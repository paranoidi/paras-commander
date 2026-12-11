package localfs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestListDirReadsDolphinIcon(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		"harbor": "[Desktop Entry]\nIcon=folder-red\n",
		"meadow": "[Other]\nIcon=folder-blue\n[Desktop Entry]\nIcon=folder-green\n",
		"quartz": "[Other]\nIcon=folder-blue\n",
		"ripple": "",
	} {
		dir := filepath.Join(root, name)
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if body != "" {
			if err := os.WriteFile(filepath.Join(dir, ".directory"), []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := os.WriteFile(filepath.Join(root, "lemon.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"harbor": "folder-red", "meadow": "folder-green"}
	for _, on := range []bool{true, false} {
		listing, err := ListDir(root, ListOptions{DirIcon: on})
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range listing.Entries {
			exp := ""
			if on {
				exp = want[e.Name]
			}
			if e.DirIcon != exp {
				t.Errorf("DirIcon=%v %s: got %q, want %q", on, e.Name, e.DirIcon, exp)
			}
		}
	}
}
