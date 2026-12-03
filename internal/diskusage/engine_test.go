package diskusage

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/fswalk"
)

func TestPathIsOrUnder(t *testing.T) {
	t.Parallel()
	if !pathIsOrUnder("/a/b", "/a") {
		t.Fatal("descendant")
	}
	if pathIsOrUnder("/ab", "/a") {
		t.Fatal("must not match sibling path prefix")
	}
	if !pathIsOrUnder("/a", "/a") {
		t.Fatal("same path")
	}
}

func TestPendingCoversQueuedSiblingsDescendantsAndLaterJobs(t *testing.T) {
	t.Parallel()

	unblock := make(chan struct{})
	e := New()
	e.runPlannerHook = func(_ uint64, _ []string, _ ShouldIgnoreFolder, _ int) {
		<-unblock
	}

	e.StartScanFromListing([]string{"/w/a", "/w/b"}, nil, 0, ListingVolumeGate{})

	waitUntil(t, func() bool { return e.PendingForPanel("/w/a", 0) }, 2*time.Second, "first root should schedule")

	if !e.PendingForPanel("/w/b", 0) {
		t.Fatal("sibling not yet walked should still tint")
	}
	if !e.PendingForPanel("/w/a/nested", 0) {
		t.Fatal("descendant of active root should tint")
	}
	if e.PendingForPanel("/z", 0) {
		t.Fatal("unrelated path should not tint")
	}

	e.StartScanFromListing([]string{"/queued"}, nil, 0, ListingVolumeGate{})
	if !e.PendingForPanel("/queued", 0) {
		t.Fatal("queued job roots should tint")
	}
	if !e.PendingForPanel("/queued/sub", 0) {
		t.Fatal("descendant of queued root should tint")
	}

	close(unblock)
}

func TestStartScanFromListingDoesNotBlockWhenScanInProgress(t *testing.T) {
	t.Parallel()

	unblock := make(chan struct{})
	started := make(chan struct{}, 1)

	e := New()
	e.runPlannerHook = func(_ uint64, _ []string, _ ShouldIgnoreFolder, _ int) {
		started <- struct{}{}
		<-unblock
	}

	e.StartScanFromListing([]string{"/first"}, nil, 0, ListingVolumeGate{})

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not start first scan")
	}

	secondReturned := make(chan struct{})
	go func() {
		e.StartScanFromListing([]string{"/second"}, nil, 0, ListingVolumeGate{})
		close(secondReturned)
	}()

	select {
	case <-secondReturned:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("second StartScanFromListing blocked the caller")
	}

	close(unblock)
}

func TestDiskScanBusyReflectsWorkerAndQueue(t *testing.T) {
	t.Parallel()

	e := New()
	if e.DiskScanBusy() {
		t.Fatal("new engine should be idle")
	}
	unblock := make(chan struct{})
	e.runPlannerHook = func(_ uint64, _ []string, _ ShouldIgnoreFolder, _ int) {
		<-unblock
	}
	e.StartScanFromListing([]string{"/a"}, nil, 0, ListingVolumeGate{})
	waitUntil(t, func() bool { return e.DiskScanBusy() }, time.Second, "want busy while worker runs")
	close(unblock)
	waitUntil(t, func() bool { return !e.DiskScanBusy() }, time.Second, "want idle after job completes")
}

func TestScanQueuePrependsNewJobs(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	var runs [][]string

	unblockFirst := make(chan struct{})

	e := New()
	e.runPlannerHook = func(_ uint64, childAbs []string, _ ShouldIgnoreFolder, _ int) {
		mu.Lock()
		runs = append(runs, append([]string(nil), childAbs...))
		first := len(runs) == 1 && len(childAbs) > 0 && childAbs[0] == "/a"
		mu.Unlock()

		if first {
			<-unblockFirst
		}
	}

	e.StartScanFromListing([]string{"/a"}, nil, 0, ListingVolumeGate{})

	waitUntil(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(runs) >= 1
	}, 2*time.Second, "first scan did not start")

	e.StartScanFromListing([]string{"/b"}, nil, 0, ListingVolumeGate{})
	e.StartScanFromListing([]string{"/c"}, nil, 0, ListingVolumeGate{})

	close(unblockFirst)

	waitUntil(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(runs) >= 3
	}, 2*time.Second, "expected 3 dequeue runs")

	mu.Lock()
	defer mu.Unlock()

	if len(runs) != 3 {
		t.Fatalf("runs = %d, want 3", len(runs))
	}
	if runs[0][0] != "/a" || runs[1][0] != "/c" || runs[2][0] != "/b" {
		t.Fatalf("run order = %v, want [/a /c /b] (newer requests before older queued)", runs)
	}
}

