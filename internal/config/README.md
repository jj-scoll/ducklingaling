# Config Package

This package provides configuration management for ducklingaling with support for YAML files and environment variable overrides.

## Features

- YAML-based configuration with sensible defaults
- Environment variable overrides following the pattern `DUCKLINGALING_SECTION_KEY`
- Support for nested configuration (e.g., S3 settings)
- Type-safe parsing with validation
- Comprehensive error handling

## Usage

### Loading Configuration from YAML

```go
cfg, err := config.LoadConfig("config.yaml")
if err != nil {
    log.Fatal(err)
}
```

### Using Default Configuration

```go
cfg := config.DefaultConfig()
```

### Applying Environment Variable Overrides

```go
cfg := config.DefaultConfig()
if err := config.ApplyEnvOverrides(cfg); err != nil {
    log.Fatal(err)
}
```

## Environment Variables

All environment variables follow the pattern `DUCKLINGALING_SECTION_KEY`:

### Server Configuration
- `DUCKLINGALING_SERVER_PORT` - Server port (e.g., `5433`)
- `DUCKLINGALING_SERVER_HOST` - Bind address (e.g., `0.0.0.0`)
- `DUCKLINGALING_SERVER_MAX_CONNECTIONS` - Maximum concurrent connections (e.g., `200`)
- `DUCKLINGALING_SERVER_QUERY_TIMEOUT` - Query timeout duration (e.g., `60s`)

### Authentication Configuration
- `DUCKLINGALING_AUTH_METHOD` - Authentication method: `cleartext`, `md5`, or `scram-sha-256`
- `DUCKLINGALING_AUTH_USERS_FILE` - Path to users.yaml file

### Storage Configuration
- `DUCKLINGALING_STORAGE_TYPE` - Storage type: `local` or `s3`
- `DUCKLINGALING_STORAGE_PATH` - Local filesystem path or S3 path

#### S3-Specific Configuration
- `DUCKLINGALING_STORAGE_S3_BUCKET` - S3 bucket name
- `DUCKLINGALING_STORAGE_S3_PREFIX` - S3 object prefix
- `DUCKLINGALING_STORAGE_S3_REGION` - AWS region
- `DUCKLINGALING_STORAGE_S3_ENDPOINT` - Custom S3 endpoint (for MinIO, etc.)

### Catalog Configuration
- `DUCKLINGALING_CATALOG_TYPE` - Catalog type: `sqlite` or `postgres`
- `DUCKLINGALING_CATALOG_PATH` - Path for SQLite catalog
- `DUCKLINGALING_CATALOG_CONNECTION_STRING` - PostgreSQL connection string

### Cache Configuration
- `DUCKLINGALING_CACHE_ENABLED` - Enable/disable cache: `true` or `false`
- `DUCKLINGALING_CACHE_MAX_MEMORY` - Maximum cache memory (e.g., `1GB`, `2GB`)

## Examples

### Example 1: Override Server Port

```bash
export DUCKLINGALING_SERVER_PORT=5433
./ducklingaling serve
```

### Example 2: Configure S3 Storage

```bash
export DUCKLINGALING_STORAGE_TYPE=s3
export DUCKLINGALING_STORAGE_S3_BUCKET=my-duckdb-data
export DUCKLINGALING_STORAGE_S3_REGION=us-west-2
export DUCKLINGALING_STORAGE_S3_PREFIX=prod/
./ducklingaling serve
```

### Example 3: Use PostgreSQL Catalog

```bash
export DUCKLINGALING_CATALOG_TYPE=postgres
export DUCKLINGALING_CATALOG_CONNECTION_STRING="postgresql://localhost/catalog"
./ducklingaling serve
```

## Debugging

List all active environment variable overrides:

```go
overrides := config.ListEnvOverrides()
for _, override := range overrides {
    log.Println(override)
}
```

## Configuration Precedence

Configuration values are applied in the following order (later values override earlier ones):

1. Default values (defined in `DefaultConfig()`)
2. YAML configuration file values
3. Environment variable overrides

## Validation

All configuration values are validated after loading. Invalid values will return an error with a descriptive message.
