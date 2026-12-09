package migrate

import (
	"strings"
	"testing"
)

func TestTranslateType(t *testing.T) {
	tests := []struct {
		name     string
		pgType   string
		expected string
	}{
		// Serial types
		{"serial", "SERIAL", "INTEGER"},
		{"bigserial", "BIGSERIAL", "INTEGER"},
		{"smallserial", "SMALLSERIAL", "INTEGER"},

		// Integer types
		{"smallint", "SMALLINT", "SMALLINT"},
		{"integer", "INTEGER", "INTEGER"},
		{"int", "INT", "INTEGER"},
		{"bigint", "BIGINT", "BIGINT"},

		// Floating point
		{"real", "REAL", "REAL"},
		{"double precision", "DOUBLE PRECISION", "DOUBLE"},
		{"float", "FLOAT", "DOUBLE"},

		// Numeric with precision
		{"numeric", "NUMERIC(10,2)", "DECIMAL(10,2)"},
		{"decimal", "DECIMAL(5,3)", "DECIMAL(5,3)"},

		// String types
		{"varchar with length", "VARCHAR(255)", "VARCHAR(255)"},
		{"varchar", "VARCHAR", "VARCHAR"},
		{"text", "TEXT", "VARCHAR"},
		{"char", "CHAR(10)", "CHAR(10)"},

		// Boolean
		{"boolean", "BOOLEAN", "BOOLEAN"},
		{"bool", "BOOL", "BOOLEAN"},

		// Date/Time
		{"date", "DATE", "DATE"},
		{"time", "TIME", "TIME"},
		{"timestamp", "TIMESTAMP", "TIMESTAMP"},
		{"timestamptz", "TIMESTAMPTZ", "TIMESTAMPTZ"},
		{"timestamp with time zone", "TIMESTAMP WITH TIME ZONE", "TIMESTAMPTZ"},

		// Binary
		{"bytea", "BYTEA", "BLOB"},

		// JSON
		{"json", "JSON", "JSON"},
		{"jsonb", "JSONB", "JSON"},

		// UUID
		{"uuid", "UUID", "UUID"},

		// Arrays
		{"integer array", "INTEGER[]", "INTEGER[]"},
		{"text array", "TEXT[]", "VARCHAR[]"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := TranslateType(tt.pgType)
			if result != tt.expected {
				t.Errorf("TranslateType(%q) = %q, expected %q", tt.pgType, result, tt.expected)
			}
		})
	}
}

func TestTranslateColumnDef(t *testing.T) {
	tests := []struct {
		name     string
		col      DDLColumnDef
		expected string
	}{
		{
			name: "simple column",
			col: DDLColumnDef{
				Name:     "id",
				Type:     "INTEGER",
				Nullable: true,
			},
			expected: "id INTEGER",
		},
		{
			name: "primary key",
			col: DDLColumnDef{
				Name:       "id",
				Type:       "INTEGER",
				PrimaryKey: true,
				Nullable:   true,
			},
			expected: "id INTEGER PRIMARY KEY",
		},
		{
			name: "not null",
			col: DDLColumnDef{
				Name:     "name",
				Type:     "VARCHAR(100)",
				Nullable: false,
			},
			expected: "name VARCHAR(100) NOT NULL",
		},
		{
			name: "with default",
			col: DDLColumnDef{
				Name:     "active",
				Type:     "BOOLEAN",
				Default:  "true",
				Nullable: true,
			},
			expected: "active BOOLEAN DEFAULT true",
		},
		{
			name: "unique column",
			col: DDLColumnDef{
				Name:     "email",
				Type:     "VARCHAR(255)",
				Unique:   true,
				Nullable: true,
			},
			expected: "email VARCHAR(255) UNIQUE",
		},
		{
			name: "serial type translation",
			col: DDLColumnDef{
				Name:       "id",
				Type:       "SERIAL",
				PrimaryKey: true,
				Nullable:   true,
			},
			expected: "id INTEGER PRIMARY KEY",
		},
		{
			name: "text to varchar",
			col: DDLColumnDef{
				Name:     "description",
				Type:     "TEXT",
				Nullable: true,
			},
			expected: "description VARCHAR",
		},
		{
			name: "jsonb to json",
			col: DDLColumnDef{
				Name:     "metadata",
				Type:     "JSONB",
				Nullable: true,
			},
			expected: "metadata JSON",
		},
		{
			name: "bytea to blob",
			col: DDLColumnDef{
				Name:     "data",
				Type:     "BYTEA",
				Nullable: true,
			},
			expected: "data BLOB",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := TranslateColumnDef(&tt.col)
			if result != tt.expected {
				t.Errorf("TranslateColumnDef() = %q, expected %q", result, tt.expected)
			}
		})
	}
}

