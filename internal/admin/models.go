// Package admin provides view models and data structures for the admin web UI.
// These models are optimized for display in the web interface and may differ
// from internal database representations.
package admin

import (
	"time"
)

// ServerStatus represents the server status information displayed on the dashboard.
// Task T019: Dashboard server status view model
type ServerStatus struct {
	// Server info
	Uptime          time.Duration
	UptimeFormatted string
	StartTime       time.Time

	// Connection metrics
	ActiveConnections int64
	TotalConnections  int64

	// Query metrics
	TotalQueries int64
	AvgLatencyMs int64

	// Storage info
	StorageType string
	StoragePath string
	CatalogType string

	// Cache status
	CacheEnabled   bool
	CacheMaxMemory string

	// Version info
	DuckDBVersion   string
	DuckLakeVersion string
	Platform        string
}

// TableInfo represents basic table metadata for the tables list view.
// Task T025: Table information view model
type TableInfo struct {
	Schema      string
	Name        string
	RowCount    int64
	ColumnCount int
}

// ColumnInfo represents column metadata for table detail views.
// Task T025: Column information view model
type ColumnInfo struct {
	Name         string
	DataType     string
	IsNullable   bool
	DefaultValue string
	OrdinalPos   int
}

// TableDetail represents detailed table information including columns and sample data.
// Task T026: Table detail view model
type TableDetail struct {
	Schema     string
	Name       string
	Columns    []ColumnInfo
	RowCount   int64
	SampleRows [][]interface{}
	SampleCols []string
}

// QueryRequest represents a SQL query request from the web UI.
// Task T035: Query request view model
type QueryRequest struct {
	SQL   string
	Limit int
}

// QueryResult represents the result of a SQL query execution.
// Task T035: Query result view model
type QueryResult struct {
	Columns       []string
	Rows          [][]interface{}
	RowCount      int
	TruncatedAt   int
	ExecutionTime time.Duration
	Error         string
}

// ConfigView represents the complete server configuration for display.
// Task T043: Configuration view models
type ConfigView struct {
	Server      ServerConfigView
	Auth        AuthConfigView
	Storage     StorageConfigView
	Catalog     CatalogConfigView
	Cache       CacheConfigView
	DuckDB      DuckDBConfigView
	Maintenance MaintenanceConfigView
	Admin       AdminConfigView
}

// ServerConfigView represents server configuration settings.
type ServerConfigView struct {
	Port           int
	Host           string
	MaxConnections int
	QueryTimeout   string // Formatted duration string
	MaxResultRows  int
}

// AuthConfigView represents authentication configuration settings.
type AuthConfigView struct {
	Method    string
	UsersFile string
}

// StorageConfigView represents storage backend configuration settings.
type StorageConfigView struct {
	Type string
	Path string
	S3   *S3ConfigView
}

// S3ConfigView represents S3-specific configuration settings.
type S3ConfigView struct {
	Bucket           string
	Prefix           string
	Region           string
	Endpoint         string
	CredentialSource string
	Profile          string
	Refresh          bool
}

// CatalogConfigView represents catalog configuration settings.
type CatalogConfigView struct {
	Type             string
	Path             string
	ConnectionString string
	AWSSecret        *AWSSecretConfigView
}

// AWSSecretConfigView represents AWS Secrets Manager configuration.
type AWSSecretConfigView struct {
	Name    string
	Region  string
	Profile string
}

// CacheConfigView represents cache configuration settings.
type CacheConfigView struct {
	Enabled   bool
	MaxMemory string
	Path      string
}

// DuckDBConfigView represents DuckDB engine configuration settings.
type DuckDBConfigView struct {
	Threads                         int
	MemoryLimit                     string
	ParquetCompression              string
	ParquetCompressionLevel         int
	ParquetRowGroupSize             int
	ParquetDictionaryRatioThreshold float64
}

// MaintenanceConfigView represents maintenance configuration settings.
type MaintenanceConfigView struct {
	Enabled                  bool
	CheckpointInterval       string // Formatted duration string
	ExpireSnapshotsInterval  string // Formatted duration string
	ExpireSnapshotsOlderThan string // Formatted duration string
	CleanupFilesInterval     string // Formatted duration string
	CleanupFilesOlderThan    string // Formatted duration string
	OrphanCleanupInterval    string // Formatted duration string
	MergeFilesInterval       string // Formatted duration string
	RewriteFilesInterval     string // Formatted duration string
	RewriteDeleteThreshold   float64
	DryRun                   bool
}

