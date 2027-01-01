package compare

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"hash"
	"io"
	"math"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/fsbackend"
	"github.com/paranoidi/paras-commander/internal/fswalk"
	"github.com/paranoidi/paras-commander/internal/pathloc"
)

// progressInterval rate-limits compare and dedup progress publishes.
// ponytail: fixed 250ms; promote to config if someone wants to tune it.
// A var only so tests can publish every update.
var progressInterval = 250 * time.Millisecond

// DedupPhase is the dedup session lifecycle stage.
type DedupPhase int

const (
	DedupWalking DedupPhase = iota
	DedupAwaitConfirm
	DedupHashing
	DedupDone
	DedupError
	DedupCanceled
	// DedupQuerying is an index-backed session (DedupOptions.Indexed) reading the index; it never
	// walks or hashes.
	DedupQuerying
)

// DedupFile is one member of a duplicate group.
type DedupFile struct {
	Rel string
	Abs pathloc.Path
}

// DedupGroup is a set of files with identical content (same size + SHA-256). A Potential group
// only shares its size and sample (first, middle and last 8 KB) (fast-hashed in the index), so its content may still differ.
type DedupGroup struct {
	Hash      [32]byte
	Size      int64
	Files     []DedupFile
	Potential bool
}

// DedupSnapshot is an immutable dedup result generation.
type DedupSnapshot struct {
	Root           pathloc.Path // scan path (unchanged after trim)
	Scope          []string     // DedupOptions.Walk.Only of the scan; empty = whole Root
	DisplayRoot    pathloc.Path // results view root; zero means same as Root
	Phase          DedupPhase
	Groups         []DedupGroup
	DirGroups      []DedupDirGroup // directories whose whole recursive content duplicates another (Done only)
	Walked         int
	Hashed         int
	HashTotal      int
	HashBytesTotal int64     // total bytes among hash candidates (confirm gate + progress context)
	HashStarted    time.Time // wall time hashing began, after the confirm gate; basis for the progress ETA
	HashedBytes    int64     // bytes hashed so far: completed candidates + in-progress partial reads
	Current        string    // rel directory of the tracked in-progress file (progress label)
	// CurrentFile is the filename (no path) of the tracked in-progress file,
	// set only when its size is at least DedupOptions.FileProgressBytes.
	CurrentFile     string
	CurrentFileSize int64
	CurrentFileDone int64
	// Workers is the adaptive read limit while hashing (DedupHashing only).
	Workers int
	// Checked of CheckTotal files are checked on disk by the Indexed source (DedupQuerying only;
	// CheckTotal 0: not started). LeftOut is how many it kept out of the results (DedupDone only).
	Checked, CheckTotal, LeftOut int
	Err                          string
}

// WithoutPaths returns a copy of the snapshot with the given absolute paths removed;
// groups that fall below two members are dropped entirely. Directory groups lose
// members whose subtree held a removed path.
func (s DedupSnapshot) WithoutPaths(removed map[string]bool) DedupSnapshot {
	out := s
	out.Groups = nil
	out.DirGroups = s.withoutDirPaths(removed)
	for _, g := range s.Groups {
		var kept []DedupFile
		for _, f := range g.Files {
			if !removed[f.Abs.String()] {
				kept = append(kept, f)
			}
		}
		if len(kept) >= 2 {
			ng := g
			ng.Files = kept
			out.Groups = append(out.Groups, ng)
		}
	}
	return out
}

// withoutDirPaths drops dir-group members containing a removed path and groups left with <2 members.
// ponytail: no re-run of maximality or of the tiers after removal; a rescan recomputes them.
func (s DedupSnapshot) withoutDirPaths(removed map[string]bool) []DedupDirGroup {
	prefix := strings.TrimSuffix(s.EffectiveDisplayRoot().String(), "/") + "/"
	touched := map[string]bool{}
	for p := range removed {
		if rel, ok := strings.CutPrefix(p, prefix); ok {
			for d := RelDir(rel); d != ""; d = RelDir(d) {
				touched[d] = true
			}
		}
	}
	var out []DedupDirGroup
	for _, g := range s.DirGroups {
		ng := g
		ng.Rels, ng.Hidden = nil, nil
		for i, r := range g.Rels {
			if !touched[r] {
				ng.Rels = append(ng.Rels, r)
				ng.Hidden = append(ng.Hidden, g.Hidden[i])
			}
		}
		if len(ng.Rels) >= 2 {
			out = append(out, ng)
		}
	}
	return out
}

