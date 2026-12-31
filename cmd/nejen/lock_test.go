package main

import (
	"os"
	"testing"
)

func TestLockScale(t *testing.T) {
	cases := []struct {
		w, h int
		want float64
	}{
		{3840, 2400, 1},
		{1920, 1080, 0.45},
		{1366, 768, 0.4},
		{1080, 1920, 0.4},
	}
	for _, c := range cases {
		if got := lockScale(c.w, c.h); got != c.want {
			t.Errorf("lockScale(%d, %d) = %v, want %v", c.w, c.h, got, c.want)
		}
	}
}

func TestScaleLockScreen(t *testing.T) {
	in := "    size = 570, 88\n    position = 0, -45\n    font_size = 145\n    dots_size = 0.24\n    blur_size = 7\n# size = 420\n    size = 20%, 5%\n"
	want := "    size = 257, 40\n    position = 0, -20\n    font_size = 65\n    dots_size = 0.24\n    blur_size = 7\n# size = 420\n    size = 20%, 5%\n"
	if got := scaleLockScreen(in, 0.45); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}

	tmpl, err := os.ReadFile("../../templates/hyprlock-full.conf.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	if scaleLockScreen(string(tmpl), 1) != string(tmpl) {
		t.Error("the lock screen changes at its own size")
	}
}
