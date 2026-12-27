// Package ops implements filesystem copy and move operations as used by
// the background job worker. Operations are independent of terminal/UI packages.
package ops

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/fsbackend"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/pathloc"
)

// ProgressEmitThrottle limits how often transfer progress callbacks fire during file copies.
type ProgressEmitThrottle struct {
	MinInterval time.Duration
}

func effectiveProgressThrottle(t ProgressEmitThrottle) ProgressEmitThrottle {
	if t.MinInterval <= 0 {
		t.MinInterval = time.Duration(config.DefaultWorkerProgressMinIntervalMS) * time.Millisecond
	}
	return t
}

// Options controls operation behavior.
type Options struct {
	// OnItemError, when set (copy jobs only), makes the executor report a source-side failure
	// (unreadable or vanished source file) and carry on with the next item instead of aborting.
	// Move leaves it nil: its copy fallback deletes sources afterwards.
	OnItemError func(item PlanItem, err error)
	// OnWarning, when set, reports a non-fatal issue the copy carried on past (a preserved
	// permission mode the destination refused). It runs on the job goroutine.
	OnWarning func(msg string)
	// SourceSizeHints (ExecuteMove only) is an estimated byte size per top-level source, aligned
	// with the sources slice (-1 = unknown). A source moved by rename credits its hint to the
	// done bytes, so a move with a byte total shows byte progress. Ignored on a length mismatch.
	SourceSizeHints     []int64
	PreservePermissions bool
	PreserveTimestamps  bool
	CopyBufferKiB       int
	// SyncAfterEachFile fsyncs each destination file after copy (durable but slow for many files).
	SyncAfterEachFile bool
	// DiskSpaceCheckMinFileBytes runs per-file EnsureDiskSpace only when the source file is at least this large.
	// Zero means check before every file (legacy behavior).
	DiskSpaceCheckMinFileBytes int64
	// CowFileCloning enables Linux FICLONE (CoW) when supported, like Midnight Commander's "file cloning".
	CowFileCloning bool
	// CopyFileRange tries Linux copy_file_range(2) after FICLONE before userspace read/write.
	CopyFileRange bool
	// SparseFileCopy preserves sparse regions on Linux (SEEK_DATA/SEEK_HOLE).
	SparseFileCopy bool
	// PreallocateDestination reserves destination space before copy when source size is known.
	PreallocateDestination bool
	// PreallocateMinFileBytes applies preallocation only when source size is at least this value (0 = always).
	PreallocateMinFileBytes int64
	// SyncAtJobEnd fsyncs copied local files once after the job when SyncAfterEachFile is false.
	SyncAtJobEnd bool
	// SyncMinFileKiB skips fsync for files smaller than this threshold (0 = no minimum).
	SyncMinFileKiB int
	// SyncWriteBehindMiB fsyncs every this many MiB mid-copy (when SyncAfterEachFile applies)
	// so progress follows the disk instead of the kernel's write cache. 0 disables it.
	SyncWriteBehindMiB int
	// FlatDestNames resolves every source to dest/<basename> (flatten jobs) instead of
	// batch-relative names below the sources' common parent (see TransferNameRoot).
	FlatDestNames bool
	// ExactDest makes the destination the target path of the job's single source: it is never
	// descended into when it is an existing directory, so a file-vs-directory clash goes through
	// the conflict resolver. Requires exactly one source (see requireSingleSource).
	ExactDest bool
	// DereferenceSymlinks copies through symlinks (file or directory targets) instead of
	// recreating them at the destination. Local-to-local Copy only; never applies to Move
	// (enforced at enqueue, see apphandler/jobs.Handler.AddTransferJob) and has no effect when
	// either endpoint is remote.
	DereferenceSymlinks bool
	// RateLimit throttles transfer throughput when set; nil (the default) means unlimited.
	// Callers must check for nil before calling it.
	RateLimit RateLimiter
	// OnRemoveSources is called with true when a move's copy fallback starts removing the sources
	// it transferred and with false once that removal ends; nil means no-op. It may block (the job
	// holds removal until its totals are final).
	OnRemoveSources func(removing bool)
	// OnCopyPhase (ExecuteMove only) is called once between the rename phase and the copy phase
	// with what the rename phase settled; nil means no-op. It may block until the job may copy.
	OnCopyPhase func(MoveCopyPhase)
	// OnJournal receives one UndoStep per item a copy created or a move relocated (undo.go); nil
	// means no-op. It runs on the job goroutine after the item exists. Undo itself never journals.
	OnJournal func(UndoStep)
	// OnItemDone reports the outcome of each file, symlink or top-level moved entry: written or
	// moved (ItemDone), or deliberately left alone (ItemSkipped, with a reason such as
	// ReasonExists). Directories are reported only when skipped (their children are not).
	// Source failures still go through OnItemError. nil means no-op; it runs on the job goroutine.
	OnItemDone ItemFunc
	// OnItemsProcessed receives, once when a copy's item loop returns (finished, failed or
	// canceled), how many non-directory plan items it went through: written, skipped (including
	// every file under a skipped directory) or failed. The counting walk's TotalFiles minus
	// TotalDirs is the same unit, so the difference is the files a canceled copy left undone.
	// nil means no-op.
	OnItemsProcessed func(n int)
	// OnSourceStart reports that the executor began work on job source i (enterSource), before
	// any of its items; nil means no-op. It runs on the job goroutine.
	OnSourceStart func(i int32)
	// OnSourceDeferred reports that the executor set job source i aside for later work after
	// entering it (deferSource; a move source whose rename fell back to copy), so it is queued
	// again rather than finished; nil means no-op. It runs on the job goroutine.
	OnSourceDeferred func(i int32)

	// source is the index of the job source being processed. Executors move it with
	// enterSource (copy: per plan item) and every item report and undo step carries it
	// (PlanItem.Source, UndoStep.Source). entered is false until the first enterSource.
	source  int32
	entered bool
	// onTransferred, when set, hears each file or symlink the copy fully transferred (src, its
	// destination before any keep-both rename, whether delete source kept the destination).
	onTransferred func(src, dst pathloc.Path, sourceDeleted bool)
}

