# Feature Specification: S3 Tables and Iceberg Catalog Support

**Feature Branch**: `004-s3-iceberg-catalogs`
**Created**: 2025-12-30
**Status**: Draft
**Input**: User description: "I'd like the ability to use s3 tables and iceberg as well if possible all using duckdb"

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Query Existing Iceberg Tables (Priority: P1)

As a data analyst, I want to query existing Iceberg tables stored in S3 so that I can analyze data managed by other systems (like Spark, Trino, or AWS Glue) through a familiar PostgreSQL-compatible interface.

**Why this priority**: This is the most common use case - connecting to existing data lakes where Iceberg tables already exist. It provides immediate value without requiring write capabilities.

**Independent Test**: Can be fully tested by attaching to an existing Iceberg catalog and running SELECT queries on tables, delivering read access to enterprise data lakes.

**Acceptance Scenarios**:

1. **Given** an Iceberg table exists in S3 with valid metadata, **When** a user connects and queries the table, **Then** results are returned correctly with appropriate data types mapped.
2. **Given** an Iceberg table has multiple snapshots (versions), **When** a user queries without specifying a version, **Then** the latest snapshot is returned by default.
3. **Given** AWS credentials are configured, **When** attaching to an S3-based Iceberg catalog, **Then** the connection succeeds with appropriate authentication.

---

### User Story 2 - Query AWS S3 Tables (Priority: P1)

As a data engineer, I want to query AWS S3 Tables (the managed Iceberg service) so that I can leverage AWS's serverless table storage without managing Iceberg metadata infrastructure.

**Why this priority**: S3 Tables is AWS's strategic offering for managed Iceberg, reducing operational overhead while providing the same analytical capabilities.

**Independent Test**: Can be fully tested by connecting to an AWS S3 Tables namespace and querying tables, delivering managed lakehouse access.

**Acceptance Scenarios**:

1. **Given** an AWS S3 Tables bucket with tables exists, **When** a user attaches the catalog with proper AWS credentials, **Then** the tables are accessible for querying.
2. **Given** valid IAM permissions for S3 Tables, **When** listing tables, **Then** all accessible tables are shown with their schemas.
3. **Given** an S3 Tables bucket in a specific region, **When** attaching with a different region configured, **Then** a clear error indicates the region mismatch.

---

### User Story 3 - Write to Iceberg Tables (Priority: P2)

As a data engineer, I want to insert, update, and delete data in Iceberg tables so that I can use ducklingaling as a lightweight ingestion and transformation tool for my data lake.

**Why this priority**: Write operations enable data pipelines but are more complex than reads; many users will start with read-only access.

**Independent Test**: Can be fully tested by creating a new Iceberg table, inserting rows, and verifying the data persists correctly in S3.

**Acceptance Scenarios**:

1. **Given** an attached Iceberg catalog with write permissions, **When** a user executes INSERT INTO, **Then** new data files are written to S3 and metadata is updated.
2. **Given** an Iceberg table with existing data, **When** a user executes DELETE with a predicate, **Then** the affected rows are marked deleted in metadata.
3. **Given** a write operation in progress, **When** the operation fails mid-flight, **Then** no partial data is visible and the table remains in a consistent state.

---

### User Story 4 - Time Travel Queries (Priority: P2)

As a data analyst, I want to query historical versions of Iceberg tables so that I can analyze data as it existed at a specific point in time or compare changes between versions.

**Why this priority**: Time travel is a key Iceberg differentiator; users familiar with Iceberg expect this capability.

**Independent Test**: Can be fully tested by querying an Iceberg table at a historical snapshot and comparing results to the current state.

**Acceptance Scenarios**:

1. **Given** an Iceberg table with multiple snapshots, **When** a user queries with a timestamp reference, **Then** data from that point in time is returned.
2. **Given** an Iceberg table with version history, **When** a user queries with a snapshot ID, **Then** data from that specific snapshot is returned.
3. **Given** a timestamp before the table existed, **When** a user queries with that timestamp, **Then** a clear error indicates no data exists for that time.

