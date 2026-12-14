package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log"
	"net/url"
	"os"
	"strings"
	"time"

	_ "github.com/sijms/go-ora/v2"
)

func main() {
	username := flag.String("username", envOrDefault("ORACLE_USERNAME", ""), "Oracle username")
	password := flag.String("password", envOrDefault("ORACLE_PASSWORD", ""), "Oracle password")
	connStr := flag.String("conn", envOrDefault("ORACLE_CONN", ""), "Oracle connection string, for example 127.0.0.1:1521/ORCL")
	timeout := flag.Duration("timeout", 15*time.Second, "connection timeout")
	flag.Parse()

	if *username == "" {
		log.Fatal("Oracle username is required: set -username or ORACLE_USERNAME")
	}
	if *connStr == "" {
		log.Fatal("Oracle connection string is required: set -conn or ORACLE_CONN")
	}
	if *timeout <= 0 {
		log.Fatal("timeout must be greater than zero")
	}

	dsn, err := buildDSN(*username, *password, *connStr)
	if err != nil {
		log.Fatalf("invalid Oracle connection string: %v", err)
	}
	db, err := sql.Open("oracle", dsn)
	if err != nil {
		log.Fatalf("open Oracle connection: %v", err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		log.Fatalf("Oracle connection failed: %v", err)
	}

	fmt.Printf("Oracle connection succeeded: user=%s, conn=%s\n", *username, *connStr)
}

func buildDSN(username, password, connStr string) (string, error) {
	if !strings.Contains(connStr, "://") {
		connStr = "oracle://" + connStr
	}

	parsed, err := url.Parse(connStr)
	if err != nil {
		return "", err
	}
	if parsed.Hostname() == "" || strings.Trim(parsed.Path, "/") == "" {
		return "", fmt.Errorf("expected host:port/service")
	}

	parsed.User = url.UserPassword(username, password)
	return parsed.String(), nil
}

func envOrDefault(key, defaultValue string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return defaultValue
}