func TestGenerateCreateTable(t *testing.T) {
	tests := []struct {
		name         string
		schema       DDLTableSchema
		targetSchema string
		expected     string
	}{
		{
			name: "simple table",
			schema: DDLTableSchema{
				Name: "users",
				Columns: []DDLColumnDef{
					{Name: "id", Type: "INTEGER", PrimaryKey: true, Nullable: true},
					{Name: "name", Type: "VARCHAR(100)", Nullable: false},
					{Name: "email", Type: "VARCHAR(255)", Unique: true, Nullable: true},
				},
			},
			expected: `CREATE TABLE users (
  id INTEGER PRIMARY KEY,
  name VARCHAR(100) NOT NULL,
  email VARCHAR(255) UNIQUE
);`,
		},
		{
			name: "table with schema",
			schema: DDLTableSchema{
				Name:   "products",
				Schema: "public",
				Columns: []DDLColumnDef{
					{Name: "id", Type: "BIGINT", PrimaryKey: true, Nullable: true},
					{Name: "name", Type: "TEXT", Nullable: false},
					{Name: "price", Type: "NUMERIC(10,2)", Nullable: true},
				},
			},
			expected: `CREATE TABLE public.products (
  id BIGINT PRIMARY KEY,
  name VARCHAR NOT NULL,
  price DECIMAL(10,2)
);`,
		},
		{
			name: "table with composite primary key",
			schema: DDLTableSchema{
				Name: "user_roles",
				Columns: []DDLColumnDef{
					{Name: "user_id", Type: "INTEGER", Nullable: false},
					{Name: "role_id", Type: "INTEGER", Nullable: false},
				},
				PrimaryKeys: []string{"user_id", "role_id"},
			},
			expected: `CREATE TABLE user_roles (
  user_id INTEGER NOT NULL,
  role_id INTEGER NOT NULL,
  PRIMARY KEY (user_id, role_id)
);`,
		},
		{
			name: "target schema override",
			schema: DDLTableSchema{
				Name: "orders",
				Columns: []DDLColumnDef{
					{Name: "id", Type: "SERIAL", PrimaryKey: true, Nullable: true},
					{Name: "total", Type: "NUMERIC(10,2)", Nullable: true},
				},
			},
			targetSchema: "sales",
			expected: `CREATE TABLE sales.orders (
  id INTEGER PRIMARY KEY,
  total DECIMAL(10,2)
);`,
		},
		{
			name: "table with various types",
			schema: DDLTableSchema{
				Name: "test_table",
				Columns: []DDLColumnDef{
					{Name: "id", Type: "BIGSERIAL", PrimaryKey: true, Nullable: true},
					{Name: "name", Type: "TEXT", Nullable: false},
					{Name: "data", Type: "JSONB", Nullable: true},
					{Name: "binary_data", Type: "BYTEA", Nullable: true},
					{Name: "created_at", Type: "TIMESTAMPTZ", Default: "CURRENT_TIMESTAMP", Nullable: true},
					{Name: "is_active", Type: "BOOLEAN", Default: "true", Nullable: true},
				},
			},
			expected: `CREATE TABLE test_table (
  id INTEGER PRIMARY KEY,
  name VARCHAR NOT NULL,
  data JSON,
  binary_data BLOB,
  created_at TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP,
  is_active BOOLEAN DEFAULT true
);`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := GenerateCreateTable(&tt.schema, tt.targetSchema)
			if result != tt.expected {
				t.Errorf("GenerateCreateTable() mismatch:\nGot:\n%s\n\nExpected:\n%s", result, tt.expected)
			}
		})
	}
}

