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
// ponytail: one stat at a time; a worker pool if slow network copies make this drag.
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
	outside := map[string][]string{} // directory -> names
	for _, g := range groups {
		in, out := splitLocations(g.Locations, prefixes)
		if len(in) == 0 || len(out) == 0 {
			continue
		}
		for _, p := range in {
			if recorded[p].Size > 0 {
				copies[p] = out
			}
		}
		for _, p := range out {
			dir := filepath.Dir(p)
			outside[dir] = append(outside[dir], filepath.Base(p))
		}
	}
	done, total := 0, len(copies)
	for _, names := range outside {
		total += len(names)
	}
	step := func() error {
		progress(done, total)
		done++
		return ctx.Err()
	}
	lister, err := d.NewDirLister()
	if err != nil {
		return res, err
	}
	defer lister.Close()
	onDisk := map[string]os.FileInfo{}
	for _, dir := range slices.Sorted(maps.Keys(outside)) {
		files, err := lister.Files(dir)
		if err != nil {
			return res, err
		}
		for _, name := range outside[dir] {
			path := filepath.Join(dir, name)
			if err := step(); err != nil {
				return res, err
			}
			if info, err := os.Lstat(path); err == nil && unchangedFile(info, files[name]) {
				onDisk[path] = info
			}
		}
	}
	for _, path := range slices.Sorted(maps.Keys(copies)) {
		if err := step(); err != nil {
			return res, err
		}
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue // nothing left to lose
		}
		e := recorded[path]
		if err == nil && unchangedFile(info, e.Recorded()) && slices.ContainsFunc(copies[path], func(c string) bool {
			other, ok := onDisk[c]
			return ok && !os.SameFile(info, other)
		}) {
			res.Verified++
			continue
		}
		res.Missing = append(res.Missing, db.Found{Name: filepath.Base(path), Path: path, Size: e.Size, Mtime: e.Mtime, Hashed: e.Hashed})
	}
	return res, nil
}

// unchangedFile reports whether the file on disk is the one the index hashed.
func unchangedFile(info os.FileInfo, rec db.Recorded) bool {
	return info.Mode().IsRegular() && rec.Unchanged(info.Size(), info.ModTime())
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
