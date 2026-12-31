package main

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
)

func TestBackupNameForNeverReusesAnExistingBackup(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "hyprland.conf")

	if got, want := backupNameFor(target), target+".pre-nejen.bak"; got != want {
		t.Fatalf("first backup = %q, want %q", got, want)
	}

	if err := os.WriteFile(target+".pre-nejen.bak", []byte("original"), 0644); err != nil {
		t.Fatal(err)
	}
	if got, want := backupNameFor(target), target+".pre-nejen.2.bak"; got != want {
		t.Fatalf("second backup = %q, want %q", got, want)
	}

	if err := os.WriteFile(target+".pre-nejen.2.bak", []byte("second"), 0644); err != nil {
		t.Fatal(err)
	}
	if got, want := backupNameFor(target), target+".pre-nejen.3.bak"; got != want {
		t.Fatalf("third backup = %q, want %q", got, want)
	}
}

func TestBackupForeignPreservesUserContent(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "config")
	if err := os.WriteFile(target, []byte("user's own config"), 0644); err != nil {
		t.Fatal(err)
	}

	if err := backupForeign(target); err != nil {
		t.Fatalf("backupForeign: %v", err)
	}
	if _, err := os.Lstat(target); err == nil {
		t.Error("target should have been moved aside")
	}
	b, err := os.ReadFile(target + ".pre-nejen.bak")
	if err != nil {
		t.Fatalf("backup unreadable: %v", err)
	}
	if string(b) != "user's own config" {
		t.Errorf("backup content = %q", b)
	}
}

func TestBackupForeignSkipsGeneratedFiles(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "config")
	if err := os.WriteFile(target, []byte("# "+genMark+"\nsource = x"), 0644); err != nil {
		t.Fatal(err)
	}

	if err := backupForeign(target); err != nil {
		t.Fatalf("backupForeign: %v", err)
	}
	if _, err := os.Lstat(target); err != nil {
		t.Error("generated file should have been left in place")
	}
	if _, err := os.Lstat(target + ".pre-nejen.bak"); err == nil {
		t.Error("generated file should not produce a backup")
	}
}

func TestWriteGenLeavesFileWhenBackupFails(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "ro")
	if err := os.Mkdir(sub, 0755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(sub, "config")
	if err := os.WriteFile(target, []byte("precious"), 0644); err != nil {
		t.Fatal(err)
	}
	// A read-only parent makes the rename fail.
	if err := os.Chmod(sub, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(sub, 0755) })

	writeGen(target, "# "+genMark+"\nreplacement")

	b, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("target vanished: %v", err)
	}
	if string(b) != "precious" {
		t.Errorf("user content was destroyed: %q", b)
	}
}

func writeManifest(t *testing.T, root, name string) string {
	t.Helper()
	dir := filepath.Join(root, "packages")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name+".txt")
	if err := os.WriteFile(path, []byte("## Official repos\nbase\n"), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestResolveManifestPrefersTheSourceTree(t *testing.T) {
	source, nejen := t.TempDir(), t.TempDir()
	want := writeManifest(t, source, "core")
	writeManifest(t, nejen, "core")

	if got := resolveManifest("core", source, nejen); got != want {
		t.Errorf("resolveManifest = %q, want the source-tree copy %q", got, want)
	}
}

func TestResolveManifestFallsBackToTheInstalledTree(t *testing.T) {
	source, nejen := t.TempDir(), t.TempDir()
	want := writeManifest(t, nejen, "core")

	if got := resolveManifest("core", source, nejen); got != want {
		t.Errorf("resolveManifest = %q, want %q", got, want)
	}
}

func TestResolveManifestReportsMissing(t *testing.T) {
	if got := resolveManifest("nope", t.TempDir(), t.TempDir()); got != "" {
		t.Errorf("resolveManifest = %q, want \"\" for an unknown manifest", got)
	}
}

func TestResolveManifestAcceptsAnExplicitPath(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "my-list.txt")
	if err := os.WriteFile(path, []byte("## Official repos\nbase\n"), 0644); err != nil {
		t.Fatal(err)
	}

	if got := resolveManifest(path, "", ""); got != path {
		t.Errorf("resolveManifest = %q, want %q", got, path)
	}
	if got := resolveManifest(filepath.Join(dir, "absent.txt"), "", ""); got != "" {
		t.Errorf("resolveManifest = %q, want \"\" for a path that does not exist", got)
	}
}

