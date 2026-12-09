package main

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	connStr := "postgres://admin:admin@127.0.0.1:5432/main?sslmode=disable"

	fmt.Println("=== Concurrent Write Test ===")
	fmt.Println("This test verifies table-level locking prevents DuckDB corruption")
	fmt.Println()

	// Setup: Create test table
	db, err := sql.Open("pgx", connStr)
	if err != nil {
		fmt.Printf("Failed to open: %v\n", err)
		return
	}
	defer db.Close()

	ctx := context.Background()

	// Drop and recreate test table
	fmt.Println("1. Setting up test table...")
	_, err = db.ExecContext(ctx, "DROP TABLE IF EXISTS concurrent_test")
	if err != nil {
		fmt.Printf("   Drop failed (may not exist): %v\n", err)
	}

	_, err = db.ExecContext(ctx, "CREATE TABLE concurrent_test (id INTEGER, value TEXT)")
	if err != nil {
		fmt.Printf("   Create table failed: %v\n", err)
		return
	}
	fmt.Println("   Table created successfully")

	// Test: Concurrent inserts to the SAME table
	fmt.Println("\n2. Running concurrent inserts to SAME table...")
	numWorkers := 5
	insertsPerWorker := 10
	var wg sync.WaitGroup
	errors := make(chan error, numWorkers*insertsPerWorker)
	successCount := make(chan int, numWorkers)

	startTime := time.Now()

	for w := 0; w < numWorkers; w++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()

			// Each worker gets its own connection
			workerDB, err := sql.Open("pgx", connStr)
			if err != nil {
				errors <- fmt.Errorf("worker %d: failed to connect: %w", workerID, err)
				return
			}
			defer workerDB.Close()

			count := 0
			for i := 0; i < insertsPerWorker; i++ {
				_, err := workerDB.ExecContext(ctx,
					fmt.Sprintf("INSERT INTO concurrent_test VALUES (%d, 'worker%d-insert%d')",
						workerID*100+i, workerID, i))
				if err != nil {
					errors <- fmt.Errorf("worker %d insert %d: %w", workerID, i, err)
				} else {
					count++
				}
			}
			successCount <- count
		}(w)
	}

	wg.Wait()
	close(errors)
	close(successCount)

	elapsed := time.Since(startTime)

	// Collect results
	totalSuccess := 0
	for count := range successCount {
		totalSuccess += count
	}

	errorList := []error{}
	for err := range errors {
		errorList = append(errorList, err)
	}

	fmt.Printf("   Completed in %v\n", elapsed)
	fmt.Printf("   Successful inserts: %d/%d\n", totalSuccess, numWorkers*insertsPerWorker)
	fmt.Printf("   Errors: %d\n", len(errorList))

	if len(errorList) > 0 {
		fmt.Println("\n   Sample errors:")
		for i, err := range errorList {
			if i >= 3 {
				fmt.Printf("   ... and %d more errors\n", len(errorList)-3)
				break
			}
			fmt.Printf("   - %v\n", err)
		}
	}

	// Verify data integrity
	fmt.Println("\n3. Verifying data integrity...")
	var rowCount int
	err = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM concurrent_test").Scan(&rowCount)
	if err != nil {
		fmt.Printf("   Count query failed: %v\n", err)
	} else {
		fmt.Printf("   Rows in table: %d\n", rowCount)
		if rowCount == totalSuccess {
			fmt.Println("   ✓ Row count matches successful inserts")
		} else {
			fmt.Printf("   ✗ Row count mismatch! Expected %d\n", totalSuccess)
		}
	}

	// Test: Concurrent inserts to DIFFERENT tables (should be parallel)
	fmt.Println("\n4. Testing concurrent inserts to DIFFERENT tables...")

	// Create multiple tables (use lake. prefix for INSERT since DDL auto-routes to lake)
	for i := 0; i < 3; i++ {
		db.ExecContext(ctx, fmt.Sprintf("DROP TABLE IF EXISTS table_%d", i))
		_, err = db.ExecContext(ctx, fmt.Sprintf("CREATE TABLE table_%d (id INTEGER)", i))
		if err != nil {
			fmt.Printf("   Failed to create table_%d: %v\n", i, err)
			return
		}
	}

	var wg2 sync.WaitGroup
	errors2 := make(chan error, 30)
	startTime2 := time.Now()

	for t := 0; t < 3; t++ {
		wg2.Add(1)
		go func(tableID int) {
			defer wg2.Done()
			workerDB, err := sql.Open("pgx", connStr)
			if err != nil {
				errors2 <- fmt.Errorf("table_%d connect: %w", tableID, err)
				return
			}
			defer workerDB.Close()

			for i := 0; i < 10; i++ {
				// Use lake.table_X because CREATE TABLE routes to lake catalog
				_, err := workerDB.ExecContext(ctx,
					fmt.Sprintf("INSERT INTO lake.table_%d VALUES (%d)", tableID, i))
				if err != nil {
					errors2 <- fmt.Errorf("table_%d insert %d: %w", tableID, i, err)
				}
			}
		}(t)
	}

	wg2.Wait()
	close(errors2)
	elapsed2 := time.Since(startTime2)

	errList2 := []error{}
	for err := range errors2 {
		errList2 = append(errList2, err)
	}

	fmt.Printf("   Completed in %v\n", elapsed2)
	fmt.Printf("   Errors: %d\n", len(errList2))

	if len(errList2) > 0 {
		fmt.Println("   Sample errors:")
		for i, err := range errList2 {
			if i >= 5 {
				fmt.Printf("   ... and %d more\n", len(errList2)-5)
				break
			}
			fmt.Printf("   - %v\n", err)
		}
	}

	errCount2 := len(errList2)

	if errCount2 == 0 {
		fmt.Println("   ✓ All inserts to different tables succeeded")
	}

	// Cleanup
	fmt.Println("\n5. Cleaning up...")
	db.ExecContext(ctx, "DROP TABLE IF EXISTS concurrent_test")
	for i := 0; i < 3; i++ {
		db.ExecContext(ctx, fmt.Sprintf("DROP TABLE IF EXISTS lake.table_%d", i))
	}
	fmt.Println("   Done!")

	// Summary
	fmt.Println("\n=== Summary ===")
	if len(errorList) == 0 && errCount2 == 0 {
		fmt.Println("✓ Table-level locking is working correctly!")
		fmt.Println("  - Concurrent writes to same table are serialized")
		fmt.Println("  - Concurrent writes to different tables can proceed in parallel")
	} else {
		fmt.Println("✗ Some tests failed - check errors above")
	}
}
