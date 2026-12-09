// Package integration provides comprehensive PostgreSQL compatibility tests for ducklingaling.
// These tests verify that ducklingaling correctly implements PostgreSQL wire protocol and SQL semantics.
package integration

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// TestConfig holds configuration for integration tests
type TestConfig struct {
	Host     string
	Port     int
	User     string
	Password string
	Database string
}

// DefaultTestConfig returns default test configuration
func DefaultTestConfig() TestConfig {
	return TestConfig{
		Host:     getEnvOrDefault("DUCKLINGALING_TEST_HOST", "127.0.0.1"),
		Port:     5432,
		User:     getEnvOrDefault("DUCKLINGALING_TEST_USER", "admin"),
		Password: getEnvOrDefault("DUCKLINGALING_TEST_PASSWORD", "admin"),
		Database: getEnvOrDefault("DUCKLINGALING_TEST_DATABASE", "main"),
	}
}

func getEnvOrDefault(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// ConnString returns a PostgreSQL connection string
func (c TestConfig) ConnString() string {
	return fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=disable",
		c.User, c.Password, c.Host, c.Port, c.Database)
}

// setupTestDB creates a connection and returns cleanup function
func setupTestDB(t *testing.T) (*sql.DB, func()) {
	t.Helper()

	cfg := DefaultTestConfig()
	db, err := sql.Open("pgx", cfg.ConnString())
	if err != nil {
		t.Fatalf("Failed to open connection: %v", err)
	}

	// Test the connection
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		db.Close()
		t.Fatalf("Failed to ping database: %v", err)
	}

	cleanup := func() {
		db.Close()
	}

	return db, cleanup
}

// ===========================================================================
// DDL Tests - Data Definition Language
// ===========================================================================

func TestDDL_CreateTable(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	tests := []struct {
		name string
		sql  string
	}{
		{
			name: "simple table",
			sql:  "CREATE TABLE test_simple (id INTEGER, name VARCHAR(100))",
		},
		{
			name: "table with primary key",
			sql:  "CREATE TABLE test_pk (id INTEGER PRIMARY KEY, name VARCHAR(100))",
		},
		{
			name: "table with multiple columns",
			sql: `CREATE TABLE test_multi (
				id INTEGER,
				name VARCHAR(100),
				email VARCHAR(255),
				age INTEGER,
				salary DECIMAL(10,2),
				active BOOLEAN,
				created_at TIMESTAMP
			)`,
		},
		{
			name: "table with default values",
			sql: `CREATE TABLE test_defaults (
				id INTEGER,
				status VARCHAR(20) DEFAULT 'pending',
				count INTEGER DEFAULT 0,
				created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
			)`,
		},
		{
			name: "table with not null constraints",
			sql: `CREATE TABLE test_notnull (
				id INTEGER NOT NULL,
				name VARCHAR(100) NOT NULL
			)`,
		},
		{
			name: "table if not exists",
			sql:  "CREATE TABLE IF NOT EXISTS test_ifnotexists (id INTEGER)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Extract table name for cleanup
			tableName := extractTableName(tt.sql)

			// Cleanup before and after
			db.Exec("DROP TABLE IF EXISTS " + tableName)
			defer db.Exec("DROP TABLE IF EXISTS " + tableName)

			_, err := db.Exec(tt.sql)
			if err != nil {
				t.Errorf("CREATE TABLE failed: %v", err)
			}
		})
	}
}

func TestDDL_DropTable(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	// Create table first
	_, err := db.Exec("CREATE TABLE test_drop (id INTEGER)")
	if err != nil {
		t.Fatalf("Setup failed: %v", err)
	}

	// Test DROP TABLE
	_, err = db.Exec("DROP TABLE test_drop")
	if err != nil {
		t.Errorf("DROP TABLE failed: %v", err)
	}

	// Test DROP TABLE IF EXISTS (should not error)
	_, err = db.Exec("DROP TABLE IF EXISTS test_drop")
	if err != nil {
		t.Errorf("DROP TABLE IF EXISTS failed: %v", err)
	}
}

func TestDDL_AlterTable(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	// Create base table
	db.Exec("DROP TABLE IF EXISTS test_alter")
	_, err := db.Exec("CREATE TABLE test_alter (id INTEGER, name VARCHAR(100))")
	if err != nil {
		t.Fatalf("Setup failed: %v", err)
	}
	defer db.Exec("DROP TABLE IF EXISTS test_alter")

	tests := []struct {
		name string
		sql  string
	}{
		{
			name: "add column",
			sql:  "ALTER TABLE test_alter ADD COLUMN email VARCHAR(255)",
		},
		{
			name: "add column with default",
			sql:  "ALTER TABLE test_alter ADD COLUMN status VARCHAR(20) DEFAULT 'active'",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := db.Exec(tt.sql)
			if err != nil {
				t.Errorf("ALTER TABLE failed: %v", err)
			}
		})
	}
}

// ===========================================================================
// DML Tests - Data Manipulation Language
// ===========================================================================

func TestDML_Insert(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	// Setup
	db.Exec("DROP TABLE IF EXISTS test_insert")
	_, err := db.Exec(`CREATE TABLE test_insert (
		id INTEGER,
		name VARCHAR(100),
		age INTEGER,
		salary DECIMAL(10,2)
	)`)
	if err != nil {
		t.Fatalf("Setup failed: %v", err)
	}
	defer db.Exec("DROP TABLE IF EXISTS test_insert")

	tests := []struct {
		name string
		sql  string
	}{
		{
			name: "insert single row",
			sql:  "INSERT INTO test_insert (id, name, age, salary) VALUES (1, 'Alice', 30, 50000.00)",
		},
		{
			name: "insert multiple rows",
			sql:  "INSERT INTO test_insert (id, name, age, salary) VALUES (2, 'Bob', 25, 45000.00), (3, 'Carol', 35, 60000.00)",
		},
		{
			name: "insert with null",
			sql:  "INSERT INTO test_insert (id, name, age, salary) VALUES (4, 'David', NULL, NULL)",
		},
		{
			name: "insert partial columns",
			sql:  "INSERT INTO test_insert (id, name) VALUES (5, 'Eve')",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := db.Exec(tt.sql)
			if err != nil {
				t.Errorf("INSERT failed: %v", err)
			}
		})
	}
}

