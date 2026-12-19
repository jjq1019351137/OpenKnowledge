//go:build darwin

package platform

import "sync"

type darwinServices struct {
	mu sync.Mutex
}

func New() Services {
	return &darwinServices{}
}

func (d *darwinServices) Capabilities() Capabilities {
	return Capabilities{
		Tray:           true,
		GlobalHotkey:   true, // requires Accessibility permission
		FloatingBall:   true,
		ClipboardRead:  true, // may require permission prompts
		BackgroundTray: true,
		Notes:          "macOS: 首次使用全局快捷键需在「系统设置 → 隐私与安全性 → 辅助功能」授权。",
	}
}

func (d *darwinServices) StartTray(actions TrayActions) error {
	_ = actions
	return nil
}

func (d *darwinServices) StopTray() {}

func (d *darwinServices) RegisterHotkeys(handlers HotkeyHandlers) error {
	// Hotkey registration for macOS can be enabled when Accessibility is granted.
	// Phase 3 ships capability flag + tray fallback; full Register mirrors Windows when deps linked.
	_ = handlers
	return nil
}

func (d *darwinServices) UnregisterHotkeys() {}

func (d *darwinServices) ReadClipboardText() (string, error) {
	return "", nil
}

func (d *darwinServices) ShowFloatingBall(onClick func()) error {
	_ = onClick
	return nil
}

func (d *darwinServices) HideFloatingBall() {}