func (s *DedupSession) walkRoot(ctx context.Context) ([]FileRecord, error) {
	walkOpts := s.opts.Walk
	walkOpts.SkipSymlinks = true
	s.skipped, s.dirs = map[string]bool{}, map[string]bool{}
	walkOpts.OnSkip = func(relDir string) { s.skipped[relDir] = true }
	walkOpts.OnDir = func(rel string) { s.dirs[rel] = true }
	var pubMu sync.Mutex
	var lastPub time.Time
	walkOpts.OnFile = func(walked int) {
		pubMu.Lock()
		if !lastPub.IsZero() && time.Since(lastPub) < progressInterval {
			pubMu.Unlock()
			return
		}
		lastPub = time.Now()
		pubMu.Unlock()
		s.publish(DedupSnapshot{
			Root:   s.root,
			Phase:  DedupWalking,
			Walked: walked,
		})
	}
	return WalkRoot(ctx, s.root, walkOpts)
}

// DedupOptions configures a dedup session.
type DedupOptions struct {
	Walk WalkOptions
	// ReadWorkers bounds concurrent chunk reads; the limit hill-climbs from
	// InitialWorkers toward MaxWorkers while byte throughput keeps improving.
	ReadWorkers fswalk.Params
	// ReadBufferBytes sizes each pooled read buffer; zero uses the built-in default.
	ReadBufferBytes int
	// ChunkBytes caps how many bytes of each same-size file one round reads, so
	// a file can be dropped as soon as its prefix diverges from every other file
	// in its partition. Zero or negative disables chunking (whole file in one round).
	ChunkBytes int64
	// MaxOpenFiles caps candidates kept open between rounds (the rest reopen
	// and seek each round). Zero uses config.DedupMaxOpenFiles.
	MaxOpenFiles int
	// FirstChunkBytes is the first round's read; each later round doubles it up
	// to ChunkBytes, so files differing near the start bail after a small read.
	// Zero or negative (or above ChunkBytes) starts at ChunkBytes; ignored when
	// ChunkBytes disables chunking.
	FirstChunkBytes int64
	// ConfirmHashBytes, when >0, pauses before hashing (phase DedupAwaitConfirm)
	// once the total byte size of hash candidates exceeds it, until Confirm() is called.
	ConfirmHashBytes int64
	// FileProgressBytes, when >0, exposes per-file hashing progress
	// (CurrentFile/CurrentFileSize/CurrentFileDone) for tracked files at or
	// above this size. Zero disables per-file progress.
	FileProgressBytes int64
	// CacheFile, when non-empty, persists full-file hashes keyed by path, size
	// and mtime so later scans skip unchanged files. Empty disables the cache.
	CacheFile string
	// Indexed, when set, supplies every file under the root (within Walk.Only) with its
	// content hash (keyed by Rel) from an index. A file without a hash matches nothing, and
	// no directory holding it is called a duplicate. The session then neither walks nor
	// hashes. progress takes how many files the source has checked on disk; leftOut is how
	// many of them it kept out of the results.
	Indexed func(ctx context.Context, progress func(done, total int)) (files []FileRecord, hashes map[string][32]byte, leftOut int, err error)
	// IndexedPartial: Indexed lists only some files, so no folder can be called a duplicate
	// and DirGroups stays empty.
	IndexedPartial bool
	OnUpdate       func(DedupSnapshot)
}

// DedupSession walks one root, size-prefilters, hashes candidates, and groups duplicates.
type DedupSession struct {
	root pathloc.Path
	opts DedupOptions

	cancel context.CancelFunc
	wg     sync.WaitGroup

	confirm     chan struct{}
	confirmOnce sync.Once

	// skipped/dirs are filled by the (sequential) walk: rel dirs that lost
	// walk-dropped entries, and every directory entered.
	skipped, dirs map[string]bool

	snap atomic.Pointer[DedupSnapshot]
}

