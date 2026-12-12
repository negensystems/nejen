package main

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

const firstRunFix = "bash $NEJEN_PATH/install/first-run/"

func securityChecks(pass, warn, fail func(string)) {
	if _, err := exec.LookPath("ufw"); err != nil {
		warn("no firewall: ufw is not installed (fix: sudo pacman -S ufw, then " + firstRunFix + "firewall.sh)")
	} else if ufwEnabled("/etc/ufw/ufw.conf") {
		pass("ufw firewall enabled")
	} else {
		warn("ufw is installed but disabled (fix: " + firstRunFix + "firewall.sh)")
	}

	problems := hookProblems([]string{"/etc/pacman.d/hooks", "/usr/share/libalpm/hooks"})
	for _, problem := range problems {
		fail(problem + " (fix for NEJEN hooks: " + firstRunFix + "pacman-hooks.sh)")
	}
	if len(problems) == 0 {
		pass("pacman hooks run only root-owned programs")
	}

	if _, err := exec.LookPath("dockerd"); err == nil {
		if dockerPublishesOnLoopback("/etc/docker/daemon.json") {
			pass("docker publishes container ports on loopback by default")
		} else {
			warn(`docker publishes container ports on every interface (fix: in /etc/docker/daemon.json set "ip": "127.0.0.1" and ` +
				`"default-network-opts": {"bridge": {"com.docker.network.bridge.host_binding_ipv4": "127.0.0.1"}}, ` +
				"restart docker, recreate compose networks)")
		}
	}
}

func ufwEnabled(conf string) bool {
	data, err := os.ReadFile(conf)
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(data), "\n") {
		if key, value, ok := strings.Cut(strings.TrimSpace(line), "="); ok && key == "ENABLED" {
			return strings.Trim(value, `"' `) == "yes"
		}
	}
	return false
}

// Both settings are needed: "ip" doesn't reach compose networks.
func dockerPublishesOnLoopback(conf string) bool {
	data, err := os.ReadFile(conf)
	if err != nil {
		return false
	}
	var cfg struct {
		IP          string                       `json:"ip"`
		NetworkOpts map[string]map[string]string `json:"default-network-opts"`
	}
	if json.Unmarshal(data, &cfg) != nil {
		return false
	}
	loopback := func(addr string) bool {
		ip := net.ParseIP(addr)
		return ip != nil && ip.IsLoopback()
	}
	return loopback(cfg.IP) && loopback(cfg.NetworkOpts["bridge"]["com.docker.network.bridge.host_binding_ipv4"])
}

// hookProblems reports hooks that run something a non-root user can rewrite.
func hookProblems(dirs []string) []string {
	var problems []string
	for _, dir := range dirs {
		hooks, _ := filepath.Glob(filepath.Join(dir, "*.hook"))
		for _, hook := range hooks {
			problems = append(problems, hookExecProblems(hook)...)
		}
	}
	return problems
}

func hookExecProblems(hook string) []string {
	data, err := os.ReadFile(hook)
	if err != nil {
		return nil
	}
	var problems []string
	for _, line := range strings.Split(string(data), "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok || strings.TrimSpace(key) != "Exec" {
			continue
		}
		words, err := alpmWordsplit(strings.TrimSpace(value))
		if err != nil || len(words) == 0 {
			problems = append(problems, fmt.Sprintf("pacman hook %s: unparsable Exec line", hook))
			continue
		}
		if err := rootOnlyWritable(words[0]); err != nil {
			problems = append(problems, fmt.Sprintf("pacman hook %s runs %s as root, but %v", hook, words[0], err))
		}
		for _, word := range words[1:] {
			if strings.Contains(word, "/home/") {
				problems = append(problems, fmt.Sprintf("pacman hook %s hands root a path under /home", hook))
				break
			}
		}
	}
	return problems
}

// rootOnlyWritable also checks every parent dir, with and without symlinks.
func rootOnlyWritable(path string) error {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	for _, start := range []string{resolved, filepath.Dir(filepath.Clean(path))} {
		for p := start; ; p = filepath.Dir(p) {
			info, err := os.Lstat(p)
			if err != nil {
				return err
			}
			st, ok := info.Sys().(*syscall.Stat_t)
			if !ok {
				return fmt.Errorf("cannot read the owner of %s", p)
			}
			if st.Uid != 0 {
				return fmt.Errorf("%s is owned by uid %d", p, st.Uid)
			}
			sticky := info.IsDir() && info.Mode()&os.ModeSticky != 0
			groupWritable := info.Mode().Perm()&0o020 != 0 && st.Gid != 0
			otherWritable := info.Mode().Perm()&0o002 != 0
			if info.Mode()&os.ModeSymlink == 0 && !sticky && (groupWritable || otherWritable) {
				return fmt.Errorf("%s is writable by non-root users", p)
			}
			if p == "/" || p == "." {
				break
			}
		}
	}
	return nil
}

// alpmWordsplit splits an Exec value the way libalpm does.
func alpmWordsplit(s string) ([]string, error) {
	var words []string
	var word strings.Builder
	inWord := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\'' || c == '"':
			inWord = true
			quote := c
			for i++; i < len(s) && s[i] != quote; i++ {
				if s[i] == '\\' && i+1 < len(s) && s[i+1] == quote {
					i++
				}
				word.WriteByte(s[i])
			}
			if i >= len(s) {
				return nil, fmt.Errorf("unbalanced %c quote", quote)
			}
		case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\v' || c == '\f':
			if inWord {
				words = append(words, word.String())
				word.Reset()
				inWord = false
			}
		default:
			if c == '\\' && i+1 < len(s) && (s[i+1] == '\'' || s[i+1] == '"') {
				i++
				c = s[i]
			}
			word.WriteByte(c)
			inWord = true
		}
	}
	if inWord {
		words = append(words, word.String())
	}
	return words, nil
}
