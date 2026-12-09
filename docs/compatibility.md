# PostgreSQL Compatibility

This document details Ducklingaling's compatibility with PostgreSQL, including supported features, known limitations, and workarounds.

## Overview

Ducklingaling implements the PostgreSQL wire protocol, allowing standard PostgreSQL clients to connect and execute queries. Under the hood, queries are executed by DuckDB with data stored in Parquet files via DuckLake.

**Compatibility Target:** PostgreSQL 14+ wire protocol

## Wire Protocol Support

### Simple Query Protocol

| Feature | Status | Notes |
|---------|--------|-------|
| Query message | Supported | Direct SQL execution |
| RowDescription | Supported | Column metadata |
| DataRow | Supported | Result rows |
| CommandComplete | Supported | Affected row counts |
| ReadyForQuery | Supported | Transaction state |
| ErrorResponse | Supported | PostgreSQL error codes |

### Extended Query Protocol

| Feature | Status | Notes |
|---------|--------|-------|
| Parse | Supported | Prepared statement creation |
| Bind | Supported | Parameter binding |
| Describe | Supported | Statement/portal metadata |
| Execute | Supported | Query execution |
| Sync | Supported | Transaction sync point |
| Close | Supported | Statement/portal cleanup |

### Not Implemented

| Feature | Reason |
|---------|--------|
| COPY protocol | Future enhancement |
| LISTEN/NOTIFY | DuckDB doesn't support pub/sub |
| Streaming replication | Not applicable to Parquet storage |
| Logical replication | Not applicable |

## Data Types

### Fully Supported

| PostgreSQL Type | DuckDB Type | OID | Notes |
|-----------------|-------------|-----|-------|
| `INTEGER` | `INTEGER` | 23 | Direct mapping |
| `BIGINT` | `BIGINT` | 20 | Direct mapping |
| `SMALLINT` | `SMALLINT` | 21 | Direct mapping |
| `TEXT` | `VARCHAR` | 25 | Unlimited length |
| `VARCHAR(n)` | `VARCHAR` | 1043 | Length constraint ignored |
| `CHAR(n)` | `VARCHAR` | 1042 | Stored as VARCHAR |
| `BOOLEAN` | `BOOLEAN` | 16 | Direct mapping |
| `REAL` | `FLOAT` | 700 | 32-bit float |
| `DOUBLE PRECISION` | `DOUBLE` | 701 | 64-bit float |
| `NUMERIC(p,s)` | `DECIMAL(p,s)` | 1700 | Precision preserved |
| `TIMESTAMP` | `TIMESTAMP` | 1114 | Microsecond precision |
| `TIMESTAMPTZ` | `TIMESTAMPTZ` | 1184 | With timezone |
| `DATE` | `DATE` | 1082 | Direct mapping |
| `TIME` | `TIME` | 1083 | Without timezone |
| `BYTEA` | `BLOB` | 17 | Binary data |
| `JSON` | `JSON` | 114 | Via DuckDB JSON extension |
| `JSONB` | `JSON` | 3802 | Treated as JSON (no binary optimization) |
| `UUID` | `UUID` | 2950 | Direct mapping |

### Partially Supported

| PostgreSQL Type | Limitation |
|-----------------|------------|
| `SERIAL` | Use `INTEGER` with application-generated IDs |
| `BIGSERIAL` | Use `BIGINT` with application-generated IDs |
| `INTERVAL` | Basic support, some edge cases may differ |

### Not Supported

| PostgreSQL Type | Workaround |
|-----------------|------------|
| Array types (`INT[]`, `TEXT[]`) | Use JSON arrays |
| Composite types | Use JSON objects |
| Range types (`INT4RANGE`) | Store as two columns |
| Geometric types (`POINT`, `LINE`) | Store as numeric columns |
| Network types (`INET`, `CIDR`) | Store as TEXT |
| Enum types | Store as TEXT |
| Domain types | Use base type directly |

## SQL Compatibility

### DDL (Data Definition Language)

