package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/paranoidi/paras-commander/internal/cmdrun"
	"github.com/paranoidi/paras-commander/internal/fswalk"
	"github.com/paranoidi/paras-commander/internal/preview/chromastyles"
)

const (
	appDirName              = "pc"
	fileName                = "config.toml"
	keybindingsFileBaseName = "keybindings.toml"

	ThemeDefault    = "default"
	SortName        = "name"
	SortExtension   = "extension"
	SortSize        = "size"
	SortMtime       = "mtime"
	SortDiskUsage   = "disk_usage"
	FilterModeFuzzy = "fuzzy"
	FilterSyntaxFZF = "subset-fzf"
	// FilterCycleMatchesVisual orders ↑/↓ among matches by panel row (basename sort order).
	FilterCycleMatchesVisual = "visual"
	// FilterCycleMatchesRanked orders ↑/↓ by fuzzy rank (best match first).
	FilterCycleMatchesRanked = "ranked"
	ScrollModeMinimal        = "minimal"
	ScrollModeCenter         = "center"
	ScrollModeEdge           = "edge"
	PanelScrollbarNone       = "none"
	PanelScrollbarThumb      = "thumb"
	PanelScrollbarBar        = "bar"
)

// Paths identifies configuration files discovered from XDG paths.
type Paths struct {
	ConfigDir        string
	ConfigFile       string
	ThemesDir        string
	PreviewStylesDir string
	KeybindingsFile  string
}

// WithResolvedLocations copies paths and derives ConfigDir or ConfigFile when only one side is set.
// When ThemesDir is empty but ConfigDir is known, ThemesDir becomes filepath.Join(ConfigDir, "themes")
// so themes on disk override embedded themes with the same declared `name` (see theme.Resolve).
func (paths Paths) WithResolvedLocations() Paths {
	out := paths
	f, err := resolvePersistPaths(out)
	if err != nil {
		return out.withDerivedThemesDir()
	}
	out.ConfigFile = f
	if strings.TrimSpace(out.ConfigDir) == "" {
		out.ConfigDir = filepath.Dir(f)
	}
	return out.withDerivedThemesDir()
}

func (paths Paths) withDerivedThemesDir() Paths {
	out := paths
	cd := strings.TrimSpace(out.ConfigDir)
	if strings.TrimSpace(out.ThemesDir) == "" && cd != "" {
		out.ThemesDir = filepath.Join(cd, "themes")
	}
	if strings.TrimSpace(out.PreviewStylesDir) == "" && cd != "" {
		out.PreviewStylesDir = filepath.Join(cd, "themes", "preview")
	}
	return out
}

// Config is the parsed general application configuration.
type Config struct {
	Theme      string           `toml:"theme"`
	Panels     PanelsConfig     `toml:"panels"`
	DiskUsage  DiskUsageConfig  `toml:"disk_usage"`
	AdaptiveIO AdaptiveIOConfig `toml:"adaptive_io"`
	Carousel   CarouselConfig   `toml:"carousel"`
	UI         UIConfig         `toml:"ui"`
	Filter     FilterConfig     `toml:"filter"`
	Jobs       JobsConfig       `toml:"jobs"`
	Operations OperationsConfig `toml:"operations"`
	Logging    LoggingConfig    `toml:"logging"`
	History    HistoryConfig    `toml:"history"`
	Bookmarks  BookmarksConfig  `toml:"bookmarks"`
	UserMenu   UserMenuConfig   `toml:"user_menu"`
	// Commands configures user commands whose output is captured into the Commands view / output
	// dialog (user menu, run-for-each, executing a file from the panel).
	Commands CommandsConfig `toml:"commands"`
	Preview  PreviewConfig  `toml:"preview"`
	SFTP     SFTPConfig     `toml:"sftp"`
	Shell    ShellConfig    `toml:"shell"`
	Editor   EditorConfig   `toml:"editor"`
	// Meta configures the separate meta.toml command definitions file and execution settings.
	Meta MetaConfig `toml:"meta"`
	// Pools configures discovery of the separate pools.toml work-pool definitions file.
	Pools PoolsConfig `toml:"pools"`
	// MassRename configures discovery of the separate patterns.toml saved mass-rename patterns file.
	MassRename MassRenameConfig `toml:"mass_rename"`
	// Columns configures discovery of the separate column-profiles.toml saved column profiles file.
	Columns ColumnsConfig `toml:"columns"`
	// Compare configures twin-panel directory compare (content hash diff).
	Compare CompareConfig `toml:"compare"`
	// Dedup configures find-duplicates within a single directory.
	Dedup DedupConfig `toml:"dedup"`
	// FileIndex configures the built-in fileindex feature (index browsing, tags, scan).
	FileIndex FileIndexConfig `toml:"fileindex"`
}

// PanelsConfig controls file panel browsing, sorting, and listing.
type PanelsConfig struct {
	ShowHidden       bool `toml:"show_hidden"`
	RespectGitignore bool `toml:"respect_gitignore"`
	// DolphinFolderColors reads each listed directory's .directory file for a Dolphin folder colour.
	DolphinFolderColors bool   `toml:"dolphin_folder_colors"`
	DefaultSort         string `toml:"default_sort"`
	// DefaultColumnProfile names the column profile both panels start with.
	DefaultColumnProfile string `toml:"default_column_profile"`
	SortReverse          bool   `toml:"sort_reverse"`
	DirectoriesFirst     bool   `toml:"directories_first"`
	// RefreshIntervalMS re-reads both panel directories on this interval in background goroutines (0 disables).
	RefreshIntervalMS int `toml:"refresh_interval_ms"`
	// WatchDirectories re-lists a panel as soon as the OS reports a change in its directory
	// (inotify, Linux local paths only); the periodic refresh keeps running regardless.
	WatchDirectories      bool `toml:"watch_directories"`
	OpenFilesExternally   bool `toml:"open_files_externally"`
	RunExecutablesOnEnter bool `toml:"run_executables_on_enter"`
	// ExecuteRules chooses background vs. foreground mode for Enter-executed files (see
	// runExecutableFromPanel). Tried top-to-bottom; the first rule whose When predicates match
	// wins. No match keeps the default: foreground, switching to the Commands view immediately.
	ExecuteRules []ExecuteRule `toml:"execute_rules"`
	// ShellPatterns selects filepath.Match (true) vs regexp (false) for every ExecuteRules
	// rule's f/d predicates.
	ShellPatterns bool `toml:"shell_patterns"`
	// PendingMarkerDelayMS is how long (ms) a meta command, directory scan or fileindex drift
	// check must run before its cell or row shows the pending marker (the checking icon): -1
	// never shows it, 0 shows it immediately, N > 0 shows it after N ms. Values below -1 reset
	// to DefaultPendingMarkerDelayMS in Validate.
	PendingMarkerDelayMS int `toml:"pending_marker_delay_ms"`
	// TreeRestoreTimeoutMS caps (from the start of the load) how long navigating into a directory
	// waits for its remembered expanded tree folders; folders that miss it collapse. Non-positive
	// values reset to DefaultTreeRestoreTimeoutMS in Validate.
	TreeRestoreTimeoutMS int `toml:"tree_restore_timeout_ms"`
	// SyncColumns is the value the Columns dialog's "Same columns in both panels" checkbox starts
	// a session with; the dialog never writes it back.
	SyncColumns bool `toml:"sync_columns"`
}

// ExecuteRule is one [[panels.execute_rules]] entry (see PanelsConfig.ExecuteRules).
type ExecuteRule struct {
	When       []string `toml:"when"`
	Background bool     `toml:"background"`
}

// DiskUsageConfig controls the disk-usage (F-key) view and its background walk.
type DiskUsageConfig struct {
	IdleSizeSort           bool `toml:"idle_size_sort"`
	IdleSortDelayMS        int  `toml:"idle_sort_delay_ms"`
	DescendIntoMountPoints bool `toml:"descend_into_mount_points"`
}

// AdaptiveIOConfig controls adaptive concurrency shared by disk-usage tree walks, find
// indexing, directory compare and find-duplicates hashing reads.
type AdaptiveIOConfig struct {
	InitialWorkers  int `toml:"initial_workers"`
	MaxWorkers      int `toml:"max_workers"`
	AdaptIntervalMS int `toml:"adapt_interval_ms"`
}

// Params converts the section to the limiter parameters used by every adaptive consumer.
func (c AdaptiveIOConfig) Params() fswalk.Params {
	return fswalk.Params{
		InitialWorkers:  c.InitialWorkers,
		MaxWorkers:      c.MaxWorkers,
		AdaptIntervalMS: c.AdaptIntervalMS,
	}
}

// CarouselConfig controls the carousel (multi-column) panel layout.
type CarouselConfig struct {
	// Split sets parent | center | child column widths: fixed cells ("16"), percent of
	// remaining width after fixed columns ("20%"), or flex remainder ("*"). Exactly 3 entries.
	Split []string `toml:"split"`
	// ShowSize toggles the size column per carousel pane (exactly 3 booleans).
	ShowSize []bool `toml:"show_size"`
	// AutohideInactivePanel hides the inactive twin panel while the active panel is in
	// carousel mode, giving its columns the full width. The panel reappears when Tab makes
	// it the active panel, and hides again when Tab leaves it. The hide-inactive-panel toggle overrides
	// it until carousel is off on both panels. With autohide in effect, quick view from a carousel
	// panel puts the preview in the right (bottom) slot. Has no effect outside carousel mode.
	AutohideInactivePanel bool `toml:"autohide_inactive_panel"`
}

// FileIndexConfig configures the built-in fileindex feature. Scan include/exclude rules come
// from fileindex's own config.ini, so the fileindex CLI and pc index the same files.
type FileIndexConfig struct {
	// Database is the fileindex SQLite database (absolute or ~/…). Empty uses the database path
	// from fileindex's config.ini.
	Database string `toml:"database"`
	// Workers is the number of hash workers a scan uses. Zero uses config.ini's
	// parallel_workers (auto-scaling when that is unset or "auto").
	Workers int `toml:"workers"`
	// DefaultProfile names the column profile applied when a panel with no active meta columns
	// enters fileindex:// or Browse with fileindex; leaving restores the panel's columns. Empty
	// applies none.
	DefaultProfile string `toml:"default_profile"`
	// BrowserScanMaxDepth is how many directory levels the automatic check of indexed folders
	// descends while browsing with fileindex: N levels, -1 unlimited, 0 off (see AutoDriftDepth).
	BrowserScanMaxDepth int `toml:"browser_scan_max_depth"`
	// AutoScan makes Browse with fileindex queue a scan of an indexed directory that differs from
	// the index, when its indexed size is at most AutoScanMaxSize.
	AutoScan bool `toml:"auto_scan"`
	// AutoScanMaxSize is the largest indexed size of a directory AutoScan scans.
	AutoScanMaxSize ByteSize `toml:"auto_scan_max_size"`
	// Hash makes scans hash the files they index; false stops a scan after the walk and prune.
	Hash bool `toml:"hash"`
	// StartBrowseWith makes both panels start in Browse with fileindex.
	StartBrowseWith bool `toml:"start_browse_with"`
	// ScanCommitIntervalMS is how often a scan commits what it hashed (see ScanCommitInterval).
	ScanCommitIntervalMS int `toml:"scan_commit_interval_ms"`
}

// ScanCommitInterval is ScanCommitIntervalMS as a duration.
func (f FileIndexConfig) ScanCommitInterval() time.Duration {
	return time.Duration(f.ScanCommitIntervalMS) * time.Millisecond
}

