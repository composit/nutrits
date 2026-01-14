package main

import (
	"database/sql"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"

	"github.com/lib/pq"
	"golang.org/x/term"
)

func main() {
	var (
		migrationsDir string
		dbHost        string
		dbPort        string
		dbUser        string
		dbPassword    string
		dbName        string
		dbSchema      string
		dbSSLMode     string
		dryRun        bool
	)

	flag.StringVar(&migrationsDir, "dir", "migrations", "Path to migrations directory")
	flag.StringVar(&dbHost, "host", envOrDefault("DB_HOST", "localhost"), "Database host")
	flag.StringVar(&dbPort, "port", envOrDefault("DB_PORT", "5432"), "Database port")
	flag.StringVar(&dbUser, "user", envOrDefault("DB_USER", "nutrits_user"), "Database user")
	flag.StringVar(&dbPassword, "password", os.Getenv("DB_PASSWORD"), "Database password")
	flag.StringVar(&dbName, "dbname", envOrDefault("DB_NAME", "nutrits"), "Database name")
	flag.StringVar(&dbSchema, "schema", envOrDefault("DB_SCHEMA", "public"), "Database schema")
	flag.StringVar(&dbSSLMode, "sslmode", envOrDefault("DB_SSLMODE", "disable"), "SSL mode (disable, require)")
	flag.BoolVar(&dryRun, "dry-run", false, "Show pending migrations without applying")
	flag.Parse()

	if dbPassword == "" {
		fmt.Print("Database password: ")
		passwordBytes, err := term.ReadPassword(int(syscall.Stdin))
		fmt.Println()
		if err != nil {
			log.Fatalf("Failed to read password: %v", err)
		}
		dbPassword = string(passwordBytes)
	}

	dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		dbHost, dbPort, dbUser, dbPassword, dbName, dbSSLMode)

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		log.Fatalf("Failed to ping database: %v", err)
	}

	log.Printf("Connected to database %s@%s:%s", dbName, dbHost, dbPort)

	if err := setupSchema(db, dbSchema); err != nil {
		log.Fatalf("Failed to setup schema %s: %v", dbSchema, err)
	}

	log.Printf("Using schema: %s", dbSchema)

	if err := ensureMigrationsTable(db); err != nil {
		log.Fatalf("Failed to create migrations table: %v", err)
	}

	migrations, err := loadMigrations(migrationsDir)
	if err != nil {
		log.Fatalf("Failed to load migrations: %v", err)
	}

	applied, err := getAppliedMigrations(db)
	if err != nil {
		log.Fatalf("Failed to get applied migrations: %v", err)
	}

	pending := getPendingMigrations(migrations, applied)

	if len(pending) == 0 {
		log.Println("No pending migrations")
		return
	}

	log.Printf("Found %d pending migration(s)", len(pending))

	for _, m := range pending {
		if dryRun {
			log.Printf("[DRY RUN] Would apply: %s", m.filename)
			continue
		}

		log.Printf("Applying migration: %s", m.filename)
		if err := applyMigration(db, m); err != nil {
			log.Fatalf("Failed to apply migration %s: %v", m.filename, err)
		}
		log.Printf("Applied migration: %s", m.filename)
	}

	if dryRun {
		log.Println("Dry run complete - no changes made")
	} else {
		log.Println("All migrations applied successfully")
	}
}

type migration struct {
	version  int
	filename string
	sql      string
}

func envOrDefault(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}

func setupSchema(db *sql.DB, schema string) error {
	quotedSchema := pq.QuoteIdentifier(schema)

	if _, err := db.Exec(fmt.Sprintf("CREATE SCHEMA IF NOT EXISTS %s", quotedSchema)); err != nil {
		return fmt.Errorf("creating schema: %w", err)
	}

	if _, err := db.Exec(fmt.Sprintf("SET search_path TO %s", quotedSchema)); err != nil {
		return fmt.Errorf("setting search_path: %w", err)
	}

	return nil
}

func ensureMigrationsTable(db *sql.DB) error {
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version INTEGER PRIMARY KEY,
			applied_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		)
	`)
	return err
}

func loadMigrations(dir string) ([]migration, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("reading migrations directory: %w", err)
	}

	var migrations []migration

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}

		version, err := parseVersion(entry.Name())
		if err != nil {
			log.Printf("Skipping %s: %v", entry.Name(), err)
			continue
		}

		content, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", entry.Name(), err)
		}

		migrations = append(migrations, migration{
			version:  version,
			filename: entry.Name(),
			sql:      string(content),
		})
	}

	sort.Slice(migrations, func(i, j int) bool {
		return migrations[i].version < migrations[j].version
	})

	return migrations, nil
}

func parseVersion(filename string) (int, error) {
	parts := strings.SplitN(filename, "_", 2)
	if len(parts) < 2 {
		return 0, fmt.Errorf("invalid migration filename format")
	}
	return strconv.Atoi(parts[0])
}

func getAppliedMigrations(db *sql.DB) (map[int]bool, error) {
	rows, err := db.Query("SELECT version FROM schema_migrations ORDER BY version")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	applied := make(map[int]bool)
	for rows.Next() {
		var version int
		if err := rows.Scan(&version); err != nil {
			return nil, err
		}
		applied[version] = true
	}

	return applied, rows.Err()
}

func getPendingMigrations(all []migration, applied map[int]bool) []migration {
	var pending []migration
	for _, m := range all {
		if !applied[m.version] {
			pending = append(pending, m)
		}
	}
	return pending
}

func applyMigration(db *sql.DB, m migration) error {
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("starting transaction: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.Exec(m.sql); err != nil {
		return fmt.Errorf("executing migration: %w", err)
	}

	if _, err := tx.Exec("INSERT INTO schema_migrations (version) VALUES ($1)", m.version); err != nil {
		return fmt.Errorf("recording migration: %w", err)
	}

	return tx.Commit()
}
