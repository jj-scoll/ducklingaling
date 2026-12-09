package pgwire

import (
	"bytes"
	"fmt"
	"log/slog"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5/pgproto3"
	"github.com/jj-scoll/ducklingaling/internal/engine"
)

// COPY TO STDOUT protocol flow:
// 1. Client sends Query with "COPY ... TO STDOUT ..."
// 2. Server sends CopyOutResponse (describes format)
// 3. Server sends CopyData messages (chunks of data)
// 4. Server sends CopyDone
// 5. Server sends CommandComplete
// 6. Server sends ReadyForQuery

// isCopyToStdout checks if a query is a COPY TO STDOUT command
func isCopyToStdout(sql string) bool {
	normalized := strings.ToUpper(strings.TrimSpace(sql))
	// Match: COPY table TO STDOUT or COPY (SELECT ...) TO STDOUT
	return strings.HasPrefix(normalized, "COPY ") && strings.Contains(normalized, "TO STDOUT")
}

// parseCopyToStdout parses a COPY TO STDOUT command and returns the source query and options
// Supports:
//   - COPY table_name TO STDOUT [WITH options]
//   - COPY (SELECT ...) TO STDOUT [WITH options]
func parseCopyToStdout(sql string) (sourceQuery string, options CopyOptions, err error) {
	// Default options
	options = CopyOptions{
		Format:    "text",
		Delimiter: "\t",
		Header:    false,
		Null:      "\\N",
	}

	normalized := strings.TrimSpace(sql)

	// Check for COPY ( subquery ) TO STDOUT pattern
	subqueryPattern := regexp.MustCompile(`(?i)^COPY\s*\(\s*(.*?)\s*\)\s*TO\s+STDOUT(.*)$`)
	if matches := subqueryPattern.FindStringSubmatch(normalized); len(matches) >= 2 {
		sourceQuery = matches[1]
		if len(matches) >= 3 {
			parseOptions(matches[2], &options)
		}
		return sourceQuery, options, nil
	}

	// Check for COPY table_name TO STDOUT pattern
	tablePattern := regexp.MustCompile(`(?i)^COPY\s+([^\s(]+)\s+TO\s+STDOUT(.*)$`)
	if matches := tablePattern.FindStringSubmatch(normalized); len(matches) >= 2 {
		tableName := matches[1]
		sourceQuery = fmt.Sprintf("SELECT * FROM %s", tableName)
		if len(matches) >= 3 {
			parseOptions(matches[2], &options)
		}
		return sourceQuery, options, nil
	}

	return "", options, fmt.Errorf("invalid COPY TO STDOUT syntax: %s", sql)
}

// CopyOptions represents COPY command options
type CopyOptions struct {
	Format    string // text, csv, binary
	Delimiter string
	Header    bool
	Null      string
	Quote     string
	Escape    string
}

// parseOptions extracts options from the WITH clause
func parseOptions(optionStr string, opts *CopyOptions) {
	upper := strings.ToUpper(optionStr)

	// Check for CSV format
	if strings.Contains(upper, "CSV") || strings.Contains(upper, "FORMAT CSV") {
		opts.Format = "csv"
		opts.Delimiter = ","
	}

	// Check for HEADER
	if strings.Contains(upper, "HEADER") {
		opts.Header = true
	}

	// Check for custom delimiter
	delimPattern := regexp.MustCompile(`(?i)DELIMITER\s*[=']?\s*'([^']*)'`)
	if matches := delimPattern.FindStringSubmatch(optionStr); len(matches) >= 2 {
		opts.Delimiter = matches[1]
	}
}