// enterSource makes i the source being processed, reporting OnSourceStart when it changes.
func (o *Options) enterSource(i int32) {
	if o.entered && o.source == i {
		return
	}
	o.source, o.entered = i, true
	if o.OnSourceStart != nil {
		o.OnSourceStart(i)
	}
}

// deferSource reports that source i's work was set aside for later. The next enterSource
// reports OnSourceStart again, even for the same index.
func (o *Options) deferSource(i int32) {
	o.entered = false
	if o.OnSourceDeferred != nil {
		o.OnSourceDeferred(i)
	}
}

// ItemFunc reports one item outcome: OnItemDone and the delete/extract item hooks.
type ItemFunc func(item PlanItem, res ItemResult, reason string)

// ItemResult is the outcome OnItemDone (and the delete/extract item hooks) report.
type ItemResult int

const (
	ItemDone ItemResult = iota
	ItemSkipped
	ItemFailed
	// ItemSourceDeleted is a skip whose conflict answer deleted the source instead of moving it
	// (reason ReasonSourceDeleted).
	ItemSourceDeleted
)

// Skip reasons reported with ItemSkipped.
const (
	ReasonExists        = "exists"
	ReasonIdentical     = "identical"
	ReasonSourceDeleted = "source deleted"
	ReasonPermission    = "permission denied"
	ReasonNotEmpty      = "not empty"
	ReasonNoPassword    = "no password"
	// ReasonArchiveKept is the reason of an extract's done row when the archive was to be deleted
	// but some of it may not have been written (files already there, or an unreadable member list).
	ReasonArchiveKept = "archive kept: could not confirm every file was extracted"
)

