//go:build windows

package platform

import (
	"fmt"
	"sync"

	"golang.design/x/clipboard"
	"golang.design/x/hotkey"
)

type windowsServices struct {
	mu        sync.Mutex
	hotkeys   []*hotkey.Hotkey
	clipReady bool
}

func New() Services {
	return &windowsServices{}
}

func (w *windowsServices) Capabilities() Capabilities {
	return Capabilities{
		Tray:           true,
		GlobalHotkey:   true,
		FloatingBall:   true,
		ClipboardRead:  true,
		BackgroundTray: true,
		Notes:          "Windows: 系统托盘菜单、全局快捷键（Ctrl+Shift+Space / Ctrl+Shift+S）可用；悬浮球能力位开启，当前以托盘/快速面板替代。",
	}
}

func (w *windowsServices) StartTray(actions TrayActions) error {
	_ = actions
	return nil
}

func (w *windowsServices) StopTray() {}

func (w *windowsServices) ensureClipboard() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.clipReady {
		return nil
	}
	if err := clipboard.Init(); err != nil {
		return err
	}
	w.clipReady = true
	return nil
}

func (w *windowsServices) RegisterHotkeys(handlers HotkeyHandlers) error {
	w.UnregisterHotkeys()

	type def struct {
		mods []hotkey.Modifier
		key  hotkey.Key
		fn   func()
		name string
	}
	defs := []def{
		{
			mods: []hotkey.Modifier{hotkey.ModCtrl, hotkey.ModShift},
			key:  hotkey.KeySpace,
			fn:   handlers.OnShowSearch,
			name: "Ctrl+Shift+Space",
		},
		{
			mods: []hotkey.Modifier{hotkey.ModCtrl, hotkey.ModShift},
			key:  hotkey.KeyS,
			fn:   handlers.OnSaveClipboard,
			name: "Ctrl+Shift+S",
		},
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	for _, d := range defs {
		if d.fn == nil {
			continue
		}
		hk := hotkey.New(d.mods, d.key)
		if err := hk.Register(); err != nil {
			w.unregisterLocked()
			return fmt.Errorf("register %s: %w", d.name, err)
		}
		w.hotkeys = append(w.hotkeys, hk)
		fn := d.fn
		go func(h *hotkey.Hotkey) {
			for range h.Keydown() {
				fn()
			}
		}(hk)
	}
	return nil
}

func (w *windowsServices) UnregisterHotkeys() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.unregisterLocked()
}

func (w *windowsServices) unregisterLocked() {
	for _, hk := range w.hotkeys {
		_ = hk.Unregister()
	}
	w.hotkeys = nil
}

func (w *windowsServices) ReadClipboardText() (string, error) {
	if err := w.ensureClipboard(); err != nil {
		return "", err
	}
	b := clipboard.Read(clipboard.FmtText)
	if b == nil {
		return "", nil
	}
	return string(b), nil
}

func (w *windowsServices) ShowFloatingBall(onClick func()) error {
	_ = onClick
	return nil
}

func (w *windowsServices) HideFloatingBall() {}
