package metacmds

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/paranoidi/paras-commander/internal/configdoc"
)

// MetaStubTOML is written when no meta.toml exists yet. All entries are commented
// so the user can uncomment and customize.
const MetaStubTOML = `# meta.toml — Meta column commands
#
# Each command is a [[entry]] block. Shell scripts use %f for the entry absolute path.
# Commands are run via: sh -c '<expanded script>'
#
# If output contains \t or \n the output will be split and aligned.
#
# ── File-level ─────────────────────────────────────────────────────────────
#
# shell_patterns  bool   default: true
#   Default pattern mode for when= on entries that omit shell_patterns.
#   true  → glob (bare patterns match basename, e.g. "*.py")
#   false → regex
#
# ── [[entry]] fields ───────────────────────────────────────────────────────
#
# name            string   required
#   Unique id shown in the meta picker.
#
# description     string   optional
#   Explanation shown as the Columns dialog checkbox's tooltip; none when absent.
#
# column          string   optional   default: name
#   Panel list header text for this meta column.
#
# order           int      optional   default: 0
#   Left-to-right column order (lower = closer to the name column).
#
#
# file            string   optional   (at least one of file | dirs required)
#   Shell script for regular files. %f = absolute path.
#
# dirs            string   optional
#   Shell script for directories. %f = absolute path.
#
# when            string | [string]   optional   default: run for every row
#   Filters both file and directory rows. OR semantics across list items
#   (e.g. ["*.py", "*.go"]). Uses the same predicate language as
#   [[preview.commands]] in config.toml: "f <pattern>" matches the row name,
#   "d <pattern>" matches the panel directory, "t <letters>" matches by type
#   (r file, d dir, l symlink, x executable, ...), combined with !/&/| and
#   parentheses. A bare pattern like "*.py" means "f *.py" — since that also
#   filters directory rows, an entry with both file and dirs should add
#   "t d" to its when to keep directories matching.
#
# shell_patterns  bool     optional   default: file-level (else true)
#   Override file default for this entry's when= patterns.
#   true → glob; false → regex.
#
# cache           bool     optional   default: false
#   Session-scoped in-memory cache keyed by absolute path (never on disk).
#   Panel refresh (panel.refresh) drops it and recalculates.
#
# workers         int      optional   default: meta.default_entry_workers (2)
#   Number of concurrent background goroutines for this entry. Clamped to 64.
#
# sort_on_activation  bool   optional   default: false
#   Switch the panel's sort to this column when the entry is newly activated
#   from the meta picker. Does not override a sort you change manually afterward.
#
# sort_reverse    bool     optional   default: false
#   Reverse the sort applied by sort_on_activation. Ignored without it.
#
# warn            string | [string]   optional
# critical        string | [string]   optional
#   Color cells whose value matches any listed rule; critical wins over warn.
#   ">N" ">=N" "<N" "<=N" compare numbers: floats and sizes ("1.5", "1G").
#   "=X" "!=X" compare whole values: as numbers when both sides are numbers,
#   else as text. Anything else is a substring ("error"; "2" also matches 12).
#   Text ignores case. Blank and tab/newline split values never alert.
#   Colors come from the theme: panel.meta.warn and panel.meta.critical.
#
# Do not wrap %f in quotes in the script — the app POSIX-single-quotes the path when expanding.
#
# Examples:
#
# [[entry]]
# name = "count-items"
# description = "Count files and folders"
# dirs = """
#   f=$(find %f -maxdepth 1 -mindepth 1 -type f | wc -l | awk '{print $1}')
#   d=$(find %f -maxdepth 1 -mindepth 1 -type d | wc -l | awk '{print $1}')
#   printf '\t%s\t\t%s\n' "$f" "$d"
# """
#
# [[entry]]
# name = "mkvinfo"
# description = "MKV Info (length, resolution)"
# when = ["*.mkv", "*.MKV"]
# cache = true
# file = """
#   mkvinfo %f 2>/dev/null | awk '
#     !/Default/&&/Duration/{split($4,d,":");dur=d[1]":"d[2]}
#     /Pixel/{if(/width/)w=$NF;else h=$NF}
#     END{print dur"\t"w"x"h}'
# """
#
# [[entry]]
# name = "movie-info"
# description = "Movie info for directories under movies/"
# shell_patterns = false
# when = "t d & d ^/storage/movies/?$"
# cache = true
# dirs = "movie-info %f"
#
# [[entry]]
# name = "line-count"
# column = "Lines"
# order = 10
# description = "Line count (text files)"
# when = ["*.py", "*.go", "*.js", "*.ts", "*.rs", "*.c", "*.h", "*.cpp"]
# cache = true
# file = "wc -l < %f | tr -d ' '"
#
# --- end of documentation ---
`

// WriteMetaStub creates path with MetaStubTOML when the file does not exist yet.
func WriteMetaStub(path string) (created bool, err error) {
	if strings.TrimSpace(path) == "" {
		return false, fmt.Errorf("meta stub path is required")
	}
	path = filepath.Clean(path)
	if _, statErr := os.Stat(path); statErr == nil {
		return false, nil
	} else if !os.IsNotExist(statErr) {
		return false, fmt.Errorf("stat meta stub %q: %w", path, statErr)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, fmt.Errorf("create meta stub dir: %w", err)
	}
	if err := os.WriteFile(path, []byte(MetaStubTOML), 0o644); err != nil {
		return false, fmt.Errorf("write meta stub %q: %w", path, err)
	}
	return true, nil
}

// RefreshDocumentation replaces the leading documentation block in path with
// MetaStubTOML while preserving user [[entry]] configuration.
func RefreshDocumentation(path string) (bool, error) {
	return configdoc.RefreshDocumentation(path, MetaStubTOML)
}
