package prefetch

import (
	"container/list"
	"crypto/sha256"
	"encoding/binary"
	"io"
	"os"
	"sync"

	"github.com/paranoidi/paras-commander/internal/config"
)

const (
	fingerprintSamples    = 5
	fingerprintSampleSize = 16 * 1024
)

// fingerprint identifies a video by its content, so its grid is found again after a move or rename.
type fingerprint [sha256.Size]byte

// readFingerprint hashes the file's size and evenly spaced samples of it, the first at its start
// and the last at its end. A file no larger than the samples together is hashed whole.
func readFingerprint(path string) (fingerprint, error) {
	f, err := os.Open(path)
	if err != nil {
		return fingerprint{}, err
	}
	defer func() { _ = f.Close() }()
	fi, err := f.Stat()
	if err != nil {
		return fingerprint{}, err
	}
	size := fi.Size()
	h := sha256.New()
	_ = binary.Write(h, binary.LittleEndian, size) // a hash never fails to write
	if size <= fingerprintSamples*fingerprintSampleSize {
		_, err = io.Copy(h, io.NewSectionReader(f, 0, size))
		return fingerprint(h.Sum(nil)), err
	}
	buf := make([]byte, fingerprintSampleSize)
	step := (size - fingerprintSampleSize) / (fingerprintSamples - 1)
	for i := range int64(fingerprintSamples) {
		off := i * step
		if i == fingerprintSamples-1 {
			off = size - fingerprintSampleSize
		}
		if _, err := io.ReadFull(io.NewSectionReader(f, off, fingerprintSampleSize), buf); err != nil {
			return fingerprint{}, err
		}
		h.Write(buf)
	}
	return fingerprint(h.Sum(nil)), nil
}

// fingerprints is shared by every Cache and VideoStore, so it outlives an Engine restart and what
// the pre-generation scan reads serves the previews too.
var fingerprints = newFingerprintCache(config.DefaultPreviewVideoFingerprintCacheEntries)

type fingerprintKey struct {
	path        string
	mtime, size int64
}

type fingerprintEntry struct {
	key fingerprintKey
	fp  fingerprint
}

// fingerprintCache remembers fingerprints, so a revisited directory needs no reads. The least
// recently used one is evicted first.
type fingerprintCache struct {
	mu    sync.Mutex
	max   int
	order *list.List // front = most recent; Value *fingerprintEntry
	byKey map[fingerprintKey]*list.Element
}

func newFingerprintCache(maxEntries int) *fingerprintCache {
	return &fingerprintCache{max: maxEntries, order: list.New(), byKey: make(map[fingerprintKey]*list.Element)}
}

// peek returns a remembered fingerprint. It does no IO, so the UI goroutine may call it.
func (c *fingerprintCache) peek(key fingerprintKey) (fingerprint, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.byKey[key]
	if !ok {
		return fingerprint{}, false
	}
	c.order.MoveToFront(el)
	return el.Value.(*fingerprintEntry).fp, true
}

// resolve returns the fingerprint, reading the file when it is not remembered; false when it cannot
// be read. A bulk caller, going through a whole tree, evicts nothing: its result is remembered only
// while there is room, so it cannot push out the directories being browsed.
func (c *fingerprintCache) resolve(key fingerprintKey, bulk bool) (fingerprint, bool) {
	if fp, ok := c.peek(key); ok {
		return fp, true
	}
	fp, err := readFingerprint(key.path)
	if err != nil {
		return fingerprint{}, false
	}
	c.put(key, fp, bulk)
	return fp, true
}

func (c *fingerprintCache) put(key fingerprintKey, fp fingerprint, bulk bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.byKey[key]; ok {
		return // another goroutine read it meanwhile
	}
	if c.order.Len() >= c.max {
		if bulk {
			return
		}
		back := c.order.Back()
		c.order.Remove(back)
		delete(c.byKey, back.Value.(*fingerprintEntry).key)
	}
	c.byKey[key] = c.order.PushFront(&fingerprintEntry{key: key, fp: fp})
}