| Statement | Status | Notes |
|-----------|--------|-------|
| `CREATE TABLE` | Supported | Basic syntax |
| `DROP TABLE` | Supported | `IF EXISTS` supported |
| `ALTER TABLE ADD COLUMN` | Supported | |
| `ALTER TABLE DROP COLUMN` | Supported | |
| `CREATE INDEX` | Limited | DuckDB manages indexes automatically |
| `DROP INDEX` | Limited | |
| `CREATE SCHEMA` | Supported | |
| `DROP SCHEMA` | Supported | |

**Not Supported DDL:**

| Statement | Reason |
|-----------|--------|
| `PRIMARY KEY` constraint | DuckLake limitation |
| `FOREIGN KEY` constraint | DuckLake limitation |
| `UNIQUE` constraint | DuckLake limitation |
| `CHECK` constraint | DuckLake limitation |
| `CREATE FUNCTION` | DuckDB doesn't support user-defined functions via SQL |
| `CREATE PROCEDURE` | Not supported |
| `CREATE TRIGGER` | Not supported |
| `CREATE VIEW` | Planned for future |

### DML (Data Manipulation Language)

| Statement | Status | Notes |
|-----------|--------|-------|
| `SELECT` | Supported | Full DuckDB SQL support |
| `INSERT` | Supported | Single and multi-row |
| `UPDATE` | Supported | |
| `DELETE` | Supported | |
| `TRUNCATE` | Supported | |

**Supported SELECT Features:**

- `WHERE`, `ORDER BY`, `GROUP BY`, `HAVING`
- `LIMIT`, `OFFSET`
- `JOIN` (INNER, LEFT, RIGHT, FULL, CROSS)
- Subqueries (scalar, IN, EXISTS)
- `UNION`, `INTERSECT`, `EXCEPT`
- Window functions (`ROW_NUMBER`, `RANK`, `LAG`, `LEAD`, etc.)
- Common Table Expressions (`WITH`)
- Aggregate functions (`COUNT`, `SUM`, `AVG`, `MIN`, `MAX`, etc.)

### Transactions

| Feature | Status | Notes |
|---------|--------|-------|
| `BEGIN` | Supported | Starts transaction |
| `COMMIT` | Supported | Commits to DuckLake/Parquet |
| `ROLLBACK` | Supported | Discards changes |
| `SAVEPOINT` | Not Supported | DuckDB limitation |
| `ROLLBACK TO SAVEPOINT` | Not Supported | DuckDB limitation |
| Autocommit | Supported | Default mode |

**Transaction Isolation:**

Ducklingaling uses DuckLake's optimistic concurrency control:
- Concurrent transactions can run in parallel
- Conflicts are detected at commit time
- On conflict, the later transaction fails with an error

## System Catalogs

### Supported

| Catalog | Notes |
|---------|-------|
| `information_schema.tables` | Table metadata |
| `information_schema.columns` | Column metadata |
| `information_schema.schemata` | Schema metadata |

### Not Supported

| Catalog | Reason |
|---------|--------|
| `pg_catalog.*` | Would require extensive emulation |
| `pg_stat_*` | Statistics not applicable |
| `pg_settings` | Configuration differs |

## Client Compatibility

### Tested Clients

| Client | Version | Status |
|--------|---------|--------|
| psql | 14+ | Works |
| pgx (Go) | v5 | Works (extended protocol) |
| psycopg2 (Python) | 2.9+ | Works |
| psycopg3 (Python) | 3.1+ | Works |
| node-postgres | 8+ | Works |
| JDBC | 42+ | Works |

### Known Client Issues

**pgAdmin:**
- Schema browser may fail due to missing `pg_catalog` tables
- Query execution works

**DBeaver:**
- Connection works
- Some metadata queries may fail
- SQL execution works

**DataGrip:**
- Basic functionality works
- Some introspection features limited

## Function Compatibility

### Supported Functions

DuckDB provides many PostgreSQL-compatible functions:

