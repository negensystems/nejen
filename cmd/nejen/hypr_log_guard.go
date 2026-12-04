package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"syscall"
	"time"
)

// Hyprland writes its log into the size-capped XDG_RUNTIME_DIR tmpfs and
// aquamarine messages ignore debug:disable_logs. When the tmpfs fills, the
// compositor dies with SIGBUS reading client buffers and restarts in safe mode.
const (
	hyprLogCap      = 256 << 20
	hyprLogTailSize = 2 << 20
	hyprLogKeep     = 5
)

func init() {
	registerCommand("hypr log guard", runHyprLogGuard)
}

func runHyprLogGuard(args []string) {
	runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
	if runtimeDir == "" {
		runtimeDir = fmt.Sprintf("/run/user/%d", os.Getuid())
	}
	stateHome := os.Getenv("XDG_STATE_HOME")
	if stateHome == "" {
		home, _ := os.UserHomeDir()
		stateHome = filepath.Join(home, ".local", "state")
	}
	saveDir := filepath.Join(stateHome, "nejen", "hyprland-log")

	for _, msg := range guardHyprLogs(runtimeDir, saveDir, hyprLogCap) {
		fmt.Println(msg)
	}
}

func guardHyprLogs(runtimeDir, saveDir string, limit int64) []string {
	logs, _ := filepath.Glob(filepath.Join(runtimeDir, "hypr", "*", "hyprland.log"))
	var msgs []string
	for _, path := range logs {
		used := allocatedBytes(path)
		if used < limit {
			continue
		}
		instance := filepath.Base(filepath.Dir(path))
		saved, err := saveLogTail(path, saveDir, instance)
		if err != nil {
			msgs = append(msgs, fmt.Sprintf("could not save tail of %s: %v", path, err))
		}
		// Hyprland's fd has no O_APPEND, so later writes land past a hole
		// that costs nothing on tmpfs.
		if err := os.Truncate(path, 0); err != nil {
			msgs = append(msgs, fmt.Sprintf("could not truncate %s: %v", path, err))
			continue
		}
		msgs = append(msgs, fmt.Sprintf("truncated %s (%d MiB), tail saved to %s", path, used>>20, saved))
	}
	pruneSavedTails(saveDir, hyprLogKeep)
	return msgs
}

func allocatedBytes(path string) int64 {
	var st syscall.Stat_t
	if err := syscall.Stat(path, &st); err != nil {
		return 0
	}
	return st.Blocks * 512
}

func saveLogTail(path, saveDir, instance string) (string, error) {
	src, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer src.Close()

	info, err := src.Stat()
	if err != nil {
		return "", err
	}
	if off := info.Size() - hyprLogTailSize; off > 0 {
		if _, err := src.Seek(off, io.SeekStart); err != nil {
			return "", err
		}
	}

	if err := os.MkdirAll(saveDir, 0755); err != nil {
		return "", err
	}
	dest := filepath.Join(saveDir, time.Now().Format("20060102-150405")+"-"+instance+".log")
	out, err := os.Create(dest)
	if err != nil {
		return "", err
	}
	defer out.Close()
	_, err = io.Copy(out, src)
	return dest, err
}

func pruneSavedTails(saveDir string, keep int) {
	saved, _ := filepath.Glob(filepath.Join(saveDir, "*.log"))
	if len(saved) <= keep {
		return
	}
	sort.Strings(saved)
	for _, old := range saved[:len(saved)-keep] {
		os.Remove(old)
	}
}
