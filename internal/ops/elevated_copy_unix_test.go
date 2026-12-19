//go:build unix

package ops

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

// rootRunner stands in for sudo: it opens dir for the duration of each command, as root would
// write into it, and runs argv as is (no shell), the way sudo execs it.
func rootRunner(t *testing.T, dir string, runs *[][]string) func(context.Context, string, []string) error {
	return func(ctx context.Context, _ string, argv []string) error {
		*runs = append(*runs, argv)
		if err := os.Chmod(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = os.Chmod(dir, 0o555) }()
		return exec.CommandContext(ctx, argv[0], argv[1:]...).Run()
	}
}

func streamCopySetup(t *testing.T, size int) (ctx context.Context, dir, src, dst string, runs *[][]string) {
	t.Helper()
	if _, err := exec.LookPath("dd"); err != nil {
		t.Skip("dd not installed")
	}
	dir = readOnlyDir(t)
	data := make([]byte, size)
	_, _ = rand.Read(data)
	// Shell syntax, quotes, spaces, '=' and a leading '-': all must reach dd as one operand.
	name := `-it's a $HOME "harbor" ` + "`id`" + ` x=y.iso`
	src = filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(src, data, 0o644); err != nil {
		t.Fatal(err)
	}
	dst = filepath.Join(dir, name)
	h := &elevHarness{answers: []PermissionAnswer{{Decision: PermissionElevate, Password: "heron"}}}
	ctx = h.ctx(true)
	runs = &[][]string{}
	elevatorOf(ctx).run = rootRunner(t, dir, runs)
	return ctx, dir, src, dst, runs
}

func TestElevatedStreamCopyWritesThroughDd(t *testing.T) {
	const size = 3<<20 + 123
	ctx, _, src, dst, runs := streamCopySetup(t, size)
	var written int64
	res, err := copyLocalFile(ctx, src, dst, DefaultOptions(), make([]byte, 64<<10), func(n int64) { written += n })
	if err != nil || res != copyDone {
		t.Fatalf("copyLocalFile() = %v, %v", res, err)
	}
	want, _ := os.ReadFile(src)
	if got, _ := os.ReadFile(dst); !bytes.Equal(got, want) {
		t.Fatalf("destination differs from source (%d vs %d bytes)", len(got), len(want))
	}
	if written != size {
		t.Fatalf("progress reported %d bytes, want %d", written, size)
	}
	argv := (*runs)[0]
	if len(*runs) != 1 || len(argv) != 6 || argv[0] != "dd" || argv[2] != "of="+dst ||
		!reflect.DeepEqual(argv[3:], []string{"bs=1M", "iflag=fullblock", "status=none"}) {
		t.Fatalf("runs = %q", *runs)
	}
}

func TestElevatedStreamCopyCancelRemovesPartial(t *testing.T) {
	ctx, _, src, dst, runs := streamCopySetup(t, 8<<20)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var written int64
	_, err := copyLocalFile(ctx, src, dst, DefaultOptions(), make([]byte, 64<<10), func(n int64) {
		if written += n; written >= 1<<20 {
			cancel() // the user cancels the job a megabyte in
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if _, serr := os.Lstat(dst); !os.IsNotExist(serr) {
		t.Fatalf("partial destination left behind: %v", serr)
	}
	if len(*runs) != 2 || (*runs)[0][0] != "dd" || !reflect.DeepEqual((*runs)[1], []string{"rm", "-f", "--", dst}) {
		t.Fatalf("runs = %q", *runs)
	}
}
