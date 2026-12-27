package fileindex

import (
	"context"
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
	StatusSampled   = localfs.IndexStatusSampled
	StatusNew       = localfs.IndexStatusNew
	StatusMissing   = localfs.IndexStatusMissing
	StatusExcluded  = localfs.IndexStatusExcluded
	StatusTagged    = localfs.IndexStatusTagged
	StatusDiffers   = localfs.IndexStatusDiffers
	StatusUnchecked = localfs.IndexStatusUnchecked
)

// Notes under the Columns dialog's Fileindex heading while the listed columns have no values. The
// dialog is as wide as its checkbox grid, so they are short.
const (
	upgradeRequiredNotice = "Database upgrade required"
	upgradingNotice       = "Database upgrade in progress"
)

// hashCells is how many hex digits the hash column shows.
const hashCells = 12

// columnValues computes one fileindex column for a listing: host is the listing's directory as
// the index stores it, onDisk whether entries come from the disk (a local panel) rather than
// from the index (a fileindex:// panel). It returns cell text keyed by entry name.
type columnValues func(ctx context.Context, d *db.DB, host string, entries []localfs.Entry, onDisk bool) (map[string]string, error)

// Providers returns the fileindex column providers in picker (and left-to-right) order, listed
// in the meta picker's Fileindex section while there is a usable or upgradable index
// (columnsOffered).
func (x *Index) Providers() []*metacmds.Provider {
	cols := []struct {
		name, title string
		values      columnValues
		alerts      panel.MetaAlerts
		mnemonic    rune // pinned Columns dialog key; 0 picks one from the title
	}{
		{name: StatusColumn, title: "Status", values: x.statusValues},
		// Before Tags: a narrow panel drops the last columns first, and in a flat tag view the
		// directory tells rows apart while the query already names the tags.
		{name: DirectoryColumn, title: "Directory", values: x.directoryValues},
		{name: TagsColumn, title: "Tags", values: tagValues, mnemonic: 't'},
		{name: CopiesColumn, title: "Copies", values: copiesValues, alerts: copiesAlerts(), mnemonic: 'i'},
		{name: FirstSeenColumn, title: "First seen", values: seenValues(func(s db.Seen) time.Time { return s.First })},
		{name: LastSeenColumn, title: "Last seen", values: seenValues(func(s db.Seen) time.Time { return s.Last })},
		{name: TreeFilesColumn, title: "Tree files", values: treeFilesValues},
		{name: HashColumn, title: "Hash", values: hashValues},
	}
	out := make([]*metacmds.Provider, len(cols))
	for i, c := range cols {
		out[i] = x.provider(c.name, c.title, config.FileIndexColumnOrder+i, c.values)
		out[i].Alerts = c.alerts
		out[i].Mnemonic = c.mnemonic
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

// columnsOffered reports whether the Columns dialog lists the index columns: the database opens,
// needs an upgrade or is being upgraded. Until the upgrade is done their cells are empty.
func (x *Index) columnsOffered() bool {
	err := x.openState()
	return err == nil || NeedsUpgrade(err) || errors.Is(err, ErrUpgrading)
}

// columnsNotice is the Columns dialog's note on why the columns are empty ("" when they are not).
func (x *Index) columnsNotice() string {
	switch err := x.openState(); {
	case NeedsUpgrade(err):
		return upgradeRequiredNotice
	case errors.Is(err, ErrUpgrading):
		return upgradingNotice
	}
	return ""
}

// askUpgrade reports an outdated database to OnOpenError, which asks the user to upgrade it. Unlike
// DB it does so every time, so ticking a column asks again after an earlier No.
func (x *Index) askUpgrade() {
	go func() {
		if err := x.openState(); NeedsUpgrade(err) && x.OnOpenError != nil {
			x.OnOpenError(err)
		}
	}()
}

// provider builds a fileindex column. It runs on local panels and fileindex:// panels alike;
// other schemes show empty cells.
func (x *Index) provider(name, title string, order int, values columnValues) *metacmds.Provider {
	return &metacmds.Provider{
		Name:      name,
		Column:    title,
		Order:     order,
		Section:   "Fileindex",
		Available: x.columnsOffered,
		Notice:    x.columnsNotice,
		Prepare:   x.askUpgrade,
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

// copiesValues shows how many indexed files share each file's content; an empty file (0) has no
// meaningful count.
func copiesValues(_ context.Context, d *db.DB, host string, _ []localfs.Entry, _ bool) (map[string]string, error) {
	counts, err := d.CopyCounts(host)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(counts))
	for name, n := range counts {
		out[name] = copiesCell(n)
	}
	return out, nil
}

// copiesCell shows a copy count; 0 is an empty file, which has no meaningful count.
func copiesCell(n int) string {
	if n == 0 {
		return panel.MetaNoValue
	}
	return strconv.Itoa(n)
}

// seenValues shows one of an entry's first/last seen times, in local time to the minute (which
// still sorts as text); an entry with no time gets no value.
func seenValues(pick func(db.Seen) time.Time) columnValues {
	return func(_ context.Context, d *db.DB, host string, _ []localfs.Entry, _ bool) (map[string]string, error) {
		seen, err := d.EntrySeen(host)
		if err != nil {
			return nil, err
		}
		out := make(map[string]string, len(seen))
		for name, s := range seen {
			out[name] = formatTimestamp(pick(s))
		}
		return out, nil
	}
}

// hashValues shows the first hashCells digits of each file's SHA-256.
func hashValues(_ context.Context, d *db.DB, host string, _ []localfs.Entry, _ bool) (map[string]string, error) {
	hashes, err := d.FileHashes(host)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(hashes))
	for name, h := range hashes {
		out[name] = h[:min(len(h), hashCells)]
	}
	return out, nil
}

// treeFilesValues shows how many indexed files lie under each subdirectory; files get no value.
func treeFilesValues(_ context.Context, d *db.DB, host string, _ []localfs.Entry, _ bool) (map[string]string, error) {
	counts, err := d.SubdirFileCounts(host)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(counts))
	for name, n := range counts {
		out[name] = strconv.FormatInt(n, 10)
	}
	return out, nil
}

// statusValues is entryStatuses with the scan rules from config.ini.
// ponytail: an unreadable config.ini means no rules, so nothing shows as excluded.
func (x *Index) statusValues(ctx context.Context, d *db.DB, host string, entries []localfs.Entry, onDisk bool) (map[string]string, error) {
	rules, _, _ := x.scanSettings()
	return entryStatuses(ctx, d, host, entries, onDisk, rules)
}

// entryStatuses compares each entry with the index: a file by size and mtime, a directory by
// whether the index has it (unhashed when a file below has no hash at all); an entry the index lacks that the scan rules skip is excluded.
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
	dirs, err := d.Subdirs(host)
	if err != nil {
		return nil, err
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
			case !r.Hashed && r.Sampled:
				out[e.Name] = StatusSampled
			case !r.Hashed:
				out[e.Name] = StatusUnhashed
			default:
				out[e.Name] = StatusIndexed
			}
		case localfs.EntryDirectory:
			sub, indexed := dirs[e.Name]
			switch {
			case indexed && sub.NoHash:
				out[e.Name] = StatusUnhashed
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

// formatTimestamp renders a time in local time to the minute; the zero time (unknown) is empty.
func formatTimestamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Local().Format("2006-01-02 15:04")
}
