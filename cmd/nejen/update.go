package main

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

func init() {
	registerCommand("update", runUpdate)
}

func handleErrorUpdate(err error) {
	if err != nil {
		fmt.Printf("\n\033[0;31mSomething went wrong during the update!\n\nPlease review the output above carefully, correct the error, and retry the update.\033[0m\n")
		os.Exit(1)
	}
}

func runUpdate(args []string) {
	nejenPath := getNejenPath()

	skipConfirm := false
	if len(args) > 0 && args[0] == "-y" {
		skipConfirm = true
	}

	if !skipConfirm {
		if _, err := exec.LookPath("gum"); err == nil {
			cmdStyle := exec.Command("gum", "style", "--border", "rounded", "--border-foreground", "4", "--padding", "0 2",
				"[ NEJEN // UPDATE ]",
				"",
				"Pulls the repo, then upgrades system and AUR packages.",
				"Interrupting a package upgrade midway can leave pacman in a",
				"broken state - stay on AC power and let it finish.")
			cmdStyle.Stdout = os.Stdout
			cmdStyle.Stderr = os.Stderr
			cmdStyle.Run()

			fmt.Println()

			cmdConfirm := exec.Command("gum", "confirm", "Run the update?")
			cmdConfirm.Stdin = os.Stdin
			cmdConfirm.Stdout = os.Stdout
			cmdConfirm.Stderr = os.Stderr
			if err := cmdConfirm.Run(); err != nil {
				fmt.Println("Update cancelled")
				os.Exit(1)
			}
		} else {
			fmt.Print("Run the update? [y/N] ")
			reader := bufio.NewReader(os.Stdin)
			reply, _ := reader.ReadString('\n')
			reply = strings.TrimSpace(reply)
			if strings.ToLower(reply) != "y" {
				fmt.Println("Update cancelled")
				os.Exit(1)
			}
		}
	}

	stopSudo, err := keepSudoAlive()
	handleErrorUpdate(err)
	defer stopSudo()

	fmt.Printf("\033[32m\nUpdate nejen\033[0m\n")
	// A packaged install has no checkout: the system upgrade below updates it.
	if _, err := os.Stat(filepath.Join(nejenPath, ".git")); err == nil {
		cmdPull := exec.Command("git", "-C", nejenPath, "pull", "--autostash")
		cmdPull.Stdout = os.Stdout
		cmdPull.Stderr = os.Stderr
		handleErrorUpdate(cmdPull.Run())
	} else {
		fmt.Println("Packaged install - nejen itself is upgraded by the system update below.")
	}

	fmt.Printf("\033[32m\nUpdate system packages\033[0m\n")
	cmdPacman := exec.Command("sudo", "pacman", "-Syu", "--noconfirm")
	cmdPacman.Stdout = os.Stdout
	cmdPacman.Stderr = os.Stderr
	handleErrorUpdate(cmdPacman.Run())

	negen := installedNegen(nejenPath)
	// Reported at the end: the pulled configs need the binary rebuilt first.
	var aurErr error
	if helper := aurHelper(); helper != "" {
		cmdQem := exec.Command("pacman", "-Qem")
		if err := cmdQem.Run(); err == nil {
			fmt.Printf("\033[32m\nUpdate AUR packages\033[0m\n")
			limitBuildJobs()
			args := []string{"-Sua", "--noconfirm", "--cleanafter"}
			if len(negen) > 0 {
				// A package of the same name on the AUR is not ours.
				args = append(args, "--ignore", strings.Join(negen, ","))
			}
			cmdAur := exec.Command(helper, args...)
			cmdAur.Stdout = os.Stdout
			cmdAur.Stderr = os.Stderr
			aurErr = cmdAur.Run()
		}
	}

	for _, pkg := range negen {
		if negenOutdated(pkg) {
			fmt.Printf("\033[32m\nUpdate %s\033[0m\n", pkg)
			buildNegen(pkg)
		}
	}

	// The pull changed the source, not the binary. A packaged install has no go.mod.
	if _, err := os.Stat(filepath.Join(nejenPath, "go.mod")); err == nil {
		if _, err := exec.LookPath("go"); err == nil {
			fmt.Printf("\033[32m\nRebuild nejen\033[0m\n")
			cmdBuild := exec.Command("go", "build", "-o", filepath.Join(nejenPath, "bin", "nejen"), "./cmd/nejen")
			cmdBuild.Dir = nejenPath
			cmdBuild.Stdout = os.Stdout
			cmdBuild.Stderr = os.Stderr
			handleErrorUpdate(cmdBuild.Run())
		} else {
			fmt.Println("warning: go not found; bin/nejen not rebuilt after pull")
		}
	}

	fmt.Printf("\033[32m\nDeploy system hooks\033[0m\n")
	if info, err := os.Stat(filepath.Join(nejenPath, "install", "first-run", "pacman-hooks.sh")); err == nil && !info.IsDir() {
		cmdHooks := exec.Command("bash", filepath.Join(nejenPath, "install", "first-run", "pacman-hooks.sh"))
		cmdHooks.Stdin = os.Stdin
		cmdHooks.Stdout = os.Stdout
		cmdHooks.Stderr = os.Stderr
		if err := cmdHooks.Run(); err != nil {
			fmt.Printf("warning: failed to deploy pacman hooks: %v\n", err)
		}
	}

	fmt.Printf("\033[32m\nRe-render keymap and theme\033[0m\n")
	nejenBin := nejenSelf()
	cmdKeymap := exec.Command(nejenBin, "keymap", "render")
	cmdKeymap.Stdout = os.Stdout
	cmdKeymap.Stderr = os.Stderr
	handleErrorUpdate(cmdKeymap.Run())

	// The id from state: `nejen theme current` prints the display name.
	stateHome := os.Getenv("XDG_STATE_HOME")
	if stateHome == "" {
		home, _ := os.UserHomeDir()
		stateHome = filepath.Join(home, ".local", "state")
	}
	if b, err := os.ReadFile(filepath.Join(stateHome, "nejen", "theme.name")); err == nil {
		currTheme := strings.TrimSpace(string(b))
		if currTheme != "" {
			cmdThemeRender := exec.Command(nejenBin, "theme", "render", currTheme)
			cmdThemeRender.Stdout = os.Stdout
			cmdThemeRender.Stderr = os.Stderr
			cmdThemeRender.Run()
		}
	}

	if missing, err := missingPackages(nejenPath); err == nil && len(missing) > 0 {
		fmt.Printf("\nNEJEN uses packages that are not installed here: %s\nTo install them, run: nejen install deps\n", strings.Join(missing, " "))
	}
	handleErrorUpdate(aurErr)
}