// AutoDriftDepth maps BrowserScanMaxDepth to the panel's automatic drift depth: the directory
// levels to check, 0 for unlimited, -1 for off. It is the one place that translates the
// config meaning (-1 unlimited, 0 off) to the DirDrift meaning.
func (f FileIndexConfig) AutoDriftDepth() int {
	switch {
	case f.BrowserScanMaxDepth == FileIndexBrowserScanMaxDepthUnlimited:
		return 0
	case f.BrowserScanMaxDepth <= 0:
		return -1
	}
	return f.BrowserScanMaxDepth
}

// DedupConfig controls find-duplicates scanning.
type DedupConfig struct {
	// HashConfirmBytes pauses before hashing when the total byte size of hash
	// candidates exceeds this value. Zero disables the confirmation gate.
	HashConfirmBytes int64 `toml:"hash_confirm_bytes"`
	// FileProgressBytes shows a per-file progress bar in the scan dialog for
	// files at or above this size. Zero disables the per-file bar.
	FileProgressBytes int64 `toml:"file_progress_bytes"`
}

// CompareConfig controls content comparison (panel compare, find duplicates, conflict
// verification) and the compare walk options.
type CompareConfig struct {
	ReadBufferKiB int `toml:"read_buffer_kib"`
	// ChunkBytes caps how many bytes of each same-size file one find-duplicates
	// round hashes, dropping a file as soon as its prefix diverges. Zero disables
	// chunking.
	ChunkBytes int64 `toml:"chunk_bytes"`
	// FirstChunkBytes is the first find-duplicates round's read; each later round
	// doubles it up to ChunkBytes. Zero (or above ChunkBytes) starts at ChunkBytes.
	FirstChunkBytes     int64 `toml:"first_chunk_bytes"`
	StayOnVolumeDefault bool  `toml:"stay_on_volume_default"`
	// SelectDefault lists the kinds the Compare view's Select dialog opens with checked:
	// equal, relocated, modified, this_side, other_side. Saved from the dialog.
	SelectDefault []string `toml:"select_default"`
}

// PoolsConfig controls discovery of the separate pools.toml file.
type PoolsConfig struct {
	// File is an absolute path or ~/… to the global pools.toml. Empty uses
	// filepath.Join(configDir, DefaultPoolsFileName) after paths are resolved.
	File string `toml:"file"`
}

// MassRenameConfig controls discovery of the separate patterns.toml file (saved mass-rename
// find/replace patterns).
type MassRenameConfig struct {
	// File is an absolute path to the global patterns.toml. Empty uses
	// filepath.Join(configDir, DefaultMassRenamePatternsFileName) after paths are resolved.
	File string `toml:"file"`
}

// ColumnsConfig controls discovery of the separate column-profiles.toml file (saved column
// profiles).
type ColumnsConfig struct {
	// File is an absolute path to the column profiles file. Empty uses
	// filepath.Join(configDir, DefaultColumnProfilesFileName) after paths are resolved.
	File string `toml:"file"`
}

// MetaConfig controls discovery of the separate meta.toml and execution settings.
type MetaConfig struct {
	// File is an absolute path or ~/… to the global meta.toml. Empty uses
	// filepath.Join(configDir, DefaultMetaFileName) after paths are resolved.
	File string `toml:"file"`
	// LocalNames lists basenames probed in the active panel directory before the global file.
	// Empty in config means use built-in default (see Default().Meta).
	LocalNames []string `toml:"local_names"`
	// DefaultEntryWorkers is the number of concurrent background goroutines used per meta
	// entry when the entry does not specify its own workers value in meta.toml.
	// Minimum 1 after Validate. Default DefaultMetaEntryWorkers.
	DefaultEntryWorkers int `toml:"default_entry_workers"`
}

// HistoryConfig controls the directory History dialog.
type HistoryConfig struct {
	// Zoxide appends `zoxide query --list` directories after the panel history when zoxide is on PATH.
	Zoxide bool `toml:"zoxide"`
}

// BookmarksConfig controls fzf-marks compatible directory marks.
type BookmarksConfig struct {
	// File is the marks file path. Empty uses FZF_MARKS_FILE or ~/.fzf-marks.
	File string `toml:"file"`
}

// CommandsConfig controls how captured user commands are run.
type CommandsConfig struct {
	// ForceColor sets FORCE_COLOR=1 and CLICOLOR_FORCE=1 for captured (non-PTY) runs so tools
	// emit ANSI color even though stdout is a pipe.
	ForceColor bool `toml:"force_color"`
}

// UserMenuConfig controls discovery of the separate menu.toml (F2 user menu).
type UserMenuConfig struct {
	// File is an absolute path or ~/… to the global menu.toml. Empty uses
	// filepath.Join(configDir, DefaultUserMenuFileName) after paths are resolved.
	File string `toml:"file"`
	// LocalNames lists basenames probed in the active panel directory before the global file.
	// Empty in config means use built-in default (see Default().UserMenu).
	LocalNames []string `toml:"local_names"`
}

// EditorConfig controls the external editor launched by Edit (F4).
type EditorConfig struct {
	// Elevate runs the editor via sudoedit when the file (or, for a new file, its directory)
	// is not writable by the current user.
	Elevate bool `toml:"elevate"`
}

// ShellConfig controls open shell (suspend TUI, run interactive shell, resume).
type ShellConfig struct {
	// Command is an optional argv template parsed like shellwords (see cmdrun.ParseCommandArgv).
	// Empty uses $SHELL then bash fallback. Setting it forces the one-shot shell even when
	// Persistent is true (a custom argv is incompatible with the persistent PTY session).
	Command string `toml:"command"`
	// SyncCwdOnReturn navigates the active panel to the persistent shell's cwd after returning from that session.
	// Has no effect on the one-shot shell (the child process cwd is not visible to the parent).
	SyncCwdOnReturn bool `toml:"sync_cwd_on_return"`
	// Persistent keeps one MC-style shell session alive across Ctrl+O toggles (Linux only;
	// falls back to the one-shot shell elsewhere or when the PTY cannot start).
	Persistent bool `toml:"persistent"`
	// TerminalPanelHeight is the embedded terminal panel's content row count (excludes the
	// separator row). Minimum 3 after Validate. Default DefaultShellTerminalPanelHeight.
	TerminalPanelHeight int `toml:"terminal_panel_height"`
}

// PreviewConfig controls file preview (internal Chroma or external command).
type PreviewConfig struct {
	// Mode is "internal" (Chroma in-process) or "external" (subprocess command).
	Mode string `toml:"mode"`
	// Style is the Chroma style name for internal mode (default catppuccin-frappe).
	Style string `toml:"style"`
	// LineNumbers prefixes each line with a gutter in internal mode.
	LineNumbers bool `toml:"line_numbers"`
	// Command is a single-line argv template parsed like shellwords (see cmdrun.ParseCommandArgv).
	// Use %f once to insert the absolute file path as one token; use %w for terminal width; if %f is omitted, the path is appended.
	Command string `toml:"command"`
	// Images enables in-process image previews (F3 / quick view / carousel) via sixel or
	// Kitty graphics. When false, image paths and video thumbnails show metadata text instead.
	Images bool `toml:"images"`
	// ImageProtocol selects the terminal graphics protocol: "auto", "sixel", "kitty", or "ueberzug".
	// Empty/invalid values normalize to DefaultPreviewImageProtocol ("auto").
	ImageProtocol string `toml:"image_protocol"`
	// TerminalSixel / TerminalKitty / TerminalKittyPlaceholder are tri-state user confirmations
	// ("auto"/"yes"/"no", default "auto") for terminal graphics capabilities that environment/tmux
	// introspection alone cannot always answer — set via the M-F3 image-capabilities dialog rather
	// than by hand-editing this file. "auto" leaves the ResolveImageProtocol/
	// TmuxSupportsKittyUnicodePlaceholders heuristics in charge; "yes"/"no" pin the answer.
	//
	// TerminalSixel / TerminalKitty override which graphics protocol "auto" picks when exactly one
	// is "yes" (or overturn a heuristic guess of the other when it's "no"); TerminalKittyPlaceholder
	// additionally confirms Kitty Unicode-placeholder support under tmux for terminals like WezTerm,
	// where Kitty protocol support is reliable and always assumed (cursor-relative placement) but
	// placeholder support is an experimental, build-specific capability that tmux's client_termtype
	// can't distinguish from a build that lacks it — confirm this only once you've verified your
	// attached build actually supports it; against a build that doesn't, placeholder mode sends
	// cells the terminal can't interpret and nothing renders.
	TerminalSixel            string `toml:"terminal_sixel"`
	TerminalKitty            string `toml:"terminal_kitty"`
	TerminalKittyPlaceholder string `toml:"terminal_kitty_placeholder"`
	// ImageMetadata selects how much EXIF detail is shown under a still-image preview: "off"
	// (image only), "basic" (camera + date), "essentials" (+ lens, exposure, ISO, focal length,
	// GPS; default), or "full" (+ software, 35mm eq., EV bias, flash, program, white balance).
	// Unknown values normalize to DefaultPreviewImageMetadata. Set via the M-F3 preview
	// settings dialog.
	ImageMetadata string `toml:"image_metadata"`
	// VideoMetadata shows the ffprobe metadata line under video thumbnail grids (default true).
	// When false, only the thumbnail grid (or "Generating thumbnails…") is shown.
	VideoMetadata bool `toml:"video_metadata"`
	// VideoThumbCols / VideoThumbRows set the video thumbnail grid size (default 2×2).
	VideoThumbCols int `toml:"video_thumb_cols"`
	VideoThumbRows int `toml:"video_thumb_rows"`
	// VideoThumbWorkers sets how many ffmpeg frame-extraction processes run concurrently
	// when building one video's thumbnail grid (default 2).
	VideoThumbWorkers int `toml:"video_thumb_workers"`
	// Prefetch enables background decode of nearby images and video thumbnail generation.
	Prefetch bool `toml:"prefetch"`
	// PrefetchAlways, when true, runs prefetch whenever Prefetch is on. When false (default),
	// prefetch only runs while quick view is latched or the active panel is in carousel mode.
	PrefetchAlways bool `toml:"prefetch_always"`
	// QuickViewDisableOnInactiveNav, when true (default), turns off quick view and shows a
	// toast whenever the inactive (non-driver) panel navigates to a new directory — e.g. via
	// Alt+I/Alt+O, a bookmark "open in other panel", or find/compare/dedup/history/SFTP results —
	// since quick view would otherwise immediately overlay the freshly opened listing with a preview.
	QuickViewDisableOnInactiveNav bool `toml:"quick_view_disable_on_inactive_nav"`
	// PrefetchWorkers is the worker-pool size for background prefetch (default 4).
	PrefetchWorkers int `toml:"prefetch_workers"`
	// PrefetchWindow bounds background prefetch to entries within this many positions of the
	// cursor in each direction (default 5, clamped 1-50). Farther entries are never queued, so
	// they can't evict already-warm near-cursor cache entries.
	PrefetchWindow int `toml:"prefetch_window"`
	// ImageMaxEdgePx caps the longest edge of decoded stills, for protocols/contexts that
	// don't need the tmux-sixel payload-safety clamp below (default 0 = unrestricted).
	// Applied even when Prefetch is false.
	ImageMaxEdgePx int `toml:"image_max_edge_px"`
	// TmuxSixelMaxEdgePx caps the longest edge of decoded stills and video-thumb grids for
	// Sixel under tmux (default 1024, floor 64). Keeps tmux graphics payloads under its
	// hardcoded ~1MB input buffer limit.
	TmuxSixelMaxEdgePx int `toml:"tmux_sixel_max_edge_px"`
	// VideoThumbMaxEdgePx caps the longest edge of composited video-thumb grids for
	// protocols/contexts that don't need the tmux-sixel clamp above (default 2048, floor 64).
	// Unlike ImageMaxEdgePx, 0/unset always falls back to a concrete default: a video-thumb
	// grid composites native-resolution frames before this clamp applies, so it can't go
	// unrestricted.
	VideoThumbMaxEdgePx int `toml:"video_thumb_max_edge_px"`
	// PrefetchMemoryMaxMB is the in-memory prefetch LRU budget in MiB (default 256).
	PrefetchMemoryMaxMB int `toml:"prefetch_memory_max_mb"`
	// RenderCacheMaxMB is the in-memory LRU budget in MiB for final render-ready payloads keyed
	// by exact on-screen pixel box, protocol, and tmux state (default 32).
	RenderCacheMaxMB int `toml:"render_cache_max_mb"`
	// VideoThumbCacheMaxMB caps the on-disk video thumbnail cache (default 1024).
	VideoThumbCacheMaxMB int `toml:"video_thumb_cache_max_mb"`
	// VideoThumbCacheDir is the directory of that cache; a leading ~ is the home directory. Empty
	// (the default) or a relative path means $XDG_CACHE_HOME/pc/video-thumbs.
	VideoThumbCacheDir string `toml:"video_thumb_cache_dir"`
	// Commands lists external preview commands tried, in order, against the file or directory
	// being previewed, before falling back to Mode/Command or the internal preview. Each rule's
	// When predicates use the same language as [[entry]] in meta.toml (internal/entrymatch):
	// "f <glob-or-regex>", "d <pattern>", "t <type-letters>", combined with !/&/|. A rule whose
	// command exits 0 has taken responsibility for the preview — its stdout is either plain/ANSI
	// text or a raw Sixel/Kitty graphics payload (auto-detected). A non-zero exit means the rule
	// declined; the next matching rule is tried, then Mode/Command or the internal preview.
	Commands []PreviewCommandRule `toml:"commands"`
	// ShellPatterns selects filepath.Match (true) vs regexp (false, default) for every
	// Commands rule's f/d predicates.
	ShellPatterns bool `toml:"shell_patterns"`
}

