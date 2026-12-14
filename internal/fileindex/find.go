package fileindex

import (
	"context"
	"path/filepath"
	"slices"
	"strings"

	"github.com/paranoidi/fileindex/db"
	"github.com/paranoidi/paras-commander/internal/findcrit"
)

// FindQuery is one find-in-index search. Mode says how Text is read: Terms (the default) and
// Pattern match basenames of files and directories, ignoring case; Boolean is an FTS5 query on
// file names (files only).
type FindQuery struct {
	Text      string
	Mode      findcrit.IndexMode
	OnlyDirs  bool
	OnlyFiles bool
	// Roots, when set, are searched instead of the root Find is given; depth and hidden checks
	// stay relative to that root.
	Roots []string
	// MaxDepth limits results to this many path segments below the root (0 = unlimited).
	MaxDepth int
	// IncludeHidden keeps results with a dot-prefixed path component below the root.
	IncludeHidden bool
}

// Find searches the index under the host directory root (the whole index for "/" without Roots)
// and returns at most limit results (limit <= 0: all), files and directories merged by name, with
// truncated set when more matched. A FTS5 syntax error comes back as err, and so does a cancelled
// ctx (as ctx.Err()).
//
// fileindex runs the search (db.DB.Search); this adapter parses Text into name terms and keeps the
// depth and hidden filters relative to root.
func (x *Index) Find(ctx context.Context, root string, q FindQuery, limit int) (found []db.Found, truncated bool, err error) {
	d, err := x.DB()
	if err != nil {
		return nil, false, err
	}
	var terms termGroups
	switch q.Mode {
	case findcrit.IndexTerms:
		terms = parseTerms(q.Text)
	case findcrit.IndexPattern:
		terms = patternTerms(q.Text)
	}
	if q.Mode != findcrit.IndexBoolean && len(terms) == 0 {
		return nil, false, nil
	}
	scopes := q.Roots
	if len(scopes) == 0 {
		scopes = []string{root}
	}
	sq := db.SearchQuery{
		Groups:        terms,
		Scopes:        scopes,
		Files:         !q.OnlyDirs,
		Dirs:          !q.OnlyFiles,
		IncludeHidden: q.IncludeHidden,
		Keep:          func(path string) bool { return q.keep(root, path) },
		Limit:         limit,
	}
	if q.Mode == findcrit.IndexBoolean {
		sq.FTS = q.Text
	}
	return d.Search(ctx, sq)
}

// keep reports whether path passes the depth limit and the hidden filter, both read from the
// path below root.
func (q FindQuery) keep(root, path string) bool {
	if q.MaxDepth <= 0 && q.IncludeHidden {
		return true
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		rel = path
	}
	parts := strings.Split(rel, string(filepath.Separator))
	if q.MaxDepth > 0 && len(parts) > q.MaxDepth {
		return false
	}
	return q.IncludeHidden || !slices.ContainsFunc(parts, func(p string) bool { return strings.HasPrefix(p, ".") })
}

// CopiesState says what the index knows about a file's copies.
type CopiesState int

const (
	// CopiesNotIndexed: the path is not in the index.
	CopiesNotIndexed CopiesState = iota
	// CopiesNotHashed: the path is indexed but has no full hash yet (a fast scan or an
	// unfinished scan), so its copies are unknown.
	CopiesNotHashed
	// CopiesHashed: the path is fully hashed; the returned list holds its copies.
	CopiesHashed
	// CopiesEmpty: the path is an empty file. All empty files share one content, so they are
	// not listed as copies of each other.
	CopiesEmpty
)

// CopyFile is one indexed copy of a file: its host path and size.
type CopyFile struct {
	Path string
	Size int64
}

// OtherCopies lists the indexed files with the same content as the file at path (a host path,
// resolved like the index records it), sorted by path, without path itself. A JPEG also matches the
// files that differ from it only in metadata, as the Copies column counts them. The list is
// only meaningful for CopiesHashed.
func (x *Index) OtherCopies(path string) ([]CopyFile, CopiesState, error) {
	d, err := x.DB()
	if err != nil {
		return nil, CopiesNotIndexed, err
	}
	host, err := IndexPath(path)
	if err != nil {
		return nil, CopiesNotIndexed, err
	}
	rec, found, err := d.FileInfo(host)
	if err != nil {
		return nil, CopiesNotIndexed, err
	}
	if !found {
		return nil, CopiesNotIndexed, nil
	}
	if rec.Size == 0 {
		return nil, CopiesEmpty, nil
	}
	if !rec.Hashed {
		return nil, CopiesNotHashed, nil
	}
	matches, err := d.FindByHash(rec.SHA256)
	if err != nil {
		return nil, CopiesHashed, err
	}
	for _, m := range matches {
		if m.Path == host && m.NoExifJPEG != "" {
			more, err := d.FindByHash(m.NoExifJPEG)
			if err != nil {
				return nil, CopiesHashed, err
			}
			matches = append(matches, more...)
			break
		}
	}
	seen := map[string]bool{host: true}
	var out []CopyFile
	for _, m := range matches {
		if !seen[m.Path] {
			seen[m.Path] = true
			out = append(out, CopyFile{Path: m.Path, Size: m.Size})
		}
	}
	slices.SortFunc(out, func(a, b CopyFile) int { return strings.Compare(a.Path, b.Path) })
	return out, CopiesHashed, nil
}
