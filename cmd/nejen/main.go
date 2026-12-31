package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
)

func getNejenPath() string {
	if path := os.Getenv("NEJEN_PATH"); path != "" {
		return path
	}
	home, _ := os.UserHomeDir()
	localShare := filepath.Join(home, ".local", "share", "nejen")
	if stat, err := os.Stat(localShare); err == nil && stat.IsDir() {
		return localShare
	}
	return "/usr/share/nejen"
}

// nejenSelf is the path to this binary. The fallback resolves through PATH.
func nejenSelf() string {
	if exe, err := os.Executable(); err == nil {
		return exe
	}
	return os.Args[0]
}

func runVersion(nejenPath string, args []string) {
	if len(args) > 0 {
		switch args[0] {
		case "branch", "channel":
			cmd := exec.Command("git", "-C", nejenPath, "rev-parse", "--abbrev-ref", "HEAD")
			if out, err := cmd.Output(); err == nil {
				fmt.Println(strings.TrimSpace(string(out)))
			} else {
				fmt.Println("unknown")
			}
			return
		case "pkgs":
			out, err := exec.Command("bash", "-c", "grep upgraded /var/log/pacman.log | tail -1 | sed -E 's/\\[([^]]+)\\].*/\\1/'").Output()
			if err != nil {
				fmt.Println("unknown")
				return
			}
			dateStr := strings.TrimSpace(string(out))
			if dateStr == "" {
				fmt.Println("unknown")
				return
			}
			dateOut, err := exec.Command("date", "-d", dateStr, "+%A, %B %d %Y at %H:%M").Output()
			if err != nil {
				fmt.Println("unknown")
				return
			}
			fmt.Println(strings.TrimSpace(string(dateOut)))
			return
		}
	}

	versionFile := filepath.Join(nejenPath, "version")
	if data, err := os.ReadFile(versionFile); err == nil {
		fmt.Print(string(data))
		return
	}
	cmd := exec.Command("git", "-C", nejenPath, "describe", "--tags", "--always")
	if out, err := cmd.Output(); err == nil {
		fmt.Print(string(out))
		return
	}
	fmt.Println("unknown")
}