// PreviewCommandRule is one [[preview.commands]] entry (see PreviewConfig.Commands).
type PreviewCommandRule struct {
	When    []string `toml:"when"`
	Command string   `toml:"command"`
}

type UIConfig struct {
	ShowMenuBar      bool `toml:"show_menu_bar"`
	UseNerdfontIcons bool `toml:"use_nerdfont_icons"`
	// Mouse enables terminal mouse reporting (click, double click, wheel, right click on the file
	// panels). Default DefaultMouse.
	Mouse bool `toml:"mouse"`
	// ViMotion enables vi-motion mode (hjkl, leader letters). When false the toggle key does
	// nothing and the mode is forced off. Default DefaultViMotion.
	ViMotion bool `toml:"vi_motion"`
	// PreferFunctionKeys shows an action's F-key in the footer and in menus; when false the hint is
	// its first non-F binding instead (an action with none keeps the F-key). Default
	// DefaultPreferFunctionKeys.
	PreferFunctionKeys bool `toml:"prefer_function_keys"`
	// LeaderMenuShowDirectKeys shows the preferred global keybind after each action name in the Esc function menu.
	LeaderMenuShowDirectKeys bool `toml:"leader_menu_show_direct_keys"`
	// NarrowPanelsNameOnly: when true, narrow panels hide trailing listing columns and show only names
	// (sort and the panel's columns are unchanged; see NarrowPanelRowTextWidthThreshold in builtin.go).
	NarrowPanelsNameOnly bool `toml:"narrow_panels_name_only"`
	// TabLabels: when true, a panel's tab bar shows each tab's directory name (a tag view's tags) beside
	// its slot number; otherwise only the numbers.
	TabLabels bool `toml:"tab_labels"`
	// OtherPanelMatchMarks: when true, each panel marks rows whose name also exists in the other
	// panel's directory (cyan for the active cursor's name).
	OtherPanelMatchMarks bool `toml:"other_panel_match_marks"`
	// PanelEntryCounts: when true, file panels show their file and folder counts on the bottom
	// border, leftmost in the right-hand slot.
	PanelEntryCounts bool `toml:"panel_entry_counts"`
	// VolumeInfo selects the panel title's free-space label (VolumeInfoFull / Medium / Small /
	// None); unknown values reset to DefaultVolumeInfo in Validate.
	VolumeInfo string `toml:"volume_info"`
	// ProgramStatusTmux selects how program status reports are sent under tmux
	// (ProgramStatusTmuxAuto / Native / Passthrough); unknown values reset to
	// DefaultProgramStatusTmux in Validate.
	ProgramStatusTmux string `toml:"program_status_tmux"`
	// OtherCopiesOrientation is how the Other copies view opens: PaneSplitStacked, PaneSplitSideBySide
	// or OtherCopiesFollow; unknown values reset to DefaultOtherCopiesOrientation in Validate.
	OtherCopiesOrientation string `toml:"other_copies_orientation"`
	// Tooltips shows the explanation box of the focused dialog widget (dlg Item.Tooltip) and the
	// other-copies box beside the cursor file of a Browse with fileindex panel.
	// Default DefaultTooltips.
	Tooltips bool `toml:"tooltips"`
	// ScreenRenderHashCache, when true, hashes the logical cell buffer after each full render and skips
	// screen.Show when unchanged from the last flush. Default DefaultScreenRenderHashCache.
	ScreenRenderHashCache bool `toml:"screen_render_hash_cache"`
	// ShowWelcome opens the welcome screen at startup. Default DefaultShowWelcome.
	ShowWelcome bool `toml:"show_welcome"`
	// DebounceCalibrated records that the welcome screen's Calibrate debounce step was done
	// (Options > Calibrate Debounce applied with OK). Default false.
	DebounceCalibrated bool `toml:"debounce_calibrated"`
	// KeyboardTested records that the welcome screen's Test keyboard step was done (a run reached
	// its summary). Default false.
	KeyboardTested bool `toml:"keyboard_tested"`
	// KeyRepeatDebounceMS coalesces rapid file-list cursor steps and directory-listing reloads
	// (quick view directory overlay, carousel child listing, panel sync follow). Zero disables
	// debouncing everywhere. Default DefaultKeyRepeatDebounceMS.
	KeyRepeatDebounceMS int `toml:"key_repeat_debounce_ms"`
	// MediaPreviewDebounceMS replaces KeyRepeatDebounceMS when the coalesced target is a heavy media
	// preview (image/media file, a [[preview.commands]] rule match, F3 style-picker re-highlight).
	// Text files always use KeyRepeatDebounceMS instead. Only selects the delay:
	// KeyRepeatDebounceMS = 0 disables debouncing entirely. Default DefaultMediaPreviewDebounceMS.
	MediaPreviewDebounceMS int `toml:"media_preview_debounce_ms"`
	// PathPickerValidateDelayMS waits after the filter changes before checking whether the typed path exists.
	// Default DefaultPathPickerValidateDelayMS. Use 0 to validate on the next scheduler tick (still not per-key synchronous).
	PathPickerValidateDelayMS int `toml:"path_picker_validate_delay_ms"`
	// SelectionSizeScanDebounceMS waits after the selection changes before scanning selected
	// directories for background disk-usage size (stats each one to check mount boundaries).
	// Default DefaultSelectionSizeScanDebounceMS. Use 0 to run on the next scheduler tick.
	SelectionSizeScanDebounceMS int `toml:"selection_size_scan_debounce_ms"`
	// SelectedPanelMaxRows caps visible rows in the cross-directory selected strip
	// (0 = DefaultSelectedPanelMaxRows).
	SelectedPanelMaxRows int `toml:"selected_panel_max_rows"`
	// SelectedPanelActivePercent is the strip share of panel height when focused in side-by-side
	// layout, and of panel width when the strip is shown in stacked layout (default 50; clamped 10–90).
	SelectedPanelActivePercent int `toml:"selected_panel_active_percent"`

	Zoom   UIZoomConfig   `toml:"zoom"`
	Scroll UIScrollConfig `toml:"scroll"`
	Find   UIFindConfig   `toml:"find"`
	Status UIStatusConfig `toml:"status"`
}

type UIZoomConfig struct {
	// ActivePanel widens the active browser column; inactive column uses the remainder (see ActivePercent/InactivePercent).
	ActivePanel bool `toml:"active_panel"`
	// MaxNameWidth: zoom applies only while the active panel's file-name column at an even
	// 50/50 split (after border, icons, git strip, listing format and meta columns) is narrower
	// than this many cells and does not already hold every visible name. Zero means no limit
	// and skips the names-fit rule (zoom follows active_panel and runtime toggle only).
	// Default DefaultZoomMaxNameWidth.
	MaxNameWidth int `toml:"max_name_width"`
	// MaxHeight: in stacked (top/bottom) layout, zoom applies only while terminal height
	// (cells) is below this value. Zero means no limit.
	// Default DefaultZoomMaxHeight.
	MaxHeight int `toml:"max_height"`
	// Orientation selects twin-pane layout: "side_by_side" (default) or "stacked".
	Orientation string `toml:"orientation"`
	// ActivePercent and InactivePercent are the width shares (must sum to 100) when ActivePanel is true.
	ActivePercent   int `toml:"active_percent"`
	InactivePercent int `toml:"inactive_percent"`
}

type UIScrollConfig struct {
	// Mode selects file-list scroll policy: minimal, center, or edge.
	Mode string `toml:"mode"`
	// EdgeMargin is rows of buffer above/below the cursor before edge mode scrolls.
	EdgeMargin int `toml:"edge_margin"`
	// Scrollbar selects the vertical scroll indicator style for panel lists (none, thumb, bar).
	Scrollbar string `toml:"scrollbar"`
	// ScrollbarInactive shows scroll indicators on the inactive panel when true.
	ScrollbarInactive bool `toml:"scrollbar_inactive"`
}

type UIFindConfig struct {
	// QueryDebounceMS waits after the last keystroke in the find dialog query field before
	// re-ranking the result list. Reducing this to 0 ranks on every keystroke (no debounce).
	// Default DefaultFindQueryDebounceMS.
	QueryDebounceMS int `toml:"query_debounce_ms"`
	// MaxResults caps the number of ranked results shown in the find dialog. The full index
	// is always retained; only the top-N scored entries are kept after each rank.
	// Default DefaultFindMaxResults.
	MaxResults int `toml:"max_results"`
	// ListNavIdleMS is the navigation-idle delay before a background rank update is applied
	// to the find result list. Resets on every Up/Down/PgUp/PgDn movement. Zero applies updates
	// immediately regardless of navigation.
	// Default DefaultFindListNavIdleMS.
	ListNavIdleMS int `toml:"list_nav_idle_ms"`
}

type UIStatusConfig struct {
	// MessageTTLSeconds is how long transient status banners stay visible before clearing.
	// Default 4.5. Use 0 to keep messages until replaced or cleared by another action.
	MessageTTLSeconds float64 `toml:"message_ttl_seconds"`
	// LogMaxEntries caps how many status/toast lines are retained for the Messages view (oldest dropped).
	// Zero means use the built-in default (see DefaultMessageLogMaxEntries).
	LogMaxEntries int `toml:"log_max_entries"`
	// Sweep animates new banners in from left to right. Default DefaultMessageSweep.
	Sweep bool `toml:"sweep"`
}

