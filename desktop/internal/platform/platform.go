package platform

// Capabilities describes what the current OS session can provide.
type Capabilities struct {
	Tray           bool `json:"tray"`
	GlobalHotkey   bool `json:"global_hotkey"`
	FloatingBall   bool `json:"floating_ball"`
	ClipboardRead  bool `json:"clipboard_read"`
	BackgroundTray bool `json:"background_tray"`
	Notes          string `json:"notes"`
}

// HotkeyID identifies a registered global shortcut.
type HotkeyID string

const (
	HotkeyShowSearch HotkeyID = "show_search"
	HotkeySaveClip   HotkeyID = "save_clipboard"
)

// Services is the platform capability facade used by the desktop app.
type Services interface {
	Capabilities() Capabilities
	StartTray(actions TrayActions) error
	StopTray()
	RegisterHotkeys(handlers HotkeyHandlers) error
	UnregisterHotkeys()
	ReadClipboardText() (string, error)
	ShowFloatingBall(onClick func()) error
	HideFloatingBall()
}

type TrayActions struct {
	ShowMain       func()
	ShowSearch     func()
	SaveClipboard  func()
	ToggleBall     func()
	Quit           func()
	OpenCapability func()
}

type HotkeyHandlers struct {
	OnShowSearch    func()
	OnSaveClipboard func()
}
