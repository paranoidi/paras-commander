package fileindex

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/paranoidi/fileindex/db"
	"github.com/paranoidi/paras-commander/internal/fschange"
	"github.com/paranoidi/paras-commander/internal/ops"
	"github.com/paranoidi/paras-commander/internal/pathloc"
)

// A recursive flatten that removes the emptied directories moves the index records with the files,
// including an item parked aside because it has the flattened directory's own name.
func TestApplyFollowsFlatten(t *testing.T) {
	x := testIndex(t, initIndex(t))
	root := tree(t) // harbor.txt, lantern/meadow.txt, lantern/thistle.md
	writeFile(t, root, "lantern/burrow/pebble.txt", "granite")
	writeFile(t, root, "lantern/lantern", "same name as its directory")
	if err := x.ScanTask([]string{root}).Run(context.Background(), &recReporter{}); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(root, "lantern")
	ctx := fschange.WithSink(context.Background(), x)
	if _, _, err := ops.ExecuteFlatten(ctx, []pathloc.Path{pathloc.MustParse(src)}, pathloc.MustParse(root),
		true, true, ops.Options{CopyBufferKiB: 4, FlatDestNames: true}, ops.ProgressEmitThrottle{}, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	x.WaitApplied()

	for name, body := range map[string]string{
		"harbor.txt": "anchor and rope",
		"meadow.txt": "clover",
		"thistle.md": "bramble patch",
		"pebble.txt": "granite",
		"lantern":    "same name as its directory",
	} {
		if got, ok := recorded(t, x, filepath.Join(root, name)); !ok || got != int64(len(body)) {
			t.Errorf("%s: record = %d, %v; want %d, true", name, got, ok, len(body))
		}
	}
	for _, rel := range []string{"lantern/meadow.txt", "lantern/thistle.md", "lantern/burrow/pebble.txt", "lantern/lantern"} {
		if _, ok := recorded(t, x, filepath.Join(root, rel)); ok {
			t.Errorf("%s keeps its record after the flatten", rel)
		}
	}
	d, err := x.DB()
	if err != nil {
		t.Fatal(err)
	}
	if _, isDir, err := db.DirByPath(d, src); err != nil || isDir {
		t.Errorf("the flattened directory keeps a directory record (err %v)", err)
	}
}
