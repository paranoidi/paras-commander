package ops

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/paranoidi/paras-commander/internal/fsbackend"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
)

// ValidateFlattenSource requires a non-empty directory-only source (selection or cursor).
// Mixed files and directories return a dedicated error message.
func ValidateFlattenSource(p *panel.State) ([]pathloc.Path, error) {
	source, err := ResolveSource(p)
	if err != nil {
		return nil, err
	}
	if len(source.Entries) == 0 {
		return nil, &Error{Op: "flatten", Text: "no entries to flatten"}
	}
	dirCount := CountDirectories(source.Entries)
	fileCount := len(source.Entries) - dirCount
	if fileCount > 0 && dirCount > 0 {
		return nil, &Error{Op: "flatten", Text: "cannot mix files and directories in selection"}
	}
	if dirCount == 0 {
		return nil, &Error{Op: "flatten", Text: "no directories selected"}
	}
	paths := SourcePaths(source)
	pruned := panel.PruneNestedPaths(paths)
	roots := make([]pathloc.Path, 0, len(pruned))
	for _, s := range pruned {
		loc, perr := pathloc.Parse(s)
		if perr != nil {
			return nil, &Error{Op: "flatten", Text: fmt.Sprintf("invalid path %q: %v", s, perr), Err: perr}
		}
		roots = append(roots, loc)
	}
	return roots, nil
}

// ValidateFlattenTarget rejects an empty root list, an invalid destination, a fileindex:// root or
// destination (the index lists indexed files only, so a flatten there would be partial), and a
// destination inside one of the roots.
func ValidateFlattenTarget(roots []pathloc.Path, dest pathloc.Path) error {
	if len(roots) == 0 {
		return &Error{Op: "flatten", Text: "no directories to flatten"}
	}
	if dest.IsZero() {
		return &Error{Op: "flatten", Text: "invalid destination"}
	}
	for _, p := range append([]pathloc.Path{dest}, roots...) {
		if p.Scheme() == pathloc.SchemeFileIndex {
			return &Error{Op: "flatten", Text: FlattenIndexRefusal}
		}
	}
	for _, root := range roots {
		if destStrictlyUnderRoot(dest, root) {
			return &Error{Op: "flatten", Text: "destination cannot be inside a selected directory"}
		}
	}
	return nil
}

// ExecuteFlatten moves every file and symlink under roots (recursive) or every immediate child of
// each root (non-recursive) to dest/<name> in a single streaming pass: each entry is listed and
// moved via moveOne, so nothing is enumerated up front. Conflicts go through resolver; an entry whose
// destination is the entry itself is left alone. Non-recursive children that are directories whose
// destination equals a flatten root are expanded to their children (recursively while the collision
// persists). Files and symlinks whose destination equals a root (e.g. root/root) cannot be moved
// while the root exists; they are parked as dest/<name>.flatten (or <name>.1.flatten, ... when
// taken), the roots are removed when removeEmpty leaves them empty, and the parked items are renamed
// to their final names. If a final path still exists the parked item is left in place and an error
// names it. With removeEmpty, each directory is removed right after its children are processed when
// nothing remains in it, roots included.
func ExecuteFlatten(ctx context.Context, roots []pathloc.Path, dest pathloc.Path, recursive, removeEmpty bool, opts Options, throttle ProgressEmitThrottle, progress ProgressCallback, resolver ConflictResolver, diskWait DiskWaitFunc) (int, int64, error) {
	if err := ValidateFlattenTarget(roots, dest); err != nil {
		return 0, 0, err
	}
	if err := ensureDir(ctx, "flatten", dest); err != nil {
		return 0, 0, err
	}
	w := &flattenWalk{
		roots: roots, dest: dest, recursive: recursive, removeEmpty: removeEmpty,
		moveRun: moveRun{opts: opts, throttle: throttle, progress: progress, resolver: resolver, diskWait: diskWait},
	}
	for i, root := range roots {
		w.opts.enterSource(int32(i))
		if err := w.walk(ctx, root); err != nil {
			return w.doneFiles, w.doneBytes, err
		}
	}
	err := w.finishDeferred(ctx)
	return w.doneFiles, w.doneBytes, err
}