// StartDedup begins scanning root for duplicate files in the background.
func StartDedup(ctx context.Context, root pathloc.Path, opts DedupOptions) *DedupSession {
	ctx, cancel := context.WithCancel(ctx)
	s := &DedupSession{
		root:    root,
		opts:    opts,
		cancel:  cancel,
		confirm: make(chan struct{}),
	}
	phase := DedupWalking
	if opts.Indexed != nil {
		phase = DedupQuerying
	}
	s.snap.Store(&DedupSnapshot{Root: root, Scope: opts.Walk.Only, Phase: phase})
	s.wg.Add(1)
	go s.run(ctx)
	return s
}

// Snapshot returns the latest dedup state.
func (s *DedupSession) Snapshot() DedupSnapshot {
	if p := s.snap.Load(); p != nil {
		return *p
	}
	return DedupSnapshot{}
}

// Close cancels and waits for the worker.
func (s *DedupSession) Close() {
	s.cancel()
	s.wg.Wait()
}

// Confirm resumes hashing after a DedupAwaitConfirm pause. Extra calls are no-ops.
func (s *DedupSession) Confirm() {
	s.confirmOnce.Do(func() { close(s.confirm) })
}

func (s *DedupSession) publish(snap DedupSnapshot) {
	cp := snap
	cp.Scope = s.opts.Walk.Only
	s.snap.Store(&cp)
	if s.opts.OnUpdate != nil {
		s.opts.OnUpdate(cp)
	}
}

