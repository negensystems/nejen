package main

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestAlpmWordsplit(t *testing.T) {
	tests := []struct {
		in   string
		want []string
	}{
		{`/usr/bin/foo a  b`, []string{"/usr/bin/foo", "a", "b"}},
		{`/usr/bin/bash -c 'echo "$x"; ls'`, []string{"/usr/bin/bash", "-c", `echo "$x"; ls`}},
		{`/usr/bin/bash -c "sed 's/\"A\"/B/' f"`, []string{"/usr/bin/bash", "-c", `sed 's/"A"/B/' f`}},
		{`a\"b`, []string{`a"b`}},
		{`pre'quoted part'post`, []string{"prequoted partpost"}},
	}
	for _, tc := range tests {
		got, err := alpmWordsplit(tc.in)
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("alpmWordsplit(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
	if _, err := alpmWordsplit(`bash -c 'unterminated`); err == nil {
		t.Error("alpmWordsplit accepted an unbalanced quote")
	}
}

func shippedHookExec(t *testing.T, name string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "system", "hooks", name))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		if key, value, ok := strings.Cut(line, "="); ok && strings.TrimSpace(key) == "Exec" {
			words, err := alpmWordsplit(strings.TrimSpace(value))
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			return words
		}
	}
	t.Fatalf("%s has no Exec line", name)
	return nil
}

func TestShippedHooksRunOnlySystemPrograms(t *testing.T) {
	hooks, _ := filepath.Glob(filepath.Join("..", "..", "system", "hooks", "*.hook"))
	if len(hooks) == 0 {
		t.Fatal("no shipped hooks found")
	}
	for _, hook := range hooks {
		name := filepath.Base(hook)
		words := shippedHookExec(t, name)
		if !strings.HasPrefix(words[0], "/usr/bin/") {
			t.Errorf("%s runs %s, want a program under /usr/bin", name, words[0])
		}
		for _, word := range words {
			if strings.Contains(word, "/home/") || strings.Contains(word, "bin/nejen") {
				t.Errorf("%s reaches into a user-writable tree: %q", name, word)
			}
		}
		if words[0] == "/usr/bin/bash" && len(words) == 3 && words[1] == "-c" {
			if out, err := exec.Command("bash", "-n", "-c", words[2]).CombinedOutput(); err != nil {
				t.Errorf("%s: bash rejects the script: %v\n%s", name, err, out)
			}
		}
	}
}

func TestWalkerHooksRestartEachSessionUser(t *testing.T) {
	for _, name := range []string{"nejen-walker-restart.hook", "nejen-app-cache.hook"} {
		t.Run(name, func(t *testing.T) {
			words := shippedHookExec(t, name)
			runDir := t.TempDir()
			for _, dir := range []string{"1000", "1001", "x"} {
				if err := os.Mkdir(filepath.Join(runDir, dir), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			for _, dir := range []string{"1000", "x"} {
				l, err := net.Listen("unix", filepath.Join(runDir, dir, "bus"))
				if err != nil {
					t.Fatal(err)
				}
				defer l.Close()
			}
			log := filepath.Join(t.TempDir(), "calls")
			stub := filepath.Join(t.TempDir(), "systemd-run")
			if err := os.WriteFile(stub, []byte("#!/bin/sh\necho \"$*\" >>"+log+"\n"), 0o755); err != nil {
				t.Fatal(err)
			}

			script := strings.ReplaceAll(words[2], "/run/user/", runDir+"/")
			script = strings.ReplaceAll(script, "/usr/bin/systemd-run", stub)
			if out, err := exec.Command("bash", "-c", script).CombinedOutput(); err != nil {
				t.Fatalf("hook script failed: %v\n%s", err, out)
			}

			got, _ := os.ReadFile(log)
			prefix := "--quiet --collect --uid=1000 --setenv=XDG_RUNTIME_DIR=" + filepath.Join(runDir, "1000") +
				" /usr/bin/systemctl --user try-restart "
			want := prefix + "elephant.service\n" + prefix + "app-walker@autostart.service\n"
			if string(got) != want {
				t.Errorf("systemd-run calls:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

func TestHookExecProblems(t *testing.T) {
	dir := t.TempDir()
	write := func(name, exec string) string {
		path := filepath.Join(dir, name)
		hook := "[Trigger]\nType = Package\nTarget = x\n\n[Action]\nWhen = PostTransaction\nExec = " + exec + "\n"
		if err := os.WriteFile(path, []byte(hook), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}

	if problems := hookExecProblems(write("ok.hook", `/usr/bin/bash -c 'true'`)); len(problems) != 0 {
		t.Errorf("root-owned program flagged: %v", problems)
	}
	if problems := hookExecProblems(write("home.hook", `/usr/bin/bash -c '/home/someone/bin/tool'`)); len(problems) != 1 {
		t.Errorf("path under /home not flagged: %v", problems)
	}

	if os.Geteuid() == 0 {
		t.Skip("files made by root are root-owned, so the ownership case cannot be staged")
	}
	program := filepath.Join(dir, "tool")
	if err := os.WriteFile(program, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if problems := hookExecProblems(write("user.hook", program+" walker restart")); len(problems) != 1 {
		t.Errorf("user-owned program not flagged: %v", problems)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink("/usr/bin/bash", link); err != nil {
		t.Fatal(err)
	}
	if problems := hookExecProblems(write("link.hook", link+" -c true")); len(problems) != 1 {
		t.Errorf("symlink in a user-owned directory not flagged: %v", problems)
	}
}

func TestUfwEnabled(t *testing.T) {
	dir := t.TempDir()
	tests := map[string]bool{
		"ENABLED=yes\nLOGLEVEL=low\n":  true,
		"# comment\nENABLED=\"yes\"\n": true,
		"ENABLED=no\n":                 false,
		"LOGLEVEL=low\n":               false,
	}
	for content, want := range tests {
		path := filepath.Join(dir, "ufw.conf")
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := ufwEnabled(path); got != want {
			t.Errorf("ufwEnabled(%q) = %v, want %v", content, got, want)
		}
	}
	if ufwEnabled(filepath.Join(dir, "missing")) {
		t.Error("missing ufw.conf reported as enabled")
	}
}

func TestDockerPublishesOnLoopback(t *testing.T) {
	dir := t.TempDir()
	both := `{"ip": "127.0.0.1", "default-network-opts": {"bridge": {"com.docker.network.bridge.host_binding_ipv4": "127.0.0.1"}}}`
	tests := map[string]bool{
		both:                  true,
		`{"ip": "127.0.0.1"}`: false,
		`{"ip": "0.0.0.0", "default-network-opts": {"bridge": {"com.docker.network.bridge.host_binding_ipv4": "127.0.0.1"}}}`: false,
		`{"log-driver": "json-file"}`: false,
		`not json`:                    false,
	}
	for content, want := range tests {
		path := filepath.Join(dir, "daemon.json")
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := dockerPublishesOnLoopback(path); got != want {
			t.Errorf("dockerPublishesOnLoopback(%s) = %v, want %v", content, got, want)
		}
	}
	if dockerPublishesOnLoopback(filepath.Join(dir, "missing")) {
		t.Error("missing daemon.json reported as loopback-only")
	}
}
