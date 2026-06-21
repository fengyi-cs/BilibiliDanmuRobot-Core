// Package store centralizes opening per-room SQLite databases used by the AI
// subsystem (conversation memory + call stats).
//
// Each room gets its own file at <DBPath>/ai/<roomID>.db so the control plane
// can discover them via a glob (db/ai/*.db) and read stats per room. WAL mode
// lets the control plane open the file read-only for stats while the worker
// keeps writing.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	_ "github.com/glebarez/go-sqlite"
)

// Open opens (creating parent dirs as needed) the SQLite database at dbPath and
// applies the connection settings and pragmas used across the project.
//
// The returned *sql.DB is configured as a single-writer connection, matching
// the convention in the app module's aitemplate store. Callers own the handle
// and must Close it. Table creation is left to the memory/stats packages, which
// each own their schema.
func Open(dbPath string) (*sql.DB, error) {
	if dbPath == "" {
		return nil, errors.New("store: empty db path")
	}
	if dir := filepath.Dir(dbPath); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("store: mkdir %q: %w", dir, err)
		}
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("store: open %q: %w", dbPath, err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)

	for _, pragma := range []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA busy_timeout=5000",
		"PRAGMA foreign_keys=ON",
	} {
		if _, err := db.Exec(pragma); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("store: %s: %w", pragma, err)
		}
	}

	return db, nil
}
