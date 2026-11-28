package fileindex

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/paranoidi/fileindex/db"
	"github.com/paranoidi/fileindex/scan"
	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/metacmds"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/primitive"
)

// Fileindex column provider names (meta entry names, as [fileindex].default_columns lists them).
const (
	StatusColumn    = "fileindex.status"
	TagsColumn      = config.FileIndexTagsColumn
	CopiesColumn    = "fileindex.copies"
	FirstSeenColumn = "fileindex.first-seen"
	LastSeenColumn  = "fileindex.last-seen"
	TreeFilesColumn = "fileindex.tree-files"
	HashColumn      = "fileindex.hash"
	DirectoryColumn = config.FileIndexDirectoryColumn
)

// Index status values shown by the status column and the browse-with overlay (localfs.IndexStatus*).
const (
	StatusIndexed   = localfs.IndexStatusIndexed
	StatusChanged   = localfs.IndexStatusChanged
	StatusUnhashed  = localfs.IndexStatusUnhashed
	StatusNew       = localfs.IndexStatusNew
	StatusMissing   = localfs.IndexStatusMissing
	StatusExcluded  = localfs.IndexStatusExcluded
	StatusTagged    = localfs.IndexStatusTagged
	StatusDiffers   = localfs.IndexStatusDiffers
	StatusUnchecked = localfs.IndexStatusUnchecked
)

// hashCells is how many hex digits the hash column shows.
const hashCells = 12

// columnValues computes one fileindex column for a listing: host is the listing's directory as
// the index stores it, onDisk whether entries come from the disk (a local panel) rather than
// from the index (a fileindex:// panel). It returns cell text keyed by entry name.
type columnValues func(ctx context.Context, d *db.DB, host string, entries []localfs.Entry, onDisk bool) (map[string]string, error)

// Providers returns the fileindex column providers in picker (and left-to-right) order, listed
// in the meta picker's Fileindex section while the index opens.
func (x *Index) Providers() []*metacmds.Provider {
	cols := []struct {
		name, title string
		values      columnValues
		alerts      panel.MetaAlerts
	}{
		{name: StatusColumn, title: "Status", values: x.statusValues},
		// Before Tags: a narrow panel drops the last columns first, and in a flat tag view the
		// directory tells rows apart while the query already names the tags.
		{name: DirectoryColumn, title: "Directory", values: x.directoryValues},
		{name: TagsColumn, title: "Tags", values: tagValues},
		{name: CopiesColumn, title: "Copies", values: byName(copiesQuery, copiesCell), alerts: copiesAlerts()},
		{name: FirstSeenColumn, title: "First seen", values: byName(timestampQuery("created_at"), formatTimestamp)},
		{name: LastSeenColumn, title: "Last seen", values: byName(timestampQuery("last_seen"), formatTimestamp)},
		{name: TreeFilesColumn, title: "Tree files", values: treeFilesValues},
		{name: HashColumn, title: "Hash", values: byName(hashQuery, func(h string) string { return h[:min(len(h), hashCells)] })},
	}
	out := make([]*metacmds.Provider, len(cols))
	for i, c := range cols {
		out[i] = x.provider(c.name, c.title, config.FileIndexColumnOrder+i, c.values)
		out[i].Alerts = c.alerts
	}
	return out
}

// directoryValues shows the listing's own directory on every row: with ~ for home and, to fit the
// meta column width, the earlier names abbreviated so the last ones stay (primitive.FitPathForWidth).
// It needs no query, so it is also the one column that works for rows of a flat tag view, whose
// groups are the row's directory. The parent row has none.
func (x *Index) directoryValues(_ context.Context, _ *db.DB, host string, entries []localfs.Entry, _ bool) (map[string]string, error) {
	dir := primitive.FitPathForWidth(primitive.PathWithHomeTilde(host, x.home), panel.MetaCellMaxWidth)
	out := make(map[string]string, len(entries))
	for _, e := range entries {
		if e.Name != ".." {
			out[e.Name] = dir
		}
	}
	return out, nil
}

// copiesAlerts are the copies column's alert rules.
func copiesAlerts() panel.MetaAlerts {
	return panel.MustMetaAlerts([]string{config.FileIndexCopiesWarn}, []string{config.FileIndexCopiesCritical})
}

// Provider returns the fileindex column provider called name, or nil.
func (x *Index) Provider(name string) *metacmds.Provider {
	for _, p := range x.Providers() {
		if p.Name == name {
			return p
		}
	}
	return nil
}

