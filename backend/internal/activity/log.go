package activity

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type Logger struct {
	db *sql.DB
}

func New(db *sql.DB) *Logger {
	return &Logger{db: db}
}

func (l *Logger) Log(ctx context.Context, deviceID, action, entityType, entityID string, meta any) {
	if l == nil || l.db == nil {
		return
	}
	var metaJSON *string
	if meta != nil {
		b, err := json.Marshal(meta)
		if err == nil {
			s := string(b)
			metaJSON = &s
		}
	}
	var dev any
	if deviceID != "" {
		dev = deviceID
	}
	_, _ = l.db.ExecContext(ctx, `
INSERT INTO activity_logs(id, device_id, action, entity_type, entity_id, metadata_json, created_at)
VALUES(?, ?, ?, ?, ?, ?, ?)`,
		uuid.NewString(), dev, action, entityType, entityID, metaJSON, time.Now().UTC().Format(time.RFC3339))
}