func runDoctor(nejenPath string) {
	passCount, warnCount, failCount := 0, 0, 0

	pass := func(msg string) {
		fmt.Printf("PASS  %s\n", msg)
		passCount++
	}
	warn := func(msg string) {
		fmt.Printf("WARN  %s\n", msg)
		warnCount++
	}
	fail := func(msg string) {
		fmt.Printf("FAIL  %s\n", msg)
		failCount++
	}

	if stat, err := os.Stat(nejenPath); err == nil && stat.IsDir() {
		pass("NEJEN_PATH resolves: " + nejenPath)
	} else {
		fail("NEJEN_PATH does not exist: " + nejenPath)
	}

	for _, dir := range []string{"config", "templates", "themes"} {
		dirPath := filepath.Join(nejenPath, dir)
		if stat, err := os.Stat(dirPath); err == nil && stat.IsDir() {
			pass("NEJEN_PATH contains " + dir + "/")
		} else {
			fail("NEJEN_PATH is missing " + dir + "/ (" + dirPath + ")")
		}
	}

	// Only a dev-mode tree has bin/: a packaged install has /usr/bin/nejen.
	devDispatcher := filepath.Join(nejenPath, "bin", "nejen")
	if stat, err := os.Stat(devDispatcher); err == nil && !stat.IsDir() && stat.Mode()&0111 != 0 {
		pass("dispatcher built: " + devDispatcher)
	} else if _, err := os.Stat(filepath.Join(nejenPath, "go.mod")); err == nil {
		fail("dispatcher missing or not executable: " + devDispatcher + " (run install.sh to rebuild)")
	} else if path, err := exec.LookPath("nejen"); err == nil {
		pass("dispatcher on PATH: " + path)
	} else {
		fail("no dispatcher found: neither " + devDispatcher + " nor nejen on PATH")
	}

	requiredCmds := []string{"bash", "git", "hyprctl", "notify-send"}
	var missingRequired []string
	for _, cmd := range requiredCmds {
		if _, err := exec.LookPath(cmd); err != nil {
			missingRequired = append(missingRequired, cmd)
		}
	}
	if len(missingRequired) == 0 {
		pass(fmt.Sprintf("required commands present: %s", strings.Join(requiredCmds, " ")))
	} else {
		fail(fmt.Sprintf("required commands missing: %s", strings.Join(missingRequired, " ")))
	}

	optionalCmds := []string{
		"gum", "walker", "uwsm", "makoctl", "brightnessctl", "swayosd-client", "slurp", "grim", "satty",
		"hyprpicker", "gpu-screen-recorder", "wl-copy", "elephant", "wiremix", "bluetuith",
		"hyprlock", "hypridle", "hyprsunset", "btop", "swaybg", "zenity", "reloj",
	}
	var missingOptional []string
	for _, cmd := range optionalCmds {
		if _, err := exec.LookPath(cmd); err != nil {
			missingOptional = append(missingOptional, cmd)
		}
	}
	if len(missingOptional) == 0 {
		pass("optional commands all present")
	} else {
		warn(fmt.Sprintf("optional commands missing (some subcommands degrade): %s", strings.Join(missingOptional, " ")))
	}

	if missing, err := missingPackages(nejenPath); err != nil {
		warn(fmt.Sprintf("cannot compare the installed packages with packages/core.txt: %v", err))
	} else if len(missing) == 0 {
		pass("every NEJEN package is installed")
	} else {
		warn(fmt.Sprintf("NEJEN packages missing: %s (fix: nejen install deps)", strings.Join(missing, " ")))
	}

	tty1Login, _ := filepath.Glob("/etc/systemd/system/getty@tty1.service.d/*.conf")
	if _, err := os.Lstat("/etc/systemd/system/display-manager.service"); err == nil || len(tty1Login) > 0 {
		pass("a login screen is enabled")
	} else {
		warn("no login screen is enabled; NEJEN has to be started by hand (fix: run install.sh again)")
	}

	if exec.Command("systemctl", "is-active", "--quiet", "NetworkManager.service").Run() == nil {
		pass("NetworkManager is running")
	} else {
		warn("NetworkManager is not running, and the Wi-Fi menu needs it (fix: sudo systemctl enable --now NetworkManager, after disabling iwd or whatever else manages the network)")
	}

	if _, err := exec.LookPath("timedatectl"); err != nil {
		warn("cannot check the system clock: timedatectl not on PATH")
	} else if out, err := exec.Command("timedatectl", "show", "--property=NTP", "--property=NTPSynchronized").Output(); err != nil {
		warn("cannot check the system clock: timedatectl failed")
	} else {
		// `--value` does not guarantee the order.
		props := map[string]string{}
		for _, line := range strings.Split(string(out), "\n") {
			if key, value, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
				props[key] = value
			}
		}
		ntpEnabled, ntpSynced := props["NTP"] == "yes", props["NTPSynchronized"] == "yes"
		switch {
		case ntpSynced:
			pass("system clock synchronized over NTP")
		case ntpEnabled:
			warn("NTP is on but the clock has not synchronized yet (no network, or a blocked NTP port)")
		default:
			warn("no time sync is enabled; the clock will drift (fix: sudo timedatectl set-ntp true)")
		}
	}

	securityChecks(pass, warn, fail)

	fmt.Printf("\nnejen doctor: %d passed, %d warnings, %d failed\n", passCount, warnCount, failCount)
	if failCount > 0 {
		os.Exit(1)
	}
}

// helpText is written by hand: the registry also holds bar modules and internal steps.
const helpText = `Usage: nejen <command> [args...]

NEJEN, an opinionated Arch + Hyprland desktop.

Core & system
  doctor                    Check system health and dependencies
  update                    Pull repository updates and upgrade packages
  search <query>            Search official and AUR packages
  version                   Show the NEJEN version
  keys                      Open the searchable keybinding sheet
  hub [menu]                Open the action menu (default: root)
  lock                      Lock the screen
  install deps              Install the NEJEN packages that are missing
  install system            Set up the firewall, clock, DNS and boot splash

Theming & display
  theme list                List installed themes
  theme set <name>          Switch theme and reload app configs
  theme current             Show the active theme name
  theme bg <sub>            Wallpapers: pick, next, prev, random, set,
                            add, list, dir, current
  night toggle              Toggle the night light warmth filter
  bar toggle | bar restart  Toggle or restart Waybar

Window management
  win detach                Float and pin the active window
  win gaps                  Toggle window gaps
  win layout                Toggle dwindle and master layouts
  win square                Toggle 1:1 aspect ratio on single windows
  win close-all             Close all windows on the current workspace

Hardware & utilities
  screenshot [mode]         Screenshot: region (default), windows, fullscreen
  screenrecord [--stop]     Start or stop a screen recording
  keyboard clean [--for D]  Lock keyboard input for cleaning
  dnd toggle                Toggle notification Do Not Disturb
  idle toggle               Toggle the sleep inhibitor (caffeine)
  audio switch              Cycle the active audio output device
  browser [cmd]             Web browser: list, set, select, current
  keymap render             Re-render Hyprland keybindings from keymap.toml

Every shipped shortcut: nejen keys (Super+/). Everything else: nejen hub (Super+N).
`

func showHelp() {
	fmt.Print(helpText)
}

