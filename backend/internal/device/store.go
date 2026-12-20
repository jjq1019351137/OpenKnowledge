package device

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/openknowledge/openknowledge/internal/auth"
)

var (
	ErrNotFound      = errors.New("not found")
	ErrAlreadyRevoked = errors.New("already revoked")
)

type Device struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Platform   string  `json:"platform"`
	Status     string  `json:"status"`
	LastSeenAt *string `json:"last_seen_at"`
	CreatedAt  string  `json:"created_at"`
	RevokedAt  *string `json:"revoked_at"`
}

type APIKey struct {
	ID            string  `json:"id"`
	DeviceID      string  `json:"device_id"`
	KeyPrefix     string  `json:"key_prefix"`
	Status        string  `json:"status"`
	CreatedAt     string  `json:"created_at"`
	RevokedAt     *string `json:"revoked_at"`
	RotatedFromID *string `json:"rotated_from_id,omitempty"`
}

type AuthContext struct {
	Device Device
	Key    APIKey
}

type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

type CreateResult struct {
	Device    Device
	Key       APIKey
	Plaintext string // only for CLI one-time display
}

func (s *Store) Create(ctx context.Context, name, platform string) (CreateResult, error) {
	if name == "" {
		name = "unnamed-device"
	}
	if platform == "" {
		platform = "unknown"
	}
	plaintext, prefix, hash, err := auth.GenerateKey()
	if err != nil {
		return CreateResult{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	dev := Device{
		ID:        uuid.NewString(),
		Name:      name,
		Platform:  platform,
		Status:    "active",
		CreatedAt: now,
	}
	key := APIKey{
		ID:        uuid.NewString(),
		DeviceID:  dev.ID,
		KeyPrefix: prefix,
		Status:    "active",
		CreatedAt: now,
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return CreateResult{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `
INSERT INTO devices(id, name, platform, status, last_seen_at, created_at, revoked_at)
VALUES(?, ?, ?, ?, NULL, ?, NULL)`,
		dev.ID, dev.Name, dev.Platform, dev.Status, dev.CreatedAt); err != nil {
		return CreateResult{}, fmt.Errorf("insert device: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
INSERT INTO api_keys(id, device_id, key_prefix, key_hash, status, created_at, revoked_at, rotated_from_id)
VALUES(?, ?, ?, ?, ?, ?, NULL, NULL)`,
		key.ID, key.DeviceID, key.KeyPrefix, hash, key.Status, key.CreatedAt); err != nil {
		return CreateResult{}, fmt.Errorf("insert api_key: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return CreateResult{}, err
	}
	return CreateResult{Device: dev, Key: key, Plaintext: plaintext}, nil
}

func (s *Store) ListDevices(ctx context.Context) ([]Device, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, name, platform, status, last_seen_at, created_at, revoked_at
FROM devices ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Device
	for rows.Next() {
		var d Device
		var last, rev sql.NullString
		if err := rows.Scan(&d.ID, &d.Name, &d.Platform, &d.Status, &last, &d.CreatedAt, &rev); err != nil {
			return nil, err
		}
		if last.Valid {
			d.LastSeenAt = &last.String
		}
		if rev.Valid {
			d.RevokedAt = &rev.String
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) ListKeys(ctx context.Context) ([]APIKey, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, device_id, key_prefix, status, created_at, revoked_at, rotated_from_id
FROM api_keys ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []APIKey
	for rows.Next() {
		var k APIKey
		var rev, rot sql.NullString
		if err := rows.Scan(&k.ID, &k.DeviceID, &k.KeyPrefix, &k.Status, &k.CreatedAt, &rev, &rot); err != nil {
			return nil, err
		}
		if rev.Valid {
			k.RevokedAt = &rev.String
		}
		if rot.Valid {
			k.RotatedFromID = &rot.String
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// KeyListItem joins device info for admin UI (never includes plaintext/hash).
type KeyListItem struct {
	APIKey
	DeviceName string `json:"device_name"`
	Platform   string `json:"platform"`
}

func (s *Store) ListKeysDetailed(ctx context.Context) ([]KeyListItem, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT k.id, k.device_id, k.key_prefix, k.status, k.created_at, k.revoked_at, k.rotated_from_id,
       d.name, d.platform
FROM api_keys k
JOIN devices d ON d.id = k.device_id
ORDER BY k.created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []KeyListItem
	for rows.Next() {
		var it KeyListItem
		var rev, rot sql.NullString
		if err := rows.Scan(&it.ID, &it.DeviceID, &it.KeyPrefix, &it.Status, &it.CreatedAt, &rev, &rot,
			&it.DeviceName, &it.Platform); err != nil {
			return nil, err
		}
		if rev.Valid {
			it.RevokedAt = &rev.String
		}
		if rot.Valid {
			it.RotatedFromID = &rot.String
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Store) GetDevice(ctx context.Context, id string) (Device, error) {
	var d Device
	var last, rev sql.NullString
	err := s.db.QueryRowContext(ctx, `
SELECT id, name, platform, status, last_seen_at, created_at, revoked_at
FROM devices WHERE id = ?`, id).Scan(
		&d.ID, &d.Name, &d.Platform, &d.Status, &last, &d.CreatedAt, &rev)
	if errors.Is(err, sql.ErrNoRows) {
		return Device{}, ErrNotFound
	}
	if err != nil {
		return Device{}, err
	}
	if last.Valid {
		d.LastSeenAt = &last.String
	}
	if rev.Valid {
		d.RevokedAt = &rev.String
	}
	return d, nil
}

func (s *Store) RenameDevice(ctx context.Context, id, name string) (Device, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE devices SET name = ? WHERE id = ?`, name, id)
	if err != nil {
		return Device{}, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return Device{}, ErrNotFound
	}
	return s.GetDevice(ctx, id)
}

func (s *Store) RevokeDevice(ctx context.Context, deviceID string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var status string
	err = tx.QueryRowContext(ctx, `SELECT status FROM devices WHERE id = ?`, deviceID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if status == "revoked" {
		return ErrAlreadyRevoked
	}
	if _, err := tx.ExecContext(ctx, `
UPDATE devices SET status = 'revoked', revoked_at = ? WHERE id = ?`, now, deviceID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
UPDATE api_keys SET status = 'revoked', revoked_at = ?
WHERE device_id = ? AND status = 'active'`, now, deviceID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) RevokeKey(ctx context.Context, keyID string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var deviceID, status string
	err = tx.QueryRowContext(ctx, `SELECT device_id, status FROM api_keys WHERE id = ?`, keyID).
		Scan(&deviceID, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if status == "revoked" {
		return ErrAlreadyRevoked
	}
	if _, err := tx.ExecContext(ctx, `
UPDATE api_keys SET status = 'revoked', revoked_at = ? WHERE id = ?`, now, keyID); err != nil {
		return err
	}
	// If no active keys remain, revoke device too.
	var active int
	if err := tx.QueryRowContext(ctx, `
SELECT COUNT(1) FROM api_keys WHERE device_id = ? AND status = 'active'`, deviceID).Scan(&active); err != nil {
		return err
	}
	if active == 0 {
		if _, err := tx.ExecContext(ctx, `
UPDATE devices SET status = 'revoked', revoked_at = ? WHERE id = ? AND status = 'active'`, now, deviceID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) RotateKey(ctx context.Context, keyID string) (CreateResult, error) {
	plaintext, prefix, hash, err := auth.GenerateKey()
	if err != nil {
		return CreateResult{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return CreateResult{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var deviceID, status string
	err = tx.QueryRowContext(ctx, `SELECT device_id, status FROM api_keys WHERE id = ?`, keyID).
		Scan(&deviceID, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return CreateResult{}, ErrNotFound
	}
	if err != nil {
		return CreateResult{}, err
	}
	if status != "active" {
		return CreateResult{}, ErrAlreadyRevoked
	}

	if _, err := tx.ExecContext(ctx, `
UPDATE api_keys SET status = 'revoked', revoked_at = ? WHERE id = ?`, now, keyID); err != nil {
		return CreateResult{}, err
	}
	newKey := APIKey{
		ID:            uuid.NewString(),
		DeviceID:      deviceID,
		KeyPrefix:     prefix,
		Status:        "active",
		CreatedAt:     now,
		RotatedFromID: &keyID,
	}
	if _, err := tx.ExecContext(ctx, `
INSERT INTO api_keys(id, device_id, key_prefix, key_hash, status, created_at, revoked_at, rotated_from_id)
VALUES(?, ?, ?, ?, 'active', ?, NULL, ?)`,
		newKey.ID, newKey.DeviceID, newKey.KeyPrefix, hash, newKey.CreatedAt, keyID); err != nil {
		return CreateResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return CreateResult{}, err
	}
	dev, err := s.GetDevice(ctx, deviceID)
	if err != nil {
		return CreateResult{}, err
	}
	return CreateResult{Device: dev, Key: newKey, Plaintext: plaintext}, nil
}

// Authenticate finds an active key matching the plaintext and returns auth context.
func (s *Store) Authenticate(ctx context.Context, plaintext string) (AuthContext, error) {
	if !auth.LooksLikeKey(plaintext) {
		return AuthContext{}, ErrNotFound
	}
	prefix := plaintext
	if len(prefix) > 10 {
		prefix = prefix[:10]
	}
	type candidate struct {
		key  APIKey
		hash string
		dev  Device
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT k.id, k.device_id, k.key_prefix, k.key_hash, k.status, k.created_at, k.revoked_at, k.rotated_from_id,
       d.id, d.name, d.platform, d.status, d.last_seen_at, d.created_at, d.revoked_at
FROM api_keys k
JOIN devices d ON d.id = k.device_id
WHERE k.key_prefix = ? AND k.status = 'active' AND d.status = 'active'`, prefix)
	if err != nil {
		return AuthContext{}, err
	}
	var candidates []candidate
	for rows.Next() {
		var (
			c              candidate
			kRev, kRot     sql.NullString
			dLast, dRev    sql.NullString
		)
		if err := rows.Scan(
			&c.key.ID, &c.key.DeviceID, &c.key.KeyPrefix, &c.hash, &c.key.Status, &c.key.CreatedAt, &kRev, &kRot,
			&c.dev.ID, &c.dev.Name, &c.dev.Platform, &c.dev.Status, &dLast, &c.dev.CreatedAt, &dRev,
		); err != nil {
			_ = rows.Close()
			return AuthContext{}, err
		}
		if kRev.Valid {
			c.key.RevokedAt = &kRev.String
		}
		if kRot.Valid {
			c.key.RotatedFromID = &kRot.String
		}
		if dLast.Valid {
			c.dev.LastSeenAt = &dLast.String
		}
		if dRev.Valid {
			c.dev.RevokedAt = &dRev.String
		}
		candidates = append(candidates, c)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return AuthContext{}, err
	}
	if err := rows.Close(); err != nil {
		return AuthContext{}, err
	}

	for _, c := range candidates {
		if auth.Verify(plaintext, c.hash) {
			now := time.Now().UTC().Format(time.RFC3339)
			_, _ = s.db.ExecContext(ctx, `UPDATE devices SET last_seen_at = ? WHERE id = ?`, now, c.dev.ID)
			c.dev.LastSeenAt = &now
			return AuthContext{Device: c.dev, Key: c.key}, nil
		}
	}
	return AuthContext{}, ErrNotFound
}