// ReasonKeptExisting is the reason of a staged extract's done row when the upload left n existing
// remote files in place (the conflict resolver answered skip); "" for none.
func ReasonKeptExisting(n int) string {
	if n <= 0 {
		return ""
	}
	return fmt.Sprintf("%d kept existing", n)
}

// itemDone reports item, tagged with the current source, through o.OnItemDone when set.
func (o Options) itemDone(item PlanItem, res ItemResult, reason string) {
	if o.OnItemDone != nil {
		item.Source = o.source
		o.OnItemDone(item, res, reason)
	}
}

// RateLimiter throttles n bytes just spent, blocking until permitted or ctx is canceled.
type RateLimiter func(ctx context.Context, n int) error

// DefaultOptions returns operation defaults aligned with config.Default().Operations.
func DefaultOptions() Options {
	o := config.Default().Operations
	return Options{
		PreservePermissions:        o.PreservePermissions,
		PreserveTimestamps:         o.PreserveTimestamps,
		CopyBufferKiB:              o.CopyBufferKiB,
		SyncAfterEachFile:          o.SyncAfterEachFile,
		DiskSpaceCheckMinFileBytes: o.DiskSpaceCheckMinFileBytes,
		CowFileCloning:             o.CowFileCloning,
		CopyFileRange:              o.CopyFileRange,
		SparseFileCopy:             o.SparseFileCopy,
		PreallocateDestination:     o.PreallocateDestination,
		PreallocateMinFileBytes:    o.PreallocateMinFileBytes,
		SyncAtJobEnd:               o.SyncAtJobEnd,
		SyncMinFileKiB:             o.SyncMinFileKiB,
		SyncWriteBehindMiB:         o.SyncWriteBehindMiB,
		DereferenceSymlinks:        o.DereferenceSymlinks,
	}
}

// SyncFileNow reports whether a copied file should be fsync'd immediately after write.
func (o Options) SyncFileNow(size int64) bool {
	if !o.SyncAfterEachFile {
		return false
	}
	return o.syncFileMeetsMinSize(size)
}

// SyncFileDeferred reports whether a copied local file should be fsync'd at job end.
func (o Options) SyncFileDeferred(size int64) bool {
	if o.SyncAfterEachFile || !o.SyncAtJobEnd {
		return false
	}
	return o.syncFileMeetsMinSize(size)
}

func (o Options) syncFileMeetsMinSize(size int64) bool {
	if o.SyncMinFileKiB <= 0 {
		return true
	}
	return size >= int64(o.SyncMinFileKiB)*1024
}

// LocalCopyFileOpts builds localfs.CopyFileOpts for a single file copy.
func (o Options) LocalCopyFileOpts(buf []byte) localfs.CopyFileOpts {
	return localfs.CopyFileOpts{
		Buf:                     buf,
		CopyFileRange:           o.CopyFileRange,
		CopyFileRangeChunkBytes: int64(config.DefaultCopyFileRangeChunkMiB) * 1024 * 1024,
		SparseCopy:              o.SparseFileCopy,
		Preallocate:             o.PreallocateDestination,
		PreallocateMin:          o.PreallocateMinFileBytes,
		SyncPerFile:             o.SyncAfterEachFile,
		SyncMinFileKiB:          o.SyncMinFileKiB,
		SyncWriteBehindBytes:    int64(o.SyncWriteBehindMiB) << 20,
		FollowSymlinks:          o.DereferenceSymlinks,
		OnModeNotKept:           o.modeNotKept,
	}
}

// PathsEquivalent reports whether two locations refer to the same path.
func PathsEquivalent(a, b pathloc.Path) bool {
	return a.Equal(b)
}

// ResolvedSameAsSource reports whether transferring src into destDir would place
// the item at the same path as src (copy/move onto itself).
func ResolvedSameAsSource(src, destDir pathloc.Path) bool {
	return PathsEquivalent(src, ResolveDestination(src, destDir))
}