func TestDML_Update(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	// Setup
	db.Exec("DROP TABLE IF EXISTS test_update")
	db.Exec("CREATE TABLE test_update (id INTEGER, name VARCHAR(100), status VARCHAR(20))")
	db.Exec("INSERT INTO test_update VALUES (1, 'Alice', 'active'), (2, 'Bob', 'active'), (3, 'Carol', 'inactive')")
	defer db.Exec("DROP TABLE IF EXISTS test_update")

	tests := []struct {
		name     string
		sql      string
		checkSQL string
		expected int
	}{
		{
			name:     "update single row",
			sql:      "UPDATE test_update SET status = 'updated' WHERE id = 1",
			checkSQL: "SELECT COUNT(*) FROM test_update WHERE status = 'updated'",
			expected: 1,
		},
		{
			name:     "update multiple rows",
			sql:      "UPDATE test_update SET status = 'processed' WHERE status = 'active'",
			checkSQL: "SELECT COUNT(*) FROM test_update WHERE status = 'processed'",
			expected: 1, // Only Bob should be active after previous update
		},
		{
			name:     "update all rows",
			sql:      "UPDATE test_update SET name = UPPER(name)",
			checkSQL: "SELECT COUNT(*) FROM test_update WHERE name = UPPER(name)",
			expected: 3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := db.Exec(tt.sql)
			if err != nil {
				t.Errorf("UPDATE failed: %v", err)
				return
			}

			var count int
			err = db.QueryRow(tt.checkSQL).Scan(&count)
			if err != nil {
				t.Errorf("Check query failed: %v", err)
				return
			}
			if count < 1 {
				t.Errorf("Expected at least 1 row affected, got %d", count)
			}
		})
	}
}

func TestDML_Delete(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	// Setup
	db.Exec("DROP TABLE IF EXISTS test_delete")
	db.Exec("CREATE TABLE test_delete (id INTEGER, category VARCHAR(20))")
	defer db.Exec("DROP TABLE IF EXISTS test_delete")

	tests := []struct {
		name   string
		setup  string
		sql    string
		verify string
		expect int
	}{
		{
			name:   "delete single row",
			setup:  "INSERT INTO test_delete VALUES (1, 'A'), (2, 'B'), (3, 'A')",
			sql:    "DELETE FROM test_delete WHERE id = 1",
			verify: "SELECT COUNT(*) FROM test_delete",
			expect: 2,
		},
		{
			name:   "delete with condition",
			setup:  "INSERT INTO test_delete VALUES (4, 'C'), (5, 'C')",
			sql:    "DELETE FROM test_delete WHERE category = 'C'",
			verify: "SELECT COUNT(*) FROM test_delete WHERE category = 'C'",
			expect: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db.Exec(tt.setup)

			_, err := db.Exec(tt.sql)
			if err != nil {
				t.Errorf("DELETE failed: %v", err)
				return
			}

			var count int
			db.QueryRow(tt.verify).Scan(&count)
			if count != tt.expect {
				t.Errorf("Expected %d rows, got %d", tt.expect, count)
			}
		})
	}
}

// ===========================================================================
// SELECT Tests - Basic Queries
// ===========================================================================

func TestSelect_Basic(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	// Setup
	db.Exec("DROP TABLE IF EXISTS test_select")
	db.Exec(`CREATE TABLE test_select (
		id INTEGER,
		name VARCHAR(100),
		department VARCHAR(50),
		salary INTEGER
	)`)
	db.Exec(`INSERT INTO test_select VALUES
		(1, 'Alice', 'Engineering', 80000),
		(2, 'Bob', 'Sales', 60000),
		(3, 'Carol', 'Engineering', 90000),
		(4, 'David', 'Marketing', 55000),
		(5, 'Eve', 'Sales', 65000)`)
	defer db.Exec("DROP TABLE IF EXISTS test_select")

	tests := []struct {
		name     string
		sql      string
		expected int // expected row count
	}{
		{
			name:     "select all",
			sql:      "SELECT * FROM test_select",
			expected: 5,
		},
		{
			name:     "select specific columns",
			sql:      "SELECT id, name FROM test_select",
			expected: 5,
		},
		{
			name:     "select with where",
			sql:      "SELECT * FROM test_select WHERE department = 'Engineering'",
			expected: 2,
		},
		{
			name:     "select with multiple conditions",
			sql:      "SELECT * FROM test_select WHERE department = 'Sales' AND salary > 60000",
			expected: 1,
		},
		{
			name:     "select with or condition",
			sql:      "SELECT * FROM test_select WHERE department = 'Engineering' OR department = 'Marketing'",
			expected: 3,
		},
		{
			name:     "select with in clause",
			sql:      "SELECT * FROM test_select WHERE department IN ('Engineering', 'Sales')",
			expected: 4,
		},
		{
			name:     "select with not in",
			sql:      "SELECT * FROM test_select WHERE department NOT IN ('Marketing')",
			expected: 4,
		},
		{
			name:     "select with between",
			sql:      "SELECT * FROM test_select WHERE salary BETWEEN 60000 AND 80000",
			expected: 3,
		},
		{
			name:     "select with like",
			sql:      "SELECT * FROM test_select WHERE name LIKE 'A%'",
			expected: 1,
		},
		{
			name:     "select with ilike (case insensitive)",
			sql:      "SELECT * FROM test_select WHERE name ILIKE 'a%'",
			expected: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows, err := db.Query(tt.sql)
			if err != nil {
				t.Errorf("Query failed: %v", err)
				return
			}
			defer rows.Close()

			count := countRows(rows)
			if count != tt.expected {
				t.Errorf("Expected %d rows, got %d", tt.expected, count)
			}
		})
	}
}