type FilterConfig struct {
	Mode   string `toml:"mode"`
	Syntax string `toml:"syntax"`
	// CycleMatches controls Up/Down among quick-filter matches: "visual" (default) or "ranked".
	CycleMatches string `toml:"cycle_matches"`
	// CaseInsensitive controls case sensitivity of the quick filter and find dialog.
	CaseInsensitive bool `toml:"case_insensitive"`
	// HideUnmatched narrows the panel listing to rows matching the quick filter query instead of
	// only highlighting them.
	HideUnmatched bool `toml:"hide_unmatched"`
	// Types holds the regexps behind the panel Filter dialog's file-type checkboxes.
	Types FilterTypesConfig `toml:"types"`
	// File is an absolute path to the saved Filter dialog patterns file. Empty uses
	// filepath.Join(configDir, DefaultFilterPatternsFileName) after paths are resolved.
	File string `toml:"file"`
}

// FilterTypesConfig is `[filter.types]`: one basename regexp per Filter dialog type checkbox.
type FilterTypesConfig struct {
	Videos    string `toml:"videos"`
	Pictures  string `toml:"pictures"`
	Archives  string `toml:"archives"`
	Audio     string `toml:"audio"`
	Documents string `toml:"documents"`
}

type JobsConfig struct {
	ShowFinished    bool `toml:"show_finished"`
	KeepFinished    int  `toml:"keep_finished"`
	AutoshowOnError bool `toml:"autoshow_on_error"`
	AutoshowOnStart bool `toml:"autoshow_on_start"`
	// ProgressUIWakeDebounceMS is minimum spacing between jobsWakePayload interrupts after worker EventProgress.
	ProgressUIWakeDebounceMS int `toml:"progress_ui_wake_debounce_ms"`
	// BlockerDialogNextDebounceMS is the delay before auto-opening the next quick blocker dialog after an answer (0 = immediate).
	BlockerDialogNextDebounceMS int `toml:"blocker_dialog_next_debounce_ms"`
	// WorkerProgressMinIntervalMS is the minimum milliseconds between worker EventProgress emits when copying.
	WorkerProgressMinIntervalMS int `toml:"worker_progress_min_interval_ms"`
	// ThroughputChartWindowSec is the wall-time span shown by the jobs details throughput chart (20–120).
	ThroughputChartWindowSec int `toml:"throughput_chart_window_sec"`
	// ThroughputChartColumnMS is milliseconds per chart column and chart ticker interval; 80–2000 after Validate.
	ThroughputChartColumnMS int `toml:"throughput_chart_column_ms"`
	// ThroughputChartEnabled controls the details-panel throughput strip and chart rendering.
	ThroughputChartEnabled bool `toml:"throughput_chart_enabled"`
	// ProgressLightbar animates a moving highlight over the done portion of the menu-bar job
	// progress bar. While on, the menu-bar activity spinner is not shown for file-operation
	// jobs (the animated bar replaces it); the spinner still appears for disk-usage scans,
	// running commands, and directory loads.
	ProgressLightbar bool `toml:"progress_lightbar"`
	// FreeSpaceOnProgressWake runs async statfs on both panels when a progress UI wake is applied,
	// at most once per JobProgressSlowRefreshInterval (see ApplyRefreshes).
	FreeSpaceOnProgressWake bool `toml:"free_space_on_progress_wake"`
	// FreeSpacePollIntervalSecs is how often to refresh panel free space while any job is unfinished (0 disables).
	FreeSpacePollIntervalSecs int `toml:"free_space_poll_interval_secs"`
	// ScanYieldIntervalMS is cooperative sleep during pre-scan walks, so they never fully
	// saturate the scheduler at the UI's expense.
	ScanYieldIntervalMS int `toml:"scan_yield_interval_ms"`
	// ScanYieldWorkMS is how long a pre-scan walk runs between ScanYieldIntervalMS sleeps.
	ScanYieldWorkMS int `toml:"scan_yield_work_ms"`
	// ScanProgressMinIntervalMS throttles scan-progress events during pre-scan.
	ScanProgressMinIntervalMS int `toml:"scan_progress_min_interval_ms"`
	// ScanAdaptiveThrottle enables the pre-scan counting walk's adaptive contention probe
	// (see jobbridge.ScanFunc), which periodically pauses the background counting walk and
	// measures whether that improves the job's transfer throughput, backing off the pause when
	// it doesn't. Default DefaultScanAdaptiveThrottle.
	ScanAdaptiveThrottle bool `toml:"scan_adaptive_throttle"`
	// OperationsMemoryRows is how many Operations-pane rows a job keeps in memory before its
	// log spills to $XDG_CACHE_HOME/pc/jobs (0 = never spill; otherwise at least 1000).
	OperationsMemoryRows int `toml:"operations_memory_rows"`
	// OperationsRefreshIntervalMS is the minimum milliseconds between Operations-pane updates
	// driven by job activity (0 = every frame, at most JobsOperationsRefreshIntervalMaxMS).
	// Scrolling, typing and switching jobs update the pane at once.
	OperationsRefreshIntervalMS int `toml:"operations_refresh_interval_ms"`
	// OperationsLayout places the jobs view Operations pane: "side" (under Details in the
	// right column) or "bottom" (full width under Queue and Details). The jobs view toggles it
	// for the session.
	OperationsLayout string `toml:"operations_layout"`
	// OperationsOrder sorts the jobs view Operations rows: "newest_first" (newest at the top)
	// or "newest_last" (newest at the bottom, like a log).
	OperationsOrder string `toml:"operations_order"`
}

type OperationsConfig struct {
	// ConfirmDelete shows a confirmation dialog before deleting files.
	ConfirmDelete bool `toml:"confirm_delete"`
	// Elevate offers (as a job blocker) to retry a local copy, move, delete, rename, mkdir, chmod,
	// chown or link as root via sudo when it fails with a permission error.
	Elevate             bool `toml:"elevate"`
	PreservePermissions bool `toml:"preserve_permissions"`
	PreserveTimestamps  bool `toml:"preserve_timestamps"`
	// DereferenceSymlinks copies through symlinks (file or directory targets) at their real
	// content instead of recreating them at the destination. Local-to-local Copy dialog only;
	// never applied to Move, and has no effect when either endpoint is remote.
	DereferenceSymlinks bool `toml:"dereference_symlinks"`
	CopyBufferKiB       int  `toml:"copy_buffer_kib"`
	// SyncAfterEachFile fsyncs each copied file before closing (durable; slow for many small files).
	SyncAfterEachFile bool `toml:"sync_after_each_file"`
	// DiskSpaceCheckMinFileBytes: per-file mid-copy disk checks run only when the source file size is >= this value.
	// Zero means run the check before every file.
	DiskSpaceCheckMinFileBytes int64 `toml:"disk_space_check_min_file_bytes"`
	// CowFileCloning enables Linux FICLONE (CoW) when supported (similar to Midnight Commander file cloning).
	CowFileCloning bool `toml:"cow_file_cloning"`
	// CopyFileRange tries Linux copy_file_range(2) after FICLONE before userspace read/write.
	CopyFileRange bool `toml:"copy_file_range"`
	// SparseFileCopy preserves holes on Linux via SEEK_DATA/SEEK_HOLE before userspace read/write.
	SparseFileCopy bool `toml:"sparse_file_copy"`
	// PreallocateDestination reserves destination space (fallocate or truncate) before copy when source size is known.
	PreallocateDestination bool `toml:"preallocate_destination"`
	// PreallocateMinFileBytes applies preallocation only when the source file is at least this large (0 = always).
	PreallocateMinFileBytes int64 `toml:"preallocate_min_file_bytes"`
	// SyncAtJobEnd fsyncs copied local files once after the job when sync_after_each_file is false.
	SyncAtJobEnd bool `toml:"sync_at_job_end"`
	// SyncMinFileKiB skips fsync for copied files smaller than this threshold (0 = no minimum).
	SyncMinFileKiB int `toml:"sync_min_file_kib"`
	// SyncWriteBehindMiB: with sync_after_each_file, also fsync every this many MiB mid-copy so
	// job progress follows the disk instead of the kernel's write cache; 0 = only the
	// end-of-file fsync.
	SyncWriteBehindMiB int `toml:"sync_write_behind_mib"`
	// FlattenDefaultLocation is the default destination prefill panel: "active" or "inactive".
	FlattenDefaultLocation string `toml:"flatten_default_location"`
	// FlattenRecursive is the default for the flatten dialog recursive checkbox.
	FlattenRecursive bool `toml:"flatten_recursive"`
	// FlattenRemoveEmptyDirs is the default for the flatten dialog remove-empty checkbox.
	FlattenRemoveEmptyDirs bool `toml:"flatten_remove_empty_dirs"`
	// RenameFocusAfter is the default for the rename dialog focus-after-rename checkbox.
	RenameFocusAfter bool `toml:"rename_focus_after"`
	// FocusOtherPanelAfterTransfer selects the first transferred entry in the inactive panel
	// after a copy/move into that panel's current directory, when the user has not moved its cursor.
	FocusOtherPanelAfterTransfer bool `toml:"focus_other_panel_after_transfer"`
	// RemoveDanglingDirs prompts (delete confirm dialog, default Yes) to remove directories
	// left empty by a browser move or delete job after it completes.
	RemoveDanglingDirs bool `toml:"remove_dangling_directories"`
}

type LoggingConfig struct {
	Enabled bool   `toml:"enabled"`
	Level   string `toml:"level"`
	Path    string `toml:"path"`
}

