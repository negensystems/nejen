package main

import (
	"os"
	"path/filepath"
	"testing"
)

func themeData() map[string]interface{} {
	return map[string]interface{}{
		"colors": map[string]interface{}{
			"bg":      "#0a0a12",
			"indigo":  "#4a4f8a",
			"nested":  map[string]interface{}{"deep": "#ffffff"},
			"notacol": "plain",
		},
		"font":    map[string]interface{}{"size": int64(11), "name": "CaskaydiaMono"},
		"opacity": map[string]interface{}{"bar": 0.65},
	}
}

func TestResolveValues(t *testing.T) {
	d := themeData()
	cases := []struct{ expr, want string }{
		{"colors.bg", "#0a0a12"},
		{"colors.nested.deep", "#ffffff"},
		{"font.size", "11"},
		{"font.name", "CaskaydiaMono"},
		{"opacity.bar", "0.65"},
		{"colors.bg.nohash", "0a0a12"},
	}
	for _, c := range cases {
		got, err := resolve(d, c.expr, nil)
		if err != nil {
			t.Errorf("resolve(%q) error: %v", c.expr, err)
			continue
		}
		if got != c.want {
			t.Errorf("resolve(%q) = %q, want %q", c.expr, got, c.want)
		}
	}
}

func TestResolveErrors(t *testing.T) {
	d := themeData()
	cases := []struct{ name, expr string }{
		{"missing key", "colors.nope"},
		{"missing root", "nope.bg"},
		{"table not value", "colors.nested"},
		{"transform on table", "colors.nohash"},
		{"two unknown segments", "colors.a.b"},
		{"nohash on non-color", "colors.notacol.nohash"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got, err := resolve(d, c.expr, nil); err == nil {
				t.Errorf("resolve(%q) = %q, want error", c.expr, got)
			}
		})
	}
}

func TestResolveRejectsUnwantedArgument(t *testing.T) {
	d := themeData()
	arg := "x"
	if _, err := resolve(d, "colors.bg", &arg); err == nil {
		t.Error("plain value should reject an argument")
	}
	if _, err := resolve(d, "colors.bg.nohash", &arg); err == nil {
		t.Error("nohash should reject an argument")
	}
}

func TestRequireHex(t *testing.T) {
	for _, ok := range []string{"#0a0a12", "#FFFFFF", "#4a4f8a"} {
		if _, err := requireHex(ok, "x"); err != nil {
			t.Errorf("requireHex(%q) unexpected error: %v", ok, err)
		}
	}
	for _, bad := range []string{"#fff", "0a0a12", "#0a0a12ff", "#gggggg", "", "red"} {
		if _, err := requireHex(bad, "x"); err == nil {
			t.Errorf("requireHex(%q) should have failed", bad)
		}
	}
}

func TestPlaceholderRegex(t *testing.T) {
	// Left alone, so that templates can carry ${VAR} for other tools.
	for _, s := range []string{"${bg}", "${PATH}", "$bg", "${}"} {
		if placeholderRegex.MatchString(s) {
			t.Errorf("%q should not be treated as a placeholder", s)
		}
	}
	for _, s := range []string{"${colors.bg}", "${colors.bg.nohash}", "${a.b:arg}", "${a.b:}"} {
		if !placeholderRegex.MatchString(s) {
			t.Errorf("%q should be a placeholder", s)
		}
	}
}

func TestIconThemeFallsBackWhenNotInstalled(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "Yaru-blue"), 0755); err != nil {
		t.Fatal(err)
	}
	if got := iconTheme("Yaru-blue", []string{dir}); got != "Adwaita" {
		t.Errorf("a directory without index.theme is no icon theme, got %q", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "Yaru-blue", "index.theme"), nil, 0644); err != nil {
		t.Fatal(err)
	}
	if got := iconTheme("Yaru-blue", []string{dir}); got != "Yaru-blue" {
		t.Errorf("iconTheme = %q, want the installed theme", got)
	}
}
