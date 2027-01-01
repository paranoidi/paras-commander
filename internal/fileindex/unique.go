package fileindex

import (
	"cmp"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/paranoidi/fileindex/db"
)

// UniqueResult is the outcome of UniqueFiles.
type UniqueResult struct {
	// Files are the listed files, sorted by path.
	Files []db.Found
	// Copied are the files left out of Files, for VerifyCopies.
	Copied []CopiedFile
	// Unverified holds the Files paths whose copies cannot be ruled out yet: not fully hashed, or
	// with a potential duplicate outside the scope.
	Unverified map[string]bool
	// NotIndexed are the scope directories the index does not know.
	NotIndexed []string
	// ToHash are the files whose full hash would settle Unverified: the listed files without one,
	// and the only fast-hashed members of their potential sets, wherever those are.
	ToHash []string
	// Checked and CheckedBytes are the indexed files compared, listed or not; Empty is how many
	// empty ones were skipped.
	Checked      int
	CheckedBytes int64
	Empty        int
}

// CopiedFile is a file with a confirmed copy outside the scope, and the paths of those copies.
type CopiedFile struct {
	db.Found
	Copies []string
}

// UniqueFiles lists the indexed files under the scope directories that have no confirmed copy
// outside them. Copies inside the scope do not count, so a file copied only within it is listed
// with all its copies. A file is left out only on a full-hash match (for a JPEG, the metadata-free
// one the Copies column uses); a file that cannot be ruled out is listed as Unverified. Empty files
// are skipped: all of them share one content, and their copies are not tracked. Nothing on disk
// is read.
func (x *Index) UniqueFiles(scope []string) (UniqueResult, error) {
	var res UniqueResult
	d, err := x.DB()
	if err != nil {
		return res, err
	}
	var found, prefixes []string
	for _, dir := range scope {
		host, err := IndexPath(dir)
		if err != nil {
			return res, err
		}
		ok, err := d.IsDir(host)
		if err != nil {
			return res, err
		}
		if !ok {
			res.NotIndexed = append(res.NotIndexed, dir)
			continue
		}
		found = append(found, host)
		prefixes = append(prefixes, dirPrefix(host))
	}
	if len(found) == 0 { // a nil scope would mean the whole index
		return res, nil
	}
	var entries []db.Entry
	for _, host := range found {
		under, err := d.FilesUnder(host, true)
		if err != nil {
			return res, err
		}
		entries = append(entries, under...)
	}
	confirmed, err := d.Duplicates(found, false)
	if err != nil {
		return res, err
	}
	potential, err := d.PotentialDuplicates(found, false)
	if err != nil {
		return res, err
	}
	confirmedCopies := copiesOutside(confirmed, prefixes)
	possibleCopies := copiesOutside(potential, prefixes)
	res.Unverified = map[string]bool{}
	seen := make(map[string]bool, len(entries))
	toHash := map[string]bool{}
	for _, g := range potential {
		if hasLocationOutside(g, prefixes) {
			for _, p := range g.Unverified {
				toHash[p] = true
			}
		}
	}
	for _, e := range entries {
		if seen[e.Path] {
			continue
		}
		seen[e.Path] = true
		if e.Size == 0 {
			res.Empty++
			continue
		}
		res.Checked++
		res.CheckedBytes += e.Size
		file := db.Found{Name: filepath.Base(e.Path), Path: e.Path, Size: e.Size, Mtime: e.Mtime, Hashed: e.Hashed}
		if copies := confirmedCopies[e.Path]; len(copies) > 0 {
			res.Copied = append(res.Copied, CopiedFile{Found: file, Copies: copies})
			continue
		}
		res.Files = append(res.Files, file)
		if !e.Hashed || len(possibleCopies[e.Path]) > 0 {
			res.Unverified[e.Path] = true
		}
		if !e.Hashed {
			toHash[e.Path] = true
		}
	}
	res.ToHash = slices.Sorted(maps.Keys(toHash))
	slices.SortFunc(res.Files, func(a, b db.Found) int { return cmp.Compare(a.Path, b.Path) })
	slices.SortFunc(res.Copied, func(a, b CopiedFile) int { return cmp.Compare(a.Path, b.Path) })
	return res, nil
}

// copiesOutside maps each location of the groups to the locations of its group under none of
// prefixes; groups without one are left out.
func copiesOutside(groups []db.DupGroup, prefixes []string) map[string][]string {
	copies := map[string][]string{}
	for _, g := range groups {
		_, out := splitLocations(g.Locations, prefixes)
		if len(out) == 0 {
			continue
		}
		for _, p := range g.Locations {
			copies[p] = out
		}
	}
	return copies
}

// hasLocationOutside reports whether a location of g is under none of prefixes.
func hasLocationOutside(g db.DupGroup, prefixes []string) bool {
	return slices.ContainsFunc(g.Locations, func(p string) bool { return !underAnyPrefix(p, prefixes) })
}

func underAnyPrefix(path string, prefixes []string) bool {
	return slices.ContainsFunc(prefixes, func(prefix string) bool { return strings.HasPrefix(path, prefix) })
}

// dirPrefix is the prefix of every path below the directory host.
func dirPrefix(host string) string {
	return strings.TrimSuffix(host, "/") + "/"
}