// Default returns built-in values that match the current application behavior.
func Default() Config {
	return Config{
		Theme: ThemeDefault,
		Panels: PanelsConfig{
			ShowHidden:            false,
			RespectGitignore:      true,
			DolphinFolderColors:   DefaultPanelDolphinFolderColors,
			DefaultSort:           SortName,
			DefaultColumnProfile:  DefaultColumnProfile,
			SortReverse:           false,
			DirectoriesFirst:      true,
			RefreshIntervalMS:     DefaultRefreshIntervalMS,
			WatchDirectories:      DefaultWatchDirectories,
			OpenFilesExternally:   true,
			RunExecutablesOnEnter: true,
			ShellPatterns:         true,
			PendingMarkerDelayMS:  DefaultPendingMarkerDelayMS,
			TreeRestoreTimeoutMS:  DefaultTreeRestoreTimeoutMS,
			ExecuteRules: []ExecuteRule{
				{When: []string{"f *.AppImage", "f *.appimage"}, Background: true},
			},
		},
		DiskUsage: DiskUsageConfig{
			IdleSizeSort:           true,
			IdleSortDelayMS:        DefaultDiskUsageIdleSortDelayMS,
			DescendIntoMountPoints: false,
		},
		AdaptiveIO: AdaptiveIOConfig{
			InitialWorkers:  DefaultAdaptiveIOInitialWorkers,
			MaxWorkers:      DefaultAdaptiveIOMaxWorkers,
			AdaptIntervalMS: DefaultAdaptiveIOAdaptIntervalMS,
		},
		Carousel: CarouselConfig{
			Split:                 DefaultCarouselSplit(),
			ShowSize:              DefaultCarouselShowSize(),
			AutohideInactivePanel: DefaultCarouselAutohideInactivePanel,
		},
		UI: UIConfig{
			ShowMenuBar:                 true,
			UseNerdfontIcons:            true,
			Mouse:                       DefaultMouse,
			ViMotion:                    DefaultViMotion,
			PreferFunctionKeys:          DefaultPreferFunctionKeys,
			ShowWelcome:                 DefaultShowWelcome,
			LeaderMenuShowDirectKeys:    DefaultLeaderMenuShowDirectKeys,
			NarrowPanelsNameOnly:        DefaultNarrowPanelsNameOnly,
			TabLabels:                   DefaultTabLabels,
			OtherPanelMatchMarks:        DefaultOtherPanelMatchMarks,
			PanelEntryCounts:            DefaultPanelEntryCounts,
			VolumeInfo:                  DefaultVolumeInfo,
			ProgramStatusTmux:           DefaultProgramStatusTmux,
			OtherCopiesOrientation:      DefaultOtherCopiesOrientation,
			Tooltips:                    DefaultTooltips,
			ScreenRenderHashCache:       DefaultScreenRenderHashCache,
			KeyRepeatDebounceMS:         DefaultKeyRepeatDebounceMS,
			MediaPreviewDebounceMS:      DefaultMediaPreviewDebounceMS,
			PathPickerValidateDelayMS:   DefaultPathPickerValidateDelayMS,
			SelectionSizeScanDebounceMS: DefaultSelectionSizeScanDebounceMS,
			SelectedPanelMaxRows:        0,
			SelectedPanelActivePercent:  DefaultSelectedPanelActivePercent,
			Zoom: UIZoomConfig{
				ActivePanel:     DefaultZoomActivePanel,
				MaxNameWidth:    DefaultZoomMaxNameWidth,
				MaxHeight:       DefaultZoomMaxHeight,
				Orientation:     DefaultPaneSplitOrientation,
				ActivePercent:   DefaultPanelZoomActivePercent,
				InactivePercent: DefaultPanelZoomInactivePercent,
			},
			Scroll: UIScrollConfig{
				Mode:              DefaultScrollMode,
				EdgeMargin:        DefaultScrollEdgeMargin,
				Scrollbar:         DefaultPanelScrollbar,
				ScrollbarInactive: DefaultPanelScrollbarInactive,
			},
			Find: UIFindConfig{
				QueryDebounceMS: DefaultFindQueryDebounceMS,
				MaxResults:      DefaultFindMaxResults,
				ListNavIdleMS:   DefaultFindListNavIdleMS,
			},
			Status: UIStatusConfig{
				MessageTTLSeconds: 4.5,
				LogMaxEntries:     DefaultMessageLogMaxEntries,
				Sweep:             DefaultMessageSweep,
			},
		},
		Filter: FilterConfig{
			Mode:            FilterModeFuzzy,
			Syntax:          FilterSyntaxFZF,
			CycleMatches:    FilterCycleMatchesVisual,
			CaseInsensitive: true,
			HideUnmatched:   false,
			Types: FilterTypesConfig{
				Videos:    DefaultFilterTypeVideos,
				Pictures:  DefaultFilterTypePictures,
				Archives:  DefaultFilterTypeArchives,
				Audio:     DefaultFilterTypeAudio,
				Documents: DefaultFilterTypeDocuments,
			},
		},
		Jobs: JobsConfig{
			ShowFinished:                true,
			KeepFinished:                20,
			AutoshowOnError:             true,
			AutoshowOnStart:             false,
			ProgressUIWakeDebounceMS:    DefaultProgressUIWakeDebounceMS,
			BlockerDialogNextDebounceMS: DefaultBlockerDialogNextDebounceMS,
			WorkerProgressMinIntervalMS: DefaultWorkerProgressMinIntervalMS,
			ThroughputChartWindowSec:    DefaultThroughputChartWindowSec,
			ThroughputChartColumnMS:     DefaultThroughputChartColumnMS,
			ThroughputChartEnabled:      DefaultThroughputChartEnabled,
			ProgressLightbar:            DefaultProgressLightbar,
			FreeSpaceOnProgressWake:     DefaultFreeSpaceOnProgressWake,
			FreeSpacePollIntervalSecs:   DefaultFreeSpacePollIntervalSecs,
			ScanYieldIntervalMS:         DefaultScanYieldIntervalMS,
			ScanYieldWorkMS:             DefaultScanYieldWorkMS,
			ScanProgressMinIntervalMS:   DefaultScanProgressMinIntervalMS,
			ScanAdaptiveThrottle:        DefaultScanAdaptiveThrottle,
			OperationsMemoryRows:        DefaultJobsOperationsMemoryRows,
			OperationsRefreshIntervalMS: DefaultJobsOperationsRefreshIntervalMS,
			OperationsLayout:            DefaultJobsOperationsLayout,
			OperationsOrder:             DefaultJobsOperationsOrder,
		},
		Operations: OperationsConfig{
			ConfirmDelete:                true,
			Elevate:                      DefaultOperationsElevate,
			PreservePermissions:          DefaultPreservePermissions,
			PreserveTimestamps:           DefaultPreserveTimestamps,
			DereferenceSymlinks:          DefaultDereferenceSymlinks,
			CopyBufferKiB:                DefaultCopyBufferKiB,
			SyncAfterEachFile:            DefaultSyncAfterEachFile,
			DiskSpaceCheckMinFileBytes:   DefaultDiskSpaceCheckMinFileBytes,
			CowFileCloning:               DefaultCowFileCloning,
			CopyFileRange:                DefaultCopyFileRange,
			SparseFileCopy:               DefaultSparseFileCopy,
			PreallocateDestination:       DefaultPreallocateDestination,
			PreallocateMinFileBytes:      DefaultPreallocateMinFileBytes,
			SyncAtJobEnd:                 DefaultSyncAtJobEnd,
			SyncMinFileKiB:               DefaultSyncMinFileKiB,
			SyncWriteBehindMiB:           DefaultSyncWriteBehindMiB,
			FlattenDefaultLocation:       DefaultFlattenDefaultLocation,
			FlattenRecursive:             DefaultFlattenRecursive,
			FlattenRemoveEmptyDirs:       DefaultFlattenRemoveEmptyDirs,
			RenameFocusAfter:             DefaultRenameFocusAfter,
			FocusOtherPanelAfterTransfer: DefaultFocusOtherPanelAfterTransfer,
			RemoveDanglingDirs:           DefaultRemoveDanglingDirs,
		},
		Logging: LoggingConfig{
			Enabled: false,
			Level:   "info",
			Path:    "",
		},
		History: HistoryConfig{
			Zoxide: DefaultHistoryZoxide,
		},
		Bookmarks: BookmarksConfig{
			File: "",
		},
		UserMenu: UserMenuConfig{
			File:       "",
			LocalNames: []string{DefaultUserMenuFileName},
		},
		Commands: CommandsConfig{ForceColor: DefaultCommandsForceColor},
		Preview: PreviewConfig{
			Mode:                          DefaultPreviewMode,
			Style:                         DefaultPreviewStyle,
			LineNumbers:                   DefaultPreviewLineNumbers,
			Command:                       DefaultFilePreviewCommand,
			Images:                        DefaultPreviewImages,
			ImageProtocol:                 DefaultPreviewImageProtocol,
			TerminalSixel:                 DefaultPreviewTerminalSixel,
			TerminalKitty:                 DefaultPreviewTerminalKitty,
			TerminalKittyPlaceholder:      DefaultPreviewTerminalKittyPlaceholder,
			ImageMetadata:                 DefaultPreviewImageMetadata,
			VideoMetadata:                 DefaultPreviewVideoMetadata,
			VideoThumbCols:                DefaultPreviewVideoThumbCols,
			VideoThumbRows:                DefaultPreviewVideoThumbRows,
			VideoThumbWorkers:             DefaultPreviewVideoThumbWorkers,
			Prefetch:                      DefaultPreviewPrefetch,
			PrefetchAlways:                DefaultPreviewPrefetchAlways,
			QuickViewDisableOnInactiveNav: DefaultPreviewQuickViewDisableOnInactiveNav,
			PrefetchWorkers:               DefaultPreviewPrefetchWorkers,
			PrefetchWindow:                DefaultPreviewPrefetchWindow,
			ImageMaxEdgePx:                DefaultPreviewImageMaxEdgePx,
			TmuxSixelMaxEdgePx:            DefaultPreviewTmuxSixelMaxEdgePx,
			VideoThumbMaxEdgePx:           DefaultPreviewVideoThumbMaxEdgePx,
			PrefetchMemoryMaxMB:           DefaultPreviewPrefetchMemoryMaxMB,
			RenderCacheMaxMB:              DefaultPreviewRenderCacheMaxMB,
			VideoThumbCacheMaxMB:          DefaultPreviewVideoThumbCacheMaxMB,
		},
		SFTP: SFTPConfig{
			IdleTimeoutSecs: DefaultSFTPIdleTimeoutSecs,
			DialTimeoutSecs: DefaultSFTPDialTimeoutSecs,
			ListTimeoutSecs: DefaultSFTPListTimeoutSecs,
		},
		Editor: EditorConfig{Elevate: DefaultEditorElevate},
		Shell: ShellConfig{
			SyncCwdOnReturn:     DefaultShellSyncCwdOnReturn,
			Persistent:          DefaultShellPersistent,
			TerminalPanelHeight: DefaultShellTerminalPanelHeight,
		},
		Meta: MetaConfig{
			File:                "",
			LocalNames:          []string{DefaultMetaFileName},
			DefaultEntryWorkers: DefaultMetaEntryWorkers,
		},
		Pools: PoolsConfig{
			File: "",
		},
		MassRename: MassRenameConfig{
			File: "",
		},
		Compare: CompareConfig{
			ReadBufferKiB:       DefaultCompareReadBufferKiB,
			ChunkBytes:          DefaultCompareChunkBytes,
			FirstChunkBytes:     DefaultCompareFirstChunkBytes,
			StayOnVolumeDefault: DefaultCompareStayOnVolumeDefault,
		},
		Dedup: DedupConfig{
			HashConfirmBytes:  DefaultDedupHashConfirmBytes,
			FileProgressBytes: DefaultDedupFileProgressBytes,
		},
		FileIndex: FileIndexConfig{
			Database:             DefaultFileIndexDatabase,
			Workers:              DefaultFileIndexWorkers,
			DefaultProfile:       DefaultFileIndexProfile,
			BrowserScanMaxDepth:  DefaultFileIndexBrowserScanMaxDepth,
			AutoScan:             DefaultFileIndexAutoScan,
			AutoScanMaxSize:      DefaultFileIndexAutoScanMaxSize,
			Hash:                 DefaultFileIndexHash,
			ScanCommitIntervalMS: DefaultFileIndexScanCommitIntervalMS,
			StartBrowseWith:      DefaultFileIndexStartBrowseWith,
		},
	}
}

// DefaultPaths returns XDG-compliant config locations.
func DefaultPaths() (Paths, error) {
	configHome := os.Getenv("XDG_CONFIG_HOME")
	if configHome == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return Paths{}, fmt.Errorf("resolve home directory: %w", err)
		}
		configHome = filepath.Join(home, ".config")
	}

	configDir := filepath.Join(configHome, appDirName)
	return Paths{
		ConfigDir:        configDir,
		ConfigFile:       filepath.Join(configDir, fileName),
		ThemesDir:        filepath.Join(configDir, "themes"),
		PreviewStylesDir: filepath.Join(configDir, "themes", "preview"),
		KeybindingsFile:  filepath.Join(configDir, keybindingsFileBaseName),
	}, nil
}

