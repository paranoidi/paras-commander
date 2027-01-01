package fileindex

import (
	"cmp"
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/paranoidi/fileindex/db"
)

// VerifyCopies checks on disk what UniqueFiles takes from the index: that each of its Copied files
// still has a copy outside the scope. It returns those with none found, in the order of copied. A
// copy counts when it is a regular file with the size and mtime it was hashed at, and not the same
// file reached by another path (a symlinked directory, a bind mount, a hard link). A file that
// changed since it was hashed has no known copy; one that is gone is skipped. Contents are not read
// and the index is not changed, so an unmounted backup loses nothing. progress gets the files
// checked so far, before each one.
func (x *Index) VerifyCopies(ctx context.Context, copied []CopiedFile, progress func(done, total int)) (missing []CopiedFile, err error) {
	d, err := x.DB()
	if err != nil {
		return nil, err
	}
	check := map[string]bool{}
	for _, c := range copied {
		check[c.Path] = true
		for _, p := range c.Copies {
			check[p] = true
		}
	}
	disk, err := statIndexed(ctx, d, check, progress)
	if err != nil {
		return nil, err
	}
	for _, c := range copied {
		f := disk[c.Path]
		backed := slices.ContainsFunc(c.Copies, func(p string) bool { return f.hashed && disk[p].hashed && !f.sameFile(disk[p]) })
		if !f.gone && !backed { // a gone one has nothing left to lose
			missing = append(missing, c)
		}
	}
	return missing, nil
}

// diskFile is what the disk holds for an indexed path.
type diskFile struct {
	info os.FileInfo
	// gone: nothing is there. same: a regular file with the recorded size and mtime. hashed: same,
	// and the index has its full hash, so its content is the one the index knows.
	gone, same, hashed bool
}

// sameFile reports whether f and other are one file under two paths.
func (f diskFile) sameFile(other diskFile) bool {
	return f.info != nil && other.info != nil && os.SameFile(f.info, other.info)
}

// statIndexed compares the indexed files at paths with the disk. progress gets the files checked so
// far, before each one.
// ponytail: one stat at a time; a worker pool if slow network copies make this drag.
func statIndexed(ctx context.Context, d *db.DB, paths map[string]bool, progress func(done, total int)) (map[string]diskFile, error) {
	lister, err := d.NewDirLister()
	if err != nil {
		return nil, err
	}
	defer lister.Close()
	out := make(map[string]diskFile, len(paths))
	// By directory first: in plain path order a directory's files interleave with its
	// subdirectories, and its records would load again after each.
	sorted := slices.SortedFunc(maps.Keys(paths), func(a, b string) int {
		return cmp.Or(cmp.Compare(filepath.Dir(a), filepath.Dir(b)), cmp.Compare(a, b))
	})
	dir, files := "", map[string]db.Recorded(nil)
	for i, path := range sorted {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		progress(i, len(paths))
		if parent := filepath.Dir(path); parent != dir {
			if files, err = lister.Files(parent); err != nil {
				return nil, err
			}
			dir = parent
		}
		info, err := os.Lstat(path)
		if err != nil {
			out[path] = diskFile{gone: os.IsNotExist(err)}
			continue
		}
		rec := files[filepath.Base(path)]
		same := info.Mode().IsRegular() && rec.Same(info.Size(), info.ModTime())
		out[path] = diskFile{info: info, same: same, hashed: same && rec.Hashed}
	}
	return out, nil
}

func splitLocations(paths, prefixes []string) (in, out []string) {
	for _, p := range paths {
		if underAnyPrefix(p, prefixes) {
			in = append(in, p)
		} else {
			out = append(out, p)
		}
	}
	return in, out
}
