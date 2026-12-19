package db

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

// Open opens SQLite with WAL, foreign keys, and busy timeout.
func Open(path string, busyTimeout time.Duration) (*sql.DB, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(%d)&_pragma=foreign_keys(1)",
		path, int(busyTimeout.Milliseconds()))
	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)
	sqlDB.SetConnMaxLifetime(0)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}

	pragmas := []string{
		"PRAGMA foreign_keys = ON",
		"PRAGMA journal_mode = WAL",
		fmt.Sprintf("PRAGMA busy_timeout = %d", int(busyTimeout.Milliseconds())),
		"PRAGMA synchronous = NORMAL",
	}
	for _, p := range pragmas {
		if _, err := sqlDB.ExecContext(ctx, p); err != nil {
			_ = sqlDB.Close()
			return nil, fmt.Errorf("pragma %q: %w", p, err)
		}
	}
	return sqlDB, nil
}

// WriteMeta holds journal/fk status for health and tests.
type WriteMeta struct {
	JournalMode string
	ForeignKeys int
}

func ReadMeta(ctx context.Context, sqlDB *sql.DB) (WriteMeta, error) {
	var m WriteMeta
	if err := sqlDB.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&m.JournalMode); err != nil {
		return m, err
	}
	if err := sqlDB.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&m.ForeignKeys); err != nil {
		return m, err
	}
	return m, nil
}
