package app

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/openknowledge/openknowledge/internal/config"
	"github.com/openknowledge/openknowledge/internal/db"
	"github.com/openknowledge/openknowledge/internal/device"
)

const Version = "0.5.0-phase5"

// Bootstrap prepares data dirs, opens DB, and runs migrations.
func Bootstrap(cfg config.Config) (*sql.DB, error) {
	if err := cfg.EnsureDirs(); err != nil {
		return nil, err
	}
	sqlDB, err := db.Open(cfg.DatabasePath, cfg.BusyTimeout)
	if err != nil {
		return nil, err
	}
	ctx := context.Background()
	if err := db.MigrateUp(ctx, sqlDB); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return sqlDB, nil
}

func DeviceStore(sqlDB *sql.DB) *device.Store {
	return device.NewStore(sqlDB)
}
