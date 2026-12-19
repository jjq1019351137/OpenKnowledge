package platform_test

import (
	"runtime"
	"testing"

	"github.com/openknowledge/openknowledge/desktop/internal/platform"
)

func TestCapabilitiesNonEmpty(t *testing.T) {
	s := platform.New()
	c := s.Capabilities()
	if c.Notes == "" {
		t.Fatal("notes should describe platform limits")
	}
	switch runtime.GOOS {
	case "windows":
		if !c.GlobalHotkey || !c.ClipboardRead {
			t.Fatalf("windows caps unexpected: %+v", c)
		}
	case "linux":
		if c.GlobalHotkey {
			t.Fatal("linux Wayland-first strategy should report GlobalHotkey=false by default")
		}
		if !c.Tray || !c.ClipboardRead {
			t.Fatalf("linux should expose tray+clipboard: %+v", c)
		}
	}
}