type flattenWalk struct {
	roots                  []pathloc.Path
	dest                   pathloc.Path
	recursive, removeEmpty bool
	moveRun
	doneFiles int
	doneBytes int64
	deferred  []pathloc.Path
}

// dstFor is the flatten destination of child: dest is always a directory (ensureDir), so no
// per-entry Stat.
func (w *flattenWalk) dstFor(child pathloc.Path) (pathloc.Path, error) {
	return w.dest.Join(child.Base())
}

func (w *flattenWalk) isRoot(p pathloc.Path) bool {
	for _, root := range w.roots {
		if p.Equal(root) {
			return true
		}
	}
	return false
}

func (w *flattenWalk) walk(ctx context.Context, dir pathloc.Path) error {
	be, err := backendFor(dir)
	if err != nil {
		return err
	}
	entries, err := be.List(ctx, dir)
	if err != nil {
		return &Error{Op: "flatten", Text: fmt.Sprintf("list %q: %v", dir, err), Err: err}
	}
	for _, e := range entries {
		if e.Name == "." || e.Name == ".." {
			continue
		}
		if err := itemBoundaryErr(ctx); err != nil {
			return err
		}
		dst, err := w.dstFor(e.Loc)
		if err != nil {
			return err
		}
		collides := w.isRoot(dst)
		switch {
		case e.Type == fsbackend.EntryDirectory && (w.recursive || collides):
			if err := w.walk(ctx, e.Loc); err != nil {
				return err
			}
		case collides:
			w.deferred = append(w.deferred, e.Loc)
		default:
			w.doneFiles, w.doneBytes, err = w.moveAndCount(ctx, e.Loc, dst, w.dest, w.doneFiles, w.doneBytes)
			if err != nil {
				return err
			}
		}
	}
	if w.removeEmpty {
		_, err = removeDirIfEmpty(ctx, be, dir, "flatten")
	}
	return err
}

// removeDirIfEmpty removes dir when it holds nothing but dot entries. A directory that no longer
// exists counts as removed. op labels returned errors. Callers have usually just emptied dir, so it
// tries the (non-recursive) Remove first and lists dir only when that fails, to tell "not empty"
// (false, nil) from a real error without parsing backend-specific error codes.
func removeDirIfEmpty(ctx context.Context, be fsbackend.Backend, dir pathloc.Path, op string) (bool, error) {
	if dir.Scheme() == pathloc.SchemeFileIndex {
		// The index backend's Remove drops the directory's whole index tree whatever is on disk,
		// and its listing hides unindexed files: never decide "empty" from it.
		return false, nil
	}
	removeErr := rmdir(ctx, be, dir)
	if removeErr == nil {
		reportRemoved(ctx, dir, true)
		return true, nil
	}
	if isNotExist(removeErr) {
		return true, nil
	}
	entries, err := be.List(ctx, dir)
	if err != nil {
		if isNotExist(err) {
			return true, nil
		}
		return false, &Error{Op: op, Text: fmt.Sprintf("list %q: %v", dir, err), Err: err}
	}
	if !dirHasOnlyDotEntries(entries) {
		return false, nil
	}
	return false, &Error{Op: op, Text: fmt.Sprintf("remove empty directory %q: %v", dir, removeErr), Err: removeErr}
}

// rmdir removes the directory dir with the backend's directory-only call when it has one, so a file
// that took dir's place since it was listed is not deleted.
func rmdir(ctx context.Context, be fsbackend.Backend, dir pathloc.Path) error {
	if dr, ok := be.(fsbackend.DirRemover); ok {
		return dr.RemoveDir(ctx, dir)
	}
	return be.Remove(ctx, dir)
}