func installedNegen(nejenPath string) []string {
	b, _ := os.ReadFile(resolveManifest("core", "", nejenPath))
	_, _, negen := parseManifest(string(b))
	missing := notInstalled(negen)
	return slices.DeleteFunc(negen, func(pkg string) bool { return slices.Contains(missing, pkg) })
}

func negenOutdated(pkg string) bool {
	installed, err := exec.Command("pacman", "-Q", pkg).Output()
	_, have, _ := strings.Cut(strings.TrimSpace(string(installed)), " ")
	if err != nil || have == "" {
		return false
	}
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get("https://raw.githubusercontent.com/negensystems/" + pkg + "/HEAD/packaging/.SRCINFO")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	latest := srcinfoVersion(string(b))
	if err != nil || resp.StatusCode != http.StatusOK || latest == "" {
		return false
	}
	out, _ := exec.Command("vercmp", latest, have).Output()
	return strings.TrimSpace(string(out)) == "1"
}

// srcinfoVersion is the full version of a .SRCINFO, as `pacman -Q` prints it.
func srcinfoVersion(srcinfo string) string {
	field := map[string]string{}
	for _, line := range strings.Split(srcinfo, "\n") {
		if key, value, ok := strings.Cut(line, "="); ok {
			field[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}
	if field["pkgver"] == "" || field["pkgrel"] == "" {
		return ""
	}
	version := field["pkgver"] + "-" + field["pkgrel"]
	if field["epoch"] != "" {
		version = field["epoch"] + ":" + version
	}
	return version
}