**String Functions:**
`concat`, `length`, `lower`, `upper`, `trim`, `substring`, `replace`, `split_part`, `regexp_matches`

**Date/Time Functions:**
`now()`, `current_timestamp`, `date_trunc`, `date_part`, `extract`, `age`

**Aggregate Functions:**
`count`, `sum`, `avg`, `min`, `max`, `string_agg`, `array_agg`

**Mathematical Functions:**
`abs`, `ceil`, `floor`, `round`, `power`, `sqrt`, `log`, `exp`

### Function Differences

| PostgreSQL | DuckDB | Notes |
|------------|--------|-------|
| `to_char(timestamp, format)` | `strftime(timestamp, format)` | Different format strings |
| `generate_series()` | `generate_series()` | Syntax compatible |
| `random()` | `random()` | Compatible |

## Default Value Limitations

DuckLake has restrictions on column defaults:

| Default Type | Status |
|--------------|--------|
| Literal values | Supported (`DEFAULT 0`, `DEFAULT 'active'`) |
| `DEFAULT NULL` | Supported |
| `DEFAULT CURRENT_TIMESTAMP` | Not Supported |
| `DEFAULT now()` | Not Supported |
| `DEFAULT gen_random_uuid()` | Not Supported |
| Sequence references | Not Supported |

**Workaround:** Set these values in application code before INSERT.

## Concurrency Behavior

### Write Concurrency

Ducklingaling uses a two-level locking strategy:

1. **Row-level locks** - For UPDATE/DELETE with `WHERE id = N`
2. **Table-level locks** - Fallback when row ID can't be extracted

**DuckLake Conflicts:**

Even with application-level locking, DuckLake may detect conflicts at the storage level:

```
Transaction conflict - attempting to delete from file with index "X"
- but another transaction has deleted from it
```

This is expected under heavy concurrent writes to the same data. The application should retry the transaction.

### Read Concurrency

Reads are not blocked by writes. The cache serves consistent snapshots.

## Migration from PostgreSQL

### Automatic Type Mapping

The `ducklingaling migrate` command handles type mapping:

```bash
ducklingaling migrate --from postgres://user:pass@host/db
```

### Manual Adjustments Needed

After migration, you may need to:

1. Remove `PRIMARY KEY` constraints (data is preserved, just no constraint)
2. Remove `FOREIGN KEY` constraints
3. Replace `SERIAL` columns with `INTEGER`
4. Update application code that relies on sequences

### Validation

```bash
# Compare row counts
ducklingaling validate --rowcount

# Compare checksums
ducklingaling validate --checksum
```

## Error Handling

### PostgreSQL Error Codes

Ducklingaling maps DuckDB errors to PostgreSQL error codes where possible:

| Error Category | PostgreSQL Code | Example |
|----------------|-----------------|---------|
| Syntax error | 42601 | Invalid SQL |
| Undefined table | 42P01 | Table doesn't exist |
| Undefined column | 42703 | Column doesn't exist |
| Duplicate key | 23505 | Unique violation (if enforced) |
| Transaction conflict | 40001 | Serialization failure |

### DuckDB-Specific Errors

Some DuckDB errors don't have PostgreSQL equivalents:
- File I/O errors (Parquet read/write)
- Extension loading errors
- Memory limit errors

These are returned with error code `XX000` (internal error) and a descriptive message.

## Performance Considerations

### Query Optimization

DuckDB's optimizer differs from PostgreSQL:

- Columnar storage favors analytical queries
- No B-tree indexes (DuckDB uses adaptive radix trees internally)
- Aggregations are typically faster
- Point lookups may be slower without caching

### Caching

Enable caching for read-heavy workloads:

```yaml
cache:
  enabled: true
  max_memory: "1GB"
```

Cache is invalidated automatically when data changes.

## Reporting Issues

If you encounter compatibility issues:

1. Check this document for known limitations
2. Search existing GitHub issues
3. Open a new issue with:
   - PostgreSQL version you're migrating from
   - Client library and version
   - Minimal reproducing query
   - Expected vs actual behavior