func runOpenBrowser(args []string) {
	cmdOut, _ := exec.Command("xdg-settings", "get", "default-web-browser").Output()
	desktopId := strings.TrimSpace(string(cmdOut))

	home, _ := os.UserHomeDir()
	dirs := []string{
		filepath.Join(home, ".local", "share", "applications"),
		filepath.Join(home, ".nix-profile", "share", "applications"),
		"/usr/share/applications",
	}

	var browserCmd []string
	for _, dir := range dirs {
		desktopFile := filepath.Join(dir, desktopId)
		if content, err := os.ReadFile(desktopFile); err == nil {
			lines := strings.Split(string(content), "\n")
			for _, line := range lines {
				if strings.HasPrefix(line, "Exec=") {
					execCmd := strings.TrimPrefix(line, "Exec=")
					tokens := parseDesktopExec(execCmd)
					if len(tokens) > 0 {
						browserCmd = tokens
						break
					}
				}
			}
			if len(browserCmd) > 0 {
				break
			}
		}
	}

	if len(browserCmd) == 0 {
		b := preferredBrowser(discoverBrowsers())
		if b == nil {
			fmt.Fprintf(os.Stderr, "nejen open browser: no browser is installed\n")
			exec.Command("notify-send", "-u", "critical", "No browser is installed", "To install the default one, run: nejen install deps").Run()
			os.Exit(1)
		}
		desktopId, browserCmd = b.id, b.execTokens
	}

	privateFlag := "--incognito"
	switch {
	case strings.Contains(desktopId, "firefox"), strings.Contains(desktopId, "librewolf"), strings.Contains(desktopId, "waterfox"), strings.Contains(desktopId, "zen"), strings.Contains(desktopId, "mozilla"):
		privateFlag = "--private-window"
	case strings.Contains(desktopId, "microsoft-edge"):
		privateFlag = "--inprivate"
	}

	var finalArgs []string
	finalArgs = append(finalArgs, browserCmd...)
	for _, arg := range args {
		if arg == "--private" {
			finalArgs = append(finalArgs, privateFlag)
		} else {
			finalArgs = append(finalArgs, arg)
		}
	}

	cmd := exec.Command("uwsm-app", append([]string{"--"}, finalArgs...)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	if err := cmd.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "nejen open browser: failed to start browser: %v\n", err)
		os.Exit(1)
	}
}

func runThemeCurrent() {
	home, _ := os.UserHomeDir()
	stateHome := os.Getenv("XDG_STATE_HOME")
	if stateHome == "" {
		stateHome = filepath.Join(home, ".local", "state")
	}
	nameFile := filepath.Join(stateHome, "nejen", "theme.name")

	if content, err := os.ReadFile(nameFile); err == nil {
		themeName := strings.TrimSpace(string(content))
		parts := strings.Split(themeName, "-")
		for i, p := range parts {
			if len(p) > 0 {
				parts[i] = strings.ToUpper(p[:1]) + p[1:]
			}
		}
		fmt.Println(strings.Join(parts, " "))
	} else {
		fmt.Println("Unknown")
	}
}

func main() {
	if len(os.Args) < 2 {
		showHelp()
		os.Exit(0)
	}

	nejenPath := getNejenPath()
	if err := os.Setenv("NEJEN_PATH", nejenPath); err != nil {
		fmt.Fprintf(os.Stderr, "failed to set NEJEN_PATH: %v\n", err)
	}

	command := os.Args[1]

	if command == "--internal-complete" {
		names := append(listCommands(), "doctor", "help", "open browser", "theme current", "version")
		sort.Strings(names)
		for _, name := range names {
			if strings.HasPrefix(name, "__internal") {
				continue // dispatcher plumbing, never typed by hand
			}
			fmt.Println(name)
		}
		return
	}

	// Longest match first: for `nejen a b c` try "a b c", then "a b", then "a".
	for n := len(os.Args) - 1; n >= 1; n-- {
		cmdName := strings.Join(os.Args[1:n+1], " ")
		if runCommand(cmdName, os.Args[n+1:]) {
			return
		}
	}

	// Commands that are not in the registry.
	switch command {
	case "help", "--help", "-h":
		showHelp()
	case "doctor":
		runDoctor(nejenPath)
	case "version":
		runVersion(nejenPath, os.Args[2:])
	case "theme":
		if len(os.Args) > 2 && os.Args[2] == "current" {
			runThemeCurrent()
			return
		}
		fallthrough
	case "open":
		if len(os.Args) > 2 && os.Args[2] == "browser" {
			runOpenBrowser(os.Args[3:])
			return
		}
		fallthrough
	default:
		fmt.Fprintf(os.Stderr, "nejen: '%s' is not a nejen command. See 'nejen help'.\n", command)
		os.Exit(1)
	}
}
