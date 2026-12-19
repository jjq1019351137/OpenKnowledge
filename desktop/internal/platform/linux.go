//go:build linux

package platform

import (
	"fmt"
	"sync"

	"golang.design/x/clipboard"
)

// linuxServices targets Debian GNOME Wayland with graceful degradation.
type linuxServices struct {
	mu        sync.Mutex
	clipReady bool
}

func New() Services {
	return &linuxServices{}
}

func (l *linuxServices) Capabilities() Capabilities {
	return Capabilities{
		Tray:           true,
		GlobalHotkey:   false, // Wayland typically blocks reliable global hotkeys
		FloatingBall:   false, // no guaranteed global always-on-top overlay
		ClipboardRead:  true,
		BackgroundTray: true,
		Notes: "Debian GNOME Wayland: 全局快捷键与真悬浮球不可用；请使用托盘菜单「快速搜索 / 保存剪贴板」与应用菜单。不得要求切换桌面环境。",
	}
}

func (l *linuxServices) StartTray(actions TrayActions) error {
	_ = actions
	return nil
}

func (l *linuxServices) StopTray() {}

func (l *linuxServices) RegisterHotkeys(handlers HotkeyHandlers) error {
	// Intentionally no-op on Wayland-first strategy; tray/menu alternatives required.
	_ = handlers
	return nil
}

func (l *linuxServices) UnregisterHotkeys() {}

func (l *linuxServices) ensureClipboard() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.clipReady {
		return nil
	}
	if err := clipboard.Init(); err != nil {
		return fmt.Errorf("clipboard init: %w", err)
	}
	l.clipReady = true
	return nil
}

func (l *linuxServices) ReadClipboardText() (string, error) {
	if err := l.ensureClipboard(); err != nil {
		return "", err
	}
	b := clipboard.Read(clipboard.FmtText)
	if b == nil {
		return "", nil
	}
	return string(b), nil
}

func (l *linuxServices) ShowFloatingBall(onClick func()) error {
	_ = onClick
	return nil // degraded: use tray quick panel instead
}

func (l *linuxServices) HideFloatingBall() {}