// finishDeferred parks each deferred item as dest/<name>.flatten, removes the directories that
// held them when they are now empty (up to and including the root), and renames the parked items to
// their final names.
func (w *flattenWalk) finishDeferred(ctx context.Context) error {
	type parked struct{ temp, final pathloc.Path }
	items := make([]parked, 0, len(w.deferred))
	for _, src := range w.deferred {
		be, err := backendFor(src)
		if err != nil {
			return err
		}
		final, err := ResolveDestinationCtx(ctx, src, w.dest)
		if err != nil {
			return err
		}
		temp, err := freeFlattenTemp(ctx, be, final)
		if err != nil {
			return err
		}
		if err := be.Rename(ctx, src, temp); err != nil {
			return &Error{Op: "flatten", Text: fmt.Sprintf("move %q aside: %v", src, err), Err: err}
		}
		reportRenamed(ctx, src, temp)
		items = append(items, parked{temp, final})
	}
	if w.removeEmpty {
		for _, src := range w.deferred {
			for dir := src.Parent(); ; dir = dir.Parent() {
				be, err := backendFor(dir)
				if err != nil {
					return err
				}
				removed, err := removeDirIfEmpty(ctx, be, dir, "flatten")
				if err != nil {
					return err
				}
				if !removed || w.isRoot(dir) {
					break
				}
			}
		}
	}
	for _, it := range items {
		be, err := backendFor(it.temp)
		if err != nil {
			return err
		}
		if _, err := be.Stat(ctx, it.final); err == nil {
			return &Error{Op: "flatten", Text: fmt.Sprintf("%q still exists; item left at %q", it.final, it.temp)}
		}
		if err := be.Rename(ctx, it.temp, it.final); err != nil {
			return &Error{Op: "flatten", Text: fmt.Sprintf("rename %q: %v", it.temp, err), Err: err}
		}
		reportRenamed(ctx, it.temp, it.final)
		w.doneFiles++
	}
	return nil
}

func destStrictlyUnderRoot(dest, root pathloc.Path) bool {
	if dest.Scheme() != root.Scheme() {
		return false
	}
	if dest.Equal(root) {
		return false
	}
	return dest.HasPrefix(root)
}

// freeFlattenTemp returns the first of <name>.flatten, <name>.1.flatten, ... that does not exist.
func freeFlattenTemp(ctx context.Context, be fsbackend.Backend, final pathloc.Path) (pathloc.Path, error) {
	for i := 0; ; i++ {
		name := final.Base() + ".flatten"
		if i > 0 {
			name = fmt.Sprintf("%s.%d.flatten", final.Base(), i)
		}
		temp, err := final.Parent().Join(name)
		if err != nil {
			return temp, err
		}
		if _, err := be.Stat(ctx, temp); err != nil {
			return temp, nil
		}
	}
}

// RemoveEmptyDirsUnder removes empty directories under each root (depth-first), including roots when
// empty. fileindex:// roots are skipped: cleanup never decides from the index what is empty on disk.
func RemoveEmptyDirsUnder(ctx context.Context, roots []pathloc.Path) error {
	for _, root := range skipIndexPaths(roots) {
		if err := removeEmptyDirsPostOrder(ctx, root); err != nil {
			return err
		}
	}
	return nil
}

func removeEmptyDirsPostOrder(ctx context.Context, dir pathloc.Path) error {
	be, err := backendFor(dir)
	if err != nil {
		return err
	}
	entries, err := be.List(ctx, dir)
	if err != nil {
		return &Error{Op: "flatten", Text: fmt.Sprintf("list %q: %v", dir, err), Err: err}
	}
	for _, e := range entries {
		if e.Name == "." || e.Name == ".." {
			continue
		}
		if e.Type != fsbackend.EntryDirectory {
			continue
		}
		if err := removeEmptyDirsPostOrder(ctx, e.Loc); err != nil {
			return err
		}
	}
	_, err = removeDirIfEmpty(ctx, be, dir, "flatten")
	return err
}