func (s *DedupSession) run(ctx context.Context) {
	defer s.wg.Done()

	if s.opts.Indexed != nil {
		s.runIndexed(ctx)
		return
	}
	if !s.root.IsLocal() {
		s.publish(DedupSnapshot{Root: s.root, Phase: DedupError, Err: pathloc.Unavailable("Find duplicates", s.root)})
		return
	}

	files, err := s.walkRoot(ctx)
	if err != nil {
		if ctx.Err() != nil {
			s.publish(DedupSnapshot{Root: s.root, Phase: DedupCanceled})
			return
		}
		s.publish(DedupSnapshot{Root: s.root, Phase: DedupError, Err: err.Error()})
		return
	}

	// Size prefilter: a file whose byte size is unique in the tree provably has no
	// duplicate, so it is never opened. Only files sharing a size are hash candidates.
	// All zero-byte files collide on size 0 and group together; the dedup view
	// hides them by default via its ignore-empty toggle (DedupEntriesFromSnapshot).
	bySize := map[int64][]FileRecord{}
	for _, f := range files {
		bySize[f.Size] = append(bySize[f.Size], f)
	}
	var candidates []FileRecord
	var sizeGroups [][]int // candidate indices per size class; each hashes as one unit
	for _, group := range bySize {
		if len(group) < 2 {
			continue
		}
		idxs := make([]int, 0, len(group))
		for _, f := range group {
			idxs = append(idxs, len(candidates))
			candidates = append(candidates, f)
		}
		sizeGroups = append(sizeGroups, idxs)
	}

	if len(candidates) == 0 {
		s.publish(DedupSnapshot{Root: s.root, Phase: DedupDone, Walked: len(files)})
		return
	}

	// Each size group is resolved by exactly one worker and groups have disjoint
	// candidate indices, so these slices need no mutex. hashOK is set only for
	// files read to EOF: partial prefix digests of early-bailed files must never
	// reach groupByHash (files from different size groups can share a prefix).
	hashes := make([][32]byte, len(candidates))
	hashOK := make([]bool, len(candidates))
	hashers := make([]hash.Hash, len(candidates))

	// Cache hits (same path, size, mtime) are prefilled and never read; only
	// misses count toward the bytes to hash.
	var cache map[string]hashCacheEntry
	var walked map[string]FileRecord
	hit := make([]bool, len(candidates))
	hits := 0
	if s.opts.CacheFile != "" {
		cache = loadHashCache(s.opts.CacheFile)
		walked = make(map[string]FileRecord, len(files))
		for _, f := range files {
			walked[f.Abs.String()] = f
		}
		for idx, f := range candidates {
			if e, ok := cache[f.Abs.String()]; ok && e.Size == f.Size && e.ModTime == f.ModTime {
				hit[idx], hashOK[idx], hashes[idx] = true, true, e.Hash
				hits++
			}
		}
	}
	var candidateBytes int64
	for idx, f := range candidates {
		if !hit[idx] {
			candidateBytes += f.Size
		}
	}
	saveCache := func() {
		if s.opts.CacheFile == "" {
			return
		}
		fresh := map[string]hashCacheEntry{}
		for idx, f := range candidates {
			if hashOK[idx] {
				fresh[f.Abs.String()] = hashCacheEntry{Size: f.Size, ModTime: f.ModTime, Hash: hashes[idx]}
			}
		}
		saveHashCache(s.opts.CacheFile, mergeHashCache(cache, s.root.String(), walked, fresh))
	}

	// Gate the expensive hashing phase behind confirmation for large candidate sets.
	if s.opts.ConfirmHashBytes > 0 && candidateBytes > s.opts.ConfirmHashBytes {
		s.publish(DedupSnapshot{
			Root:           s.root,
			Phase:          DedupAwaitConfirm,
			Walked:         len(files),
			HashTotal:      len(candidates),
			HashBytesTotal: candidateBytes,
		})
		select {
		case <-ctx.Done():
			s.publish(DedupSnapshot{Root: s.root, Phase: DedupCanceled})
			return
		case <-s.confirm:
		}
	}

	// Reads run under one adaptive limit shared by every size group (bytes read feed it).
	pool := newReadPool(ctx, s.opts.ReadWorkers, s.opts.ReadBufferBytes)
	defer pool.Stop()

	hashStarted := time.Now()
	s.publish(DedupSnapshot{
		Root:           s.root,
		Phase:          DedupHashing,
		Walked:         len(files),
		Hashed:         hits,
		HashTotal:      len(candidates),
		HashBytesTotal: candidateBytes,
		HashStarted:    hashStarted,
		Workers:        pool.Workers(),
	})

	maxChunk := s.opts.ChunkBytes
	if maxChunk <= 0 {
		maxChunk = math.MaxInt64
	}
	firstChunk := s.opts.FirstChunkBytes
	if s.opts.ChunkBytes <= 0 || firstChunk <= 0 || firstChunk > maxChunk {
		firstChunk = maxChunk
	}

	// Progress is byte-based so large files advance the bar smoothly instead of
	// jumping one file at a time. One mutex guards the tracker; contention is one
	// lock per read-buffer chunk per worker, which is negligible.
	var pubMu sync.Mutex
	var lastPub time.Time
	doneFiles := hits
	var doneBytes int64
	inProgress := map[int]int64{} // candidate idx -> bytes hashed so far
	publishProgress := func() {
		pubMu.Lock()
		if !lastPub.IsZero() && time.Since(lastPub) < progressInterval {
			pubMu.Unlock()
			return
		}
		lastPub = time.Now()
		// Track the largest in-progress candidate (lowest index tiebreak): it is
		// stable for as long as it hashes, so the label does not jitter between
		// whichever worker last reported.
		tracked := -1
		hashedBytes := doneBytes
		for idx, read := range inProgress {
			hashedBytes += read
			if tracked < 0 || candidates[idx].Size > candidates[tracked].Size ||
				(candidates[idx].Size == candidates[tracked].Size && idx < tracked) {
				tracked = idx
			}
		}
		snap := DedupSnapshot{
			Root:           s.root,
			Phase:          DedupHashing,
			Walked:         len(files),
			Hashed:         doneFiles,
			HashTotal:      len(candidates),
			HashBytesTotal: candidateBytes,
			HashedBytes:    hashedBytes,
			HashStarted:    hashStarted,
			Workers:        pool.Workers(),
		}
		if tracked >= 0 {
			snap.Current = RelDir(candidates[tracked].Rel)
			if s.opts.FileProgressBytes > 0 && candidates[tracked].Size >= s.opts.FileProgressBytes {
				snap.CurrentFile = RelBase(candidates[tracked].Rel)
				snap.CurrentFileSize = candidates[tracked].Size
				snap.CurrentFileDone = inProgress[tracked]
			}
		}
		// Publish while still holding the lock so snapshots cannot be stored out
		// of order (HashedBytes must never regress); publish is an atomic store
		// plus a coalesced wake, so this is cheap.
		s.publish(snap)
		pubMu.Unlock()
	}

	readers := newCandidateReaders(len(candidates), s.opts.MaxOpenFiles)

	// resolve retires a candidate (EOF, early bail, or read error). Charging the
	// full size even for bailed/errored files keeps HashedBytes monotonic and
	// reaching HashBytesTotal; skipped bytes just jump the bar forward.
	resolve := func(idx int) {
		readers.close(idx)
		pubMu.Lock()
		delete(inProgress, idx)
		doneFiles++
		doneBytes += candidates[idx].Size
		pubMu.Unlock()
		publishProgress()
	}

	// processGroup compares one size class chunk by chunk: each round hashes the
	// next chunk of every member, then splits the partition by prefix digest.
	// Rounds start at firstChunk and double up to maxChunk, so files that differ
	// near the start bail after a small read while long survivors still read in
	// big chunks. Singleton partitions are provably unique and stop reading
	// immediately; partitions that reach EOF are duplicate sets and their hashers
	// now hold the true full-file SHA-256. Members of a round read in parallel,
	// bounded by the adaptive semaphore shared by every group.
	type partition struct {
		idxs   []int
		offset int64
		chunk  int64
	}
	// full forces whole-file digests (chunk = MaxInt64, singletons included) so
	// uncached members of a partly cached group compare against cached digests.
	processGroup := func(group []int, full bool) {
		first := firstChunk
		if full {
			first = math.MaxInt64
		}
		size := candidates[group[0]].Size
		pubMu.Lock()
		for _, idx := range group {
			hashers[idx] = sha256.New()
			inProgress[idx] = 0
		}
		pubMu.Unlock()
		defer func() { // canceled mid-group: release kept readers
			for _, idx := range group {
				readers.close(idx)
			}
		}()
		stack := []partition{{idxs: group, chunk: first}}
		for len(stack) > 0 {
			if ctx.Err() != nil {
				return
			}
			p := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if p.offset >= size {
				for _, idx := range p.idxs {
					copy(hashes[idx][:], hashers[idx].Sum(nil))
					hashOK[idx] = true
					resolve(idx)
				}
				continue
			}
			end := p.offset + p.chunk
			if end > size || end < 0 { // end < 0: offset+MaxInt64 overflow
				end = size
			}
			var keyMu sync.Mutex
			var reads sync.WaitGroup
			byKey := map[string][]int{}
			for _, idx := range p.idxs {
				if !pool.goRead(ctx, &reads, func(buf []byte) {
					rc, done, err := readers.get(ctx, idx, candidates[idx].Abs, p.offset)
					if err != nil {
						resolve(idx) // unreadable: drop it, keep comparing the rest
						return
					}
					defer done()
					var reported int64
					err = hashChunk(ctx, rc, hashers[idx], buf, end-p.offset, func(read int64) {
						pool.Add(read - reported)
						reported = read
						pubMu.Lock()
						inProgress[idx] = p.offset + read
						pubMu.Unlock()
						publishProgress()
					})
					if err != nil {
						resolve(idx) // unreadable: drop it, keep comparing the rest
						return
					}
					key := string(hashers[idx].Sum(nil))
					keyMu.Lock()
					byKey[key] = append(byKey[key], idx)
					keyMu.Unlock()
				}) {
					break
				}
			}
			reads.Wait()
			next := maxChunk
			if p.chunk <= maxChunk/2 { // doubling, capped without overflow
				next = p.chunk * 2
			}
			for _, sub := range byKey {
				if len(sub) == 1 && !full {
					resolve(sub[0]) // unique prefix: no duplicate possible, skip the rest
					continue
				}
				// Read order varies with parallel reads; sorting keeps the
				// partition (and the cache-write order) deterministic.
				slices.Sort(sub)
				stack = append(stack, partition{idxs: sub, offset: end, chunk: next})
			}
		}
	}

	// Dispatchers only hand out reads: each one acquires the read semaphore per
	// member, so MaxWorkers dispatchers keep it saturated even when every group
	// has only two members.
	jobCh := make(chan []int)
	var wg sync.WaitGroup
	for range pool.MaxWorkers() {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for group := range jobCh {
				if ctx.Err() != nil {
					return
				}
				var misses []int
				for _, idx := range group {
					if !hit[idx] {
						misses = append(misses, idx)
					}
				}
				switch {
				case len(misses) == len(group):
					processGroup(group, false)
				case len(misses) > 0:
					// ponytail: mixed groups lose early-bail for uncached members; cache prefix digests if that bites.
					processGroup(misses, true)
				}
			}
		}()
	}
	for _, group := range sizeGroups {
		if ctx.Err() != nil {
			break
		}
		jobCh <- group
	}
	close(jobCh)
	wg.Wait()

	// ponytail: last-writer-wins across concurrent pc processes; entries only for files hashed to EOF (duplicates), so the file stays small.
	saveCache()
	if ctx.Err() != nil {
		s.publish(DedupSnapshot{Root: s.root, Phase: DedupCanceled})
		return
	}

	hashOf := make(map[string][32]byte, len(candidates))
	for idx, f := range candidates {
		if hashOK[idx] {
			hashOf[f.Rel] = hashes[idx]
		}
	}
	s.publish(DedupSnapshot{
		Root:           s.root,
		Phase:          DedupDone,
		Groups:         groupByHash(candidates, hashes, hashOK),
		DirGroups:      groupDirsByDigest(files, hashOf, s.skipped, s.dirs, s.opts.Walk.Only),
		Walked:         len(files),
		Hashed:         len(candidates),
		HashTotal:      len(candidates),
		HashBytesTotal: candidateBytes,
		HashedBytes:    candidateBytes,
	})
}

