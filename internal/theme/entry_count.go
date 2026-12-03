package theme

import (
	"strconv"
	"strings"
)

// Icon keys of `[icons.count]`: file/folder counts (dialog scope counts, panel bottom-border count).
const (
	IconKeyCountFiles   = "count.files"
	IconKeyCountFolders = "count.folders"
)

// IconCountFiles is the glyph after a file count ([icons.count] files).
func (t *Theme) IconCountFiles() string { return t.icon(IconKeyCountFiles) }

// IconCountFolders is the glyph after a folder count ([icons.count] folders).
func (t *Theme) IconCountFolders() string { return t.icon(IconKeyCountFolders) }

// EntryCountText is the single formatter of file/folder counts: "<files> <icon> <dirs> <icon>",
// or "<files>f <dirs>d" when UseNerdfontIcons is false; a zero count is omitted, "" when both are.
func (t *Theme) EntryCountText(files, dirs int) string {
	fileSuffix, dirSuffix := " "+t.IconCountFiles(), " "+t.IconCountFolders()
	if !t.UseNerdfontIcons {
		fileSuffix, dirSuffix = "f", "d"
	}
	var parts []string
	if files > 0 {
		parts = append(parts, strconv.Itoa(files)+fileSuffix)
	}
	if dirs > 0 {
		parts = append(parts, strconv.Itoa(dirs)+dirSuffix)
	}
	return strings.Join(parts, " ")
}