func TestTranslateDDL(t *testing.T) {
	tests := []struct {
		name        string
		pgDDL       string
		shouldErr   bool
		contains    []string // Strings that should be in the result
		notContains []string // Strings that should NOT be in the result
	}{
		{
			name: "simple create table with serial",
			pgDDL: `CREATE TABLE users (
				id SERIAL PRIMARY KEY,
				name TEXT NOT NULL
			);`,
			contains:    []string{"INTEGER", "VARCHAR"},
			notContains: []string{"SERIAL", "TEXT"},
		},
		{
			name: "table with bigserial",
			pgDDL: `CREATE TABLE posts (
				id BIGSERIAL PRIMARY KEY,
				title VARCHAR(255)
			);`,
			contains:    []string{"INTEGER"},
			notContains: []string{"BIGSERIAL"},
		},
		{
			name: "table with jsonb",
			pgDDL: `CREATE TABLE documents (
				id INTEGER,
				data JSONB
			);`,
			contains:    []string{"JSON"},
			notContains: []string{"JSONB"},
		},
		{
			name: "table with bytea",
			pgDDL: `CREATE TABLE files (
				id INTEGER,
				content BYTEA
			);`,
			contains:    []string{"BLOB"},
			notContains: []string{"BYTEA"},
		},
		{
			name: "unsupported type - money",
			pgDDL: `CREATE TABLE products (
				id INTEGER,
				price MONEY
			);`,
			shouldErr: true,
		},
		{
			name: "unsupported type - inet",
			pgDDL: `CREATE TABLE logs (
				id INTEGER,
				ip_address INET
			);`,
			shouldErr: true,
		},
		{
			name:      "empty DDL",
			pgDDL:     "",
			shouldErr: true,
		},
		{
			name:     "create index (should pass through)",
			pgDDL:    `CREATE INDEX idx_users_email ON users(email);`,
			contains: []string{"CREATE INDEX"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := TranslateDDL(tt.pgDDL)

			if tt.shouldErr {
				if err == nil {
					t.Errorf("TranslateDDL() expected error, got nil")
				}
				return
			}

			if err != nil {
				t.Errorf("TranslateDDL() unexpected error: %v", err)
				return
			}

			for _, str := range tt.contains {
				if !strings.Contains(result, str) {
					t.Errorf("TranslateDDL() result should contain %q, got:\n%s", str, result)
				}
			}

			for _, str := range tt.notContains {
				if strings.Contains(result, str) {
					t.Errorf("TranslateDDL() result should NOT contain %q, got:\n%s", str, result)
				}
			}
		})
	}
}

func TestTranslateDefaultValue(t *testing.T) {
	tests := []struct {
		name       string
		defaultVal string
		columnType string
		expected   string
	}{
		{
			name:       "now() to current_timestamp",
			defaultVal: "now()",
			columnType: "TIMESTAMP",
			expected:   "CURRENT_TIMESTAMP",
		},
		{
			name:       "current_timestamp",
			defaultVal: "CURRENT_TIMESTAMP",
			columnType: "TIMESTAMP",
			expected:   "CURRENT_TIMESTAMP",
		},
		{
			name:       "nextval removed",
			defaultVal: "nextval('users_id_seq'::regclass)",
			columnType: "INTEGER",
			expected:   "",
		},
		{
			name:       "uuid_generate_v4 to uuid()",
			defaultVal: "uuid_generate_v4()",
			columnType: "UUID",
			expected:   "uuid()",
		},
		{
			name:       "gen_random_uuid to uuid()",
			defaultVal: "gen_random_uuid()",
			columnType: "UUID",
			expected:   "uuid()",
		},
		{
			name:       "simple value",
			defaultVal: "0",
			columnType: "INTEGER",
			expected:   "0",
		},
		{
			name:       "string value",
			defaultVal: "'active'",
			columnType: "VARCHAR",
			expected:   "'active'",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := translateDefaultValue(tt.defaultVal, tt.columnType)
			if result != tt.expected {
				t.Errorf("translateDefaultValue(%q, %q) = %q, expected %q",
					tt.defaultVal, tt.columnType, result, tt.expected)
			}
		})
	}
}

func TestNilColumnDef(t *testing.T) {
	result := TranslateColumnDef(nil)
	if result != "" {
		t.Errorf("TranslateColumnDef(nil) should return empty string, got %q", result)
	}
}

func TestNilTableSchema(t *testing.T) {
	result := GenerateCreateTable(nil, "")
	if result != "" {
		t.Errorf("GenerateCreateTable(nil) should return empty string, got %q", result)
	}
}
