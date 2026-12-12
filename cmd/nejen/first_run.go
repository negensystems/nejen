package main

import (
	"os"
	"os/exec"
	"path/filepath"
)

func init() {
	registerCommand("first run", runFirstRun)
}

func runFirstRunScript(nejenPath, script string) error {
	scriptPath := filepath.Join(nejenPath, "install", "first-run", script)
	cmd := exec.Command("bash", scriptPath)
	// The scripts resolve their own paths from NEJEN_PATH; without
	// it inherited they guess, and guess the dev-mode tree.
	cmd.Env = append(os.Environ(), "NEJEN_PATH="+nejenPath)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func runFirstRun(args []string) {
	home, _ := os.UserHomeDir()
	firstRunMode := filepath.Join(home, ".local", "state", "nejen", "first-run.mode")

	if _, err := os.Stat(firstRunMode); err == nil {
		os.Remove(firstRunMode)

		nejenPath := getNejenPath()
		scripts := []string{
			"battery-monitor.sh",
			"cleanup-reboot-sudoers.sh",
			"firewall.sh",
			"time-sync.sh",
			"dns-resolver.sh",
			"gnome-theme.sh",
			"elephant.sh",
			"pacman-hooks.sh",
			"boot-theme.sh",
		}

		failed := false
		for _, script := range scripts {
			if err := runFirstRunScript(nejenPath, script); err != nil {
				failed = true
				break
			}
		}

		// Remove the sudo grant even if a step failed; nothing retries it later.
		removeErr := exec.Command("sudo", "rm", "-f", "/etc/sudoers.d/first-run").Run()
		if failed || removeErr != nil {
			os.Exit(1)
		}

		postScripts := []string{
			"welcome.sh",
			"wifi.sh",
		}

		for _, script := range postScripts {
			if err := runFirstRunScript(nejenPath, script); err != nil {
				os.Exit(1)
			}
		}
	}
}
