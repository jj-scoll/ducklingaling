package main

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	connStr := "postgres://admin:admin@127.0.0.1:5432/main?sslmode=disable"

	fmt.Println("Opening connection...")
	db, err := sql.Open("pgx", connStr)
	if err != nil {
		fmt.Printf("Failed to open: %v\n", err)
		return
	}
	defer db.Close()

	fmt.Println("Calling Ping...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		fmt.Printf("Ping failed: %v\n", err)
	} else {
		fmt.Println("Ping succeeded!")
	}

	// Try a simple query
	fmt.Println("\nTrying SELECT 1...")
	var result int
	err = db.QueryRowContext(ctx, "SELECT 1").Scan(&result)
	if err != nil {
		fmt.Printf("Query failed: %v\n", err)
	} else {
		fmt.Printf("Query succeeded, result: %d\n", result)
	}
}
