//go:build linux

package subshell

import (
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestHookLaunchFiles(t *testing.T) {
	l, ok := hookLaunch("/bin/bash", "/tmp/dir", nil)
	if !ok || strings.Join(l.args, " ") != "--rcfile /tmp/dir/bashrc -i" {
		t.Fatalf("bash launch = %+v", l)
	}
	rc := l.files["bashrc"]
	for _, want := range []string{"/etc/bash.bashrc", "~/.bashrc", "PROMPT_COMMAND"} {
		if !strings.Contains(rc, want) {
			t.Errorf("bashrc lacks %q:\n%s", want, rc)
		}
	}
	if strings.Index(rc, "~/.bashrc") > strings.Index(rc, "PROMPT_COMMAND") {
		t.Errorf("hook must come after the user's bashrc:\n%s", rc)
	}

	l, ok = hookLaunch("zsh", "/tmp/dir", []string{"A=b", "ZDOTDIR=/home/x/zdot"})
	if !ok {
		t.Fatal("zsh has no hook")
	}
	env := strings.Join(l.env, " ")
	for _, want := range []string{"ZDOTDIR=/tmp/dir", "PC_ORIG_ZDOTDIR=/home/x/zdot", "PC_ORIG_ZDOTDIR_SET=1"} {
		if !strings.Contains(env, want) {
			t.Errorf("zsh env lacks %q: %s", want, env)
		}
	}
	if env2 := strings.Join(mustLaunch(t, "zsh", nil).env, " "); !strings.Contains(env2, "PC_ORIG_ZDOTDIR_SET= ") && !strings.HasSuffix(env2, "PC_ORIG_ZDOTDIR_SET=") {
		t.Errorf("unset ZDOTDIR must give an empty SET flag: %s", env2)
	}
	if !strings.Contains(l.files[".zshenv"], `. "${ZDOTDIR:-$HOME}/.zshenv"`) {
		t.Errorf(".zshenv = %s", l.files[".zshenv"])
	}
	zshrc := l.files[".zshrc"]
	if !strings.Contains(zshrc, `. "${ZDOTDIR:-$HOME}/.zshrc"`) || strings.Index(zshrc, ".zshrc\"") > strings.Index(zshrc, "precmd_functions") {
		t.Errorf(".zshrc = %s", zshrc)
	}

	l, ok = hookLaunch("fish", "", nil)
	if !ok || len(l.args) != 3 || l.args[1] != "--init-command" || !strings.Contains(l.args[2], "fish_prompt_pc") || len(l.files) != 0 {
		t.Fatalf("fish launch = %+v", l)
	}
	if _, ok := hookLaunch("/bin/sh", "", nil); ok {
		t.Fatal("sh must have no hook")
	}
}

func mustLaunch(t *testing.T, shell string, environ []string) shellLaunch {
	t.Helper()
	l, ok := hookLaunch(shell, "/tmp/dir", environ)
	if !ok {
		t.Fatalf("%s has no hook", shell)
	}
	return l
}

// The hook is loaded through launch arguments, so none of its text may reach the terminal,
// however slowly the shell starts, while the cwd pipe still reports.
func testHookNeverEchoed(t *testing.T, shell string) {
	if _, err := exec.LookPath(shell); err != nil {
		t.Skipf("%s not installed", shell)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home+"/.config")
	t.Setenv("ZDOTDIR", "")

	sub, err := Start(StartOptions{Shell: shell, Dir: home})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sub.Close() })

	// Read the raw PTY (no emulator): answer DA1 like the panel feed so fish 4 never stalls.
	var mu sync.Mutex
	var out strings.Builder
	go func() {
		var q queryScanner
		buf := make([]byte, 4096)
		for {
			n, err := sub.pty.Read(buf)
			if n > 0 {
				mu.Lock()
				out.Write(buf[:n])
				mu.Unlock()
				q.scan(buf[:n], func(_ int, k termQuery) {
					if k == queryDA1 {
						_, _ = sub.pty.WriteString(da1Reply)
					}
				})
			}
			if err != nil {
				return
			}
		}
	}()

	pollUntil(t, 10*time.Second, "first prompt report", func() bool {
		cwd, err := sub.Cwd()
		return err == nil && cwd == home
	})
	time.Sleep(300 * time.Millisecond)
	mu.Lock()
	got := out.String()
	mu.Unlock()
	for _, marker := range []string{"_pc_stash", "fish_prompt_pc", "PROMPT_COMMAND", "precmd_functions", ">&3"} {
		if strings.Contains(got, marker) {
			t.Fatalf("hook text %q reached the terminal:\n%q", marker, got)
		}
	}
}

func TestHookNeverEchoedBash(t *testing.T) { testHookNeverEchoed(t, "bash") }
func TestHookNeverEchoedFish(t *testing.T) { testHookNeverEchoed(t, "fish") }
func TestHookNeverEchoedZsh(t *testing.T)  { testHookNeverEchoed(t, "zsh") }
