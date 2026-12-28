package prefetch

import (
	"bytes"
	"encoding/gob"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// fingerprintFileName is in the thumbnail cache directory, so emptying that also forgets the
// fingerprints. Eviction ignores it (cacheFileName).
const fingerprintFileName = "fingerprints.gob"

// savedFingerprint is the fingerprint of a video, valid while its mtime and size still match.
type savedFingerprint struct {
	MTime, Size int64
	Fingerprint fingerprint
}

// fingerprintFile keeps the fingerprints a bulk caller resolves across sessions, by path, so the
// next one reads only new and changed videos.
type fingerprintFile struct {
	path string

	mu    sync.Mutex
	known map[string]savedFingerprint // nil until loaded
	fresh map[string]savedFingerprint // not saved yet
	seen  map[string]struct{}         // paths asked for
}

func newFingerprintFile(dir string) *fingerprintFile {
	return &fingerprintFile{
		path:  filepath.Join(dir, fingerprintFileName),
		fresh: map[string]savedFingerprint{}, seen: map[string]struct{}{},
	}
}

// readFingerprintFile returns the saved fingerprints; none when the file is missing or corrupt.
func readFingerprintFile(path string) map[string]savedFingerprint {
	saved := map[string]savedFingerprint{}
	b, err := os.ReadFile(path)
	if err != nil || gob.NewDecoder(bytes.NewReader(b)).Decode(&saved) != nil {
		return map[string]savedFingerprint{}
	}
	return saved
}

// resolve returns the video's fingerprint, reading the video only when neither this session nor
// the file knows it; false when it cannot be read.
func (f *fingerprintFile) resolve(key fingerprintKey) (fingerprint, bool) {
	f.mu.Lock()
	if f.known == nil {
		f.known = readFingerprintFile(f.path)
	}
	f.seen[key.path] = struct{}{}
	e, ok := f.known[key.path]
	f.mu.Unlock()
	if ok && e.MTime == key.mtime && e.Size == key.size {
		fingerprints.put(key, e.Fingerprint, true)
		return e.Fingerprint, true
	}
	fp, ok := fingerprints.resolve(key, true)
	if !ok {
		return fingerprint{}, false
	}
	e = savedFingerprint{MTime: key.mtime, Size: key.size, Fingerprint: fp}
	f.mu.Lock()
	f.fresh[key.path] = e
	f.mu.Unlock()
	return fp, true
}

// fingerprintSaveMu serializes the read-merge-write of save within this process. Another pc saving
// at the same moment can lose entries, which are then read again.
var fingerprintSaveMu sync.Mutex

// save merges the fingerprints resolved since the last save into the file. Entries at or below
// searched, the roots that were gone through completely, are dropped when their video is gone.
// ponytail: a deleted tree nobody searches again keeps its entries (about 100 bytes each); add an
// age limit if the file ever grows too big.
func (f *fingerprintFile) save(searched []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	fingerprintSaveMu.Lock()
	defer fingerprintSaveMu.Unlock()
	saved := readFingerprintFile(f.path)
	before := len(saved)
	maps.DeleteFunc(saved, func(path string, _ savedFingerprint) bool {
		if _, ok := f.seen[path]; ok || !belowAny(path, searched) {
			return false
		}
		_, err := os.Lstat(path)
		return errors.Is(err, fs.ErrNotExist)
	})
	if len(f.fresh) == 0 && len(saved) == before {
		return nil
	}
	maps.Copy(saved, f.fresh)
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(saved); err != nil {
		return err
	}
	if err := writeCacheFile(f.path, buf.Bytes()); err != nil {
		return err
	}
	clear(f.fresh)
	return nil
}

// release frees the memory of a finished caller; a later resolve loads the file again.
func (f *fingerprintFile) release() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.known = nil
	clear(f.fresh)
	f.seen = map[string]struct{}{}
}

func belowAny(path string, roots []string) bool {
	const sep = string(filepath.Separator)
	for _, root := range roots {
		if path == root || strings.HasPrefix(path, strings.TrimSuffix(root, sep)+sep) {
			return true
		}
	}
	return false
}
