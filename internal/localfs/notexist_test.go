package localfs

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestNotExist(t *testing.T) {
	file := filepath.Join(t.TempDir(), "harbor.txt")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	_, underFile := os.Lstat(filepath.Join(file, "lantern"))
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"missing", fmt.Errorf("stat: %w", fs.ErrNotExist), true},
		{"under a file", underFile, true},
		{"enotdir", syscall.ENOTDIR, true},
		{"permission", fmt.Errorf("stat: %w", fs.ErrPermission), false},
		{"other", errors.New("backend down"), false},
	}
	for _, tc := range cases {
		if got := NotExist(tc.err); got != tc.want {
			t.Errorf("%s: NotExist = %v, want %v", tc.name, got, tc.want)
		}
	}
}
