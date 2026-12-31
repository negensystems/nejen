package main

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

func init() {
	registerCommand("lock", runLock)
}

func runLock(args []string) {
	// The live medium has no password to unlock with.
	if _, err := os.Stat("/etc/nejen-live"); err == nil {
		exec.Command("notify-send", "No screen lock here", "The live system has no password to unlock with.").Run()
		return
	}

	if err := exec.Command("pidof", "hyprlock").Run(); err != nil {
		if err := sizeLockScreen(themeOutDir()); err != nil {
			fmt.Fprintf(os.Stderr, "nejen lock: %v\n", err)
		}
		cmd := exec.Command("hyprlock")
		cmd.Start()
	}

	exec.Command("hyprctl", "switchxkblayout", "all", "0").Run()

	if err := exec.Command("pgrep", "-x", "1password").Run(); err == nil {
		cmd := exec.Command("1password", "--lock")
		cmd.Start()
	}

	exec.Command("pkill", "-f", screensaverClass).Run()
}

var lockSizes = regexp.MustCompile(`(?m)^( *(?:font_size|size|position|rounding|outline_thickness|shadow_size) *= *)(-?\d+(?: *, *-?\d+)?) *$`)

// sizeLockScreen fits the lock screen, designed for 3840x2400, to this display.
func sizeLockScreen(dir string) error {
	text, err := os.ReadFile(filepath.Join(dir, "hyprlock-full.conf"))
	if err != nil {
		return err
	}
	w, h := 1920, 1080
	for i, m := range hyprMonitors() {
		if i == 0 || m.Focused {
			w, h = m.Width, m.Height
			if m.Transform%2 == 1 {
				w, h = h, w
			}
		}
	}
	out := filepath.Join(dir, "hyprlock.conf")
	if err := os.WriteFile(out+".tmp", []byte(scaleLockScreen(string(text), lockScale(w, h))), 0644); err != nil {
		return err
	}
	return os.Rename(out+".tmp", out)
}

func lockScale(w, h int) float64 {
	return math.Max(0.4, math.Min(float64(w)/3840, float64(h)/2400))
}

func scaleLockScreen(text string, scale float64) string {
	return lockSizes.ReplaceAllStringFunc(text, func(line string) string {
		m := lockSizes.FindStringSubmatch(line)
		numbers := strings.Split(m[2], ",")
		for i, n := range numbers {
			v, _ := strconv.Atoi(strings.TrimSpace(n))
			numbers[i] = strconv.Itoa(int(math.Round(float64(v) * scale)))
		}
		return m[1] + strings.Join(numbers, ", ")
	})
}
