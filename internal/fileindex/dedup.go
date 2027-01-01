package fileindex

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"slices"
	"strings"

	"github.com/paranoidi/fileindex/db"
	"github.com/paranoidi/paras-commander/internal/compare"
	"github.com/paranoidi/paras-commander/internal/pathloc"
)

// DedupFiles lists every indexed file under root with its content hash (the
// metadata-free hash for JPEGs, else SHA-256), keyed by Rel. Nothing on
// disk is read. Files in a potential duplicate set (same size and sample hash, at
// least one only fast-hashed) carry FileRecord.Potential. Other entries without a
// valid hash are skipped.
func (x *Index) DedupFiles(ctx context.Context, root pathloc.Path) ([]compare.FileRecord, map[string][32]byte, error) {
	host, err := pathloc.IndexHostPath(root)
	if err != nil {
		return nil, nil, err
	}
	d, err := x.DB()
	if err != nil {
		return nil, nil, err
	}
	found, err := d.IsDir(host)
	if err != nil {
		return nil, nil, err
	}
	if !found { // the index records real paths: retry through symlinks (a gone directory stays as is)
		if real, rerr := db.Resolve(host); rerr == nil && real != host {
			host = real
			found, err = d.IsDir(host)
		}
	}
	if err != nil || !found {
		return nil, nil, err
	}
	entries, err := d.FilesUnder(host, true)
	if err != nil {
		return nil, nil, err
	}
	potential, err := potentialKeys(d, entries)
	if err != nil {
		return nil, nil, err
	}
	var files []compare.FileRecord
	hashes := make(map[string][32]byte, len(entries))
	for i, e := range entries {
		if i%1024 == 0 && ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		b, err := hex.DecodeString(e.Content)
		valid := err == nil && len(b) == 32
		key, isPotential := potential[e.Path]
		if !valid && !isPotential {
			continue
		}
		abs, err := pathloc.FileIndex(e.Path)
		if err != nil {
			continue
		}
		rel := filepath.ToSlash(strings.TrimPrefix(e.Path, strings.TrimSuffix(host, "/")+"/"))
		files = append(files, compare.FileRecord{Abs: abs, Rel: rel, Size: e.Size, Potential: key})
		if valid {
			hashes[rel] = [32]byte(b)
		}
	}
	return files, hashes, nil
}