func TestAbortClearsQueuedJobs(t *testing.T) {
	t.Parallel()

	unblock := make(chan struct{})
	var mu sync.Mutex
	var runs [][]string

	e := New()
	e.runPlannerHook = func(_ uint64, childAbs []string, _ ShouldIgnoreFolder, _ int) {
		mu.Lock()
		runs = append(runs, append([]string(nil), childAbs...))
		mu.Unlock()
		<-unblock
	}

	e.StartScanFromListing([]string{"/a"}, nil, 0, ListingVolumeGate{})
	waitUntil(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(runs) >= 1
	}, 2*time.Second, "first scan did not start")

	e.StartScanFromListing([]string{"/queued"}, nil, 0, ListingVolumeGate{})
	e.Abort()
	close(unblock)

	waitUntil(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(runs) >= 1
	}, 2*time.Second, "first scan should complete")

	mu.Lock()
	defer mu.Unlock()
	if len(runs) != 1 {
		t.Fatalf("after abort, runs = %d (%v), want only the in-flight /a", len(runs), runs)
	}
	if runs[0][0] != "/a" {
		t.Fatalf("got %v, want [/a]", runs[0])
	}
}

func TestApplyRemovedDropsScannedRootAndDescendants(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	nested := filepath.Join(sub, "nested")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{
		filepath.Join(sub, "a.dat"),
		filepath.Join(nested, "b.dat"),
	} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	other := filepath.Join(root, "other.dat")
	if err := os.WriteFile(other, []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}

	e := New()
	e.StartScanFromListing([]string{sub, other}, nil, 0, ListingVolumeGate{})
	waitUntil(t, func() bool {
		_, okSub := e.Size(sub)
		_, okOther := e.Size(other)
		return okSub && okOther
	}, 5*time.Second, "sizes not cached")

	applyWait(t, e, removed(sub, true))
	if _, ok := e.Size(sub); ok {
		t.Fatal("sub size should be gone after removal")
	}
	if _, ok := e.Size(nested); ok {
		t.Fatal("nested size should be gone after removal")
	}
	if _, ok := e.Size(other); !ok {
		t.Fatal("unrelated path should remain cached")
	}
}