// EmptyDirRoots is where a cleanup of the directories that held deleted files starts: each of dirs,
// or its highest ancestor up to and including the stop directory holding it that would be empty
// too, with nested results dropped. A directory under no stop does not climb. removed holds the
// files about to be deleted (nil once they are gone), as in PreviewEmptyDirsUnder. Hand the result
// to PreviewEmptyDirsUnder and RemoveEmptyDirsUnder, so what is asked is what gets removed.
func EmptyDirRoots(ctx context.Context, dirs, stops []pathloc.Path, removed map[string]bool) ([]pathloc.Path, error) {
	removed = localRemovedPaths(removed)
	localStops := make([]pathloc.Path, len(stops))
	for i, s := range stops {
		localStops[i] = s.Local()
	}
	wouldEmpty := map[string]bool{} // siblings ask about the same ancestors
	var climbed []pathloc.Path
	seen := map[string]bool{}
	for _, dir := range skipIndexPaths(OnDiskPaths(dirs)) {
		stopAt := slices.IndexFunc(localStops, func(s pathloc.Path) bool { return pathloc.EqualOrUnder(s, dir) })
		for stopAt >= 0 && !dir.Equal(localStops[stopAt]) {
			up := dir.Parent()
			if up.Equal(dir) {
				break
			}
			key := up.String()
			empty, known := wouldEmpty[key]
			if !known {
				var err error
				if empty, err = dirWouldBeEmpty(ctx, up, removed); err != nil {
					return nil, err
				}
				wouldEmpty[key] = empty
			}
			if !empty {
				break
			}
			dir = up
		}
		if key := dir.String(); !seen[key] {
			seen[key] = true
			climbed = append(climbed, dir)
		}
	}
	out := climbed[:0]
	for _, dir := range climbed {
		nested := false
		for cur, up := dir, dir.Parent(); !up.Equal(cur) && !nested; cur, up = up, up.Parent() {
			nested = seen[up.String()]
		}
		if !nested {
			out = append(out, dir)
		}
	}
	return out, nil
}

// dirWouldBeEmpty reports whether dir holds only removed files and directories that would be
// empty themselves. It stops at the first entry that stays.
func dirWouldBeEmpty(ctx context.Context, dir pathloc.Path, removed map[string]bool) (bool, error) {
	be, err := backendFor(dir)
	if err != nil {
		return false, err
	}
	entries, err := be.List(ctx, dir)
	if err != nil {
		return false, &Error{Op: "flatten", Text: fmt.Sprintf("list %q: %v", dir, err), Err: err}
	}
	for _, e := range entries {
		if e.Name == "." || e.Name == ".." {
			continue
		}
		if e.Type != fsbackend.EntryDirectory {
			if !removed[e.Loc.String()] {
				return false, nil
			}
			continue
		}
		empty, err := dirWouldBeEmpty(ctx, e.Loc, removed)
		if err != nil || !empty {
			return false, err
		}
	}
	return true, nil
}

// localRemovedPaths maps removed's fileindex:// keys to their paths on disk, where cleanup runs.
func localRemovedPaths(removed map[string]bool) map[string]bool {
	local := make(map[string]bool, len(removed))
	for k := range removed {
		if loc, err := pathloc.Parse(k); err == nil {
			k = loc.Local().String()
		}
		local[k] = true
	}
	return local
}

