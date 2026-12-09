package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
)

// schemaHandler displays the database schema visualization
func (s *AdminServer) schemaHandler(w http.ResponseWriter, r *http.Request) {
	// Only allow GET requests
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Get username from session
	username := s.getSessionUsername(r)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Fetch schema information
	schemaInfo, err := s.fetchSchemaInfo(ctx)
	if err != nil {
		slog.Error("Failed to fetch schema info", "error", err)
		http.Error(w, "Failed to fetch schema information", http.StatusInternalServerError)
		return
	}

	// Prepare data for template
	data := map[string]interface{}{
		"ActivePage":    "schema",
		"PageTitle":     "Schema",
		"PageSubtitle":  "Database schema visualization",
		"Username":      username,
		"Tables":        schemaInfo.Tables,
		"Relationships": schemaInfo.Relationships,
	}

	// Render template
	err = s.templates["schema.html"].ExecuteTemplate(w, "schema.html", data)
	if err != nil {
		slog.Error("Failed to render schema page", "error", err)
		http.Error(w, "Failed to render schema page", http.StatusInternalServerError)
	}
}

// schemaAPIHandler returns schema information as JSON
func (s *AdminServer) schemaAPIHandler(w http.ResponseWriter, r *http.Request) {
	// Only allow GET requests
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Fetch schema information
	schemaInfo, err := s.fetchSchemaInfo(ctx)
	if err != nil {
		slog.Error("Failed to fetch schema info for API", "error", err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprintf(w, `{"error": "%s"}`, err.Error())
		return
	}

	// Return as JSON
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(schemaInfo); err != nil {
		slog.Error("Failed to encode schema info as JSON", "error", err)
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
	}
}

// fetchSchemaInfo retrieves complete schema information including tables, columns, and relationships
func (s *AdminServer) fetchSchemaInfo(ctx context.Context) (*SchemaInfo, error) {
	schemaInfo := &SchemaInfo{
		Tables:        []SchemaTable{},
		Relationships: []SchemaRelationship{},
	}

	// Query to get all tables with their columns
	tablesSQL := `
		SELECT
			t.schema_name,
			t.table_name,
			c.column_name,
			c.data_type,
			c.is_nullable
		FROM duckdb_tables() t
		JOIN duckdb_columns() c
			ON t.database_name = c.database_name
			AND t.schema_name = c.schema_name
			AND t.table_name = c.table_name
		WHERE t.schema_name NOT IN ('information_schema', 'pg_catalog')
			AND t.internal = false
		ORDER BY t.schema_name, t.table_name, c.column_index
	`

	result, err := s.engine.QueryInformationSchemaTables(ctx, tablesSQL)
	if err != nil {
		return nil, fmt.Errorf("failed to query schema tables: %w", err)
	}

	// Build table map to organize columns by table
	tableMap := make(map[string]*SchemaTable)
	var tableKeys []string // Preserve order

	for _, row := range result.Rows {
		if len(row) < 5 {
			continue
		}

		schema, _ := row[0].(string)
		tableName, _ := row[1].(string)
		columnName, _ := row[2].(string)
		dataType, _ := row[3].(string)
		isNullable := false
		if nullable, ok := row[4].(bool); ok {
			isNullable = nullable
		}

		// Skip memory/system tables
		if schema == "memory" || schema == "system" || schema == "temp" {
			continue
		}

		tableKey := schema + "." + tableName
		table, exists := tableMap[tableKey]
		if !exists {
			table = &SchemaTable{
				Schema:      schema,
				Name:        tableName,
				Columns:     []SchemaColumn{},
				PrimaryKeys: []string{},
			}
			tableMap[tableKey] = table
			tableKeys = append(tableKeys, tableKey)
		}

		table.Columns = append(table.Columns, SchemaColumn{
			Name:       columnName,
			DataType:   dataType,
			IsNullable: isNullable,
			IsPrimary:  false, // Will be set below
		})
	}

	// Query for primary keys
	pkSQL := `
		SELECT
			schema_name,
			table_name,
			constraint_text
		FROM duckdb_constraints()
		WHERE constraint_type = 'PRIMARY KEY'
	`

	pkResult, err := s.engine.QueryInformationSchemaTables(ctx, pkSQL)
	if err == nil {
		for _, row := range pkResult.Rows {
			if len(row) < 3 {
				continue
			}

			schema, _ := row[0].(string)
			tableName, _ := row[1].(string)
			constraintText, _ := row[2].(string)

			tableKey := schema + "." + tableName
			if table, exists := tableMap[tableKey]; exists {
				// Parse PRIMARY KEY constraint text to extract column names
				// Format is typically: "PRIMARY KEY(column1, column2)"
				pkCols := parsePrimaryKeyColumns(constraintText)
				table.PrimaryKeys = pkCols

				// Mark columns as primary
				for i := range table.Columns {
					for _, pkCol := range pkCols {
						if table.Columns[i].Name == pkCol {
							table.Columns[i].IsPrimary = true
						}
					}
				}
			}
		}
	}

	// Get row counts for each table (in parallel for speed)
	var wg sync.WaitGroup
	for _, tableKey := range tableKeys {
		wg.Add(1)
		go func(key string) {
			defer wg.Done()
			table := tableMap[key]
			dbName := s.findTableDatabase(ctx, table.Schema, table.Name)
			table.RowCount = s.getTableRowCount(ctx, dbName, table.Schema, table.Name)
		}(tableKey)
	}
	wg.Wait()

	// Convert map to slice in preserved order
	for _, key := range tableKeys {
		schemaInfo.Tables = append(schemaInfo.Tables, *tableMap[key])
	}

	// Query for foreign key relationships
	fkSQL := `
		SELECT
			schema_name,
			table_name,
			constraint_text
		FROM duckdb_constraints()
		WHERE constraint_type = 'FOREIGN KEY'
	`

	fkResult, err := s.engine.QueryInformationSchemaTables(ctx, fkSQL)
	if err == nil {
		for _, row := range fkResult.Rows {
			if len(row) < 3 {
				continue
			}

			schema, _ := row[0].(string)
			tableName, _ := row[1].(string)
			constraintText, _ := row[2].(string)

			// Parse FOREIGN KEY constraint
			// Format: "FOREIGN KEY(column) REFERENCES schema.table(column)"
			if rel := parseForeignKeyConstraint(schema, tableName, constraintText); rel != nil {
				schemaInfo.Relationships = append(schemaInfo.Relationships, *rel)
			}
		}
	}

	return schemaInfo, nil
}

// parsePrimaryKeyColumns extracts column names from a PRIMARY KEY constraint text
func parsePrimaryKeyColumns(constraintText string) []string {
	// Format: "PRIMARY KEY(column1, column2)" or "PRIMARY KEY (column1, column2)"
	start := strings.Index(constraintText, "(")
	end := strings.LastIndex(constraintText, ")")

	if start == -1 || end == -1 || end <= start {
		return []string{}
	}

	columnsStr := constraintText[start+1 : end]
	columns := strings.Split(columnsStr, ",")

	result := make([]string, 0, len(columns))
	for _, col := range columns {
		col = strings.TrimSpace(col)
		// Remove quotes if present
		col = strings.Trim(col, `"`)
		if col != "" {
			result = append(result, col)
		}
	}

	return result
}

// parseForeignKeyConstraint parses a FOREIGN KEY constraint and returns a SchemaRelationship
func parseForeignKeyConstraint(fromSchema, fromTable, constraintText string) *SchemaRelationship {
	// Format: "FOREIGN KEY(column) REFERENCES schema.table(column)"
	// or: "FOREIGN KEY (column) REFERENCES table(column)"

	// Extract source column
	fkStart := strings.Index(constraintText, "(")
	fkEnd := strings.Index(constraintText, ")")
	if fkStart == -1 || fkEnd == -1 || fkEnd <= fkStart {
		return nil
	}
	fromColumn := strings.TrimSpace(constraintText[fkStart+1 : fkEnd])
	fromColumn = strings.Trim(fromColumn, `"`)

	// Extract REFERENCES clause
	referencesIdx := strings.Index(strings.ToUpper(constraintText), "REFERENCES")
	if referencesIdx == -1 {
		return nil
	}
	referencesClause := strings.TrimSpace(constraintText[referencesIdx+10:]) // Skip "REFERENCES"

	// Extract target table and column
	refStart := strings.Index(referencesClause, "(")
	if refStart == -1 {
		return nil
	}

	tableRef := strings.TrimSpace(referencesClause[:refStart])
	refEnd := strings.Index(referencesClause, ")")
	if refEnd == -1 {
		return nil
	}
	toColumn := strings.TrimSpace(referencesClause[refStart+1 : refEnd])
	toColumn = strings.Trim(toColumn, `"`)

	// Parse schema.table or just table
	toSchema := fromSchema // Default to same schema
	toTable := tableRef
	if strings.Contains(tableRef, ".") {
		parts := strings.Split(tableRef, ".")
		if len(parts) == 2 {
			toSchema = strings.Trim(parts[0], `"`)
			toTable = strings.Trim(parts[1], `"`)
		}
	}
	toTable = strings.Trim(toTable, `"`)

	return &SchemaRelationship{
		FromSchema: fromSchema,
		FromTable:  fromTable,
		FromColumn: fromColumn,
		ToSchema:   toSchema,
		ToTable:    toTable,
		ToColumn:   toColumn,
	}
}