// runIndexed publishes duplicates from the Indexed source.
// ponytail: empty directories are not in index results, so they never affect dir digests.
func (s *DedupSession) runIndexed(ctx context.Context) {
	lastPercent := -1
	all, hashOf, leftOut, err := s.opts.Indexed(ctx, func(done, total int) {
		if percent := done * 100 / total; percent != lastPercent {
			lastPercent = percent
			s.publish(DedupSnapshot{Root: s.root, Phase: DedupQuerying, Checked: done, CheckTotal: total})
		}
	})
	if err != nil {
		if ctx.Err() != nil {
			s.publish(DedupSnapshot{Root: s.root, Phase: DedupCanceled})
			return
		}
		s.publish(DedupSnapshot{Root: s.root, Phase: DedupError, Err: err.Error()})
		return
	}
	var files []FileRecord // the ones to group
	var hashes [][32]byte
	potential := map[[32]byte]bool{}
	var total int64
	for _, f := range all {
		h, ok := hashOf[f.Rel]
		if !ok && f.Potential == ([32]byte{}) {
			continue
		}
		if f.Potential != ([32]byte{}) {
			h = f.Potential
			potential[h] = true
		}
		files = append(files, f)
		hashes = append(hashes, h)
		total += f.Size
	}
	hashOK := make([]bool, len(files))
	for i := range hashOK {
		hashOK[i] = true
	}
	groups := groupByHash(files, hashes, hashOK)
	for i := range groups {
		groups[i].Potential = potential[groups[i].Hash]
	}
	var dirGroups []DedupDirGroup
	if !s.opts.IndexedPartial {
		// Every file counts, by its real hash only: one without (a potential match says nothing
		// about content) rules its directory out.
		dirGroups = groupDirsByDigest(all, hashOf, nil, nil, s.opts.Walk.Only)
	}
	s.publish(DedupSnapshot{
		Root:           s.root,
		Phase:          DedupDone,
		Groups:         groups,
		DirGroups:      dirGroups,
		Walked:         len(files),
		Hashed:         len(files),
		HashTotal:      len(files),
		HashBytesTotal: total,
		HashedBytes:    total,
		LeftOut:        leftOut,
	})
}