// PreviewEmptyDirsUnder dry-runs RemoveEmptyDirsUnder: it reports which
// directories under each root would be removed if the paths in removed were
// deleted first, without touching the filesystem. removed keys are
// pathloc.Path.String() values of files about to be deleted.
func PreviewEmptyDirsUnder(ctx context.Context, roots []pathloc.Path, removed map[string]bool) ([]pathloc.Path, error) {
	var out []pathloc.Path
	// fileindex:// roots and removed paths are previewed on disk, as the cleanup will run there.
	removed = localRemovedPaths(removed)
	for _, root := range skipIndexPaths(OnDiskPaths(roots)) {
		if _, err := previewEmptyDirsPostOrder(ctx, root, removed, &out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func previewEmptyDirsPostOrder(ctx context.Context, dir pathloc.Path, removed map[string]bool, out *[]pathloc.Path) (bool, error) {
	be, err := backendFor(dir)
	if err != nil {
		return false, err
	}
	entries, err := be.List(ctx, dir)
	if err != nil {
		return false, &Error{Op: "flatten", Text: fmt.Sprintf("list %q: %v", dir, err), Err: err}
	}
	empty := true
	for _, e := range entries {
		if e.Name == "." || e.Name == ".." {
			continue
		}
		if e.Type == fsbackend.EntryDirectory {
			childEmpty, err := previewEmptyDirsPostOrder(ctx, e.Loc, removed, out)
			if err != nil {
				return false, err
			}
			if !childEmpty {
				empty = false
			}
			continue
		}
		if !removed[e.Loc.String()] {
			empty = false
		}
	}
	if empty {
		*out = append(*out, dir)
	}
	return empty, nil
}

func dirHasOnlyDotEntries(entries []fsbackend.Entry) bool {
	for _, e := range entries {
		if e.Name == "." || e.Name == ".." {
			continue
		}
		return false
	}
	return true
}

// DanglingDirsAfter reports directories left empty by removing sources (e.g. after a
// move or delete job completes): starting from each source's parent, it climbs upward
// while every remaining entry in the directory is itself a qualifying (already-empty
// or fully-emptied-below) directory, stopping at the first ancestor with any other
// content. It never climbs above the deepest of stops holding the parent (the stop itself
// can qualify), and a parent under no stop does not climb. Only the topmost directory of each emptied chain
// is returned (removing it recursively covers the rest and avoids re-prompting for the
// children next time). Nonexistent parents (already removed as part of the operation)
// are skipped rather than treated as an error; unexpected listing failures on parents
// that do exist are still returned, matching RemoveEmptyDirsUnder's error style.
func DanglingDirsAfter(ctx context.Context, sources, stops []pathloc.Path) ([]pathloc.Path, error) {
	candidates := make(map[string]bool)
	var order []pathloc.Path
	for _, parent := range skipIndexPaths(uniqueParentDirs(sources)) {
		if err := climbDanglingChain(ctx, parent, deepestStop(stops, parent), candidates, &order); err != nil {
			return nil, err
		}
	}
	var out []pathloc.Path
	for _, c := range order {
		if !candidates[c.Parent().String()] {
			out = append(out, c)
		}
	}
	return out, nil
}

// skipIndexPaths drops fileindex:// paths, which cleanup never translates or walks.
func skipIndexPaths(paths []pathloc.Path) []pathloc.Path {
	out := make([]pathloc.Path, 0, len(paths))
	for _, p := range paths {
		if p.Scheme() != pathloc.SchemeFileIndex {
			out = append(out, p)
		}
	}
	return out
}

// uniqueParentDirs returns each path's parent directory, first-seen order, deduplicated.
func uniqueParentDirs(paths []pathloc.Path) []pathloc.Path {
	seen := make(map[string]bool, len(paths))
	out := make([]pathloc.Path, 0, len(paths))
	for _, p := range paths {
		parent := p.Parent()
		key := parent.String()
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, parent)
	}
	return out
}

// deepestStop is the deepest of stops that dir is equal to or under, or the zero Path.
func deepestStop(stops []pathloc.Path, dir pathloc.Path) pathloc.Path {
	var best pathloc.Path
	for _, s := range stops {
		if pathloc.EqualOrUnder(s, dir) && (best.IsZero() || pathloc.EqualOrUnder(best, s)) {
			best = s
		}
	}
	return best
}

// climbDanglingChain walks dir upward, marking it and each qualifying ancestor as a
// candidate, until an ancestor has non-candidate content, the chain merges into an
// already-processed candidate, dir is stop (or there is no stop: dir alone is checked), or
// dir is the filesystem root (Parent() == dir).
func climbDanglingChain(ctx context.Context, dir, stop pathloc.Path, candidates map[string]bool, order *[]pathloc.Path) error {
	for {
		if candidates[dir.String()] {
			return nil
		}
		be, err := backendFor(dir)
		if err != nil {
			return nil
		}
		entries, err := be.List(ctx, dir)
		if err != nil {
			// errors.Is, not os.IsNotExist: localfs.ListDir wraps the cause with %w.
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return &Error{Op: "dangling-dirs", Text: fmt.Sprintf("list %q: %v", dir, err), Err: err}
		}
		for _, e := range entries {
			if e.Name == "." || e.Name == ".." {
				continue
			}
			if e.Type != fsbackend.EntryDirectory || !candidates[e.Loc.String()] {
				return nil
			}
		}
		candidates[dir.String()] = true
		*order = append(*order, dir)
		if stop.IsZero() || dir.Equal(stop) {
			return nil
		}
		parent := dir.Parent()
		if parent.Equal(dir) {
			return nil
		}
		dir = parent
	}
}