// AdminConfigView represents admin UI configuration settings.
type AdminConfigView struct {
	Enabled        bool
	Port           int
	SessionTimeout string // Formatted duration string
	SecureCookies  bool
}

// UserView represents a user for display and editing in the admin UI.
type UserView struct {
	Username          string
	AuthMethod        string
	PasswordCleartext string   // For editing - cleartext password
	Databases         []string // Database access list
	DatabasesStr      string   // Comma-separated databases for form display
	Role              string   // User role: "admin" or "viewer"
}

// PageContext contains common context data for all pages.
type PageContext struct {
	ActivePage   string
	PageTitle    string
	PageSubtitle string
	Username     string
}

// SchemaInfo represents the complete database schema with tables and relationships.
type SchemaInfo struct {
	Tables        []SchemaTable
	Relationships []SchemaRelationship
}

// SchemaTable represents a table in the schema visualization.
type SchemaTable struct {
	Schema      string
	Name        string
	Columns     []SchemaColumn
	RowCount    int64
	PrimaryKeys []string
}

// SchemaColumn represents a column in a table for schema visualization.
type SchemaColumn struct {
	Name       string
	DataType   string
	IsNullable bool
	IsPrimary  bool
}

// SchemaRelationship represents a foreign key relationship between tables.
type SchemaRelationship struct {
	FromSchema string
	FromTable  string
	FromColumn string
	ToSchema   string
	ToTable    string
	ToColumn   string
}

// SavedQuery represents a saved SQL query that can be loaded and reused.
type SavedQuery struct {
	ID          string    // UUID or incremental ID
	Name        string    // User-friendly name for the query
	SQL         string    // The SQL query text
	Description string    // Optional description
	CreatedBy   string    // Username who created it
	CreatedAt   time.Time // When it was created
	IsPublic    bool      // If true, visible to all users; if false, only to creator
}

// QueryHistoryView represents a query history entry formatted for display in templates.
type QueryHistoryView struct {
	SQL           string // The SQL query text
	Username      string // Who ran the query
	Timestamp     string // Formatted timestamp (e.g., "2:04 PM")
	TimestampFull string // Full timestamp for tooltips
	ExecutionTime string // Formatted execution time (e.g., "123ms")
	RowCount      int    // Number of rows returned
	Success       bool   // Whether the query succeeded
	ErrorMessage  string // Error message if failed
	StatusClass   string // CSS class for status indicator ("success" or "error")
	TruncatedSQL  string // Shortened SQL for display (first 100 chars)
	IsTruncated   bool   // Whether SQL was truncated for display
}

// DatabaseStats represents database statistics for the stats page.
type DatabaseStats struct {
	// Memory and performance
	MemoryUsage        string
	MemoryLimit        string
	MemoryUsageBytes   int64
	MemoryLimitBytes   int64
	MemoryUsagePercent float64

	// Storage statistics
	DatabaseSize      string
	DatabaseSizeBytes int64
	TableCount        int64
	TotalRowCount     int64

	// Connection and query metrics
	ActiveConnections int64
	TotalConnections  int64
	QueryThroughput   float64 // queries per minute
	AvgLatencyMs      int64
	TotalQueries      int64

	// Cache statistics (if enabled)
	CacheEnabled   bool
	CacheHitRate   float64
	CacheSize      string
	CacheSizeBytes int64

	// Timestamp for refresh
	CollectedAt    time.Time
	CollectedAtStr string
}

// SessionView represents a session for display in the admin UI.
type SessionView struct {
	ID            string
	Username      string
	IPAddress     string
	CreatedAt     string
	LastSeen      string
	IsCurrent     bool
	CreatedAtUnix int64
	LastSeenUnix  int64
}

// ConnectionView represents a connection for display in the admin UI.
type ConnectionView struct {
	ID                    uint32
	Username              string
	Database              string
	RemoteAddr            string
	ConnectedAt           time.Time
	ConnectedAtFormatted  string
	LastActivity          time.Time
	LastActivityFormatted string
	CurrentQuery          string
	TxState               string
	TwoFAPending          bool
}