// dedupOpen opens a hash candidate for a round; tests swap it to count opens.
var dedupOpen = openAt

// candidateReaders keeps a candidate's reader open between hashing rounds, so a
// round continues where the last one stopped instead of reopening (an SFTP open
// is several round trips). At most max stay open; others reopen and seek each
// round. Slot idx is only touched by the goroutine owning idx's size group.
type candidateReaders struct {
	open []io.ReadSeekCloser
	kept atomic.Int64
	max  int64
}

func newCandidateReaders(n, maxOpen int) *candidateReaders {
	if maxOpen <= 0 {
		maxOpen = config.DedupMaxOpenFiles
	}
	return &candidateReaders{open: make([]io.ReadSeekCloser, n), max: int64(maxOpen)}
}

// get returns idx's reader positioned at offset, opening it if it is not kept.
// done closes a reader that could not be kept; call it after the round's read.
func (r *candidateReaders) get(ctx context.Context, idx int, loc pathloc.Path, offset int64) (io.ReadSeekCloser, func(), error) {
	if rc := r.open[idx]; rc != nil {
		return rc, func() {}, nil
	}
	rc, err := dedupOpen(ctx, loc, offset)
	if err != nil {
		return nil, nil, err
	}
	if r.kept.Add(1) <= r.max {
		r.open[idx] = rc
		return rc, func() {}, nil
	}
	r.kept.Add(-1)
	return rc, func() { _ = rc.Close() }, nil
}

