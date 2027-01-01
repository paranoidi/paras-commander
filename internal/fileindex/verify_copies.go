package fileindex

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/paranoidi/fileindex/db"
)

// CopyCheck is the outcome of VerifyCopies.
type CopyCheck struct {
	// Verified is how many files have a copy outside the scope on disk.
	Verified int
	// Missing are the files the index has a copy of outside the scope, with none found on disk,
	// sorted by path.
	Missing []db.Found
}

// VerifyCopies checks on disk what UniqueFiles takes from the index: that each file left out of its
// list still has a copy outside scope. A copy counts when it is a regular file with the size and
// mtime it was hashed at, and not the same file reached by another path (a symlinked directory, a
// bind mount, a hard link). A file under scope that changed since it was hashed has no known copy;
// one that is gone is skipped. Contents are not read and the index is not changed, so an unmounted
// backup loses nothing. progress gets the files checked so far, before each one.
func (x *Index) VerifyCopies(ctx context.Context, scope []string, progress func(done, total int)) (CopyCheck, error) {
	var res CopyCheck
	d, err := x.DB()
	if err != nil {
		return res, err
	}
	hosts := make([]string, 0, len(scope)) // never nil: a nil scope is the whole index
	var prefixes []string
	recorded := map[string]db.Entry{}
	for _, dir := range scope {
		host, err := IndexPath(dir)
		if err != nil {
			return res, err
		}
		entries, err := d.FilesUnder(host, true)
		if err != nil {
			return res, err
		}
		for _, e := range entries {
			recorded[e.Path] = e
		}
		hosts, prefixes = append(hosts, host), append(prefixes, dirPrefix(host))
	}
	groups, err := d.Duplicates(hosts, false)
	if err != nil {
		return res, err
	}
	// copies are the outside locations of each file under scope.
	copies := map[string][]string{}
	check := map[string]bool{}
	for _, g := range groups {
		in, out := splitLocations(g.Locations, prefixes)
		if len(in) == 0 || len(out) == 0 {
			continue
		}
		for _, p := range in {
			if recorded[p].Size > 0 {
				copies[p], check[p] = out, true
			}
		}
		for _, p := range out {
			check[p] = true
		}
	}
	disk, err := statIndexed(ctx, d, check, progress)
	if err != nil {
		return res, err
	}
	for _, path := range slices.Sorted(maps.Keys(copies)) {
		f, e := disk[path], recorded[path]
		switch {
		case f.gone: // nothing left to lose
		case slices.ContainsFunc(copies[path], func(c string) bool { return f.hashed && disk[c].hashed && !f.sameFile(disk[c]) }):
			res.Verified++
		default:
			res.Missing = append(res.Missing, db.Found{Name: filepath.Base(path), Path: path, Size: e.Size, Mtime: e.Mtime, Hashed: e.Hashed})
		}
	}
	return res, nil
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
	dir, files := "", map[string]db.Recorded(nil)
	for i, path := range slices.Sorted(maps.Keys(paths)) {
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
