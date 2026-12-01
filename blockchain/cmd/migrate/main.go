package main

import (
	"flag"
	"fmt"
	"os"

	"golang-blockchain/internal/storage/postgres"
)

func main() {
	target := flag.String("target", "", "migration target: node or api")
	databaseURL := flag.String("database-url", os.Getenv("DATABASE_URL"), "PostgreSQL connection URL")
	flag.Parse()

	if *databaseURL == "" {
		fmt.Fprintln(os.Stderr, "migrate error: DATABASE_URL or -database-url is required")
		os.Exit(1)
	}

	var err error
	switch *target {
	case "node":
		err = postgres.MigrateNode(*databaseURL)
	case "api":
		err = postgres.MigrateAPI(*databaseURL)
	default:
		fmt.Fprintln(os.Stderr, "migrate error: -target must be 'node' or 'api'")
		os.Exit(1)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "migrate error: %v\n", err)
		os.Exit(1)
	}
}