// DedupOutside lists the files under dir (a host path) that also have a copy somewhere else in
// the index, with every member of those groups, so the dedup view answers "is this safe to delete
// because it exists elsewhere?". Groups entirely inside or entirely outside dir are left out.
// Records are relative to the index root (Rel has no leading "/"). A group with a fast-hashed
// member carries FileRecord.Potential and no hashes entry; a confirmed group's hashes entry is a
// key derived from its Locations, which only needs to be a stable group identity.
//
// The groups are checked on disk first, because the view deletes from them: a member counts only as
// statIndexed's same file, and a member outside dir only if it is not a member inside under another
// path. A group with no member left on either side is dropped; unbacked is how many files on disk
// under dir that leaves out. progress gets the files checked so far, before each one.
// ponytail: JPEG copies differing in metadata all show the group's smallest size, because DupGroup
// carries no per-file size; upgrade path is a per-location size from the library.
func (x *Index) DedupOutside(ctx context.Context, dir string, progress func(done, total int)) (files []compare.FileRecord, hashes map[string][32]byte, unbacked int, err error) {
	host, err := IndexPath(dir)
	if err != nil {
		return nil, nil, 0, err
	}
	d, err := x.DB()
	if err != nil {
		return nil, nil, 0, err
	}
	found, err := d.IsDir(host)
	if err != nil || !found { // the index root has nothing outside it
		return nil, nil, 0, err
	}
	prefixes := []string{dirPrefix(host)}
	// spans reports whether g has a member inside dir and one outside it.
	spans := func(g db.DupGroup) bool {
		in := slices.ContainsFunc(g.Locations, func(p string) bool { return underAnyPrefix(p, prefixes) })
		return in && hasLocationOutside(g, prefixes)
	}
	potential, err := d.PotentialDuplicates([]string{host}, false)
	if err != nil {
		return nil, nil, 0, err
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, 0, err
	}
	confirmed, err := d.Duplicates([]string{host}, false)
	if err != nil {
		return nil, nil, 0, err
	}
	check := map[string]bool{}
	for _, g := range slices.Concat(potential, confirmed) {
		if spans(g) {
			for _, p := range g.Locations {
				check[p] = true
			}
		}
	}
	disk, err := statIndexed(ctx, d, check, progress)
	if err != nil {
		return nil, nil, 0, err
	}
	hashes = map[string][32]byte{}
	seen := map[string]bool{}
	add := func(g db.DupGroup, path string, key [32]byte, isPotential bool) {
		abs, err := pathloc.FileIndex(path)
		if err != nil {
			return
		}
		rel := strings.TrimPrefix(path, "/")
		rec := compare.FileRecord{Abs: abs, Rel: rel, Size: g.Size}
		if isPotential {
			rec.Potential = key
		} else {
			hashes[rel] = key
		}
		files = append(files, rec)
		seen[path] = true
	}
	for i, g := range potential {
		if i%256 == 0 && ctx.Err() != nil {
			return nil, nil, 0, ctx.Err()
		}
		if !spans(g) {
			continue
		}
		g = groupOnDisk(g, prefixes, func(p string) (diskFile, bool) { return disk[p], disk[p].same })
		if len(g.Unverified) == 0 || !spans(g) {
			continue
		}
		key := sha256.Sum256([]byte(strings.Join(g.Locations, "\x00")))
		for _, p := range g.Locations {
			add(g, p, key, true)
		}
	}
	for i, g := range confirmed {
		if i%256 == 0 && ctx.Err() != nil {
			return nil, nil, 0, ctx.Err()
		}
		if !spans(g) {
			continue
		}
		g = groupOnDisk(g, prefixes, func(p string) (diskFile, bool) { return disk[p], disk[p].hashed })
		if !spans(g) {
			continue
		}
		key := sha256.Sum256([]byte(strings.Join(g.Locations, "\x00")))
		for _, p := range g.Locations {
			if !seen[p] { // a fully hashed member of a potential set stays in that set
				add(g, p, key, false)
			}
		}
	}
	for p := range check {
		if underAnyPrefix(p, prefixes) && !seen[p] && !disk[p].gone {
			unbacked++
		}
	}
	return files, hashes, unbacked, nil
}

// groupOnDisk is g without the members ok refuses and without the members outside prefixes that are
// a member inside under another path: deleting one would delete the other.
func groupOnDisk(g db.DupGroup, prefixes []string, ok func(path string) (diskFile, bool)) db.DupGroup {
	in, out := splitLocations(g.Locations, prefixes)
	drop := map[string]bool{}
	var inside []diskFile
	for _, p := range in {
		f, good := ok(p)
		if drop[p] = !good; good {
			inside = append(inside, f)
		}
	}
	for _, p := range out {
		f, good := ok(p)
		drop[p] = !good || slices.ContainsFunc(inside, f.sameFile)
	}
	dropped := func(p string) bool { return drop[p] }
	g.Locations = slices.DeleteFunc(slices.Clone(g.Locations), dropped)
	g.Unverified = slices.DeleteFunc(slices.Clone(g.Unverified), dropped)
	return g
}

// potentialKeys maps the entries in a potential duplicate set to that set's key. A set needs two
// entries with at least one only fast-hashed: without one, full hashes already decide it.
// ponytail: a fully hashed member leaves its confirmed group for the potential set, so a JPEG
// copy of another size (same metadata-free hash) can drop out until a full scan settles it.
func potentialKeys(d *db.DB, entries []db.Entry) (map[string][32]byte, error) {
	groups, err := d.PotentialDuplicates(nil, false)
	if err != nil || len(groups) == 0 {
		return nil, err
	}
	inScope := make(map[string]bool, len(entries))
	for _, e := range entries {
		inScope[e.Path] = true
	}
	keys := map[string][32]byte{}
	for _, g := range groups {
		isIn := func(p string) bool { return inScope[p] }
		if !slices.ContainsFunc(g.Unverified, isIn) {
			continue
		}
		members := slices.DeleteFunc(slices.Clone(g.Locations), func(p string) bool { return !isIn(p) })
		if len(members) < 2 {
			continue
		}
		key := sha256.Sum256([]byte(strings.Join(g.Locations, "\x00")))
		for _, p := range members {
			keys[p] = key
		}
	}
	return keys, nil
}
