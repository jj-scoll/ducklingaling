# Changelog

All notable changes to Ducklingaling will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added
- DuckLake integration for Python client library (time travel, snapshots, CDC)
- 2FA/WebAuthn support for pgwire connections
- Connection string (DSN) parsing support in Python client
- `ping()` method for connection health checks

### Fixed
- Documentation naming consistency (DuckDBLayer -> Ducklingaling)

## [0.0.3] - 2025-12-16

### Added
- Dynamic config options for runtime configuration
- `--no-systemd` flag for Docker/container installations
- Install and uninstall CLI commands
- systemd deployment files for Linux servers

### Fixed
- Password hashing for MD5 authentication
- Build compatibility on Ubuntu 22.04 for broader GLIBC support
- `chown` now runs correctly when user exists with `--no-systemd`

## [0.0.2] - 2025-12-15

### Added
- WebAuthn/2FA support for admin UI authentication
- Admin web UI for server monitoring and management
- ducklingaling Python client library (DB-API 2.0 compliant)
- Async support via asyncpg
- Connection pooling
- pandas DataFrame integration

### Changed
- Renamed project from DuckDBLayer to Ducklingaling
- Added GitHub releases workflow

### Fixed
- Removed Linux ARM64 build (compatibility issues)
- macOS builds now use macos-15 for ARM support

## [0.0.1] - 2025-12-14

### Added
- Initial release
- PostgreSQL wire protocol implementation (simple and extended query protocols)
- DuckDB query engine with DuckLake integration
- Query result caching with threshold-based invalidation
- Row-level and table-level locking for concurrent writes
- Local filesystem and S3 storage backends
- MD5 and cleartext authentication
- Basic SQL support: SELECT, INSERT, UPDATE, DELETE, CREATE TABLE, DROP TABLE
- Transaction support: BEGIN, COMMIT, ROLLBACK
- DuckDB-style preview mode
- Cache warmup on startup
- Configurable threads and memory limits

[Unreleased]: https://github.com/jj-scoll/ducklingaling/compare/v0.0.3...HEAD
[0.0.3]: https://github.com/jj-scoll/ducklingaling/compare/v0.0.2...v0.0.3
[0.0.2]: https://github.com/jj-scoll/ducklingaling/compare/v0.0.1...v0.0.2
[0.0.1]: https://github.com/jj-scoll/ducklingaling/releases/tag/v0.0.1