// provider builds a fileindex column. It runs on local panels and fileindex:// panels alike;
// other schemes show empty cells.
func (x *Index) provider(name, title string, order int, values columnValues) *metacmds.Provider {
	return &metacmds.Provider{
		Name:      name,
		Column:    title,
		Order:     order,
		Section:   "Fileindex",
		Available: x.Available,
		Values: func(ctx context.Context, dir string, entries []localfs.Entry) (map[string]string, error) {
			loc, err := pathloc.Parse(dir)
			if err != nil || loc.Scheme() == pathloc.SchemeSFTP || len(entries) == 0 {
				return nil, nil
			}
			host, err := indexPath(loc)
			if err != nil {
				return nil, nil
			}
			d, err := x.DB()
			if err != nil {
				return nil, nil
			}
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			byName, err := values(ctx, d, host, entries, loc.Scheme() == pathloc.SchemeFile)
			if err != nil {
				return nil, err
			}
			out := make(map[string]string, len(byName))
			for _, e := range entries {
				if v := byName[e.Name]; v != "" {
					out[e.Path] = v
				}
			}
			return out, nil
		},
	}
}

// tagValues shows a file's instance tags or a directory's dir tags, comma separated.
func tagValues(_ context.Context, d *db.DB, host string, entries []localfs.Entry, _ bool) (map[string]string, error) {
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name
	}
	tags, err := d.EntryTags(host, names)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(tags))
	for n, t := range tags {
		out[n] = strings.Join(t, ", ")
	}
	return out, nil
}

// byName runs query, which takes the listing's dir id for each of its parameters and returns
// (entry name, value) rows, and formats each value.
func byName[T any](query string, format func(T) string) columnValues {
	return func(_ context.Context, d *db.DB, host string, _ []localfs.Entry, _ bool) (map[string]string, error) {
		id, found, err := db.DirByPath(d, host)
		if err != nil || !found {
			return nil, err
		}
		args := make([]any, strings.Count(query, "?"))
		for i := range args {
			args[i] = id
		}
		rows, err := d.Query(query, args...)
		if err != nil {
			return nil, err
		}
		defer func() { _ = rows.Close() }()
		out := map[string]string{}
		for rows.Next() {
			var name string
			var v T
			if err := rows.Scan(&name, &v); err != nil {
				return nil, err
			}
			out[name] = format(v)
		}
		return out, rows.Err()
	}
}

// timestampQuery lists (entry name, col) for the files and subdirectories directly in a dir; a
// NULL dir id is the index root, which holds only top-level dirs.
func timestampQuery(col string) string {
	return `SELECT filename, CAST(` + col + ` AS TEXT) FROM instance WHERE dir_id IS ?
UNION ALL SELECT name, CAST(` + col + ` AS TEXT) FROM dir WHERE parent_id IS ?`
}

// copiesQuery counts, per file directly in a dir, the indexed files with the same content: the
// same metadata-free hash for a JPEG (as find duplicates groups them), else the same file row.
// An empty file gives 0, hashed or not: all empty files share one content, so the count says
// nothing. Other unhashed files have no row.
const copiesQuery = `SELECT i.filename, CASE WHEN i.size = 0 THEN 0
WHEN f.sha256_noexif_jpeg IS NOT NULL
THEN (SELECT COUNT(*) FROM instance i2 JOIN file f2 ON f2.id = i2.file_id WHERE f2.sha256_noexif_jpeg = f.sha256_noexif_jpeg)
ELSE (SELECT COUNT(*) FROM instance i2 WHERE i2.file_id = i.file_id) END
FROM instance i LEFT JOIN file f ON f.id = i.file_id
WHERE i.dir_id IS ? AND (i.file_id IS NOT NULL OR i.size = 0)`

// contentKeyQuery lists, per non-empty file directly in a dir, its content identity: the same
// one copiesQuery counts by (the metadata-free hash for a JPEG, else the sha256). Rows with the
// same value hold the same content. Empty files and unhashed files have no row.
const contentKeyQuery = `SELECT i.filename, COALESCE(f.sha256_noexif_jpeg, f.sha256)
FROM instance i JOIN file f ON f.id = i.file_id
WHERE i.dir_id IS ? AND i.size > 0`

// copiesCell shows a copiesQuery count; 0 is an empty file, which has no meaningful count.
func copiesCell(n int) string {
	if n == 0 {
		return panel.MetaNoValue
	}
	return strconv.Itoa(n)
}

// hashQuery lists the SHA-256 of each file directly in a dir.
const hashQuery = `SELECT i.filename, f.sha256 FROM instance i JOIN file f ON f.id = i.file_id
WHERE i.dir_id IS ?`

// treeFilesQuery counts the indexed files under each subdirectory directly in a dir.
const treeFilesQuery = `WITH RECURSIVE t(top, id) AS (
  SELECT id, id FROM dir WHERE parent_id IS ?
  UNION ALL SELECT t.top, d.id FROM dir d JOIN t ON d.parent_id = t.id)
SELECT top.name, COUNT(i.id) FROM t JOIN dir top ON top.id = t.top
LEFT JOIN instance i ON i.dir_id = t.id GROUP BY t.top`