// ConfigFileName returns the basename of the main configuration file (config.toml).
func ConfigFileName() string { return fileName }

// KeybindingsFileName returns the basename of the keybindings file (keybindings.toml).
func KeybindingsFileName() string { return keybindingsFileBaseName }

// Load resolves the default XDG paths and loads config.toml if present.
func Load() (Config, error) {
	paths, err := DefaultPaths()
	if err != nil {
		return Config{}, err
	}
	return LoadFromPaths(paths)
}

// LoadFromPaths loads config.toml from paths, merging it over built-in defaults.
func LoadFromPaths(paths Paths) (Config, error) {
	paths = paths.WithResolvedLocations()
	_ = chromastyles.LoadFromDir(paths.PreviewStylesDir)

	cfg := Default()
	configFile := paths.ConfigFile
	if configFile == "" && paths.ConfigDir != "" {
		configFile = filepath.Join(paths.ConfigDir, fileName)
	}
	if configFile == "" {
		return cfg, cfg.Validate()
	}

	meta, err := toml.DecodeFile(configFile, &cfg)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, cfg.Validate()
		}
		return Config{}, fmt.Errorf("load config %q: %w", configFile, err)
	}
	for _, key := range meta.Undecoded() {
		return Config{}, fmt.Errorf("load config %q: unknown field %q", configFile, key.String())
	}
	if err := (&cfg).Validate(); err != nil {
		return Config{}, fmt.Errorf("validate config %q: %w", configFile, err)
	}
	return cfg, nil
}

// WriteDefaultStub writes the full default configuration as TOML.
func WriteDefaultStub(filename string) error {
	if filename == "" {
		return fmt.Errorf("config stub filename is required")
	}

	var buffer bytes.Buffer
	if err := EncodeDefaultStub(&buffer); err != nil {
		return err
	}
	if err := os.WriteFile(filename, buffer.Bytes(), 0o644); err != nil {
		return fmt.Errorf("write config stub %q: %w", filename, err)
	}
	return nil
}

// EncodeDefaultStub writes the full default configuration as TOML.
func EncodeDefaultStub(w io.Writer) error {
	if err := toml.NewEncoder(w).Encode(Default()); err != nil {
		return fmt.Errorf("encode default config stub: %w", err)
	}
	return nil
}

func resolvePersistPaths(paths Paths) (configFile string, err error) {
	file := strings.TrimSpace(paths.ConfigFile)
	dir := strings.TrimSpace(paths.ConfigDir)
	switch {
	case file != "":
		return file, nil
	case dir != "":
		return filepath.Join(dir, fileName), nil
	default:
		return "", fmt.Errorf("config: ConfigFile or ConfigDir required to persist configuration")
	}
}

// CanPersist reports whether Paths identify a writable config.toml target.
func (paths Paths) CanPersist() bool {
	f, err := resolvePersistPaths(paths)
	return err == nil && f != ""
}

// WriteMergedPartial merges patch keys into config.toml using TOML as a generic document:
// absent files are written with only patched keys (minimal); existing files preserve other
// keys from the decoded map. Nested tables are merged recursively when both sides are maps.
//
// Leading comments in existing files cannot be preserved.
func WriteMergedPartial(paths Paths, patch map[string]interface{}) error {
	if len(patch) == 0 {
		return nil
	}
	configFile, err := resolvePersistPaths(paths)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(configFile), 0o755); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}

	var merged map[string]interface{}
	switch _, statErr := os.Stat(configFile); {
	case errors.Is(statErr, os.ErrNotExist):
		merged = shallowCloneRoot(patch)
	case statErr != nil:
		return fmt.Errorf("stat config %q: %w", configFile, statErr)
	default:
		raw, readErr := os.ReadFile(configFile)
		if readErr != nil {
			return fmt.Errorf("read config %q: %w", configFile, readErr)
		}
		rawTrim := strings.TrimSpace(string(raw))
		if rawTrim == "" {
			merged = shallowCloneRoot(patch)
		} else {
			decoded := make(map[string]interface{})
			if _, decErr := toml.Decode(rawTrim, &decoded); decErr != nil {
				return fmt.Errorf("parse config %q: %w", configFile, decErr)
			}
			mergeRoot(decoded, patch)
			merged = decoded
		}
	}

	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(merged); err != nil {
		return fmt.Errorf("encode config %q: %w", configFile, err)
	}
	out := bytes.TrimSuffix(buf.Bytes(), []byte{'\n'})
	payload := append(out, '\n')
	if err := atomicWrite(configFile, payload, 0o644); err != nil {
		return fmt.Errorf("write config %q: %w", configFile, err)
	}
	return nil
}

