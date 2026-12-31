package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func init() {
	registerCommand("first run", runFirstRun)
	registerCommand("install system", runInstallSystem)
}

func runFirstRunScript(nejenPath, script string) error {
	cmd := exec.Command("bash", filepath.Join(nejenPath, "install", "first-run", script))
	// Without NEJEN_PATH the scripts guess the dev-mode tree.
	cmd.Env = append(os.Environ(), "NEJEN_PATH="+nejenPath)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

func runFirstRunScripts(scripts ...string) (ok bool) {
	ok = true
	for _, script := range scripts {
		if err := runFirstRunScript(getNejenPath(), script); err != nil {
			fmt.Fprintf(os.Stderr, "nejen: %s failed: %v\n", script, err)
			ok = false
		}
	}
	return ok
}

// firstRunMarker exists from the install until the first desktop login.
func firstRunMarker() string {
	return filepath.Join(nejenState(), "first-run.mode")
}

// No sudo in here: at login there is no terminal to type the password into.
func runFirstRun(args []string) {
	if os.Remove(firstRunMarker()) != nil {
		return
	}
	adoptPreferredBrowser()
	applyIconTheme()
	// An install from the ISO had no user manager running to enable this in.
	exec.Command("systemctl", "--user", "enable", "--now", "nejen-hypr-log-guard.timer").Run()
	scripts := []string{"battery-monitor.sh", "gnome-theme.sh", "elephant.sh", "welcome.sh"}
	if !onLiveMedium() {
		scripts = append(scripts, "wifi.sh")
	}
	if !runFirstRunScripts(scripts...) {
		os.Exit(1)
	}
}

func runInstallSystem(args []string) {
	if !runFirstRunScripts("firewall.sh", "time-sync.sh", "dns-resolver.sh", "boot-theme.sh") {
		os.Exit(1)
	}
}