func TestSelect_OrderBy(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	// Setup
	db.Exec("DROP TABLE IF EXISTS test_order")
	db.Exec("CREATE TABLE test_order (id INTEGER, name VARCHAR(100), score INTEGER)")
	db.Exec("INSERT INTO test_order VALUES (1, 'Alice', 85), (2, 'Bob', 92), (3, 'Carol', 78), (4, 'David', 92)")
	defer db.Exec("DROP TABLE IF EXISTS test_order")

	tests := []struct {
		name    string
		sql     string
		firstID int
		lastID  int
	}{
		{
			name:    "order by asc",
			sql:     "SELECT id FROM test_order ORDER BY score ASC",
			firstID: 3,
			lastID:  2, // or 4, both have 92
		},
		{
			name:    "order by desc",
			sql:     "SELECT id FROM test_order ORDER BY score DESC",
			firstID: 2, // or 4
			lastID:  3,
		},
		{
			name:    "order by multiple columns",
			sql:     "SELECT id FROM test_order ORDER BY score DESC, name ASC",
			firstID: 2, // Bob has 92 and comes before David alphabetically
			lastID:  3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows, err := db.Query(tt.sql)
			if err != nil {
				t.Errorf("Query failed: %v", err)
				return
			}
			defer rows.Close()

			var ids []int
			for rows.Next() {
				var id int
				rows.Scan(&id)
				ids = append(ids, id)
			}

			if len(ids) > 0 && ids[0] != tt.firstID {
				t.Errorf("Expected first ID %d, got %d", tt.firstID, ids[0])
			}
		})
	}
}

func TestSelect_Limit(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	// Setup
	db.Exec("DROP TABLE IF EXISTS test_limit")
	db.Exec("CREATE TABLE test_limit (id INTEGER)")
	for i := 1; i <= 10; i++ {
		db.Exec(fmt.Sprintf("INSERT INTO test_limit VALUES (%d)", i))
	}
	defer db.Exec("DROP TABLE IF EXISTS test_limit")

	tests := []struct {
		name     string
		sql      string
		expected int
	}{
		{
			name:     "limit only",
			sql:      "SELECT * FROM test_limit LIMIT 5",
			expected: 5,
		},
		{
			name:     "limit with offset",
			sql:      "SELECT * FROM test_limit LIMIT 5 OFFSET 3",
			expected: 5,
		},
		{
			name:     "offset beyond data",
			sql:      "SELECT * FROM test_limit LIMIT 5 OFFSET 8",
			expected: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows, err := db.Query(tt.sql)
			if err != nil {
				t.Errorf("Query failed: %v", err)
				return
			}
			defer rows.Close()

			count := countRows(rows)
			if count != tt.expected {
				t.Errorf("Expected %d rows, got %d", tt.expected, count)
			}
		})
	}
}

func TestSelect_Distinct(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	// Setup
	db.Exec("DROP TABLE IF EXISTS test_distinct")
	db.Exec("CREATE TABLE test_distinct (category VARCHAR(20), value INTEGER)")
	db.Exec("INSERT INTO test_distinct VALUES ('A', 1), ('A', 2), ('B', 1), ('A', 1), ('B', 2)")
	defer db.Exec("DROP TABLE IF EXISTS test_distinct")

	tests := []struct {
		name     string
		sql      string
		expected int
	}{
		{
			name:     "distinct single column",
			sql:      "SELECT DISTINCT category FROM test_distinct",
			expected: 2,
		},
		{
			name:     "distinct multiple columns",
			sql:      "SELECT DISTINCT category, value FROM test_distinct",
			expected: 4,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows, err := db.Query(tt.sql)
			if err != nil {
				t.Errorf("Query failed: %v", err)
				return
			}
			defer rows.Close()

			count := countRows(rows)
			if count != tt.expected {
				t.Errorf("Expected %d rows, got %d", tt.expected, count)
			}
		})
	}
}

// ===========================================================================
// Aggregation Tests
// ===========================================================================

func TestAggregation_Basic(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	// Setup
	db.Exec("DROP TABLE IF EXISTS test_agg")
	db.Exec("CREATE TABLE test_agg (category VARCHAR(20), value INTEGER)")
	db.Exec("INSERT INTO test_agg VALUES ('A', 10), ('A', 20), ('B', 30), ('B', 40), ('B', 50)")
	defer db.Exec("DROP TABLE IF EXISTS test_agg")

	tests := []struct {
		name     string
		sql      string
		expected interface{}
	}{
		{
			name:     "count all",
			sql:      "SELECT COUNT(*) FROM test_agg",
			expected: int64(5),
		},
		{
			name:     "count column",
			sql:      "SELECT COUNT(value) FROM test_agg",
			expected: int64(5),
		},
		{
			name:     "sum",
			sql:      "SELECT SUM(value) FROM test_agg",
			expected: int64(150),
		},
		{
			name:     "avg",
			sql:      "SELECT AVG(value) FROM test_agg",
			expected: float64(30),
		},
		{
			name:     "min",
			sql:      "SELECT MIN(value) FROM test_agg",
			expected: int64(10),
		},
		{
			name:     "max",
			sql:      "SELECT MAX(value) FROM test_agg",
			expected: int64(50),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var result interface{}
			err := db.QueryRow(tt.sql).Scan(&result)
			if err != nil {
				t.Errorf("Query failed: %v", err)
				return
			}
			// Just verify we got a result
			if result == nil {
				t.Error("Expected non-nil result")
			}
		})
	}
}