---

### User Story 5 - Multiple Catalog Types Simultaneously (Priority: P3)

As a data architect, I want to query from both DuckLake and Iceberg catalogs in the same session so that I can join data across different storage systems.

**Why this priority**: Cross-catalog queries enable powerful analytics but add complexity; most users will start with single-catalog access.

**Independent Test**: Can be fully tested by attaching two catalogs and running a JOIN query across them.

**Acceptance Scenarios**:

1. **Given** both DuckLake and Iceberg catalogs attached, **When** a user runs a query joining tables from each, **Then** results are returned correctly.
2. **Given** multiple catalogs attached, **When** listing tables without catalog qualifier, **Then** only the default catalog's tables are shown.
3. **Given** two catalogs with tables of the same name, **When** a user queries with fully-qualified names, **Then** the correct table from each catalog is accessed.

---

### Edge Cases

- What happens when Iceberg metadata files are corrupted or missing?
- How does the system handle S3 Tables namespace permissions that differ from bucket permissions?
- What happens when an Iceberg table is modified externally while a query is running?
- How are schema evolution scenarios handled when querying older snapshots?
- What happens when AWS credentials expire during a long-running query?

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: System MUST support attaching Iceberg catalogs stored in S3 with standard Iceberg metadata layout
- **FR-002**: System MUST support attaching AWS S3 Tables (managed Iceberg) catalogs using AWS Glue Data Catalog integration
- **FR-003**: System MUST support reading Iceberg tables with Parquet data files
- **FR-004**: System MUST map Iceberg data types to PostgreSQL-compatible wire types correctly
- **FR-005**: System MUST support time travel queries using both timestamp and snapshot ID references
- **FR-006**: System MUST support INSERT operations to Iceberg tables with proper metadata updates
- **FR-007**: System MUST support DELETE operations with predicate pushdown for efficient soft deletes
- **FR-008**: System MUST allow multiple catalogs (DuckLake and/or Iceberg) to be attached simultaneously
- **FR-009**: System MUST support all existing S3 credential sources (env, profile, IAM, SSO) for Iceberg access
- **FR-010**: System MUST provide clear error messages when Iceberg-specific operations fail
- **FR-011**: System MUST expose Iceberg catalog configuration through the same configuration file format used for DuckLake

### Key Entities

- **Catalog**: Represents a logical catalog (DuckLake, Iceberg, or S3 Tables) with its connection parameters
- **Iceberg Table**: A table stored in Iceberg format with metadata pointing to Parquet data files
- **Snapshot**: A point-in-time version of an Iceberg table
- **S3 Tables Namespace**: An AWS-managed container for S3 Tables within a bucket

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Users can connect to and query Iceberg tables within 5 seconds of catalog attachment
- **SC-002**: Read queries on Iceberg tables perform within 20% of equivalent DuckLake table queries for comparable data sizes
- **SC-003**: Time travel queries return correct historical data for any snapshot within the table's retention period
- **SC-004**: Write operations to Iceberg tables complete successfully with ACID guarantees
- **SC-005**: Users can seamlessly switch between DuckLake and Iceberg catalogs without reconnecting
- **SC-006**: 100% of existing S3 credential configurations work for Iceberg catalog access without additional setup

## Assumptions

1. Users have DuckDB's Iceberg extension available (it will be installed/loaded automatically like the DuckLake extension)
2. Iceberg tables use Parquet as the underlying data format (ORC and Avro are out of scope for initial release)
3. AWS S3 Tables uses the AWS Glue Data Catalog or S3 Tables API for metadata access
4. Schema evolution operations (ALTER TABLE) on Iceberg are out of scope for initial release
5. Iceberg catalog types supported initially: Hadoop-style (files in S3), AWS Glue Catalog, S3 Tables
6. Merge-on-read (UPDATE) operations are out of scope; copy-on-write only for writes
