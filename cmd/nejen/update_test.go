package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSrcinfoVersionMatchesPacman(t *testing.T) {
	for srcinfo, want := range map[string]string{
		"pkgbase = reloj\n\tpkgver = 0.1.0\n\tpkgrel = 2\n\npkgname = reloj\n": "0.1.0-2",
		"\tepoch = 1\n\tpkgver = 0.2.0\n\tpkgrel = 1\n":                        "1:0.2.0-1",
		"404: Not Found": "",
	} {
		if got := srcinfoVersion(srcinfo); got != want {
			t.Errorf("srcinfoVersion(%q) = %q, want %q", srcinfo, got, want)
		}
	}
}

func TestInstallNegenBuildsOnlyWhatIsMissing(t *testing.T) {
	db := fakePackages(t, "here")
	dir := filepath.Dir(db)
	fakeCommand(t, dir, "git", `for last in "$@"; do :; done
mkdir -p "$last/packaging" && basename "$4" .git >"$last/packaging/name"
`)
	fakeCommand(t, dir, "makepkg", `name=$(cat name)
[ "$name" = broken ] && exit 1
echo "$name" >>`+db+`
`)
	missing := installNegen([]string{"here", "broken", "reloj"})
	if want := []string{"broken"}; !slices.Equal(missing, want) {
		t.Errorf("missing = %q, want %q", missing, want)
	}
	b, _ := os.ReadFile(db)
	if strings.Count(string(b), "here") != 1 || !strings.Contains(string(b), "reloj") {
		t.Errorf("installed: %q", b)
	}
}

// The bar's config is plain text, so its version has to be bumped by hand.
func TestTheBarShowsTheVersion(t *testing.T) {
	version, err := os.ReadFile(filepath.Join("..", "..", "version"))
	if err != nil {
		t.Fatal(err)
	}
	bar, err := os.ReadFile(filepath.Join("..", "..", "config", "waybar", "config.jsonc"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "[ NEJEN " + strings.TrimSpace(string(version)) + " ]"; !strings.Contains(string(bar), want) {
		t.Errorf("config/waybar/config.jsonc does not say %q", want)
	}
}