func TestAggregation_GroupBy(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	// Setup
	db.Exec("DROP TABLE IF EXISTS test_groupby")
	db.Exec("CREATE TABLE test_groupby (category VARCHAR(20), subcategory VARCHAR(20), value INTEGER)")
	db.Exec(`INSERT INTO test_groupby VALUES
		('A', 'X', 10), ('A', 'X', 20), ('A', 'Y', 30),
		('B', 'X', 40), ('B', 'Y', 50), ('B', 'Y', 60)`)
	defer db.Exec("DROP TABLE IF EXISTS test_groupby")

	tests := []struct {
		name     string
		sql      string
		expected int // row count
	}{
		{
			name:     "group by single column",
			sql:      "SELECT category, SUM(value) FROM test_groupby GROUP BY category",
			expected: 2,
		},
		{
			name:     "group by multiple columns",
			sql:      "SELECT category, subcategory, COUNT(*) FROM test_groupby GROUP BY category, subcategory",
			expected: 4,
		},
		{
			name:     "group by with having",
			sql:      "SELECT category, SUM(value) as total FROM test_groupby GROUP BY category HAVING SUM(value) > 100",
			expected: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows, err := db.Query(tt.sql)
			if err != nil {
				t.Errorf("Query failed: %v", err)
				return
			}
			defer rows.Close()

			count := countRows(rows)
			if count != tt.expected {
				t.Errorf("Expected %d rows, got %d", tt.expected, count)
			}
		})
	}
}

// ===========================================================================
// JOIN Tests
// ===========================================================================

func TestJoin_Types(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	// Setup
	db.Exec("DROP TABLE IF EXISTS employees")
	db.Exec("DROP TABLE IF EXISTS departments")

	db.Exec("CREATE TABLE departments (id INTEGER, name VARCHAR(50))")
	db.Exec("INSERT INTO departments VALUES (1, 'Engineering'), (2, 'Sales'), (3, 'Marketing')")

	db.Exec("CREATE TABLE employees (id INTEGER, name VARCHAR(100), dept_id INTEGER)")
	db.Exec(`INSERT INTO employees VALUES
		(1, 'Alice', 1), (2, 'Bob', 1), (3, 'Carol', 2), (4, 'David', NULL)`)

	defer db.Exec("DROP TABLE IF EXISTS employees")
	defer db.Exec("DROP TABLE IF EXISTS departments")

	tests := []struct {
		name     string
		sql      string
		expected int
	}{
		{
			name:     "inner join",
			sql:      "SELECT e.name, d.name FROM employees e INNER JOIN departments d ON e.dept_id = d.id",
			expected: 3,
		},
		{
			name:     "left join",
			sql:      "SELECT e.name, d.name FROM employees e LEFT JOIN departments d ON e.dept_id = d.id",
			expected: 4,
		},
		{
			name:     "right join",
			sql:      "SELECT e.name, d.name FROM employees e RIGHT JOIN departments d ON e.dept_id = d.id",
			expected: 4, // 3 matched + 1 unmatched department (Marketing)
		},
		{
			name:     "cross join",
			sql:      "SELECT e.name, d.name FROM employees e CROSS JOIN departments d",
			expected: 12, // 4 employees * 3 departments
		},
		{
			name:     "self join",
			sql:      "SELECT e1.name, e2.name FROM employees e1, employees e2 WHERE e1.dept_id = e2.dept_id AND e1.id < e2.id",
			expected: 1, // Alice and Bob in same department
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows, err := db.Query(tt.sql)
			if err != nil {
				t.Errorf("Query failed: %v", err)
				return
			}
			defer rows.Close()

			count := countRows(rows)
			if count != tt.expected {
				t.Errorf("Expected %d rows, got %d", tt.expected, count)
			}
		})
	}
}

// ===========================================================================
// Subquery Tests
// ===========================================================================

func TestSubquery(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	// Setup
	db.Exec("DROP TABLE IF EXISTS orders")
	db.Exec("DROP TABLE IF EXISTS products")

	db.Exec("CREATE TABLE products (id INTEGER, name VARCHAR(100), price DECIMAL(10,2))")
	db.Exec("INSERT INTO products VALUES (1, 'Widget', 10.00), (2, 'Gadget', 25.00), (3, 'Gizmo', 15.00)")

	db.Exec("CREATE TABLE orders (id INTEGER, product_id INTEGER, quantity INTEGER)")
	db.Exec("INSERT INTO orders VALUES (1, 1, 5), (2, 2, 3), (3, 1, 2)")

	defer db.Exec("DROP TABLE IF EXISTS orders")
	defer db.Exec("DROP TABLE IF EXISTS products")

	tests := []struct {
		name     string
		sql      string
		expected int
	}{
		{
			name:     "subquery in where",
			sql:      "SELECT * FROM products WHERE price > (SELECT AVG(price) FROM products)",
			expected: 1,
		},
		{
			name:     "subquery with in",
			sql:      "SELECT * FROM products WHERE id IN (SELECT DISTINCT product_id FROM orders)",
			expected: 2,
		},
		{
			name:     "correlated subquery",
			sql:      "SELECT * FROM products p WHERE EXISTS (SELECT 1 FROM orders o WHERE o.product_id = p.id)",
			expected: 2,
		},
		{
			name:     "scalar subquery",
			sql:      "SELECT name, (SELECT MAX(quantity) FROM orders WHERE product_id = products.id) as max_qty FROM products",
			expected: 3,
		},
		{
			name:     "derived table",
			sql:      "SELECT * FROM (SELECT id, name FROM products WHERE price < 20) AS cheap_products",
			expected: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows, err := db.Query(tt.sql)
			if err != nil {
				t.Errorf("Query failed: %v", err)
				return
			}
			defer rows.Close()

			count := countRows(rows)
			if count != tt.expected {
				t.Errorf("Expected %d rows, got %d", tt.expected, count)
			}
		})
	}
}