// close releases idx's kept reader, if any.
func (r *candidateReaders) close(idx int) {
	if rc := r.open[idx]; rc != nil {
		_ = rc.Close()
		r.open[idx] = nil
		r.kept.Add(-1)
	}
}

// openAt opens loc positioned at offset.
func openAt(ctx context.Context, loc pathloc.Path, offset int64) (io.ReadSeekCloser, error) {
	be, err := fsbackend.Default().Backend(loc)
	if err != nil {
		return nil, err
	}
	rc, err := be.OpenRead(ctx, loc)
	if err != nil {
		return nil, err
	}
	if offset > 0 {
		if _, err := rc.Seek(offset, io.SeekStart); err != nil {
			_ = rc.Close()
			return nil, err
		}
	}
	return rc, nil
}

// hashChunk feeds the next n bytes of rc into h, reporting cumulative bytes
// read within the chunk via onRead after every buffer read.
func hashChunk(ctx context.Context, rc io.Reader, h hash.Hash, buf []byte, n int64, onRead func(read int64)) error {
	var read int64
	for read < n {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		want := min(n-read, int64(len(buf)))
		nr, readErr := rc.Read(buf[:want])
		if nr > 0 {
			if _, werr := h.Write(buf[:nr]); werr != nil {
				return werr
			}
			read += int64(nr)
			onRead(read)
		}
		if readErr == io.EOF {
			if read < n {
				return io.ErrUnexpectedEOF // file shrank since the walk
			}
			break
		}
		if readErr != nil {
			return readErr
		}
	}
	return nil
}

func groupByHash(candidates []FileRecord, hashes [][32]byte, hashOK []bool) []DedupGroup {
	byHash := map[[32]byte][]int{}
	for idx := range candidates {
		if !hashOK[idx] {
			continue
		}
		byHash[hashes[idx]] = append(byHash[hashes[idx]], idx)
	}
	var groups []DedupGroup
	for h, idxs := range byHash {
		if len(idxs) < 2 {
			continue
		}
		files := make([]DedupFile, 0, len(idxs))
		for _, idx := range idxs {
			files = append(files, DedupFile{Rel: candidates[idx].Rel, Abs: candidates[idx].Abs})
		}
		slices.SortFunc(files, func(a, b DedupFile) int { return cmp.Compare(a.Rel, b.Rel) })
		groups = append(groups, DedupGroup{Hash: h, Size: candidates[idxs[0]].Size, Files: files})
	}
	slices.SortFunc(groups, DedupGroupBySize)
	return groups
}

// DedupGroupBySize orders duplicate groups "most space wasted" first: largest
// file size first, hash as a stable tiebreak. Shared by the backend group build
// and the view's sort toggle so ordering has one definition.
func DedupGroupBySize(a, b DedupGroup) int {
	if a.Size != b.Size {
		return cmp.Compare(b.Size, a.Size) // largest first
	}
	return bytes.Compare(a.Hash[:], b.Hash[:])
}
