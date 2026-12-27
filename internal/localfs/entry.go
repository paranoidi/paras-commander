package localfs

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/paranoidi/paras-commander/internal/gitignore"
)

// EntryType is the file kind the UI needs for Phase 1 rendering.
type EntryType int

const (
	EntryFile EntryType = iota
	EntryDirectory
	EntrySymlink
	EntryOther
)

// Entry is a normalized directory entry independent of terminal rendering.
type Entry struct {
	Name       string
	Path       string
	Type       EntryType
	Size       int64
	Mode       fs.FileMode
	ModifiedAt time.Time
	// Dev is the entry's st_dev captured from the listing Lstat (DevValid gates it).
	// Mount-boundary checks (panel mount icon) must compare this cached value —
	// never re-stat entry paths at paint time (stat on a copy-saturated NAS mount
	// blocks the UI thread for seconds).
	Dev      uint64
	DevValid bool
	// AccessDenied is derived from the listing Lstat (no re-stat at paint time), same
	// rationale as Dev above.
	AccessDenied bool
	// BrokenLink marks a symlink whose target does not resolve. Captured by the same listing
	// access check as AccessDenied, and exclusive with it: a dangling link is not a permission
	// problem.
	BrokenLink bool
	// IndexStatus is the fileindex state of the row (an IndexStatus* value), set only on
	// listings of a panel browsing with the fileindex overlay; "" elsewhere.
	IndexStatus string
	// Unhashed is set on an indexed file that has no full hash yet, and on a directory with one
	// below it. A scan task job keeps such a row scanning after its walk ends (IndexStatusScanning).
	// A fast-hashed (sampled) file counts.
	Unhashed bool
	// NoHash is set on an indexed file with neither a full hash nor a sample, and on a directory
	// with one below it.
	NoHash bool
	// ContentHash is the content identity the fileindex overlay gives an indexed or tagged,
	// hashed, non-empty file whose size and mtime match the disk (the sha256 without JPEG
	// metadata for a JPEG); "" on every other row. Rows with the same value hold the same content.
	ContentHash string
	// Owner and Group are the entry's owner and group, resolved to names during the listing
	// fetch (numeric ids when unknown); the painters never look them up. "" when the source has
	// no such fact, like fileindex:// rows.
	Owner string
	Group string
	// Links is st_nlink; 0 when the source has no such fact.
	Links uint64
	// ChangedAt is ctime and AccessedAt atime; zero when the source has no such fact.
	ChangedAt  time.Time
	AccessedAt time.Time
	// CreatedAt is the birth time. It takes a statx per entry, so it is set only when
	// ListOptions.BirthTime asks for it.
	CreatedAt time.Time
	// DirIcon is the Icon= value of a directory's own .directory file (Dolphin stores a folder
	// colour as "folder-red"); "" for files, a missing file, or when ListOptions.DirIcon is off.
	DirIcon string
}

// Fileindex states a row can carry in Entry.IndexStatus. The fileindex.status column shows the
// same words; scanning is never stored, the renderer derives it from the row's task-job mark, which
// outlives the walk while the row is still new, changed or Unhashed.
const (
	IndexStatusIndexed   = "indexed"   // in the index and, for a file, the same size and mtime on disk
	IndexStatusChanged   = "changed"   // a file whose size or mtime on disk differs from the index
	IndexStatusUnhashed  = "unhashed"  // an indexed file (same size and mtime) with no hash, or a directory with one below
	IndexStatusSampled   = "sampled"   // an indexed file (same size and mtime) with only a sample hashed (fast scan)
	IndexStatusNew       = "new"       // on disk but not in the index
	IndexStatusMissing   = "missing"   // in the index but gone from disk (a ghost row)
	IndexStatusExcluded  = "excluded"  // on disk, not in the index, and the scan rules skip it
	IndexStatusTagged    = "tagged"    // indexed and carrying tags
	IndexStatusDiffers   = "differs"   // an indexed directory whose subtree differs from the index
	IndexStatusUnchecked = "unchecked" // an indexed directory with a subdirectory too deep for the automatic check
	IndexStatusScanning  = "scanning"  // render-only: a scan or prune task job walks the row or has yet to hash it
	IndexStatusChecking  = "checking"  // render-only: a drift pass has yet to report on the directory
)

// ListOptions controls directory listing behavior.
type ListOptions struct {
	ShowHidden bool
	Gitignore  *gitignore.Matcher // nil = no gitignore filtering
	// BirthTime fills Entry.CreatedAt, at the cost of a statx per entry.
	BirthTime bool
	// DirIcon fills Entry.DirIcon for directories, at the cost of one open per directory.
	DirIcon bool
}

// DirectoryListing is a normalized local directory snapshot.
type DirectoryListing struct {
	Path    string
	Entries []Entry
}

// DefaultListOptions returns built-in listing defaults.
func DefaultListOptions() ListOptions {
	return ListOptions{
		ShowHidden: false,
	}
}