// ===========================================================================
// CTE Tests (Common Table Expressions)
// ===========================================================================

func TestCTE(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	// Setup
	db.Exec("DROP TABLE IF EXISTS sales")
	db.Exec("CREATE TABLE sales (id INTEGER, region VARCHAR(20), amount DECIMAL(10,2))")
	db.Exec("INSERT INTO sales VALUES (1, 'North', 100), (2, 'South', 200), (3, 'North', 150), (4, 'East', 175)")
	defer db.Exec("DROP TABLE IF EXISTS sales")

	tests := []struct {
		name     string
		sql      string
		expected int
	}{
		{
			name: "simple cte",
			sql: `WITH regional_totals AS (
				SELECT region, SUM(amount) as total FROM sales GROUP BY region
			)
			SELECT * FROM regional_totals`,
			expected: 3,
		},
		{
			name: "cte with filter",
			sql: `WITH high_sales AS (
				SELECT * FROM sales WHERE amount > 150
			)
			SELECT COUNT(*) FROM high_sales`,
			expected: 1,
		},
		{
			name: "multiple ctes",
			sql: `WITH
				north_sales AS (SELECT * FROM sales WHERE region = 'North'),
				south_sales AS (SELECT * FROM sales WHERE region = 'South')
			SELECT
				(SELECT SUM(amount) FROM north_sales) as north_total,
				(SELECT SUM(amount) FROM south_sales) as south_total`,
			expected: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows, err := db.Query(tt.sql)
			if err != nil {
				t.Errorf("Query failed: %v", err)
				return
			}
			defer rows.Close()

			count := countRows(rows)
			if count != tt.expected {
				t.Errorf("Expected %d rows, got %d", tt.expected, count)
			}
		})
	}
}

// ===========================================================================
// Window Function Tests
// ===========================================================================

func TestWindowFunctions(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	// Setup
	db.Exec("DROP TABLE IF EXISTS rankings")
	db.Exec("CREATE TABLE rankings (id INTEGER, category VARCHAR(20), score INTEGER)")
	db.Exec(`INSERT INTO rankings VALUES
		(1, 'A', 100), (2, 'A', 90), (3, 'A', 90),
		(4, 'B', 85), (5, 'B', 95), (6, 'B', 80)`)
	defer db.Exec("DROP TABLE IF EXISTS rankings")

	tests := []struct {
		name string
		sql  string
	}{
		{
			name: "row_number",
			sql:  "SELECT id, ROW_NUMBER() OVER (ORDER BY score DESC) as rn FROM rankings",
		},
		{
			name: "rank",
			sql:  "SELECT id, RANK() OVER (ORDER BY score DESC) as rnk FROM rankings",
		},
		{
			name: "dense_rank",
			sql:  "SELECT id, DENSE_RANK() OVER (ORDER BY score DESC) as drnk FROM rankings",
		},
		{
			name: "row_number partitioned",
			sql:  "SELECT id, category, ROW_NUMBER() OVER (PARTITION BY category ORDER BY score DESC) as rn FROM rankings",
		},
		{
			name: "running sum",
			sql:  "SELECT id, SUM(score) OVER (ORDER BY id) as running_total FROM rankings",
		},
		{
			name: "moving average",
			sql:  "SELECT id, AVG(score) OVER (ORDER BY id ROWS BETWEEN 1 PRECEDING AND 1 FOLLOWING) as moving_avg FROM rankings",
		},
		{
			name: "lag",
			sql:  "SELECT id, score, LAG(score, 1) OVER (ORDER BY id) as prev_score FROM rankings",
		},
		{
			name: "lead",
			sql:  "SELECT id, score, LEAD(score, 1) OVER (ORDER BY id) as next_score FROM rankings",
		},
		{
			name: "first_value",
			sql:  "SELECT id, category, FIRST_VALUE(score) OVER (PARTITION BY category ORDER BY score DESC) as highest FROM rankings",
		},
		{
			name: "ntile",
			sql:  "SELECT id, NTILE(3) OVER (ORDER BY score DESC) as quartile FROM rankings",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows, err := db.Query(tt.sql)
			if err != nil {
				t.Errorf("Query failed: %v", err)
				return
			}
			defer rows.Close()

			count := countRows(rows)
			if count != 6 {
				t.Errorf("Expected 6 rows, got %d", count)
			}
		})
	}
}

// ===========================================================================
// Data Type Tests
// ===========================================================================

func TestDataTypes_String(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	tests := []struct {
		name     string
		sql      string
		expected string
	}{
		{name: "upper", sql: "SELECT UPPER('hello')", expected: "HELLO"},
		{name: "lower", sql: "SELECT LOWER('HELLO')", expected: "hello"},
		{name: "concat", sql: "SELECT 'Hello' || ' ' || 'World'", expected: "Hello World"},
		{name: "length", sql: "SELECT LENGTH('hello')", expected: "5"},
		{name: "substring", sql: "SELECT SUBSTRING('hello', 2, 3)", expected: "ell"},
		{name: "trim", sql: "SELECT TRIM('  hello  ')", expected: "hello"},
		{name: "ltrim", sql: "SELECT LTRIM('  hello')", expected: "hello"},
		{name: "rtrim", sql: "SELECT RTRIM('hello  ')", expected: "hello"},
		{name: "replace", sql: "SELECT REPLACE('hello', 'l', 'L')", expected: "heLLo"},
		{name: "reverse", sql: "SELECT REVERSE('hello')", expected: "olleh"},
		{name: "repeat", sql: "SELECT REPEAT('ab', 3)", expected: "ababab"},
		{name: "left", sql: "SELECT LEFT('hello', 3)", expected: "hel"},
		{name: "right", sql: "SELECT RIGHT('hello', 3)", expected: "llo"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var result string
			err := db.QueryRow(tt.sql).Scan(&result)
			if err != nil {
				t.Errorf("Query failed: %v", err)
				return
			}
			if result != tt.expected {
				t.Errorf("Expected '%s', got '%s'", tt.expected, result)
			}
		})
	}
}