// SelfTargetCount reports how many of sources would resolve onto themselves when
// transferred into destDir, using the same batch-relative naming as BuildPlan.
// flatDestNames mirrors the "Flatten into destination" transfer option: when true,
// naming is basename-only (zero root) instead of batch-relative structure.
func SelfTargetCount(sources []pathloc.Path, destDir pathloc.Path, flatDestNames bool) int {
	// One stat for destDir, not one per source: ResolveDestinationNamed stats the
	// destination on every call, so a large selection on a high-latency mount would
	// otherwise cost len(sources) x round-trip latency. Stats, so worker goroutines only.
	destIsDir, err := destinationIsDir(context.Background(), destDir.Local())
	if err != nil {
		destIsDir = false
	}
	return SelfTargetCountWithDestDir(sources, destDir, flatDestNames, destIsDir)
}

// SelfTargetCountWithDestDir is SelfTargetCount for a caller that already knows whether destDir
// is an existing directory (destIsDir), so it does not stat.
func SelfTargetCountWithDestDir(sources []pathloc.Path, destDir pathloc.Path, flatDestNames, destIsDir bool) int {
	sources, destDir = pathloc.Locals(sources), destDir.Local() // compare the files the entries name
	var root pathloc.Path
	if !flatDestNames {
		root = TransferNameRoot(sources)
	}
	n := 0
	for _, src := range sources {
		dst := destDir
		if destIsDir {
			if child, err := destDir.Join(TransferDestName(src, root)); err == nil {
				dst = child
			}
		}
		if PathsEquivalent(src, dst) {
			n++
		}
	}
	return n
}

// TransferNameRoot returns the deepest common ancestor of the sources' parent
// directories. Destination names for a batch transfer are taken relative to this
// root so a selection spanning multiple directories keeps its structure under
// the destination. Zero when sources are empty or mix schemes/hosts (callers
// fall back to basename naming).
func TransferNameRoot(sources []pathloc.Path) pathloc.Path {
	parents := make([]pathloc.Path, 0, len(sources))
	for _, src := range sources {
		parents = append(parents, src.Parent())
	}
	root, _, ok := pathloc.CommonParent(parents)
	if !ok {
		return pathloc.Path{}
	}
	return root
}