// handleCopyToStdout handles COPY ... TO STDOUT commands using PostgreSQL COPY protocol
func (c *Connection) handleCopyToStdout(eng *engine.Engine, sql string) error {
	c.logger.Info("COPY TO STDOUT started", slog.String("sql", truncate(sql, 200)))

	// Parse the COPY command
	sourceQuery, options, err := parseCopyToStdout(sql)
	if err != nil {
		c.backend.Send(BuildErrorResponse(NewError(SQLStateSyntaxError, err.Error())))
		c.backend.Send(&pgproto3.ReadyForQuery{TxStatus: byte(c.txState)})
		return c.backend.Flush()
	}

	c.logger.Debug("COPY parsed",
		slog.String("source_query", truncate(sourceQuery, 200)),
		slog.String("format", options.Format),
		slog.Bool("header", options.Header))

	// Execute the source query
	result, err := eng.Execute(c.ctx, sourceQuery)
	if err != nil {
		c.backend.Send(BuildErrorResponse(NewError(SQLStateInternalError, err.Error())))
		c.backend.Send(&pgproto3.ReadyForQuery{TxStatus: byte(c.txState)})
		return c.backend.Flush()
	}

	// Determine format code (0 = text, 1 = binary)
	formatCode := uint16(0) // text format

	// Build column format codes (all text for now)
	columnFormats := make([]uint16, len(result.Columns))
	for i := range columnFormats {
		columnFormats[i] = formatCode
	}

	// Send CopyOutResponse
	c.backend.Send(&pgproto3.CopyOutResponse{
		OverallFormat:     byte(formatCode),
		ColumnFormatCodes: columnFormats,
	})

	// Flush the CopyOutResponse immediately
	if err := c.backend.Flush(); err != nil {
		return fmt.Errorf("failed to flush CopyOutResponse: %w", err)
	}

	// Send header row if requested
	if options.Header && len(result.Columns) > 0 {
		headerRow := make([]string, len(result.Columns))
		for i, col := range result.Columns {
			headerRow[i] = col.Name
		}
		headerLine := strings.Join(headerRow, options.Delimiter) + "\n"
		c.backend.Send(&pgproto3.CopyData{Data: []byte(headerLine)})
	}

	// Stream data rows
	const flushInterval = 1000
	var buf bytes.Buffer
	rowCount := 0

	for i, row := range result.Rows {
		buf.Reset()

		// Build the row
		for j, val := range row {
			if j > 0 {
				buf.WriteString(options.Delimiter)
			}

			if val == nil {
				if options.Format == "csv" {
					// CSV: empty for NULL
				} else {
					buf.WriteString(options.Null)
				}
			} else {
				strVal := fmt.Sprintf("%v", val)

				// CSV quoting for values containing delimiter, quote, or newline
				if options.Format == "csv" && needsQuoting(strVal, options.Delimiter) {
					buf.WriteByte('"')
					buf.WriteString(strings.ReplaceAll(strVal, "\"", "\"\""))
					buf.WriteByte('"')
				} else {
					buf.WriteString(strVal)
				}
			}
		}
		buf.WriteByte('\n')

		// Send CopyData
		c.backend.Send(&pgproto3.CopyData{Data: buf.Bytes()})
		rowCount++

		// Periodic flush for large result sets
		if (i+1)%flushInterval == 0 {
			if err := c.backend.Flush(); err != nil {
				return fmt.Errorf("failed to flush CopyData: %w", err)
			}
		}
	}

	// Send CopyDone
	c.backend.Send(&pgproto3.CopyDone{})

	// Send CommandComplete
	cmdTag := fmt.Sprintf("COPY %d", rowCount)
	c.backend.Send(&pgproto3.CommandComplete{CommandTag: []byte(cmdTag)})

	// Send ReadyForQuery
	c.backend.Send(&pgproto3.ReadyForQuery{TxStatus: byte(c.txState)})

	c.logger.Info("COPY TO STDOUT complete", slog.Int("rows", rowCount))

	return c.backend.Flush()
}

// needsQuoting checks if a CSV value needs to be quoted
func needsQuoting(val, delimiter string) bool {
	return strings.ContainsAny(val, delimiter+"\"\n\r")
}