// treeFilesValues shows treeFilesQuery's count for each subdirectory; files get no value.
func treeFilesValues(_ context.Context, d *db.DB, host string, _ []localfs.Entry, _ bool) (map[string]string, error) {
	id, found, err := db.DirByPath(d, host)
	if err != nil || !found {
		return nil, err
	}
	rows, err := d.Query(treeFilesQuery, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]string{}
	for rows.Next() {
		var name string
		var files int64
		if err := rows.Scan(&name, &files); err != nil {
			return nil, err
		}
		out[name] = strconv.FormatInt(files, 10)
	}
	return out, rows.Err()
}

// statusValues is entryStatuses with the scan rules from config.ini.
// ponytail: an unreadable config.ini means no rules, so nothing shows as excluded.
func (x *Index) statusValues(ctx context.Context, d *db.DB, host string, entries []localfs.Entry, onDisk bool) (map[string]string, error) {
	rules, _, _ := x.scanSettings()
	return entryStatuses(ctx, d, host, entries, onDisk, rules)
}

// entryStatuses compares each entry with the index: a file by size and mtime, a directory by
// whether the index has it; an entry the index lacks that the scan rules skip is excluded.
// Entries of a local panel carry their disk state; entries of a fileindex:// panel are stat'ed.
// A symlink is judged by its target: a regular file like a file (the target's size and mtime, as
// the scan records them), a dangling link only when the index recorded it (missing); a link to a
// directory and other entry types (devices) get no status. It is the one status source for the
// status column and the browse-with overlay.
func entryStatuses(ctx context.Context, d *db.DB, host string, entries []localfs.Entry, onDisk bool, rules scan.Rules) (map[string]string, error) {
	files, err := d.DirFiles(host)
	if err != nil {
		return nil, err
	}
	var dirs map[string]bool
	if id, found, err := db.DirByPath(d, host); err != nil {
		return nil, err
	} else if found {
		if dirs, err = subdirs(d, id); err != nil {
			return nil, err
		}
	}
	out := make(map[string]string, len(entries))
	for i, e := range entries {
		if i%256 == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		typ, size, mtime := e.Type, e.Size, e.ModifiedAt
		if !onDisk {
			fi, err := os.Lstat(filepath.Join(host, e.Name))
			if errors.Is(err, fs.ErrNotExist) {
				out[e.Name] = StatusMissing
				continue
			}
			if err != nil {
				continue
			}
			typ, size, mtime = entryType(fi), fi.Size(), fi.ModTime()
		}
		if typ == localfs.EntrySymlink {
			target, err := os.Stat(filepath.Join(host, e.Name))
			switch {
			case err != nil:
				if _, recorded := files[e.Name]; recorded {
					out[e.Name] = StatusMissing
				}
				continue
			case !target.Mode().IsRegular():
				continue
			}
			typ, size, mtime = localfs.EntryFile, target.Size(), target.ModTime()
		}
		switch typ {
		case localfs.EntryFile:
			r, ok := files[e.Name]
			switch {
			case !ok && !rules.IncludeFile(e.Name):
				out[e.Name] = StatusExcluded
			case !ok:
				out[e.Name] = StatusNew
			case !r.Same(size, mtime):
				out[e.Name] = StatusChanged
			case !r.Hashed:
				out[e.Name] = StatusUnhashed
			default:
				out[e.Name] = StatusIndexed
			}
		case localfs.EntryDirectory:
			_, indexed := dirs[e.Name]
			switch {
			case indexed:
				out[e.Name] = StatusIndexed
			case rules.ExcludeDir(e.Name):
				out[e.Name] = StatusExcluded
			default:
				out[e.Name] = StatusNew
			}
		}
	}
	return out, nil
}

// subdirs maps each subdirectory directly in the dir with id to whether a file below it waits to
// be hashed (dir.unhashed_below).
func subdirs(d *db.DB, id *int64) (map[string]bool, error) {
	rows, err := d.Query("SELECT name, unhashed_below > 0 FROM dir WHERE parent_id IS ?", id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]bool{}
	for rows.Next() {
		var n sql.NullString
		var unhashed bool
		if err := rows.Scan(&n, &unhashed); err != nil {
			return nil, err
		}
		out[n.String] = unhashed
	}
	return out, rows.Err()
}

// entryType is the listing type of an Lstat'ed path as far as statusValues cares: file,
// directory, symlink or anything else.
func entryType(fi fs.FileInfo) localfs.EntryType {
	switch {
	case fi.Mode()&fs.ModeSymlink != 0:
		return localfs.EntrySymlink
	case fi.Mode().IsRegular():
		return localfs.EntryFile
	case fi.IsDir():
		return localfs.EntryDirectory
	}
	return localfs.EntryOther
}

// formatTimestamp renders a stored CURRENT_TIMESTAMP (UTC "YYYY-MM-DD HH:MM:SS") in local time
// to the minute, which still sorts as text; anything else is shown as stored.
func formatTimestamp(s string) string {
	t, err := time.ParseInLocation(time.DateTime, s, time.UTC)
	if err != nil {
		return s
	}
	return t.Local().Format("2006-01-02 15:04")
}