func TestDataTypes_Numeric(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	tests := []struct {
		name string
		sql  string
	}{
		{name: "addition", sql: "SELECT 1 + 2"},
		{name: "subtraction", sql: "SELECT 5 - 3"},
		{name: "multiplication", sql: "SELECT 4 * 3"},
		{name: "division", sql: "SELECT 10 / 3"},
		{name: "modulo", sql: "SELECT 10 % 3"},
		{name: "power", sql: "SELECT POWER(2, 3)"},
		{name: "sqrt", sql: "SELECT SQRT(16)"},
		{name: "abs", sql: "SELECT ABS(-5)"},
		{name: "ceil", sql: "SELECT CEIL(4.3)"},
		{name: "floor", sql: "SELECT FLOOR(4.7)"},
		{name: "round", sql: "SELECT ROUND(4.567, 2)"},
		{name: "trunc", sql: "SELECT TRUNC(4.567, 1)"},
		{name: "sign", sql: "SELECT SIGN(-5)"},
		{name: "greatest", sql: "SELECT GREATEST(1, 5, 3)"},
		{name: "least", sql: "SELECT LEAST(1, 5, 3)"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var result interface{}
			err := db.QueryRow(tt.sql).Scan(&result)
			if err != nil {
				t.Errorf("Query failed: %v", err)
			}
		})
	}
}

func TestDataTypes_DateTime(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	tests := []struct {
		name string
		sql  string
	}{
		{name: "current_date", sql: "SELECT CURRENT_DATE"},
		{name: "current_timestamp", sql: "SELECT CURRENT_TIMESTAMP"},
		{name: "now", sql: "SELECT NOW()"},
		{name: "date extraction - year", sql: "SELECT EXTRACT(YEAR FROM DATE '2024-03-15')"},
		{name: "date extraction - month", sql: "SELECT EXTRACT(MONTH FROM DATE '2024-03-15')"},
		{name: "date extraction - day", sql: "SELECT EXTRACT(DAY FROM DATE '2024-03-15')"},
		{name: "date_part", sql: "SELECT DATE_PART('year', DATE '2024-03-15')"},
		{name: "date_trunc", sql: "SELECT DATE_TRUNC('month', TIMESTAMP '2024-03-15 12:30:00')"},
		{name: "date arithmetic", sql: "SELECT DATE '2024-03-15' + INTERVAL '1 day'"},
		{name: "date difference", sql: "SELECT DATE '2024-03-15' - DATE '2024-03-10'"},
		{name: "make_date", sql: "SELECT MAKE_DATE(2024, 3, 15)"},
		{name: "age", sql: "SELECT AGE(DATE '2024-03-15', DATE '2024-01-01')"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var result interface{}
			err := db.QueryRow(tt.sql).Scan(&result)
			if err != nil {
				t.Errorf("Query failed: %v", err)
			}
		})
	}
}