func atomicWrite(dest string, data []byte, perm fs.FileMode) error {
	dir := filepath.Dir(dest)
	temp, err := os.CreateTemp(dir, "."+filepath.Base(dest)+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := temp.Name()
	_, copyErr := temp.Write(data)
	syncErr := temp.Sync()
	closeErr := temp.Close()
	if copyErr != nil || syncErr != nil || closeErr != nil {
		_ = os.Remove(tmpPath)
		return errors.Join(copyErr, syncErr, closeErr)
	}
	if err := os.Chmod(tmpPath, perm); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, dest); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

func shallowCloneRoot(m map[string]interface{}) map[string]interface{} {
	if m == nil {
		return nil
	}
	out := make(map[string]interface{}, len(m))
	for key, val := range m {
		next, ok := val.(map[string]interface{})
		if ok {
			out[key] = shallowCloneRoot(next)
			continue
		}
		out[key] = val
	}
	return out
}

func mergeRoot(dst map[string]interface{}, patch map[string]interface{}) {
	for key, pv := range patch {
		next, ok := pv.(map[string]interface{})
		if !ok || next == nil {
			dst[key] = pv
			continue
		}
		ex, ok := dst[key].(map[string]interface{})
		if !ok || ex == nil {
			dst[key] = shallowCloneRoot(next)
			continue
		}
		mergeRoot(ex, next)
	}
}

// Validate clamps unsupported values to their valid defaults instead of rejecting
// the config. This allows users to write a forward-looking config.toml that works
// now and will work as features are added.
func (c *Config) Validate() error {
	if strings.TrimSpace(c.Theme) == "" {
		return fmt.Errorf("theme is required")
	}
	builtin := Default()
	c.validateGeneral(&builtin)
	c.validateCompareDedupShell(&builtin)
	c.validateSortAndDelete(&builtin)
	c.validateUI(&builtin)
	c.validateUIZoom(&builtin)
	c.validateFilter(&builtin)
	c.validateJobs(&builtin)
	c.validateJobsWorkerTiming(&builtin)
	c.validateJobsScan(&builtin)
	c.validateOperations(&builtin)
	if !validLoggingLevel(c.Logging.Level) {
		c.Logging.Level = builtin.Logging.Level
	}
	if len(c.UserMenu.LocalNames) == 0 {
		c.UserMenu.LocalNames = append([]string(nil), builtin.UserMenu.LocalNames...)
	}
	c.validatePreview(&builtin)
	c.validateSFTP(&builtin)
	c.validateMeta(&builtin)
	return nil
}

func (c *Config) validateGeneral(builtin *Config) {
	ds := strings.ToLower(strings.TrimSpace(c.Panels.DefaultSort))
	if ds == SortDiskUsage || ds == "disk-usage" {
		c.Panels.DefaultSort = SortName
		c.DiskUsage.IdleSizeSort = true
	}
	if c.DiskUsage.IdleSortDelayMS <= 0 {
		c.DiskUsage.IdleSortDelayMS = DefaultDiskUsageIdleSortDelayMS
	}
	if c.Panels.RefreshIntervalMS < 0 {
		c.Panels.RefreshIntervalMS = DefaultRefreshIntervalMS
	}
	if c.Panels.PendingMarkerDelayMS < -1 {
		c.Panels.PendingMarkerDelayMS = DefaultPendingMarkerDelayMS
	}
	if c.Panels.TreeRestoreTimeoutMS <= 0 {
		c.Panels.TreeRestoreTimeoutMS = DefaultTreeRestoreTimeoutMS
	}
	if c.Panels.RefreshIntervalMS > 0 {
		if c.Panels.RefreshIntervalMS < RefreshIntervalMinMS {
			c.Panels.RefreshIntervalMS = RefreshIntervalMinMS
		}
		if c.Panels.RefreshIntervalMS > RefreshIntervalMaxMS {
			c.Panels.RefreshIntervalMS = RefreshIntervalMaxMS
		}
	}
	if c.AdaptiveIO.InitialWorkers < 1 {
		c.AdaptiveIO.InitialWorkers = builtin.AdaptiveIO.InitialWorkers
	}
	if c.AdaptiveIO.MaxWorkers < c.AdaptiveIO.InitialWorkers {
		c.AdaptiveIO.MaxWorkers = c.AdaptiveIO.InitialWorkers
	}
	if c.AdaptiveIO.AdaptIntervalMS < AdaptiveIOAdaptIntervalMinMS {
		c.AdaptiveIO.AdaptIntervalMS = builtin.AdaptiveIO.AdaptIntervalMS
	}
}

func (c *Config) validateCompareDedupShell(builtin *Config) {
	if c.Compare.ReadBufferKiB < 1 {
		c.Compare.ReadBufferKiB = builtin.Compare.ReadBufferKiB
	}
	if c.Dedup.HashConfirmBytes < 0 {
		c.Dedup.HashConfirmBytes = 0
	}
	if c.Dedup.FileProgressBytes < 0 {
		c.Dedup.FileProgressBytes = 0
	}
	if c.Compare.ChunkBytes < 0 {
		c.Compare.ChunkBytes = 0
	}
	if c.Compare.FirstChunkBytes < 0 {
		c.Compare.FirstChunkBytes = 0
	}
	if c.Shell.TerminalPanelHeight < MinShellTerminalPanelHeight {
		c.Shell.TerminalPanelHeight = builtin.Shell.TerminalPanelHeight
	}
	c.FileIndex.Workers = min(max(c.FileIndex.Workers, 0), FileIndexWorkersMax)
	c.FileIndex.BrowserScanMaxDepth = max(c.FileIndex.BrowserScanMaxDepth, FileIndexBrowserScanMaxDepthUnlimited)
	c.FileIndex.ScanCommitIntervalMS = min(max(c.FileIndex.ScanCommitIntervalMS, FileIndexScanCommitIntervalMinMS), FileIndexScanCommitIntervalMaxMS)
}

func (c *Config) validateSortAndDelete(builtin *Config) {
	if !c.sortModeValid(c.Panels.DefaultSort) {
		c.Panels.DefaultSort = builtin.Panels.DefaultSort
	}
	if strings.TrimSpace(c.Panels.DefaultColumnProfile) == "" {
		c.Panels.DefaultColumnProfile = DefaultColumnProfile
	}
}

func (c *Config) validateUI(builtin *Config) {
	if c.UI.Status.MessageTTLSeconds < 0 {
		c.UI.Status.MessageTTLSeconds = builtin.UI.Status.MessageTTLSeconds
	}
	if c.UI.PathPickerValidateDelayMS < 0 {
		c.UI.PathPickerValidateDelayMS = builtin.UI.PathPickerValidateDelayMS
	}
	const debounceMaxMS = 30_000
	if c.UI.PathPickerValidateDelayMS > debounceMaxMS {
		c.UI.PathPickerValidateDelayMS = debounceMaxMS
	}
	if c.UI.SelectionSizeScanDebounceMS < 0 {
		c.UI.SelectionSizeScanDebounceMS = builtin.UI.SelectionSizeScanDebounceMS
	}
	if c.UI.SelectionSizeScanDebounceMS > debounceMaxMS {
		c.UI.SelectionSizeScanDebounceMS = debounceMaxMS
	}
	if c.UI.KeyRepeatDebounceMS < 0 {
		c.UI.KeyRepeatDebounceMS = builtin.UI.KeyRepeatDebounceMS
	}
	if c.UI.KeyRepeatDebounceMS > KeyRepeatDebounceMaxMS {
		c.UI.KeyRepeatDebounceMS = KeyRepeatDebounceMaxMS
	}
	if c.UI.MediaPreviewDebounceMS < 0 {
		c.UI.MediaPreviewDebounceMS = builtin.UI.MediaPreviewDebounceMS
	}
	if c.UI.MediaPreviewDebounceMS > KeyRepeatDebounceMaxMS {
		c.UI.MediaPreviewDebounceMS = KeyRepeatDebounceMaxMS
	}
	if c.UI.Find.QueryDebounceMS < 0 {
		c.UI.Find.QueryDebounceMS = builtin.UI.Find.QueryDebounceMS
	}
	if c.UI.Find.QueryDebounceMS > KeyRepeatDebounceMaxMS {
		c.UI.Find.QueryDebounceMS = KeyRepeatDebounceMaxMS
	}
	if c.UI.Find.MaxResults <= 0 {
		c.UI.Find.MaxResults = builtin.UI.Find.MaxResults
	}
	if c.UI.Find.ListNavIdleMS < 0 {
		c.UI.Find.ListNavIdleMS = builtin.UI.Find.ListNavIdleMS
	}
	if c.UI.SelectedPanelActivePercent < SelectedPanelActivePercentMin ||
		c.UI.SelectedPanelActivePercent > SelectedPanelActivePercentMax {
		c.UI.SelectedPanelActivePercent = DefaultSelectedPanelActivePercent
	}
}

func (c *Config) validateUIZoom(builtin *Config) {
	if c.UI.Zoom.ActivePercent <= 0 || c.UI.Zoom.InactivePercent <= 0 ||
		c.UI.Zoom.ActivePercent+c.UI.Zoom.InactivePercent != 100 {
		c.UI.Zoom.ActivePercent = DefaultPanelZoomActivePercent
		c.UI.Zoom.InactivePercent = DefaultPanelZoomInactivePercent
	}
	if c.UI.Zoom.MaxNameWidth < 0 {
		c.UI.Zoom.MaxNameWidth = builtin.UI.Zoom.MaxNameWidth
	}
	if c.UI.Zoom.MaxHeight < 0 {
		c.UI.Zoom.MaxHeight = builtin.UI.Zoom.MaxHeight
	}
	if !c.paneSplitOrientationValid(c.UI.Zoom.Orientation) {
		c.UI.Zoom.Orientation = DefaultPaneSplitOrientation
	}
	c.UI.OtherCopiesOrientation = strings.ToLower(strings.TrimSpace(c.UI.OtherCopiesOrientation))
	if o := c.UI.OtherCopiesOrientation; o != OtherCopiesFollow && !c.paneSplitOrientationValid(o) {
		c.UI.OtherCopiesOrientation = DefaultOtherCopiesOrientation
	}
	if !c.scrollModeValid(c.UI.Scroll.Mode) {
		c.UI.Scroll.Mode = DefaultScrollMode
	}
	switch c.UI.VolumeInfo {
	case VolumeInfoFull, VolumeInfoMedium, VolumeInfoSmall, VolumeInfoNone:
	default:
		c.UI.VolumeInfo = DefaultVolumeInfo
	}
	c.UI.ProgramStatusTmux = strings.ToLower(strings.TrimSpace(c.UI.ProgramStatusTmux))
	switch c.UI.ProgramStatusTmux {
	case ProgramStatusTmuxAuto, ProgramStatusTmuxNative, ProgramStatusTmuxPassthrough:
	default:
		c.UI.ProgramStatusTmux = DefaultProgramStatusTmux
	}
	if !c.panelScrollbarValid(c.UI.Scroll.Scrollbar) {
		c.UI.Scroll.Scrollbar = DefaultPanelScrollbar
	}
	if c.UI.Scroll.EdgeMargin < 0 {
		c.UI.Scroll.EdgeMargin = DefaultScrollEdgeMargin
	}
	if c.UI.Scroll.EdgeMargin > ScrollEdgeMarginMax {
		c.UI.Scroll.EdgeMargin = ScrollEdgeMarginMax
	}
	if c.UI.Status.LogMaxEntries <= 0 {
		c.UI.Status.LogMaxEntries = builtin.UI.Status.LogMaxEntries
	}
	const messageLogMaxCap = 50_000
	if c.UI.Status.LogMaxEntries > messageLogMaxCap {
		c.UI.Status.LogMaxEntries = messageLogMaxCap
	}
	normalizeCarousel(&c.Carousel)
}

func (c *Config) validateFilter(builtin *Config) {
	if c.Filter.Mode != FilterModeFuzzy {
		c.Filter.Mode = builtin.Filter.Mode
	}
	if c.Filter.Syntax != FilterSyntaxFZF {
		c.Filter.Syntax = builtin.Filter.Syntax
	}
	cm := strings.ToLower(strings.TrimSpace(c.Filter.CycleMatches))
	switch cm {
	case FilterCycleMatchesVisual, FilterCycleMatchesRanked:
		c.Filter.CycleMatches = cm
	default:
		c.Filter.CycleMatches = builtin.Filter.CycleMatches
	}
	validType := func(rx *string, def string) {
		if _, err := regexp.Compile(*rx); *rx == "" || err != nil {
			*rx = def
		}
	}
	t, b := &c.Filter.Types, builtin.Filter.Types
	validType(&t.Videos, b.Videos)
	validType(&t.Pictures, b.Pictures)
	validType(&t.Archives, b.Archives)
	validType(&t.Audio, b.Audio)
	validType(&t.Documents, b.Documents)
}

func (c *Config) validateJobs(builtin *Config) {
	if c.Jobs.KeepFinished <= 0 {
		c.Jobs.KeepFinished = builtin.Jobs.KeepFinished
	}
	switch rows := c.Jobs.OperationsMemoryRows; {
	case rows < 0:
		c.Jobs.OperationsMemoryRows = builtin.Jobs.OperationsMemoryRows
	case rows > 0 && rows < JobsOperationsMemoryRowsMin:
		c.Jobs.OperationsMemoryRows = JobsOperationsMemoryRowsMin
	}
	switch ms := c.Jobs.OperationsRefreshIntervalMS; {
	case ms < 0:
		c.Jobs.OperationsRefreshIntervalMS = builtin.Jobs.OperationsRefreshIntervalMS
	case ms > JobsOperationsRefreshIntervalMaxMS:
		c.Jobs.OperationsRefreshIntervalMS = JobsOperationsRefreshIntervalMaxMS
	}
	switch strings.ToLower(strings.TrimSpace(c.Jobs.OperationsLayout)) {
	case JobsOperationsLayoutSide, JobsOperationsLayoutBottom:
		c.Jobs.OperationsLayout = strings.ToLower(strings.TrimSpace(c.Jobs.OperationsLayout))
	default:
		c.Jobs.OperationsLayout = DefaultJobsOperationsLayout
	}
	switch order := strings.ToLower(strings.TrimSpace(c.Jobs.OperationsOrder)); order {
	case JobsOperationsOrderNewestFirst, JobsOperationsOrderNewestLast:
		c.Jobs.OperationsOrder = order
	default:
		c.Jobs.OperationsOrder = DefaultJobsOperationsOrder
	}
	if c.Jobs.ProgressUIWakeDebounceMS <= 0 {
		c.Jobs.ProgressUIWakeDebounceMS = builtin.Jobs.ProgressUIWakeDebounceMS
	}
	const jobsProgressTimingMinMS = JobsProgressTimingMinMS
	const jobsProgressTimingMaxMS = JobsProgressTimingMaxMS
	if c.Jobs.ProgressUIWakeDebounceMS < jobsProgressTimingMinMS {
		c.Jobs.ProgressUIWakeDebounceMS = jobsProgressTimingMinMS
	}
	if c.Jobs.ProgressUIWakeDebounceMS > jobsProgressTimingMaxMS {
		c.Jobs.ProgressUIWakeDebounceMS = jobsProgressTimingMaxMS
	}
	if c.Jobs.BlockerDialogNextDebounceMS < 0 {
		c.Jobs.BlockerDialogNextDebounceMS = 0
	}
	if c.Jobs.BlockerDialogNextDebounceMS > BlockerDialogNextDebounceMaxMS {
		c.Jobs.BlockerDialogNextDebounceMS = BlockerDialogNextDebounceMaxMS
	}
}

func (c *Config) validateJobsWorkerTiming(builtin *Config) {
	const jobsProgressTimingMinMS = JobsProgressTimingMinMS
	const jobsProgressTimingMaxMS = JobsProgressTimingMaxMS
	if c.Jobs.WorkerProgressMinIntervalMS <= 0 {
		c.Jobs.WorkerProgressMinIntervalMS = builtin.Jobs.WorkerProgressMinIntervalMS
	}
	if c.Jobs.WorkerProgressMinIntervalMS < jobsProgressTimingMinMS {
		c.Jobs.WorkerProgressMinIntervalMS = jobsProgressTimingMinMS
	}
	if c.Jobs.WorkerProgressMinIntervalMS > jobsProgressTimingMaxMS {
		c.Jobs.WorkerProgressMinIntervalMS = jobsProgressTimingMaxMS
	}
	const throughputChartWindowMinSec = 20
	const throughputChartWindowMaxSec = 120
	if c.Jobs.ThroughputChartWindowSec <= 0 {
		c.Jobs.ThroughputChartWindowSec = builtin.Jobs.ThroughputChartWindowSec
	}
	if c.Jobs.ThroughputChartWindowSec < throughputChartWindowMinSec {
		c.Jobs.ThroughputChartWindowSec = throughputChartWindowMinSec
	}
	if c.Jobs.ThroughputChartWindowSec > throughputChartWindowMaxSec {
		c.Jobs.ThroughputChartWindowSec = throughputChartWindowMaxSec
	}
	if c.Jobs.ThroughputChartColumnMS <= 0 {
		c.Jobs.ThroughputChartColumnMS = builtin.Jobs.ThroughputChartColumnMS
	}
	if c.Jobs.ThroughputChartColumnMS < ThroughputChartColumnMinMS {
		c.Jobs.ThroughputChartColumnMS = ThroughputChartColumnMinMS
	}
	if c.Jobs.ThroughputChartColumnMS > ThroughputChartColumnMaxMS {
		c.Jobs.ThroughputChartColumnMS = ThroughputChartColumnMaxMS
	}
}

func (c *Config) validateJobsScan(builtin *Config) {
	const jobsProgressTimingMinMS = JobsProgressTimingMinMS
	const jobsProgressTimingMaxMS = JobsProgressTimingMaxMS
	if c.Jobs.FreeSpacePollIntervalSecs < 0 {
		c.Jobs.FreeSpacePollIntervalSecs = builtin.Jobs.FreeSpacePollIntervalSecs
	}
	const freeSpacePollIntervalMaxSecs = 3600
	if c.Jobs.FreeSpacePollIntervalSecs > freeSpacePollIntervalMaxSecs {
		c.Jobs.FreeSpacePollIntervalSecs = freeSpacePollIntervalMaxSecs
	}
	if c.Jobs.ScanYieldIntervalMS <= 0 {
		c.Jobs.ScanYieldIntervalMS = builtin.Jobs.ScanYieldIntervalMS
	}
	if c.Jobs.ScanYieldIntervalMS < jobsProgressTimingMinMS {
		c.Jobs.ScanYieldIntervalMS = jobsProgressTimingMinMS
	}
	if c.Jobs.ScanYieldIntervalMS > jobsProgressTimingMaxMS {
		c.Jobs.ScanYieldIntervalMS = jobsProgressTimingMaxMS
	}
	if c.Jobs.ScanYieldWorkMS <= 0 {
		c.Jobs.ScanYieldWorkMS = builtin.Jobs.ScanYieldWorkMS
	}
	if c.Jobs.ScanYieldWorkMS < jobsProgressTimingMinMS {
		c.Jobs.ScanYieldWorkMS = jobsProgressTimingMinMS
	}
	if c.Jobs.ScanYieldWorkMS > jobsProgressTimingMaxMS {
		c.Jobs.ScanYieldWorkMS = jobsProgressTimingMaxMS
	}
	if c.Jobs.ScanProgressMinIntervalMS <= 0 {
		c.Jobs.ScanProgressMinIntervalMS = builtin.Jobs.ScanProgressMinIntervalMS
	}
	if c.Jobs.ScanProgressMinIntervalMS < jobsProgressTimingMinMS {
		c.Jobs.ScanProgressMinIntervalMS = jobsProgressTimingMinMS
	}
	if c.Jobs.ScanProgressMinIntervalMS > jobsProgressTimingMaxMS {
		c.Jobs.ScanProgressMinIntervalMS = jobsProgressTimingMaxMS
	}
}

func (c *Config) validateOperations(builtin *Config) {
	if c.Operations.CopyBufferKiB <= 0 {
		c.Operations.CopyBufferKiB = builtin.Operations.CopyBufferKiB
	}
	if c.Operations.DiskSpaceCheckMinFileBytes < 0 {
		c.Operations.DiskSpaceCheckMinFileBytes = builtin.Operations.DiskSpaceCheckMinFileBytes
	}
	if c.Operations.SyncWriteBehindMiB < 0 {
		c.Operations.SyncWriteBehindMiB = builtin.Operations.SyncWriteBehindMiB
	}
	loc := strings.ToLower(strings.TrimSpace(c.Operations.FlattenDefaultLocation))
	if loc != FlattenDefaultLocationActive && loc != FlattenDefaultLocationInactive {
		c.Operations.FlattenDefaultLocation = builtin.Operations.FlattenDefaultLocation
	} else {
		c.Operations.FlattenDefaultLocation = loc
	}
}

func (c *Config) validatePreview(builtin *Config) {
	if strings.TrimSpace(c.Preview.Command) == "" {
		c.Preview.Command = builtin.Preview.Command
	}
	mode := strings.ToLower(strings.TrimSpace(c.Preview.Mode))
	switch mode {
	case PreviewModeExternal:
		c.Preview.Mode = PreviewModeExternal
	case "", PreviewModeInternal:
		c.Preview.Mode = PreviewModeInternal
	default:
		c.Preview.Mode = builtin.Preview.Mode
	}
	c.Preview.Style = previewValidateStyle(c.Preview.Style)
	switch strings.ToLower(strings.TrimSpace(c.Preview.ImageProtocol)) {
	case PreviewImageProtocolSixel:
		c.Preview.ImageProtocol = PreviewImageProtocolSixel
	case PreviewImageProtocolKitty:
		c.Preview.ImageProtocol = PreviewImageProtocolKitty
	case PreviewImageProtocolUeberzug:
		c.Preview.ImageProtocol = PreviewImageProtocolUeberzug
	case "", PreviewImageProtocolAuto:
		c.Preview.ImageProtocol = PreviewImageProtocolAuto
	default:
		c.Preview.ImageProtocol = builtin.Preview.ImageProtocol
	}
	c.Preview.TerminalSixel = validateTerminalCapability(c.Preview.TerminalSixel, builtin.Preview.TerminalSixel)
	c.Preview.TerminalKitty = validateTerminalCapability(c.Preview.TerminalKitty, builtin.Preview.TerminalKitty)
	c.Preview.TerminalKittyPlaceholder = validateTerminalCapability(c.Preview.TerminalKittyPlaceholder, builtin.Preview.TerminalKittyPlaceholder)
	switch strings.ToLower(strings.TrimSpace(c.Preview.ImageMetadata)) {
	case PreviewImageMetadataOff, PreviewImageMetadataBasic, PreviewImageMetadataEssentials, PreviewImageMetadataFull:
		c.Preview.ImageMetadata = strings.ToLower(strings.TrimSpace(c.Preview.ImageMetadata))
	default:
		c.Preview.ImageMetadata = builtin.Preview.ImageMetadata
	}
	if c.Preview.VideoThumbCols < PreviewVideoThumbGridMin || c.Preview.VideoThumbCols > PreviewVideoThumbGridMax {
		c.Preview.VideoThumbCols = builtin.Preview.VideoThumbCols
	}
	if c.Preview.VideoThumbRows < PreviewVideoThumbGridMin || c.Preview.VideoThumbRows > PreviewVideoThumbGridMax {
		c.Preview.VideoThumbRows = builtin.Preview.VideoThumbRows
	}
	if c.Preview.VideoThumbWorkers < PreviewVideoThumbWorkersMin || c.Preview.VideoThumbWorkers > PreviewVideoThumbWorkersMax {
		c.Preview.VideoThumbWorkers = builtin.Preview.VideoThumbWorkers
	}
	if c.Preview.PrefetchWorkers < PreviewPrefetchWorkersMin || c.Preview.PrefetchWorkers > PreviewPrefetchWorkersMax {
		c.Preview.PrefetchWorkers = builtin.Preview.PrefetchWorkers
	}
	if c.Preview.PrefetchWindow < PreviewPrefetchWindowMin || c.Preview.PrefetchWindow > PreviewPrefetchWindowMax {
		c.Preview.PrefetchWindow = builtin.Preview.PrefetchWindow
	}
	if c.Preview.ImageMaxEdgePx != 0 && c.Preview.ImageMaxEdgePx < PreviewImageMaxEdgePxMin {
		c.Preview.ImageMaxEdgePx = PreviewImageMaxEdgePxMin
	}
	if c.Preview.TmuxSixelMaxEdgePx < PreviewImageMaxEdgePxMin {
		c.Preview.TmuxSixelMaxEdgePx = builtin.Preview.TmuxSixelMaxEdgePx
	}
	if c.Preview.VideoThumbMaxEdgePx < PreviewImageMaxEdgePxMin {
		c.Preview.VideoThumbMaxEdgePx = builtin.Preview.VideoThumbMaxEdgePx
	}
	if c.Preview.PrefetchMemoryMaxMB < 1 {
		c.Preview.PrefetchMemoryMaxMB = builtin.Preview.PrefetchMemoryMaxMB
	}
	if c.Preview.RenderCacheMaxMB < 1 {
		c.Preview.RenderCacheMaxMB = builtin.Preview.RenderCacheMaxMB
	}
	if c.Preview.VideoThumbCacheMaxMB < 1 {
		c.Preview.VideoThumbCacheMaxMB = builtin.Preview.VideoThumbCacheMaxMB
	}
	if c.Preview.Mode == PreviewModeExternal {
		if _, err := cmdrun.PreviewCommandArgv(c.Preview.Command, "/tmp/pc-preview-validate", 80); err != nil {
			c.Preview.Command = builtin.Preview.Command
		}
	}
	if len(c.Preview.Commands) > 0 {
		kept := c.Preview.Commands[:0]
		for _, rule := range c.Preview.Commands {
			if strings.TrimSpace(rule.Command) == "" {
				continue
			}
			if _, err := cmdrun.PreviewCommandArgv(rule.Command, "/tmp/pc-preview-validate", 80); err != nil {
				continue
			}
			kept = append(kept, rule)
		}
		c.Preview.Commands = kept
	}
}

// validateTerminalCapability normalizes a [preview] terminal_* tri-state value to
// "auto"/"yes"/"no", falling back to fallback for anything else (mirrors ImageProtocol's
// switch/normalize pattern above).
func validateTerminalCapability(v, fallback string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case PreviewTerminalCapabilityYes:
		return PreviewTerminalCapabilityYes
	case PreviewTerminalCapabilityNo:
		return PreviewTerminalCapabilityNo
	case "", PreviewTerminalCapabilityAuto:
		return PreviewTerminalCapabilityAuto
	default:
		return fallback
	}
}

