package engine

import (
	"database/sql"
	"testing"

	_ "github.com/duckdb/duckdb-go/v2"
)

func TestInstallPGCompatShims(t *testing.T) {
	// Open an in-memory DuckDB database
	db, err := sql.Open("duckdb", "")
	if err != nil {
		t.Fatalf("failed to open DuckDB: %v", err)
	}
	defer db.Close()

	// Install the shims
	if err := InstallPGCompatShims(db); err != nil {
		t.Fatalf("failed to install PG compat shims: %v", err)
	}

	// Test pg_get_userbyid
	var username string
	err = db.QueryRow("SELECT pg_catalog.pg_get_userbyid(1)").Scan(&username)
	if err != nil {
		t.Errorf("pg_get_userbyid failed: %v", err)
	} else if username != "duckdb" {
		t.Errorf("pg_get_userbyid returned %q, expected 'duckdb'", username)
	}

	// Test pg_encoding_to_char
	var encoding string
	err = db.QueryRow("SELECT pg_catalog.pg_encoding_to_char(6)").Scan(&encoding)
	if err != nil {
		t.Errorf("pg_encoding_to_char failed: %v", err)
	} else if encoding != "UTF8" {
		t.Errorf("pg_encoding_to_char returned %q, expected 'UTF8'", encoding)
	}

	// Test pg_size_pretty
	var sizeStr string
	err = db.QueryRow("SELECT pg_catalog.pg_size_pretty(1048576)").Scan(&sizeStr)
	if err != nil {
		t.Errorf("pg_size_pretty failed: %v", err)
	} else if sizeStr != "1.0 MB" {
		t.Errorf("pg_size_pretty returned %q, expected '1.0 MB'", sizeStr)
	}

	// Test has_table_privilege
	var hasPriv bool
	err = db.QueryRow("SELECT pg_catalog.has_table_privilege(1, 'test', 'SELECT')").Scan(&hasPriv)
	if err != nil {
		t.Errorf("has_table_privilege failed: %v", err)
	} else if !hasPriv {
		t.Errorf("has_table_privilege returned false, expected true")
	}

	// Test pg_is_in_recovery
	var inRecovery bool
	err = db.QueryRow("SELECT pg_catalog.pg_is_in_recovery()").Scan(&inRecovery)
	if err != nil {
		t.Errorf("pg_is_in_recovery failed: %v", err)
	} else if inRecovery {
		t.Errorf("pg_is_in_recovery returned true, expected false")
	}
}

func TestDropPGCompatShims(t *testing.T) {
	// Open an in-memory DuckDB database
	db, err := sql.Open("duckdb", "")
	if err != nil {
		t.Fatalf("failed to open DuckDB: %v", err)
	}
	defer db.Close()

	// Install the shims first
	if err := InstallPGCompatShims(db); err != nil {
		t.Fatalf("failed to install PG compat shims: %v", err)
	}

	// Verify shim works
	var username string
	err = db.QueryRow("SELECT pg_catalog.pg_get_userbyid(1)").Scan(&username)
	if err != nil {
		t.Fatalf("pg_get_userbyid should work after install: %v", err)
	}

	// Drop the shims
	if err := DropPGCompatShims(db); err != nil {
		t.Fatalf("failed to drop PG compat shims: %v", err)
	}

	// Verify shim no longer works (should error)
	err = db.QueryRow("SELECT pg_catalog.pg_get_userbyid(1)").Scan(&username)
	if err == nil {
		t.Error("pg_get_userbyid should fail after drop, but it succeeded")
	}
}
