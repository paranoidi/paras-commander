package privexec

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func fakeShell(script string) func(context.Context, string, ...string) *exec.Cmd {
	return func(ctx context.Context, _ string, _ ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "sh", "-c", script)
	}
}

func TestArgv(t *testing.T) {
	got := Argv(true, []string{"rm", "-rf", "--", "/srv/otter"})
	want := []string{"sudo", "-S", "-k", "-p", "", "--", "rm", "-rf", "--", "/srv/otter"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Argv(true) = %q, want %q", got, want)
	}
	got = Argv(false, []string{"mkdir", "--", "/srv/otter"})
	want = []string{"sudo", "-n", "--", "mkdir", "--", "/srv/otter"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Argv(false) = %q, want %q", got, want)
	}
}

func TestRunClassifiesResults(t *testing.T) {
	orig := command
	t.Cleanup(func() { command = orig })

	command = fakeShell("echo 'Sorry, try again.' >&2; exit 1")
	if err := Run(context.Background(), "wrong", "true"); !errors.Is(err, ErrBadPassword) {
		t.Fatalf("bad password: err = %v, want ErrBadPassword", err)
	}

	command = fakeShell("echo 'mv: cannot move' >&2; exit 1")
	err := Run(context.Background(), "pw", "mv")
	if err == nil || errors.Is(err, ErrBadPassword) {
		t.Fatalf("other failure: err = %v, want non-password error", err)
	}

	// Password reaches stdin (fake sudo succeeds only when it reads the expected line).
	for _, msg := range []string{"sudo: a password is required", "sudo: interactive authentication is required"} {
		command = fakeShell("echo '" + msg + "' >&2; exit 1")
		if err := RunNoPassword(context.Background(), "dd"); !errors.Is(err, ErrPasswordRequired) {
			t.Fatalf("%q: err = %v, want ErrPasswordRequired", msg, err)
		}
	}

	command = fakeShell(`read l; [ "$l" = "heron" ]`)
	if err := Run(context.Background(), "heron", "true"); err != nil {
		t.Fatalf("stdin password: %v", err)
	}
}

func TestNoPassword(t *testing.T) {
	orig := command
	t.Cleanup(func() { command = orig })
	command = fakeShell("exit 0")
	if !NoPassword(context.Background()) {
		t.Fatal("NoPassword = false, want true")
	}
	command = fakeShell("echo 'sudo: a password is required' >&2; exit 1")
	if NoPassword(context.Background()) {
		t.Fatal("NoPassword = true, want false")
	}
}

func TestRunCancelTerminatesCommand(t *testing.T) {
	orig := command
	t.Cleanup(func() { command = orig })
	marker := filepath.Join(t.TempDir(), "lantern")
	started := filepath.Join(t.TempDir(), "harbor")
	command = fakeShell(`trap 'echo term > "` + marker + `"; exit 0' TERM; : > "` + started + `"; while :; do sleep 0.02; done`)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- RunNoPassword(ctx, "cp") }()
	for deadline := time.Now().Add(5 * time.Second); ; {
		if _, err := os.Stat(started); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("command did not start")
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if b, err := os.ReadFile(marker); err != nil || string(b) != "term\n" {
		t.Fatalf("command got no SIGTERM: %q, %v", b, err)
	}
}
