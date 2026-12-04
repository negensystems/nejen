package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGuardHyprLogsTruncatesOversizedLog(t *testing.T) {
	runtimeDir := t.TempDir()
	saveDir := filepath.Join(t.TempDir(), "saved")

	big := filepath.Join(runtimeDir, "hypr", "big", "hyprland.log")
	small := filepath.Join(runtimeDir, "hypr", "small", "hyprland.log")
	for _, p := range []string{big, small} {
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
	}
	content := append(bytes.Repeat([]byte("spam\n"), 40000), []byte("LAST LINE\n")...)
	if err := os.WriteFile(big, content, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(small, []byte("quiet\n"), 0644); err != nil {
		t.Fatal(err)
	}

	msgs := guardHyprLogs(runtimeDir, saveDir, 64<<10)
	if len(msgs) != 1 || !strings.Contains(msgs[0], "truncated "+big) {
		t.Fatalf("unexpected messages: %q", msgs)
	}

	if info, _ := os.Stat(big); info.Size() != 0 {
		t.Errorf("big log not truncated, size %d", info.Size())
	}
	if got, _ := os.ReadFile(small); string(got) != "quiet\n" {
		t.Errorf("small log changed: %q", got)
	}

	saved, _ := filepath.Glob(filepath.Join(saveDir, "*-big.log"))
	if len(saved) != 1 {
		t.Fatalf("expected one saved tail, got %v", saved)
	}
	tail, _ := os.ReadFile(saved[0])
	if !bytes.HasSuffix(tail, []byte("LAST LINE\n")) {
		t.Errorf("saved tail is missing the end of the log")
	}
}

func TestPruneSavedTailsKeepsNewest(t *testing.T) {
	dir := t.TempDir()
	names := []string{"20261101-000000-a.log", "20261102-000000-a.log", "20261103-000000-a.log"}
	for _, n := range names {
		os.WriteFile(filepath.Join(dir, n), nil, 0644)
	}
	pruneSavedTails(dir, 2)
	left, _ := filepath.Glob(filepath.Join(dir, "*.log"))
	if len(left) != 2 || filepath.Base(left[0]) != names[1] {
		t.Errorf("unexpected survivors: %v", left)
	}
}
