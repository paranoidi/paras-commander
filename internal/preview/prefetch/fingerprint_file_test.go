package prefetch

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFingerprintFileSkipsKnownVideos(t *testing.T) {
	dir, cache := t.TempDir(), t.TempDir()
	key := writeFile(t, filepath.Join(dir, "lantern.mkv"), []byte("video"))
	gone := writeFile(t, filepath.Join(dir, "harbor.mkv"), []byte("other"))
	elsewhere := writeFile(t, filepath.Join(t.TempDir(), "willow.mkv"), []byte("third"))

	f := newFingerprintFile(cache)
	want, ok := f.resolve(key)
	if !ok {
		t.Fatal("resolve failed")
	}
	f.resolve(gone)
	f.resolve(elsewhere)
	if err := f.save(nil); err != nil {
		t.Fatal(err)
	}

	// A new session: same mtime and size, so the changed content must not be read.
	newSession := func() *fingerprintFile {
		old := fingerprints
		fingerprints = newFingerprintCache(10)
		t.Cleanup(func() { fingerprints = old })
		return newFingerprintFile(cache)
	}
	if err := os.WriteFile(key.path, []byte("VIDEO"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{gone.path, elsewhere.path} {
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
	}
	f = newSession()
	if got, ok := f.resolve(key); !ok || got != want {
		t.Fatal("a known video was read again")
	}
	if err := f.save([]string{dir}); err != nil {
		t.Fatal(err)
	}
	saved := readFingerprintFile(f.path)
	if _, ok := saved[gone.path]; ok {
		t.Fatal("a deleted video below the searched root is still remembered")
	}
	if _, ok := saved[elsewhere.path]; !ok || len(saved) != 2 {
		t.Fatalf("saved = %v, want the known video and the one outside the searched root", saved)
	}

	key.mtime++
	f = newSession()
	if got, ok := f.resolve(key); !ok || got == want {
		t.Fatal("a changed video kept its old fingerprint")
	}

	// A corrupt file counts as empty.
	if err := os.WriteFile(f.path, []byte("not gob"), 0o644); err != nil {
		t.Fatal(err)
	}
	f = newSession()
	if _, ok := f.resolve(key); !ok {
		t.Fatal("resolve failed with a corrupt file")
	}
	if err := f.save(nil); err != nil || len(readFingerprintFile(f.path)) != 1 {
		t.Fatalf("save over a corrupt file: %v", err)
	}
}