// TransferDestName returns the destination child name for src in a batch rooted
// at root (from TransferNameRoot): src's path below root, or its basename when
// root is zero or src is not under it. The result may span multiple path
// segments; pathloc.Path.Join accepts it.
func TransferDestName(src, root pathloc.Path) string {
	if !root.IsZero() && !src.Equal(root) && src.HasPrefix(root) {
		rel := strings.TrimPrefix(src.String(), root.String())
		rel = strings.TrimLeft(rel, `/\`)
		if rel != "" {
			return rel
		}
	}
	return src.Base()
}

// requireSingleSource rejects an exact-destination transfer (Options.ExactDest) that does not
// have exactly one source: a single target path cannot receive several sources.
func requireSingleSource(exact bool, sources []pathloc.Path) error {
	if exact && len(sources) != 1 {
		return fmt.Errorf("exact destination needs exactly one source, got %d", len(sources))
	}
	return nil
}

// DestinationUnderSource reports whether resolvedDest lies inside src (strict descendant).
func DestinationUnderSource(src, resolvedDest pathloc.Path) bool {
	if src.IsZero() || resolvedDest.IsZero() || src.Equal(resolvedDest) {
		return false
	}
	return pathloc.EqualOrUnder(src, resolvedDest)
}

// ResolveDestination resolves the full destination path for a source path
// given a user-supplied destination (which may be a directory or a file path).
func ResolveDestination(src, dest pathloc.Path) pathloc.Path {
	resolved, err := ResolveDestinationCtx(context.Background(), src, dest)
	if err != nil {
		return dest
	}
	return resolved
}

// ResolveDestinationCtx is ResolveDestination with backend Stat for remote paths.
func ResolveDestinationCtx(ctx context.Context, src, dest pathloc.Path) (pathloc.Path, error) {
	return resolveDestinationNamedCtx(ctx, dest, src.Base())
}

// ResolveDestinationNamed is ResolveDestination with an explicit child name
// (see TransferDestName) instead of src's basename.
func ResolveDestinationNamed(dest pathloc.Path, name string) pathloc.Path {
	resolved, err := resolveDestinationNamedCtx(context.Background(), dest, name)
	if err != nil {
		return dest
	}
	return resolved
}

func resolveDestinationNamedCtx(ctx context.Context, dest pathloc.Path, name string) (pathloc.Path, error) {
	isDir, err := destinationIsDir(ctx, dest)
	if err != nil {
		return dest, err
	}
	if isDir {
		child, err := dest.Join(name)
		if err != nil {
			return dest, err
		}
		return child, nil
	}
	return dest, nil
}

// DestinationIsDir reports whether dest names an existing directory, using the same Stat
// semantics as ResolveDestination, for any scheme. It may block on disk or a remote round
// trip, so call it only off the UI goroutine (a worker probe).
func DestinationIsDir(ctx context.Context, dest pathloc.Path) bool {
	isDir, err := destinationIsDir(ctx, dest)
	return err == nil && isDir
}

// osRename is os.Rename; tests replace it to simulate EXDEV.
var osRename = os.Rename

// RenameFastPath attempts a backend rename and returns true on success.
// If the rename fails due to a cross-device link (local) or a non-context remote
// error, it returns false and nil so the caller can fall back to copy+delete.
// Remote backends use ctx; local os.Rename is not context-aware.
func RenameFastPath(ctx context.Context, src, dest pathloc.Path) (ok bool, err error) {
	if src.Scheme() != dest.Scheme() {
		return false, nil
	}
	if !src.IsLocal() {
		if !SameRenameRoot(src, dest) {
			return false, nil
		}
		be, err := backendFor(src)
		if err != nil {
			return false, err
		}
		if renameErr := be.Rename(ctx, src, dest); renameErr != nil {
			if errors.Is(renameErr, context.Canceled) || errors.Is(renameErr, context.DeadlineExceeded) {
				return false, renameErr
			}
			return false, nil
		}
		return true, nil
	}
	srcHost, err := src.FilePath()
	if err != nil {
		return false, err
	}
	destHost, err := dest.FilePath()
	if err != nil {
		return false, err
	}
	err = withElevation(ctx, "move", srcHost, []string{"mv", "-T", "--", srcHost, destHost}, func() error {
		return osRename(srcHost, destHost)
	})
	if err == nil {
		reportRenamedHost(ctx, srcHost, destHost)
		return true, nil
	}
	if localfs.IsCrossDeviceRenameError(err) {
		return false, nil
	}
	return false, err
}

// BufferSize returns the copy buffer size in bytes from the KiB option.
func BufferSize(copyBufferKiB int) int {
	if copyBufferKiB <= 0 {
		return config.DefaultCopyBufferKiB * 1024
	}
	return copyBufferKiB * 1024
}

// MoveCopyPhase is what ExecuteMove knows once its rename phase is done. Items and Bytes are the
// progress units already settled: one item per top-level source moved by rename or merge (a merge
// still copying counts once its directory is removed) and the size hints credited for renamed
// sources. Count, nil when nothing needs copying, walks every source left for the copy phase the
// way the copy will plan it and feeds sink one PlanItem each, so Items plus the walked items (and
// Bytes plus their file sizes) are the move's totals in the units its progress reports. opts
// supplies the walk's pacing and item-error handling.
type MoveCopyPhase struct {
	Items int
	Bytes int64
	Count func(ctx context.Context, opts PlanBuildOptions, sink func(PlanItem)) error
}

// ProgressCallback is called during copy/move to report progress.
// destPath is the target path inside the destination tree (used for UI-relative labels).
type ProgressCallback func(sourcePath, destPath string, doneFiles int, doneBytes int64)

// CopyRegular copies a regular file from src to dest.
// dest is the exact target path (not a directory).
func CopyRegular(src, dest string, opts Options, progress ProgressCallback) error {
	bufSize := BufferSize(opts.CopyBufferKiB)
	srcInfo, err := os.Lstat(src)
	if err != nil {
		return fmt.Errorf("stat source %q: %w", src, err)
	}

	if err := localfs.CopyFile(context.Background(), src, dest, bufSize, opts.PreservePermissions, opts.PreserveTimestamps, false, opts.CowFileCloning, opts.LocalCopyFileOpts(nil), nil); err != nil {
		return err
	}

	if progress != nil {
		progress(src, dest, 1, srcInfo.Size())
	}
	return nil
}

// CopySymlink recreates a symlink at dest pointing to the same target as src.
func CopySymlink(src, dest string, progress ProgressCallback) error {
	target, err := os.Readlink(src)
	if err != nil {
		return fmt.Errorf("read symlink %q: %w", src, err)
	}
	if err := os.Symlink(target, dest); err != nil {
		return fmt.Errorf("create symlink %q -> %q: %w", dest, target, err)
	}
	if progress != nil {
		progress(src, dest, 1, 0)
	}
	return nil
}

// PlanItem describes a single file to copy/move.
type PlanItem struct {
	Src        pathloc.Path
	Dst        pathloc.Path
	IsDir      bool
	IsSymlink  bool
	FileSize   int64
	Mode       fs.FileMode // source permission bits when known; zero uses mkdir default
	AccessTime time.Time   // zero when unknown (remote backends may omit atime)
	ModTime    time.Time   // zero when unknown
	// Source is the index of the job source the item belongs to (its position in the sources
	// passed to the planner or executor that produced it).
	Source int32
}

// BuildPlan walks sources and creates a flat list of files to copy/move.
func BuildPlan(sources []pathloc.Path, destination pathloc.Path, followDirChildren bool) ([]PlanItem, error) {
	return BuildPlanCtx(context.Background(), sources, destination, followDirChildren, PlanBuildOptions{})
}

// BuildPlanCtx is BuildPlan with context cancellation and optional walk hooks.
func BuildPlanCtx(ctx context.Context, sources []pathloc.Path, destination pathloc.Path, followDirChildren bool, opts PlanBuildOptions) ([]PlanItem, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var items []PlanItem
	sink := func(it PlanItem) error {
		items = append(items, it)
		return nil
	}
	if err := buildPlan(ctx, sources, destination, followDirChildren, opts, sink); err != nil {
		return nil, err
	}
	return items, nil
}

// BuildPlanStreamCtx is BuildPlanCtx but streams discovered PlanItems to out as they are found
// instead of building a slice, letting a consumer start transferring before the whole source
// tree is enumerated. The producer (this call) owns out: it closes out exactly once, whether the
// walk finishes normally, fails, or is canceled via ctx. Callers should drain out until closed and
// then call BuildPlanStreamCtx's return value to learn whether the walk succeeded.
func BuildPlanStreamCtx(ctx context.Context, sources []pathloc.Path, destination pathloc.Path, followDirChildren bool, opts PlanBuildOptions, out chan<- PlanItem) error {
	defer close(out)
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := validateBatchDestinationCtx(ctx, sources, destination); err != nil {
		return err
	}
	sink := func(it PlanItem) error {
		select {
		case out <- it:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return buildPlan(ctx, sources, destination, followDirChildren, opts, sink)
}

// buildPlan walks sources and feeds each discovered PlanItem to sink, in the same
// parent-before-children order regardless of whether sink appends to a slice (BuildPlanCtx)
// or sends on a channel (BuildPlanStreamCtx).
func buildPlan(ctx context.Context, sources []pathloc.Path, destination pathloc.Path, followDirChildren bool, opts PlanBuildOptions, sink func(PlanItem) error) error {
	var visitCount int
	afterVisit := func(path string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if opts.OnPath != nil {
			if err := opts.OnPath(path); err != nil {
				return err
			}
		}
		visitCount++
		if opts.Yield != nil && opts.YieldEveryN > 0 && visitCount%opts.YieldEveryN == 0 {
			opts.Yield()
		}
		return nil
	}
	if err := requireSingleSource(opts.ExactDest, sources); err != nil {
		return err
	}
	var nameRoot pathloc.Path
	if !opts.FlatDestNames {
		nameRoot = TransferNameRoot(sources)
	}
	for i, srcLoc := range sources {
		if err := ctx.Err(); err != nil {
			return err
		}
		srcSink, srcOpts := sourceStamped(int32(i), sink, opts)
		dstLoc := destination
		if !opts.ExactDest {
			var err error
			if dstLoc, err = resolveDestinationNamedCtx(ctx, destination, TransferDestName(srcLoc, nameRoot)); err != nil {
				return err
			}
		}
		if DestinationUnderSource(srcLoc, dstLoc) {
			return fmt.Errorf("cannot copy %s into a subdirectory of itself", srcLoc)
		}
		if !srcLoc.IsLocal() || !destination.IsLocal() || !useLocalFastPath(srcLoc, dstLoc) {
			if err := planRemoteSource(ctx, srcLoc, dstLoc, followDirChildren, srcOpts, srcSink, afterVisit); err != nil {
				return err
			}
			continue
		}
		if err := planLocalSource(srcLoc, dstLoc, followDirChildren, srcOpts, srcSink, afterVisit); err != nil {
			return err
		}
	}
	return nil
}

// sourceStamped wraps sink and opts.OnItemError so every item planned under one source carries
// its index: the one place planned items get PlanItem.Source.
func sourceStamped(source int32, sink func(PlanItem) error, opts PlanBuildOptions) (func(PlanItem) error, PlanBuildOptions) {
	stamped := func(it PlanItem) error {
		it.Source = source
		return sink(it)
	}
	if onErr := opts.OnItemError; onErr != nil {
		opts.OnItemError = func(it PlanItem, err error) {
			it.Source = source
			onErr(it, err)
		}
	}
	return stamped, opts
}

// planRemoteSource plans one buildPlan source through the fsbackend stat/walk path: used
// when either endpoint is remote or the local os fast path isn't available for this src/dst
// pair. Stats srcLoc, then either walks a directory tree via walkBackendTree or feeds a
// single planItemFromEntry to sink.
func planRemoteSource(ctx context.Context, srcLoc, dstLoc pathloc.Path, followDirChildren bool, opts PlanBuildOptions, sink func(PlanItem) error, afterVisit func(string) error) error {
	srcEnt, err := statEntry(ctx, srcLoc)
	if err != nil {
		return fmt.Errorf("stat %q: %w", srcLoc, err)
	}
	if srcEnt.Type == fsbackend.EntryDirectory {
		if !followDirChildren {
			return nil
		}
		return walkBackendTree(ctx, srcLoc, dstLoc, opts, sink, afterVisit)
	}
	if err := afterVisit(srcLoc.String()); err != nil {
		return err
	}
	item, err := planItemFromEntry(srcLoc, dstLoc, srcEnt)
	if err != nil {
		return skipOrFail(opts, PlanItem{Src: srcLoc, Dst: dstLoc}, err)
	}
	return sink(item)
}

// planLocalSource plans one buildPlan source through the local os.Lstat/WalkDirRecursive
// fast path (both endpoints local and useLocalFastPath allows it). Feeds resulting items
// to sink. When opts.DereferenceSymlinks is set, symlinks at or under src are resolved via
// localfs.WalkDirRecursiveDeref instead of walked as symlinks (see planDerefWarning); a symlink
// that cannot be safely dereferenced falls back to being planned as a symlink item, same as the
// non-dereferencing path, with opts.OnWarning notified.
func planLocalSource(srcLoc, dstLoc pathloc.Path, followDirChildren bool, opts PlanBuildOptions, sink func(PlanItem) error, afterVisit func(string) error) error {
	src, err := srcLoc.FilePath()
	if err != nil {
		return err
	}
	srcInfo, err := os.Lstat(src)
	if err != nil {
		return fmt.Errorf("stat %q: %w", src, err)
	}
	if opts.DereferenceSymlinks && localfs.IsSymlink(srcInfo) {
		if resolved, statErr := os.Stat(src); statErr != nil {
			planDerefWarning(opts, src, PathErrorReason(statErr).Error())
		} else {
			srcInfo = resolved
		}
	}
	if srcInfo.IsDir() {
		if !followDirChildren {
			return nil
		}
		dst, err := dstLoc.FilePath()
		if err != nil {
			return err
		}
		walkFn := func(path string, info os.FileInfo) error {
			if err := afterVisit(path); err != nil {
				return err
			}
			rel, err := filepath.Rel(src, path)
			if err != nil {
				return fmt.Errorf("compute relative path for %q: %w", path, err)
			}
			childDstHost := filepath.Join(dst, rel)
			srcItem, err := pathloc.File(path)
			if err != nil {
				return err
			}
			dstItem, err := pathloc.File(childDstHost)
			if err != nil {
				return err
			}
			switch {
			case info.IsDir():
				return sink(planItemFromLocalInfo(srcItem, dstItem, info, true, localfs.IsSymlink(info)))
			case localfs.IsSymlink(info):
				return sink(planItemFromLocalInfo(srcItem, dstItem, info, false, true))
			case info.Mode().IsRegular():
				return sink(planItemFromLocalInfo(srcItem, dstItem, info, false, false))
			default:
				return skipOrFail(opts, PlanItem{Src: srcItem, Dst: dstItem}, fmt.Errorf("unsupported file type for %q (mode %v)", path, info.Mode()))
			}
		}
		if opts.DereferenceSymlinks {
			return localfs.WalkDirRecursiveDeref(src, func(path, reason string) {
				planDerefWarning(opts, path, reason)
			}, walkFn)
		}
		return localfs.WalkDirRecursive(src, walkFn)
	}
	if err := afterVisit(src); err != nil {
		return err
	}
	switch {
	case localfs.IsSymlink(srcInfo):
		return sink(planItemFromLocalInfo(srcLoc, dstLoc, srcInfo, false, true))
	case srcInfo.Mode().IsRegular():
		return sink(planItemFromLocalInfo(srcLoc, dstLoc, srcInfo, false, false))
	default:
		return skipOrFail(opts, PlanItem{Src: srcLoc, Dst: dstLoc}, fmt.Errorf("unsupported file type for %q (mode %v)", src, srcInfo.Mode()))
	}
}

// skipOrFail reports err for item through opts.OnItemError and returns nil (skip the item) when
// the callback is set; otherwise it returns err and the walk aborts.
func skipOrFail(opts PlanBuildOptions, item PlanItem, err error) error {
	if opts.OnItemError == nil {
		return err
	}
	opts.OnItemError(item, err)
	return nil
}

// planDerefWarning reports a non-fatal symlink-dereference fallback through opts.OnWarning
// (nil-safe): the entry at path could not be safely dereferenced (reason) and was planned as a
// plain symlink instead.
func planDerefWarning(opts PlanBuildOptions, path, reason string) {
	if opts.OnWarning == nil {
		return
	}
	opts.OnWarning(fmt.Sprintf("link %q: %s, copied as symlink", path, reason))
}

func planItemFromLocalInfo(src, dst pathloc.Path, info os.FileInfo, isDir, isSymlink bool) PlanItem {
	atime, mtime := localfs.FileTimes(info)
	return PlanItem{
		Src:        src,
		Dst:        dst,
		IsDir:      isDir,
		IsSymlink:  isSymlink,
		FileSize:   localfs.GetFileSize(info),
		Mode:       info.Mode().Perm(),
		AccessTime: atime,
		ModTime:    mtime,
	}
}
