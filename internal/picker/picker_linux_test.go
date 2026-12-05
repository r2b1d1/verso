package picker

import "testing"

func TestNoDisplayIsAnError(t *testing.T) {
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	if dir, chosen, err := Folder("."); err == nil || chosen || dir != "" {
		t.Fatalf("Folder = %q, %v, %v; want an error", dir, chosen, err)
	}
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	if err := checkDisplay(); err != nil {
		t.Errorf("with a display: %v", err)
	}
}