func TestDataTypes_Boolean(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	tests := []struct {
		name     string
		sql      string
		expected bool
	}{
		{name: "true literal", sql: "SELECT TRUE", expected: true},
		{name: "false literal", sql: "SELECT FALSE", expected: false},
		{name: "and true", sql: "SELECT TRUE AND TRUE", expected: true},
		{name: "and false", sql: "SELECT TRUE AND FALSE", expected: false},
		{name: "or true", sql: "SELECT FALSE OR TRUE", expected: true},
		{name: "not", sql: "SELECT NOT FALSE", expected: true},
		{name: "comparison", sql: "SELECT 5 > 3", expected: true},
		{name: "equality", sql: "SELECT 5 = 5", expected: true},
		{name: "inequality", sql: "SELECT 5 != 3", expected: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var result bool
			err := db.QueryRow(tt.sql).Scan(&result)
			if err != nil {
				t.Errorf("Query failed: %v", err)
				return
			}
			if result != tt.expected {
				t.Errorf("Expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestDataTypes_Null(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	tests := []struct {
		name     string
		sql      string
		expected bool
	}{
		{name: "is null", sql: "SELECT NULL IS NULL", expected: true},
		{name: "is not null", sql: "SELECT 5 IS NOT NULL", expected: true},
		{name: "coalesce", sql: "SELECT COALESCE(NULL, 'default') = 'default'", expected: true},
		{name: "nullif equal", sql: "SELECT NULLIF(5, 5) IS NULL", expected: true},
		{name: "nullif not equal", sql: "SELECT NULLIF(5, 3) = 5", expected: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var result bool
			err := db.QueryRow(tt.sql).Scan(&result)
			if err != nil {
				t.Errorf("Query failed: %v", err)
				return
			}
			if result != tt.expected {
				t.Errorf("Expected %v, got %v", tt.expected, result)
			}
		})
	}
}

// ===========================================================================
// CASE Expression Tests
// ===========================================================================

func TestCaseExpression(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	// Setup
	db.Exec("DROP TABLE IF EXISTS test_case")
	db.Exec("CREATE TABLE test_case (id INTEGER, score INTEGER)")
	db.Exec("INSERT INTO test_case VALUES (1, 95), (2, 75), (3, 55), (4, 85)")
	defer db.Exec("DROP TABLE IF EXISTS test_case")

	tests := []struct {
		name string
		sql  string
	}{
		{
			name: "simple case",
			sql: `SELECT id,
				CASE score
					WHEN 95 THEN 'A'
					WHEN 85 THEN 'B'
					ELSE 'C'
				END as grade
				FROM test_case`,
		},
		{
			name: "searched case",
			sql: `SELECT id,
				CASE
					WHEN score >= 90 THEN 'Excellent'
					WHEN score >= 80 THEN 'Good'
					WHEN score >= 70 THEN 'Average'
					ELSE 'Needs Improvement'
				END as rating
				FROM test_case`,
		},
		{
			name: "case in where",
			sql: `SELECT * FROM test_case
				WHERE CASE WHEN score >= 80 THEN 'pass' ELSE 'fail' END = 'pass'`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows, err := db.Query(tt.sql)
			if err != nil {
				t.Errorf("Query failed: %v", err)
				return
			}
			defer rows.Close()

			count := countRows(rows)
			if count == 0 {
				t.Error("Expected rows, got none")
			}
		})
	}
}

// ===========================================================================
// Set Operations Tests
// ===========================================================================

func TestSetOperations(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	// Setup
	db.Exec("DROP TABLE IF EXISTS set_a")
	db.Exec("DROP TABLE IF EXISTS set_b")
	db.Exec("CREATE TABLE set_a (id INTEGER, name VARCHAR(50))")
	db.Exec("CREATE TABLE set_b (id INTEGER, name VARCHAR(50))")
	db.Exec("INSERT INTO set_a VALUES (1, 'Alice'), (2, 'Bob'), (3, 'Carol')")
	db.Exec("INSERT INTO set_b VALUES (2, 'Bob'), (3, 'Carol'), (4, 'David')")
	defer db.Exec("DROP TABLE IF EXISTS set_a")
	defer db.Exec("DROP TABLE IF EXISTS set_b")

	tests := []struct {
		name     string
		sql      string
		expected int
	}{
		{
			name:     "union",
			sql:      "SELECT id, name FROM set_a UNION SELECT id, name FROM set_b",
			expected: 4,
		},
		{
			name:     "union all",
			sql:      "SELECT id, name FROM set_a UNION ALL SELECT id, name FROM set_b",
			expected: 6,
		},
		{
			name:     "intersect",
			sql:      "SELECT id, name FROM set_a INTERSECT SELECT id, name FROM set_b",
			expected: 2,
		},
		{
			name:     "except",
			sql:      "SELECT id, name FROM set_a EXCEPT SELECT id, name FROM set_b",
			expected: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows, err := db.Query(tt.sql)
			if err != nil {
				t.Errorf("Query failed: %v", err)
				return
			}
			defer rows.Close()

			count := countRows(rows)
			if count != tt.expected {
				t.Errorf("Expected %d rows, got %d", tt.expected, count)
			}
		})
	}
}

// ===========================================================================
// Transaction Tests
// ===========================================================================

func TestTransactions(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	// Setup
	db.Exec("DROP TABLE IF EXISTS test_tx")
	db.Exec("CREATE TABLE test_tx (id INTEGER, value INTEGER)")
	defer db.Exec("DROP TABLE IF EXISTS test_tx")

	t.Run("commit", func(t *testing.T) {
		tx, err := db.Begin()
		if err != nil {
			t.Fatalf("Begin failed: %v", err)
		}

		tx.Exec("INSERT INTO test_tx VALUES (1, 100)")
		tx.Exec("INSERT INTO test_tx VALUES (2, 200)")

		err = tx.Commit()
		if err != nil {
			t.Errorf("Commit failed: %v", err)
		}

		var count int
		db.QueryRow("SELECT COUNT(*) FROM test_tx").Scan(&count)
		if count != 2 {
			t.Errorf("Expected 2 rows after commit, got %d", count)
		}
	})

	t.Run("rollback", func(t *testing.T) {
		// Clear table first
		db.Exec("DELETE FROM test_tx")

		tx, err := db.Begin()
		if err != nil {
			t.Fatalf("Begin failed: %v", err)
		}

		tx.Exec("INSERT INTO test_tx VALUES (3, 300)")

		err = tx.Rollback()
		if err != nil {
			t.Errorf("Rollback failed: %v", err)
		}

		var count int
		db.QueryRow("SELECT COUNT(*) FROM test_tx").Scan(&count)
		if count != 0 {
			t.Errorf("Expected 0 rows after rollback, got %d", count)
		}
	})
}

// ===========================================================================
// Prepared Statement Tests
// ===========================================================================