// ListDir reads and normalizes a local directory listing.
func ListDir(path string, opts ListOptions) (DirectoryListing, error) {
	cleanPath, err := filepath.Abs(path)
	if err != nil {
		return DirectoryListing{}, fmt.Errorf("resolve directory %q: %w", path, pathErrorReason(err))
	}

	info, err := os.Stat(cleanPath)
	if err != nil {
		return DirectoryListing{}, fmt.Errorf("stat directory %q: %w", cleanPath, pathErrorReason(err))
	}
	if !info.IsDir() {
		return DirectoryListing{}, fmt.Errorf("stat directory %q: not a directory", cleanPath)
	}

	dirEntries, err := os.ReadDir(cleanPath)
	if err != nil {
		return DirectoryListing{}, fmt.Errorf("read directory %q: %w", cleanPath, pathErrorReason(err))
	}

	entries := make([]Entry, 0, len(dirEntries))
	for _, dirEntry := range dirEntries {
		name := dirEntry.Name()
		isDir := dirEntry.IsDir()
		if !EntryVisible(name, cleanPath, isDir, opts) {
			continue
		}

		entry, keep, err := entryFromDirEntry(cleanPath, dirEntry, opts)
		if err != nil {
			return DirectoryListing{}, err
		}
		if !keep {
			continue
		}
		entries = append(entries, entry)
	}

	return DirectoryListing{Path: cleanPath, Entries: entries}, nil
}

// entryFromDirEntry stats one ReadDir result. When the name vanishes between ReadDir and Info
// (e.g. a concurrent move/delete), keep is false and the caller skips it — aborting the whole
// listing for that race would toast a transient lstat error and leave a stale panel.
func entryFromDirEntry(cleanPath string, dirEntry os.DirEntry, opts ListOptions) (Entry, bool, error) {
	name := dirEntry.Name()
	path := filepath.Join(cleanPath, name)
	info, err := dirEntry.Info()
	if err != nil {
		if os.IsNotExist(err) || errors.Is(err, fs.ErrNotExist) {
			return Entry{}, false, nil
		}
		return Entry{}, false, fmt.Errorf("read metadata for %q: %w", path, err)
	}

	dev, devOK := entryDevice(info)
	denied, brokenLink := entryAccess(path, info)
	attrs := entryAttrsFrom(info)
	var createdAt time.Time
	if opts.BirthTime {
		createdAt = entryBirthTime(path)
	}
	var dirIcon string
	if opts.DirIcon && info.IsDir() {
		dirIcon = readDirIcon(path)
	}
	return Entry{
		Name:         name,
		Path:         path,
		Type:         ClassifyMode(info.Mode()),
		Size:         info.Size(),
		Mode:         info.Mode(),
		ModifiedAt:   info.ModTime(),
		Dev:          dev,
		DevValid:     devOK,
		AccessDenied: denied,
		BrokenLink:   brokenLink,
		Owner:        attrs.owner,
		Group:        attrs.group,
		Links:        attrs.links,
		ChangedAt:    attrs.changedAt,
		AccessedAt:   attrs.accessedAt,
		CreatedAt:    createdAt,
		DirIcon:      dirIcon,
	}, true, nil
}

// entryAttrs are the listing facts read off a FileInfo for the file columns.
type entryAttrs struct {
	owner, group          string
	links                 uint64
	changedAt, accessedAt time.Time
}

// IsDir returns true if the entry is a directory.
func (e Entry) IsDir() bool {
	return e.Type == EntryDirectory
}

// ResolvesToDir reports whether e is a directory, or a symlink whose target is a
// directory. Unlike IsDir, this stats the filesystem for symlinks — call it only
// on a user-triggered action (e.g. Enter), never on a per-paint/per-row hot path
// (see the Dev/AccessDenied fields above for why).
func (e Entry) ResolvesToDir() bool {
	if e.Type == EntryDirectory {
		return true
	}
	if e.Type != EntrySymlink {
		return false
	}
	info, err := os.Stat(e.Path)
	return err == nil && info.IsDir()
}

// ClassifyMode maps a file mode to an EntryType (dir/symlink/regular/other).
func ClassifyMode(mode fs.FileMode) EntryType {
	switch {
	case mode.IsDir():
		return EntryDirectory
	case mode&fs.ModeSymlink != 0:
		return EntrySymlink
	case mode.IsRegular():
		return EntryFile
	default:
		return EntryOther
	}
}

// readDirIcon returns the Icon= value of the [Desktop Entry] section of dir/.directory, reading at
// most 4 KiB; "" when the file is missing, unreadable or has no icon.
func readDirIcon(dir string) string {
	f, err := os.Open(filepath.Join(dir, ".directory"))
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	buf := make([]byte, 4096)
	n, _ := io.ReadFull(f, buf)
	inEntry := false
	for _, line := range strings.Split(string(buf[:n]), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			inEntry = line == "[Desktop Entry]"
			continue
		}
		if v, ok := strings.CutPrefix(line, "Icon="); ok && inEntry {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