func (c *Config) validateSFTP(builtin *Config) {
	if c.SFTP.IdleTimeoutSecs < 15 {
		c.SFTP.IdleTimeoutSecs = builtin.SFTP.IdleTimeoutSecs
	}
	if c.SFTP.IdleTimeoutSecs > 3600 {
		c.SFTP.IdleTimeoutSecs = 3600
	}
	if c.SFTP.DialTimeoutSecs < 5 {
		c.SFTP.DialTimeoutSecs = builtin.SFTP.DialTimeoutSecs
	}
	if c.SFTP.DialTimeoutSecs > 300 {
		c.SFTP.DialTimeoutSecs = 300
	}
	if c.SFTP.ListTimeoutSecs < 5 {
		c.SFTP.ListTimeoutSecs = builtin.SFTP.ListTimeoutSecs
	}
	if c.SFTP.ListTimeoutSecs > 300 {
		c.SFTP.ListTimeoutSecs = 300
	}
}

func (c *Config) validateMeta(builtin *Config) {
	if len(c.Meta.LocalNames) == 0 {
		c.Meta.LocalNames = append([]string(nil), builtin.Meta.LocalNames...)
	}
	if c.Meta.DefaultEntryWorkers < 1 {
		c.Meta.DefaultEntryWorkers = builtin.Meta.DefaultEntryWorkers
	}
	const metaWorkersMax = 64
	if c.Meta.DefaultEntryWorkers > metaWorkersMax {
		c.Meta.DefaultEntryWorkers = metaWorkersMax
	}
}

func (c Config) sortModeValid(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case SortName, SortExtension, SortSize, SortMtime:
		return true
	default:
		return false
	}
}

func (c Config) scrollModeValid(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case ScrollModeMinimal, ScrollModeCenter, ScrollModeEdge:
		return true
	default:
		return false
	}
}

func (c Config) panelScrollbarValid(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case PanelScrollbarNone, PanelScrollbarThumb, PanelScrollbarBar:
		return true
	default:
		return false
	}
}

func (c Config) paneSplitOrientationValid(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case PaneSplitSideBySide, PaneSplitStacked:
		return true
	default:
		return false
	}
}

func validLoggingLevel(level string) bool {
	switch strings.ToLower(level) {
	case "debug", "info", "warn", "error":
		return true
	default:
		return false
	}
}

func previewValidateStyle(name string) string {
	n := strings.TrimSpace(name)
	if n == "" {
		return DefaultPreviewStyle
	}
	if canonical := chromastyles.CanonicalName(n); canonical != "" {
		return canonical
	}
	return DefaultPreviewStyle
}

// NormalizePreviewStyle returns a valid Chroma style registry name.
func NormalizePreviewStyle(name string) string {
	return previewValidateStyle(name)
}
