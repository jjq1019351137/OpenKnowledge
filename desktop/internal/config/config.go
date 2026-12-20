package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type Config struct {
	ServerURL     string `json:"server_url"`
	APIKey        string `json:"api_key"`
	ShowBall      bool   `json:"show_ball"` // legacy; UI no longer uses floating tile
	LayoutMode    string `json:"layout_mode"` // landscape | portrait
	GlassEnabled  bool   `json:"glass_enabled"`
	GlassBlur     bool   `json:"glass_blur"`
	Opacity       int    `json:"opacity"`         // 30–100
	ReverseAppend bool   `json:"reverse_append"`  // 导入/追加倒序（新内容在上）
	UITheme       string `json:"ui_theme"`        // system|white|black|orange|pink
	AlwaysOnTop   bool   `json:"always_on_top"`   // 窗口置顶
}

func Default() Config {
	return Config{
		ServerURL:     "http://127.0.0.1:8080",
		ShowBall:      false,
		LayoutMode:    "landscape",
		GlassEnabled:  true,
		GlassBlur:     true,
		Opacity:       82,
		ReverseAppend: true,
		UITheme:       "system",
		AlwaysOnTop:   false,
	}
}

func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	p := filepath.Join(dir, "OpenKnowledge")
	if err := os.MkdirAll(p, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(p, "desktop.json"), nil
}

func clampOpacity(n int) int {
	if n < 30 {
		return 30
	}
	if n > 100 {
		return 100
	}
	return n
}

func Normalize(cfg *Config) {
	if cfg.LayoutMode != "portrait" {
		cfg.LayoutMode = "landscape"
	}
	cfg.Opacity = clampOpacity(cfg.Opacity)
	switch cfg.UITheme {
	case "system", "white", "black", "orange", "pink":
	default:
		cfg.UITheme = "system"
	}
}

func Load() (Config, error) {
	cfg := Default()
	path, err := Path()
	if err != nil {
		return cfg, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, err
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		return cfg, err
	}
	Normalize(&cfg)
	return cfg, nil
}

func Save(cfg Config) error {
	Normalize(&cfg)
	path, err := Path()
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}
