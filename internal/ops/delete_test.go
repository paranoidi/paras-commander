package ops

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	_ "github.com/paranoidi/paras-commander/internal/fsbackend/file"
)

// English-word basenames for generated trees (repo convention: never use local filenames).
var deleteTreeWords = []string{
	"meadow", "harbor", "lantern", "copper", "willow", "orchard",
	"pebble", "thicket", "bramble", "garden", "acorn", "wombat",
	"cinder", "ripple", "falcon", "grove", "nectar", "plover",
	"quarry", "sundew",
}

func buildLargeDeleteTree(t *testing.T) (root string, entries int) {
	t.Helper()
	root = filepath.Join(t.TempDir(), "thicket")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatalf("mkdir root: %v", err)
	}
	const dirs = 16
	const filesPerDir = 32
	for i := 0; i < dirs; i++ {
		dir := filepath.Join(root, fmt.Sprintf("%s-%02d", deleteTreeWords[i%len(deleteTreeWords)], i))
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatalf("mkdir %q: %v", dir, err)
		}
		entries++
		for j := 0; j < filesPerDir; j++ {
			name := fmt.Sprintf("%s-%02d.txt", deleteTreeWords[(i+j)%len(deleteTreeWords)], j)
			path := filepath.Join(dir, name)
			if err := os.WriteFile(path, []byte(name), 0o644); err != nil {
				t.Fatalf("write %q: %v", path, err)
			}
			entries++
		}
	}
	return root, entries
}

func countTreeEntries(t *testing.T, root string) int {
	t.Helper()
	n := 0
	err := filepath.WalkDir(root, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if path == root {
			return nil
		}
		n++
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("walk %q: %v", root, err)
	}
	return n
}

// cancelAfterCtx cancels itself once Err has been checked n times, so a test can stop a walk
// mid-tree deterministically instead of racing a poller against the delete.
type cancelAfterCtx struct {
	context.Context
	cancel context.CancelFunc
	n      int32
	calls  atomic.Int32
}

func (c *cancelAfterCtx) Err() error {
	if c.calls.Add(1) > c.n {
		c.cancel()
	}
	return c.Context.Err()
}

func TestExecuteDeletePathsCancelMidRecursiveWalk(t *testing.T) {
	t.Parallel()
	root, initial := buildLargeDeleteTree(t)
	if initial < 100 {
		t.Fatalf("generated tree entries = %d, want a large tree", initial)
	}

	parent, cancel := context.WithCancel(context.Background())
	defer cancel()
	ctx := &cancelAfterCtx{Context: parent, cancel: cancel, n: int32(initial / 4)}

	_, _, err := ExecuteDeletePaths(ctx, []string{root}, nil, nil, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}

	remaining := countTreeEntries(t, root)
	if remaining == 0 {
		t.Fatal("entire tree was deleted after cancel; walk should have stopped mid-tree")
	}
	if remaining >= initial {
		t.Fatalf("remaining = %d, want fewer than %d: delete should have started", remaining, initial)
	}
}
