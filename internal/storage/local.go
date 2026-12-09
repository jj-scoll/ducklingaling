package storage

import (
	"fmt"
	"os"
	"path/filepath"
)

// LocalStorage implements the Backend interface for local filesystem storage.
type LocalStorage struct {
	path string
}

// NewLocalStorage creates a new LocalStorage backend with the specified path.
func NewLocalStorage(path string) *LocalStorage {
	return &LocalStorage{
		path: path,
	}
}

// Init creates the directory if it does not exist.
func (l *LocalStorage) Init() error {
	// Create directory with appropriate permissions (0755)
	if err := os.MkdirAll(l.path, 0755); err != nil {
		return fmt.Errorf("failed to create directory %s: %w", l.path, err)
	}
	return nil
}

// GetDataPath returns the local filesystem path.
func (l *LocalStorage) GetDataPath() string {
	return l.path
}

// Ping checks that the directory exists and is writable.
func (l *LocalStorage) Ping() error {
	// Check if directory exists
	info, err := os.Stat(l.path)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("directory %s does not exist", l.path)
		}
		return fmt.Errorf("failed to stat directory %s: %w", l.path, err)
	}

	// Check if it's actually a directory
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", l.path)
	}

	// Check if directory is writable by attempting to create a temporary file
	testFile := filepath.Join(l.path, ".write_test")
	f, err := os.Create(testFile)
	if err != nil {
		return fmt.Errorf("directory %s is not writable: %w", l.path, err)
	}
	f.Close()

	// Clean up test file
	if err := os.Remove(testFile); err != nil {
		// Log but don't fail if we can't remove the test file
		// The directory is still writable
		return nil
	}

	return nil
}

// Close is a no-op for local storage as there are no resources to clean up.
func (l *LocalStorage) Close() error {
	return nil
}
