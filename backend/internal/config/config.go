package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// Config holds runtime configuration for the OpenKnowledge server and CLI.
type Config struct {
	Host            string
	Port            int
	DataDir         string
	DatabasePath    string
	AttachmentsDir  string
	ExportsDir      string
	BackupsDir      string
	LogsDir         string
	BusyTimeout     time.Duration
	BackupRetain    int
	MaxUploadBytes  int64
	VersionHistoryN int
	StaticDir       string // optional Web SPA root (OK_STATIC_DIR)
}

func Default() Config {
	return Config{
		Host:            "127.0.0.1",
		Port:            8080,
		DataDir:         "./data",
		BusyTimeout:     5 * time.Second,
		BackupRetain:    10,
		MaxUploadBytes:  50 << 20, // 50 MiB
		VersionHistoryN: 50,
	}
}

// Load reads configuration from environment variables with sensible defaults.
func Load() (Config, error) {
	cfg := Default()

	if v := os.Getenv("OK_HOST"); v != "" {
		cfg.Host = v
	}
	if v := os.Getenv("OK_PORT"); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil {
			return Config{}, fmt.Errorf("OK_PORT: %w", err)
		}
		cfg.Port = p
	}
	if v := os.Getenv("OK_DATA_DIR"); v != "" {
		cfg.DataDir = v
	}
	if v := os.Getenv("OK_BUSY_TIMEOUT_MS"); v != "" {
		ms, err := strconv.Atoi(v)
		if err != nil {
			return Config{}, fmt.Errorf("OK_BUSY_TIMEOUT_MS: %w", err)
		}
		cfg.BusyTimeout = time.Duration(ms) * time.Millisecond
	}
	if v := os.Getenv("OK_BACKUP_RETAIN"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return Config{}, fmt.Errorf("OK_BACKUP_RETAIN: %w", err)
		}
		cfg.BackupRetain = n
	}
	if v := os.Getenv("OK_MAX_UPLOAD_BYTES"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return Config{}, fmt.Errorf("OK_MAX_UPLOAD_BYTES: %w", err)
		}
		cfg.MaxUploadBytes = n
	}
	if v := os.Getenv("OK_VERSION_HISTORY_N"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return Config{}, fmt.Errorf("OK_VERSION_HISTORY_N: %w", err)
		}
		cfg.VersionHistoryN = n
	}
	if v := os.Getenv("OK_STATIC_DIR"); v != "" {
		cfg.StaticDir = filepath.Clean(v)
	}

	cfg.ResolvePaths()
	return cfg, nil
}

// ResolvePaths derives storage paths from DataDir.
func (c *Config) ResolvePaths() {
	c.DataDir = filepath.Clean(c.DataDir)
	c.DatabasePath = filepath.Join(c.DataDir, "database", "knowledge.db")
	c.AttachmentsDir = filepath.Join(c.DataDir, "attachments")
	c.ExportsDir = filepath.Join(c.DataDir, "exports")
	c.BackupsDir = filepath.Join(c.DataDir, "backups")
	c.LogsDir = filepath.Join(c.DataDir, "logs")
}

func (c Config) Addr() string {
	return fmt.Sprintf("%s:%d", c.Host, c.Port)
}

// EnsureDirs creates the required data directory layout.
func (c *Config) EnsureDirs() error {
	c.ResolvePaths()
	dirs := []string{
		filepath.Join(c.DataDir, "database"),
		filepath.Join(c.AttachmentsDir, "images"),
		filepath.Join(c.AttachmentsDir, "documents"),
		filepath.Join(c.AttachmentsDir, "code"),
		filepath.Join(c.AttachmentsDir, "other"),
		c.ExportsDir,
		c.BackupsDir,
		c.LogsDir,
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return fmt.Errorf("mkdir %s: %w", d, err)
		}
	}
	return nil
}
