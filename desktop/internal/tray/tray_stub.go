//go:build !windows && !linux

package tray

// Actions mirrors Windows/Linux tray callbacks.
type Actions struct {
	ShowMain      func()
	ShowSearch    func()
	SaveClipboard func()
	Quit          func()
}

// Start is a no-op outside Windows/Linux; use application menu / capability notes instead.
func Start(actions Actions) {
	_ = actions
}

func Stop() {}