func TestResolveManifestIgnoresWorkingDirectoryCollisions(t *testing.T) {
	source, nejen := t.TempDir(), t.TempDir()
	want := writeManifest(t, nejen, "core")

	t.Chdir(t.TempDir())
	if err := os.Mkdir("core", 0755); err != nil {
		t.Fatal(err)
	}

	if got := resolveManifest("core", source, nejen); got != want {
		t.Errorf("resolveManifest = %q, want %q -- a stray \"core\" directory hijacked the name", got, want)
	}
}

func TestHyprlandLoaderLua(t *testing.T) {
	got := hyprlandLoaderLua("/opt/nejen")
	for _, want := range []string{
		genMark,
		`nejenPath = "/opt/nejen"`,
		`dofile(nejenPath .. "/config/hypr/hyprland.lua")`,
		`configHome .. "/hypr/overrides.lua"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("hyprlandLoaderLua output missing %q:\n%s", want, got)
		}
	}
}

func TestHasCustomConfLines(t *testing.T) {
	dir := t.TempDir()
	boilerplate := filepath.Join(dir, "empty.conf")
	if err := os.WriteFile(boilerplate, []byte("# comment only\n\n  # indented\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if hasCustomConfLines(boilerplate) {
		t.Error("expected comment-only file to report false")
	}

	custom := filepath.Join(dir, "custom.conf")
	if err := os.WriteFile(custom, []byte("# comment\nbind = , F4, exec, foo\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if !hasCustomConfLines(custom) {
		t.Error("expected file with bind directive to report true")
	}
}

func TestParseManifestSplitsTheSections(t *testing.T) {
	official, aur, negen := parseManifest("# intro\n## Official repos (core/extra)\n# Shell\nwaybar\n\nuwsm\n## AUR (install via paru)\nwalker-bin\n## NEGEN SYSTEMS (from GitHub)\nreloj\n")
	if want := []string{"waybar", "uwsm"}; !slices.Equal(official, want) {
		t.Errorf("official = %q, want %q", official, want)
	}
	if want := []string{"walker-bin"}; !slices.Equal(aur, want) {
		t.Errorf("aur = %q, want %q", aur, want)
	}
	if want := []string{"reloj"}; !slices.Equal(negen, want) {
		t.Errorf("negen = %q, want %q", negen, want)
	}
}

// What opens a terminal must not depend on an AUR build.
func TestCoreManifestCoversTheDesktop(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "packages", "core.txt"))
	if err != nil {
		t.Fatal(err)
	}
	official, aur, negen := parseManifest(string(b))
	for _, pkg := range []string{"alacritty", "xdg-terminal-exec", "firefox", "waybar", "uwsm", "greetd-tuigreet", "rsync", "go"} {
		if !slices.Contains(official, pkg) {
			t.Errorf("%s is missing from the official section", pkg)
		}
	}
	for _, pkg := range []string{"walker-bin", "elephant-bin", "elephant-menus-bin", "zen-browser-bin"} {
		if !slices.Contains(aur, pkg) {
			t.Errorf("%s is missing from the AUR section", pkg)
		}
	}
	if !slices.Contains(negen, "reloj") {
		t.Error("reloj is missing from the NEGEN SYSTEMS section")
	}

	walker, err := os.ReadFile(filepath.Join("..", "..", "config", "walker", "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Providers struct {
			Default  []string `toml:"default"`
			Prefixes []struct {
				Provider string `toml:"provider"`
			} `toml:"prefixes"`
		} `toml:"providers"`
	}
	if err := toml.Unmarshal(walker, &config); err != nil {
		t.Fatal(err)
	}
	providers := config.Providers.Default
	for _, p := range config.Providers.Prefixes {
		providers = append(providers, p.Provider)
	}
	if len(providers) == 0 {
		t.Fatal("no providers found in config/walker/config.toml")
	}
	for _, p := range providers {
		if !slices.Contains(aur, "elephant-"+p+"-bin") {
			t.Errorf("walker asks for the %s provider, but elephant-%s-bin is not in the manifest", p, p)
		}
	}
}

func TestInstallBlocker(t *testing.T) {
	if why := installBlocker(1000, false); why != "" {
		t.Errorf("a normal user on an installed system was refused: %s", why)
	}
	if why := installBlocker(0, false); !strings.Contains(why, "useradd") {
		t.Errorf("root should be told how to create a user, got %q", why)
	}
	if why := installBlocker(0, true); !strings.Contains(why, "nejen install disk") {
		t.Errorf("a live system should point to the disk installer, got %q", why)
	}
}

func fakeCommand(t *testing.T, dir, name, script string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script), 0755); err != nil {
		t.Fatal(err)
	}
}

// fakePackages puts a fake pacman and paru on PATH. The paru fails any batch
// with "broken" (does not build) or "gone" (not in the AUR).
func fakePackages(t *testing.T, installed ...string) string {
	t.Helper()
	dir := t.TempDir()
	db := filepath.Join(dir, "db")
	if err := os.WriteFile(db, []byte(strings.Join(installed, "\n")+"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	fakeCommand(t, dir, "pacman", `[ "$1" = -T ] || exit 1
shift
for p in "$@"; do grep -qx -- "$p" `+db+` || echo "$p"; done
`)
	fakeCommand(t, dir, "paru", `if [ "$1" = -Si ]; then
  shift 2
  for p in "$@"; do [ "$p" = gone ] || echo "Name            : $p"; done
  exit 0
fi
shift 3
echo "$*" >>`+filepath.Join(dir, "calls")+`
case " $* " in *" broken "* | *" gone "*) exit 1 ;; esac
for p in "$@"; do echo "$p" >>`+db+`; done
`)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	return db
}

func TestNotInstalledCountsTheSourcePackageAsTheBinaryOne(t *testing.T) {
	fakePackages(t, "walker", "elephant-bin", "picker")
	got := notInstalled([]string{"walker-bin", "elephant-bin", "picker-git", "zen-browser-bin"})
	if want := []string{"zen-browser-bin"}; !slices.Equal(got, want) {
		t.Errorf("notInstalled = %q, want %q", got, want)
	}
}

func TestInstallAURSurvivesOneBrokenPackage(t *testing.T) {
	db := fakePackages(t, "paru-bin")
	missing := installAUR([]string{"paru-bin", "walker-bin", "broken", "zen-browser-bin"})
	if want := []string{"broken"}; !slices.Equal(missing, want) {
		t.Errorf("missing = %q, want %q", missing, want)
	}
	b, _ := os.ReadFile(db)
	for _, pkg := range []string{"walker-bin", "zen-browser-bin"} {
		if !strings.Contains(string(b), pkg) {
			t.Errorf("%s was not installed because another package failed", pkg)
		}
	}
}

func TestInstallAURLeavesOutWhatTheAURNoLongerHas(t *testing.T) {
	db := fakePackages(t, "paru-bin")
	missing := installAUR([]string{"walker-bin", "gone", "zen-browser-bin"})
	if want := []string{"gone"}; !slices.Equal(missing, want) {
		t.Errorf("missing = %q, want %q", missing, want)
	}
	calls, _ := os.ReadFile(filepath.Join(filepath.Dir(db), "calls"))
	if got, want := string(calls), "walker-bin zen-browser-bin\n"; got != want {
		t.Errorf("paru installed %q, want one batch: %q", got, want)
	}
}

func TestAURHelperPrefersParuAndReportsNone(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)

	if got := aurHelper(); got != "" {
		t.Errorf("aurHelper = %q on a PATH with no helper, want %q", got, "")
	}

	for _, name := range []string{"yay", "paru"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if got := aurHelper(); got != "paru" {
		t.Errorf("aurHelper = %q with both installed, want %q", got, "paru")
	}

	if err := os.Remove(filepath.Join(dir, "paru")); err != nil {
		t.Fatal(err)
	}
	if got := aurHelper(); got != "yay" {
		t.Errorf("aurHelper = %q with only yay installed, want %q", got, "yay")
	}
}

func TestNamedIn(t *testing.T) {
	info := "Repository      : aur\nName            : walker-bin\nURL             : https://example.org\n\nName            : bluetuith\n"
	got := namedIn(info, []string{"walker-bin", "gone-from-the-aur", "bluetuith"})
	if want := []string{"walker-bin", "bluetuith"}; !reflect.DeepEqual(got, want) {
		t.Errorf("namedIn = %v, want %v", got, want)
	}
	if got := namedIn("", []string{"walker-bin"}); !reflect.DeepEqual(got, []string{"walker-bin"}) {
		t.Errorf("without an answer every package should be tried, got %v", got)
	}
}