func TestClearCacheRemovesSizes(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	f := filepath.Join(root, "file.dat")
	if err := os.WriteFile(f, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	e := New()
	e.StartScanFromListing([]string{f}, nil, 0, ListingVolumeGate{})
	waitUntil(t, func() bool {
		_, ok := e.Size(f)
		return ok
	}, 5*time.Second, "file size not cached")

	e.ClearCache()
	if _, ok := e.Size(f); ok {
		t.Fatal("size should be gone after ClearCache")
	}
	if e.DiskScanBusy() {
		t.Fatal("ClearCache should abort busy scans")
	}
}

func TestCacheVersionIncrementsOnMutationOnly(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	f := filepath.Join(root, "file.dat")
	if err := os.WriteFile(f, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	e := New()
	v0 := e.CacheVersion()

	e.StartScanFromListing([]string{f}, nil, 0, ListingVolumeGate{})
	waitUntil(t, func() bool {
		_, ok := e.Size(f)
		return ok
	}, 5*time.Second, "file size not cached")

	v1 := e.CacheVersion()
	if v1 == v0 {
		t.Fatal("CacheVersion should increment after a cache mutation")
	}
	if got := e.CacheVersion(); got != v1 {
		t.Fatalf("CacheVersion changed without a mutation: got %d, want %d", got, v1)
	}

	e.ClearCache()
	if v2 := e.CacheVersion(); v2 == v1 {
		t.Fatal("CacheVersion should increment after ClearCache")
	}
}

func TestPendingForPanelOtherPanelNotTinted(t *testing.T) {
	t.Parallel()

	unblock := make(chan struct{})
	e := New()
	e.runPlannerHook = func(_ uint64, _ []string, _ ShouldIgnoreFolder, _ int) {
		<-unblock
	}

	e.StartScanFromListing([]string{"/w/a"}, nil, 0, ListingVolumeGate{})

	waitUntil(t, func() bool { return e.PendingForPanel("/w/a", 0) }, 2*time.Second, "source panel should tint")
	if e.PendingForPanel("/w/a", 1) {
		t.Fatal("other panel should not show disk-scan tint for sibling panel's scan job")
	}
	close(unblock)
}

func TestScanEmitsSubtreeIndexedPerRootAndJobFinished(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	d1 := filepath.Join(root, "d1")
	d2 := filepath.Join(root, "d2")
	if err := os.Mkdir(d1, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(d2, 0o755); err != nil {
		t.Fatal(err)
	}

	e := New()
	e.StartScanFromListing([]string{d1, d2}, nil, 0, ListingVolumeGate{})

	subtrees := 0
	finished := false
	timeout := time.After(15 * time.Second)
	for !finished || subtrees != 2 {
		select {
		case ev := <-e.Events():
			switch ev.Kind {
			case EventSubtreeIndexed:
				subtrees++
			case EventJobFinished:
				finished = true
			}
		case <-timeout:
			t.Fatalf("timeout subtrees=%d finished=%v busy=%v", subtrees, finished, e.DiskScanBusy())
		}
	}
}

func TestFileScanRootEmitsSubtreeIndexedAndCachesSize(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	f := filepath.Join(root, "x.dat")
	if err := os.WriteFile(f, []byte("abcd"), 0o644); err != nil {
		t.Fatal(err)
	}

	e := New()
	e.StartScanFromListing([]string{f}, nil, 0, ListingVolumeGate{})

	subtrees := 0
	finished := false
	timeout := time.After(15 * time.Second)
	for !finished || subtrees < 1 {
		select {
		case ev := <-e.Events():
			switch ev.Kind {
			case EventSubtreeIndexed:
				subtrees++
			case EventJobFinished:
				finished = true
			}
		case <-timeout:
			t.Fatalf("timeout subtrees=%d finished=%v", subtrees, finished)
		}
	}

	sz, ok := e.Size(f)
	if !ok || sz != 4 {
		t.Fatalf("Size(f) = %d ok=%v want 4 true", sz, ok)
	}
}

func waitUntil(t *testing.T, cond func() bool, d time.Duration, msg string) {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	if !cond() {
		t.Fatal(msg)
	}
}

type fakeDirInfo struct {
	name  string
	isDir bool
	size  int64
}

func (f fakeDirInfo) Name() string { return f.name }
func (f fakeDirInfo) Size() int64  { return f.size }
func (f fakeDirInfo) Mode() fs.FileMode {
	if f.isDir {
		return fs.ModeDir | 0o755
	}
	return 0o644
}
func (f fakeDirInfo) ModTime() time.Time { return time.Time{} }
func (f fakeDirInfo) IsDir() bool        { return f.isDir }
func (f fakeDirInfo) Sys() any           { return nil }

// TestAbortCancelsActiveWalkAndNextRequestStarts proves Abort cancels WalkFolder instead of
// waiting for the stale subtree: a blocked child ReadDir is released, siblings are not
// descended into, post-abort results stay uncached, and a replacement scan starts.
func TestAbortCancelsActiveWalkAndNextRequestStarts(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	dirA := filepath.Join(root, "dirA")
	dirB := filepath.Join(root, "dirB")
	dirC := filepath.Join(root, "dirC")
	next := t.TempDir()
	children := map[string][]fs.FileInfo{
		filepath.Clean(root): {
			fakeDirInfo{name: "dirA", isDir: true},
			fakeDirInfo{name: "dirB", isDir: true},
			fakeDirInfo{name: "dirC", isDir: true},
		},
		filepath.Clean(next): {
			fakeDirInfo{name: "leaf.dat", isDir: false, size: 4},
		},
	}

	var mu sync.Mutex
	var reads []string
	enteredChild := make(chan struct{})
	blockChild := make(chan struct{})
	nextStarted := make(chan struct{})

	e := New()
	e.fsWalk = fswalk.Params{InitialWorkers: 1, MaxWorkers: 1, AdaptIntervalMS: 60000}
	e.walkReadDir = func(path string) ([]fs.FileInfo, error) {
		clean := filepath.Clean(path)
		mu.Lock()
		reads = append(reads, clean)
		isFirstChild := clean != filepath.Clean(root) && clean != filepath.Clean(next) && len(reads) == 2
		mu.Unlock()

		switch clean {
		case filepath.Clean(next):
			close(nextStarted)
		default:
			if isFirstChild {
				close(enteredChild)
				<-blockChild
			}
		}

		if entries, ok := children[clean]; ok {
			return entries, nil
		}
		return nil, nil
	}

	e.StartScanFromListing([]string{root}, nil, 0, ListingVolumeGate{})

	select {
	case <-enteredChild:
	case <-time.After(2 * time.Second):
		t.Fatal("walk did not reach blocking child ReadDir")
	}

	e.Abort()
	e.StartScanFromListing([]string{next}, nil, 0, ListingVolumeGate{})
	close(blockChild)

	select {
	case <-nextStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("next request did not start after abort released the stale walk")
	}

	waitUntil(t, func() bool { return !e.DiskScanBusy() }, 2*time.Second, "want idle after replacement scan")

	mu.Lock()
	got := append([]string(nil), reads...)
	mu.Unlock()
	firstChild := firstReadUnder(got, root)
	for _, p := range got {
		if p == dirA || p == dirB || p == dirC {
			if p != firstChild {
				t.Fatalf("stale walk kept descending after abort: reads=%v", got)
			}
		}
	}
	if _, ok := e.Size(root); ok {
		t.Fatal("aborted walk result must be rejected by generation check")
	}
}

func TestStartScanClassifiesIgnoredListingChildren(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	skip := filepath.Join(root, "node_modules")
	keep := filepath.Join(root, "src")
	nestedSkip := filepath.Join(keep, "node_modules")
	for _, dir := range []string{skip, keep, nestedSkip} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(keep, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	ignore := func(abs string) bool {
		return filepath.Base(abs) == "node_modules"
	}
	e := New()
	e.StartScanFromListing([]string{skip, keep}, ignore, 0, ListingVolumeGate{})
	waitUntil(t, func() bool { return !e.DiskScanBusy() }, 5*time.Second, "scan should finish")

	if !e.IsKnownExcluded(skip) {
		t.Fatal("listing child matching ignore must be classified excluded")
	}
	if !e.IsKnownExcluded(nestedSkip) {
		t.Fatal("nested ignore match must be classified during the walk")
	}
	if e.IsKnownExcluded(keep) {
		t.Fatal("unignored listing child must not be classified excluded")
	}
}

func firstReadUnder(reads []string, root string) string {
	root = filepath.Clean(root)
	for _, p := range reads {
		if p != root {
			return p
		}
	}
	return ""
}

// A FromRoot gate compares against the scan root's own device, so an explicit scan of a
// directory on another volume than the listing (e.g. a mount point) still descends into it.
func TestFromRootVolumeGateUsesScanRootDevice(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	child := filepath.Join(root, "lantern")
	if err := os.Mkdir(child, 0o755); err != nil {
		t.Fatal(err)
	}
	got := make(chan bool, 1)
	e := New()
	e.runPlannerHook = func(_ uint64, _ []string, ignore ShouldIgnoreFolder, _ int) {
		got <- ignore(child)
	}

	// RefDev 0 never matches a real device: without FromRoot every child would be skipped.
	e.StartScanFromListing([]string{root}, nil, 0, ListingVolumeGate{Enabled: true, Valid: true, FromRoot: true})
	select {
	case ignored := <-got:
		if ignored {
			t.Fatal("child on the scan root's own volume must not be ignored")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("planner not invoked")
	}
}

// TestPriorityScanPreemptsAndRequeuesRest proves StartPriorityScan runs ahead of a walk in
// progress, then re-walks the preempted root in full and still walks its unstarted siblings.
func TestPriorityScanPreemptsAndRequeuesRest(t *testing.T) {
	t.Parallel()

	slow, sibling, prio := t.TempDir(), t.TempDir(), t.TempDir()
	sub := filepath.Join(slow, "sub")
	children := map[string][]fs.FileInfo{
		slow:    {fakeDirInfo{name: "sub", isDir: true}},
		sub:     {fakeDirInfo{name: "leaf.dat", size: 5}},
		sibling: {fakeDirInfo{name: "leaf.dat", size: 3}},
		prio:    {fakeDirInfo{name: "leaf.dat", size: 7}},
	}

	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	var mu sync.Mutex
	var reads []string
	e := New()
	e.fsWalk = fswalk.Params{InitialWorkers: 1, MaxWorkers: 1, AdaptIntervalMS: 60000}
	e.walkReadDir = func(path string) ([]fs.FileInfo, error) {
		mu.Lock()
		reads = append(reads, filepath.Clean(path))
		mu.Unlock()
		if path == sub {
			once.Do(func() {
				close(entered)
				<-release
			})
		}
		return children[filepath.Clean(path)], nil
	}

	e.StartScanFromListing([]string{slow, sibling}, nil, 0, ListingVolumeGate{})
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("walk did not reach blocking ReadDir")
	}

	e.StartPriorityScan([]string{prio}, nil, 0, ListingVolumeGate{})
	close(release)

	waitUntil(t, func() bool { return !e.DiskScanBusy() }, 2*time.Second, "want idle")
	for path, want := range map[string]int64{prio: 7, slow: 5, sibling: 3} {
		if got, ok := e.Size(path); !ok || got != want {
			t.Fatalf("Size(%s) = %d ok=%v want %d", path, got, ok, want)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if slices.Index(reads, prio) > slices.Index(reads, sibling) {
		t.Fatalf("priority root walked after queued sibling: %v", reads)
	}

	var finished []bool
	for len(e.events) > 0 {
		if ev := <-e.events; ev.Kind == EventJobFinished {
			finished = append(finished, ev.QueueEmpty)
		}
	}
	if !slices.Equal(finished, []bool{false, true}) {
		t.Fatalf("JobFinished QueueEmpty = %v, want [false true] (priority job, then requeued rest)", finished)
	}
}

func seedSizes(e *Engine, sizes map[string]int64) {
	for p, n := range sizes {
		e.SetSize(p, int(n/10), n)
	}
}

func wantSizes(t *testing.T, e *Engine, sizes map[string]int64) {
	t.Helper()
	for p, want := range sizes {
		n, ok := e.Size(p)
		if want < 0 {
			if ok {
				t.Errorf("%s still cached (%d)", p, n)
			}
			continue
		}
		if !ok || n != want {
			t.Errorf("%s = %d, %v; want %d", p, n, ok, want)
		}
		if fc, _ := e.FileCount(p); fc != want/10 {
			t.Errorf("%s file count = %d, want %d", p, fc, want/10)
		}
	}
}

func TestNewWithAdaptiveIOUsesConfigParams(t *testing.T) {
	cfg := config.AdaptiveIOConfig{InitialWorkers: 3, MaxWorkers: 7, AdaptIntervalMS: 900}
	if e := NewWithAdaptiveIO(cfg); e.fsWalk != cfg.Params() {
		t.Fatalf("fsWalk = %+v, want %+v", e.fsWalk, cfg.Params())
	}
}

// TestStartScanFromDirectoryCachesOriginTotal proves a directory scan caches the origin's own
// total, counting children the listing left out (hidden dotfiles).
func TestStartScanFromDirectoryCachesOriginTotal(t *testing.T) {
	t.Parallel()

	origin := filepath.Join(t.TempDir(), "harbor")
	lantern := filepath.Join(origin, "lantern")
	if err := os.MkdirAll(lantern, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		filepath.Join(lantern, "meadow.txt"): "abcd",
		filepath.Join(origin, "pebble.txt"):  "xy",
		filepath.Join(origin, ".whisper"):    "hidden",
	}
	for p, body := range files {
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	e := New()
	e.StartScanFromDirectory(origin, []string{lantern, filepath.Join(origin, "pebble.txt")}, nil, 0, ListingVolumeGate{})
	waitUntil(t, func() bool {
		_, ok := e.Size(origin)
		return ok
	}, 5*time.Second, "origin size not cached")

	if got, _ := e.Size(origin); got != 4+2+6 {
		t.Fatalf("origin size = %d, want 12", got)
	}
	if got, _ := e.FileCount(origin); got != 3 {
		t.Fatalf("origin file count = %d, want 3", got)
	}
}

// holdEngine returns an engine whose worker blocks in the planner until the returned func runs.
func holdEngine(t *testing.T) (*Engine, func()) {
	t.Helper()
	unblock := make(chan struct{})
	e := New()
	e.runPlannerHook = func(_ uint64, _ []string, _ ShouldIgnoreFolder, _ int) { <-unblock }
	var once sync.Once
	release := func() { once.Do(func() { close(unblock) }) }
	t.Cleanup(release)
	return e, release
}

func TestSizePendingDueWaitsForMarkerDelay(t *testing.T) {
	t.Parallel()
	e, _ := holdEngine(t)
	e.SetPendingMarkerDelayMS(int(time.Hour / time.Millisecond))
	e.StartScanFromListing([]string{"/orchard/plum"}, nil, 0, ListingVolumeGate{})
	waitUntil(t, func() bool { return e.PendingForPanel("/orchard/plum", 0) }, 2*time.Second, "job should be pending")
	if e.SizePendingDue("/orchard/plum", 0) {
		t.Fatal("marker must not be due before the delay")
	}
	// Shortening the delay is what elapsing it looks like to the reader.
	e.SetPendingMarkerDelayMS(1)
	waitUntil(t, func() bool { return e.SizePendingDue("/orchard/plum", 0) }, 2*time.Second, "marker due after delay")
	if e.SizePendingDue("/orchard/plum", 1) || e.SizePendingDue("/elsewhere", 0) {
		t.Fatal("due must follow PendingForPanel's panel and path matching")
	}
}

func TestSizePendingDueNeverAndImmediate(t *testing.T) {
	t.Parallel()
	e, _ := holdEngine(t)
	e.StartScanFromListing([]string{"/orchard/fig"}, nil, 0, ListingVolumeGate{})
	waitUntil(t, func() bool { return e.PendingForPanel("/orchard/fig", 0) }, 2*time.Second, "job should be pending")

	e.SetPendingMarkerDelayMS(-1)
	if e.SizePendingDue("/orchard/fig", 0) || !e.PendingForPanel("/orchard/fig", 0) {
		t.Fatal("-1: never due, tint still pending")
	}
	e.SetPendingMarkerDelayMS(0)
	if !e.SizePendingDue("/orchard/fig", 0) {
		t.Fatal("0: due immediately")
	}
}

func TestSizePendingDueUsesOwnJobEnqueueTime(t *testing.T) {
	t.Parallel()
	e, _ := holdEngine(t)
	e.SetPendingMarkerDelayMS(int(10 * time.Minute / time.Millisecond))
	e.StartScanFromListing([]string{"/orchard/pear"}, nil, 0, ListingVolumeGate{})
	waitUntil(t, func() bool { return e.PendingForPanel("/orchard/pear", 0) }, 2*time.Second, "first job running")
	waitUntil(t, func() bool { e.jobMu.Lock(); defer e.jobMu.Unlock(); return e.curJobRoots != nil }, 2*time.Second, "worker holds first job")
	e.StartScanFromListing([]string{"/orchard/lime"}, nil, 0, ListingVolumeGate{})

	// Age the running job only; the one queued behind it is fresh.
	e.jobMu.Lock()
	e.curJob.enqueuedAt = time.Now().Add(-time.Hour)
	e.jobMu.Unlock()

	if !e.SizePendingDue("/orchard/pear", 0) {
		t.Fatal("old running job should be due")
	}
	if e.SizePendingDue("/orchard/lime", 0) {
		t.Fatal("queued job is judged by its own enqueue time")
	}
	if !e.PendingForPanel("/orchard/lime", 0) {
		t.Fatal("queued job still tints at once")
	}
}

func TestPendingRevealPokesUpdatesAfterDelay(t *testing.T) {
	t.Parallel()
	e, _ := holdEngine(t)
	e.SetPendingMarkerDelayMS(20)
	drainUpdates(e)
	e.StartScanFromListing([]string{"/orchard/lemon"}, nil, 0, ListingVolumeGate{})
	select {
	case <-e.Updates():
	case <-time.After(5 * time.Second):
		t.Fatal("no Updates poke after the marker delay")
	}
}

func TestNoPendingRevealTimerWhenNeverOrImmediate(t *testing.T) {
	t.Parallel()
	for _, ms := range []int{-1, 0} {
		e, _ := holdEngine(t)
		e.SetPendingMarkerDelayMS(ms)
		drainUpdates(e)
		e.StartScanFromListing([]string{"/orchard/apricot"}, nil, 0, ListingVolumeGate{})
		select {
		case <-e.Updates():
			t.Fatalf("delay %d: unexpected Updates poke", ms)
		case <-time.After(150 * time.Millisecond):
		}
	}
}

func drainUpdates(e *Engine) {
	for {
		select {
		case <-e.Updates():
		default:
			return
		}
	}
}

func TestIsOrUnderClean(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		c, r string
		want bool
	}{
		{"/a/b", "/a/b", true},
		{"/a/b/c", "/a/b", true},
		{"/a/bc", "/a/b", false},
		{"/a", "/a/b", false},
		{"/", "/", true},
		{"/a", "/", false}, // nothing is strictly under the root /
		{"/a/b/c/d/e/f", "/a/b/c", true},
		{"/a/b/c", "/a/b/c/d/e", false},
		{"fileindex://a/b", "fileindex://a", true},
		{"fileindex://ab", "fileindex://a", false},
		{"/z", "/a/b", false},
	} {
		if got := isOrUnderClean(tc.c, tc.r); got != tc.want {
			t.Fatalf("isOrUnderClean(%q, %q) = %v, want %v", tc.c, tc.r, got, tc.want)
		}
	}
}

func TestSizePendingDueSkipsCachedSize(t *testing.T) {
	t.Parallel()
	e, _ := holdEngine(t)
	e.SetPendingMarkerDelayMS(0)
	e.StartScanFromListing([]string{"/orchard/cherry"}, nil, 0, ListingVolumeGate{})
	waitUntil(t, func() bool { return e.SizePendingDue("/orchard/cherry", 0) }, 2*time.Second, "uncached path is due")
	e.SetSize("/orchard/cherry", 3, 1024)
	if e.SizePendingDue("/orchard/cherry", 0) {
		t.Fatal("a cached size must not show the marker")
	}
	if !e.PendingForPanel("/orchard/cherry", 0) {
		t.Fatal("the tint must stay pending")
	}
}

func TestQueuedRootsAreStoredClean(t *testing.T) {
	t.Parallel()
	e, _ := holdEngine(t)
	e.StartScanFromListing([]string{"/orchard/a"}, nil, 0, ListingVolumeGate{})
	waitUntil(t, func() bool { e.jobMu.Lock(); defer e.jobMu.Unlock(); return e.curJobRoots != nil }, 2*time.Second, "worker holds first job")
	e.StartScanFromListing([]string{"/orchard/dirty//plum/", "/orchard/x/../fig"}, nil, 0, ListingVolumeGate{})
	if !e.PendingForPanel("/orchard/dirty/plum/leaf", 0) || !e.PendingForPanel("/orchard/fig", 0) {
		t.Fatal("unclean queued roots must still match")
	}
}

func TestWalkMergeYieldingPastLockBudgetCachesEverything(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	sub := filepath.Join(root, "orchard")
	words := []string{"apple", "birch", "cedar", "dune", "ember", "fern"}
	for i := range 600 {
		dir := filepath.Join(sub, words[i%len(words)])
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		name := filepath.Join(dir, words[(i/len(words))%len(words)]+"-"+strconv.Itoa(i)+".dat")
		if err := os.WriteFile(name, []byte("xy"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	e := New()
	e.lockBudget = -1 // yield at every clock check: the merge spans several lock holds
	before := e.CacheVersion()
	e.StartScanFromListing([]string{sub}, nil, 0, ListingVolumeGate{})
	waitUntil(t, func() bool {
		n, ok := e.FileCount(sub)
		return ok && n == 600 && !e.DiskScanBusy() // keys merge in map order: wait for the whole merge
	}, 5*time.Second, "walk not merged")
	if got, _ := e.Size(sub); got != 1200 {
		t.Fatalf("size = %d, want 1200", got)
	}
	if d := e.CacheVersion() - before; d < 3 {
		t.Fatalf("cache version moved %d times, want one per lock hold (>= 3)", d)
	}
}

func TestRefreshScanQueuesBehindUserScans(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	var mu sync.Mutex
	var order []string
	e := New()
	e.runPlannerHook = func(_ uint64, childAbs []string, _ ShouldIgnoreFolder, _ int) {
		mu.Lock()
		order = append(order, childAbs[0])
		first := len(order) == 1
		mu.Unlock()
		if first {
			<-release
		}
	}

	e.StartScanFromListing([]string{"/w/orchard"}, nil, 0, ListingVolumeGate{})
	waitUntil(t, func() bool { mu.Lock(); defer mu.Unlock(); return len(order) == 1 }, 2*time.Second, "first job should start")
	e.StartScanFromListing([]string{"/w/meadow"}, nil, 0, ListingVolumeGate{})
	e.queueRefresh([]string{"/w/willow"})
	e.StartScanFromListing([]string{"/w/ember"}, nil, 0, ListingVolumeGate{})
	close(release)

	waitUntil(t, func() bool { mu.Lock(); defer mu.Unlock(); return len(order) == 4 }, 2*time.Second, "all jobs should run")
	mu.Lock()
	defer mu.Unlock()
	want := []string{"/w/orchard", "/w/ember", "/w/meadow", "/w/willow"}
	if !slices.Equal(order, want) {
		t.Fatalf("job order = %v, want %v (refresh scan last)", order, want)
	}
}

func TestContendedWalkUsesOneWorker(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	for _, name := range []string{"anchor", "bramble", "cobble", "dune", "fjord", "grove"} {
		writeSized(t, filepath.Join(root, name, "leaf.dat"), 4)
	}
	var running, peak atomic.Int32
	e := New()
	e.fsWalk = fswalk.Params{InitialWorkers: 4, MaxWorkers: 4, AdaptIntervalMS: 60000}
	e.walkReadDir = func(p string) ([]fs.FileInfo, error) {
		n := running.Add(1)
		defer running.Add(-1)
		for {
			old := peak.Load()
			if n <= old || peak.CompareAndSwap(old, n) {
				break
			}
		}
		time.Sleep(10 * time.Millisecond)
		return ReadDirInfos(p)
	}
	e.SetVolumeContention(func(string) bool { return true })

	// A refresh scan is background work, so it is paced as well as limited to one worker.
	e.queueRefresh([]string{root})
	waitUntil(t, func() bool { _, ok := e.Size(root); return ok && !e.DiskScanBusy() }, 10*time.Second, "scan did not finish")
	if got := peak.Load(); got != 1 {
		t.Fatalf("peak concurrent readdirs = %d, want 1", got)
	}
	if size, _ := e.Size(root); size != 24 {
		t.Fatalf("size = %d, want 24", size)
	}
}
