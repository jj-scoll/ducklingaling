package storage

import (
	"context"
)

// StorageBackend defines the interface for storage implementations.
// Implementations include local filesystem and S3-compatible storage.
type StorageBackend interface {
	// Init initializes the storage backend and prepares it for use.
	// It should create necessary directories, validate configurations,
	// and establish connections as needed.
	Init(ctx context.Context) error

	// GetDataPath returns the path where DuckDB database files are stored.
	// For local storage, this is a filesystem path.
	// For remote storage, this is a virtual path or prefix.
	GetDataPath() string

	// Ping verifies that the storage backend is accessible and healthy.
	// It performs a lightweight check without modifying state.
	Ping(ctx context.Context) error

	// Close releases any resources held by the storage backend.
	// It should be called when the storage backend is no longer needed.
	Close() error
}

// StorageConfig holds common configuration for storage backends.
type StorageConfig struct {
	// Type specifies the storage backend type (e.g., "local", "s3")
	Type string

	// DataPath is the base path for storing database files
	DataPath string
}

// StorageType represents the type of storage backend.
type StorageType string

const (
	// StorageTypeLocal represents local filesystem storage
	StorageTypeLocal StorageType = "local"

	// StorageTypeS3 represents S3-compatible object storage
	StorageTypeS3 StorageType = "s3"
)