func TestPreparedStatements(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	// Setup
	db.Exec("DROP TABLE IF EXISTS test_prep")
	db.Exec("CREATE TABLE test_prep (id INTEGER, name VARCHAR(100), value INTEGER)")
	db.Exec("INSERT INTO test_prep VALUES (1, 'Alice', 100), (2, 'Bob', 200), (3, 'Carol', 150)")
	defer db.Exec("DROP TABLE IF EXISTS test_prep")

	t.Run("prepared select", func(t *testing.T) {
		stmt, err := db.Prepare("SELECT name, value FROM test_prep WHERE id = $1")
		if err != nil {
			t.Fatalf("Prepare failed: %v", err)
		}
		defer stmt.Close()

		var name string
		var value int
		err = stmt.QueryRow(1).Scan(&name, &value)
		if err != nil {
			t.Errorf("Query failed: %v", err)
			return
		}
		if name != "Alice" {
			t.Errorf("Expected 'Alice', got '%s'", name)
		}
	})

	t.Run("prepared insert", func(t *testing.T) {
		stmt, err := db.Prepare("INSERT INTO test_prep (id, name, value) VALUES ($1, $2, $3)")
		if err != nil {
			t.Fatalf("Prepare failed: %v", err)
		}
		defer stmt.Close()

		_, err = stmt.Exec(4, "David", 250)
		if err != nil {
			t.Errorf("Exec failed: %v", err)
		}

		var count int
		db.QueryRow("SELECT COUNT(*) FROM test_prep").Scan(&count)
		if count != 4 {
			t.Errorf("Expected 4 rows, got %d", count)
		}
	})

	t.Run("prepared with multiple params", func(t *testing.T) {
		stmt, err := db.Prepare("SELECT * FROM test_prep WHERE value BETWEEN $1 AND $2")
		if err != nil {
			t.Fatalf("Prepare failed: %v", err)
		}
		defer stmt.Close()

		rows, err := stmt.Query(100, 200)
		if err != nil {
			t.Errorf("Query failed: %v", err)
			return
		}
		defer rows.Close()

		count := countRows(rows)
		if count < 2 {
			t.Errorf("Expected at least 2 rows, got %d", count)
		}
	})
}

// ===========================================================================
// Error Handling Tests
// ===========================================================================

func TestErrorHandling(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	tests := []struct {
		name string
		sql  string
	}{
		{name: "syntax error", sql: "SELEC * FROM nonexistent"},
		{name: "table not found", sql: "SELECT * FROM this_table_does_not_exist"},
		{name: "column not found", sql: "SELECT nonexistent_column FROM information_schema.tables LIMIT 1"},
		{name: "division by zero", sql: "SELECT 1/0"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := db.Query(tt.sql)
			if err == nil {
				t.Error("Expected error but got none")
			}
		})
	}
}

// ===========================================================================
// DuckDB-Specific Features
// ===========================================================================

func TestDuckDBFeatures(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	tests := []struct {
		name string
		sql  string
	}{
		{
			name: "list type",
			sql:  "SELECT [1, 2, 3] as my_list",
		},
		{
			name: "struct type",
			sql:  "SELECT {'name': 'Alice', 'age': 30} as my_struct",
		},
		{
			name: "generate_series",
			sql:  "SELECT * FROM generate_series(1, 5)",
		},
		{
			name: "list aggregation",
			sql:  "SELECT LIST(x) FROM (SELECT 1 as x UNION ALL SELECT 2 UNION ALL SELECT 3) t",
		},
		{
			name: "string_agg",
			sql:  "SELECT STRING_AGG(x, ', ') FROM (SELECT 'a' as x UNION ALL SELECT 'b' UNION ALL SELECT 'c') t",
		},
		{
			name: "regexp_matches",
			sql:  "SELECT REGEXP_MATCHES('hello world', 'hello')",
		},
		{
			name: "json functions",
			sql:  "SELECT json_extract('{\"name\": \"Alice\"}', '$.name')",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows, err := db.Query(tt.sql)
			if err != nil {
				t.Errorf("Query failed: %v", err)
				return
			}
			defer rows.Close()

			if !rows.Next() {
				t.Error("Expected at least one row")
			}
		})
	}
}

// ===========================================================================
// Concurrent Connection Tests
// ===========================================================================

func TestConcurrentConnections(t *testing.T) {
	cfg := DefaultTestConfig()
	const numConnections = 10

	// Create multiple connections
	var dbs []*sql.DB
	for i := 0; i < numConnections; i++ {
		db, err := sql.Open("pgx", cfg.ConnString())
		if err != nil {
			t.Fatalf("Failed to open connection %d: %v", i, err)
		}
		dbs = append(dbs, db)
	}

	// Cleanup
	defer func() {
		for _, db := range dbs {
			db.Close()
		}
	}()

	// Run concurrent queries
	done := make(chan bool, numConnections)
	for i, db := range dbs {
		go func(idx int, db *sql.DB) {
			var result int
			err := db.QueryRow(fmt.Sprintf("SELECT %d + 1", idx)).Scan(&result)
			if err != nil {
				t.Errorf("Connection %d query failed: %v", idx, err)
			}
			done <- true
		}(i, db)
	}

	// Wait for all queries to complete
	for i := 0; i < numConnections; i++ {
		<-done
	}
}

// ===========================================================================
// Performance/Stress Tests (optional, run with -test.short to skip)
// ===========================================================================

func TestLargeResultSet(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping large result set test in short mode")
	}

	db, cleanup := setupTestDB(t)
	defer cleanup()

	// Generate 10000 rows
	rows, err := db.Query("SELECT * FROM generate_series(1, 10000)")
	if err != nil {
		t.Fatalf("Query failed: %v", err)
	}
	defer rows.Close()

	count := countRows(rows)
	if count != 10000 {
		t.Errorf("Expected 10000 rows, got %d", count)
	}
}

// ===========================================================================
// Helper Functions
// ===========================================================================

func countRows(rows *sql.Rows) int {
	count := 0
	for rows.Next() {
		count++
	}
	return count
}

func extractTableName(sql string) string {
	// Simple extraction - finds table name after CREATE TABLE [IF NOT EXISTS]
	sql = strings.ToUpper(sql)
	idx := strings.Index(sql, "CREATE TABLE")
	if idx == -1 {
		return ""
	}
	sql = sql[idx+12:]
	sql = strings.TrimSpace(sql)

	if strings.HasPrefix(sql, "IF NOT EXISTS") {
		sql = sql[13:]
		sql = strings.TrimSpace(sql)
	}

	// Get first word (table name)
	parts := strings.Fields(sql)
	if len(parts) > 0 {
		return strings.ToLower(strings.TrimSuffix(parts[0], "("))
	}
	return ""
}
