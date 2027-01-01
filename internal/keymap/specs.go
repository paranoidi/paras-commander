package keymap

import "strconv"

// HelpViews is a bitmask of views whose F1 help lists the action.
// The zero value means the action appears in no F1 help — used for
// dialog-overlay-only shortcuts documented by the dialog itself.
type HelpViews uint16

const (
	HelpBrowser HelpViews = 1 << iota
	HelpJobs
	HelpCommands
	HelpMessages
	HelpCompare
	HelpDedup
	HelpUnique
	HelpCopies
	HelpFilePreview
	// HelpSelectedStrip is only a leader-menu scope (leaderMenuViewSpecs): no ActionSpec.Views
	// is tagged with it and it is not in helpAllViews.
	HelpSelectedStrip
	// HelpFindDialog is only a leader-menu scope (leaderMenuViewSpecs), like HelpSelectedStrip.
	HelpFindDialog
)

// Tagging shorthands for DefaultActionSpecs.
const (
	helpAllViews      = HelpBrowser | HelpJobs | HelpCommands | HelpMessages | HelpCompare | HelpDedup | HelpUnique | HelpCopies | HelpFilePreview
	helpAllButPreview = helpAllViews &^ HelpFilePreview // menu bar and list nav are absent in file preview
)

// ActionSpec describes one configurable action: its stable ID, human-friendly
// display metadata, default chord strings, and search keywords.
type ActionSpec struct {
	// ID is the stable TOML action identifier (e.g. "file.copy").
	ID string
	// Title is a short human-readable name (e.g. "Copy").
	Title string
	// Section groups actions in the help screen (e.g. "File").
	Section string
	// Views selects which views' F1 help lists the action (zero = none).
	Views HelpViews
	// DefaultKeys is the built-in chord strings (e.g. []string{"F5"}); empty = unbound by default.
	DefaultKeys []string
	// PreferredKey is the visual label shown in menus, footer, and help summary.
	// When empty, the first DefaultKey (if any) is used.
	PreferredKey string
	// Keywords are extra fuzzy-search terms for the help screen.
	Keywords []string
	// LeaderKey is the activation character for the leader menu (empty = excluded).
	// Lowercase and uppercase are distinct (f vs F). Use lowercase for the frequent action
	// and uppercase for a related secondary action on the same letter. Non-letters (e.g. ?) allowed.
	LeaderKey string
	// LeaderLabel overrides Title for the leader-menu row label (empty = Title), for an action
	// whose group title already supplies the context the help title has to spell out.
	LeaderLabel string
	// CopyMenuKey is the activation character for the `"` copy menu (empty = excluded).
	CopyMenuKey string
	// CopyMenuLabel overrides Title for the copy-menu row label (empty = Title).
	CopyMenuLabel string
	// FileIndexMenuKey is the activation letter in the fileindex menu (ActionFileIndexMenu;
	// empty = excluded). Case-sensitive; it is the action's default chord letter in lowercase.
	FileIndexMenuKey string
	// PreviewMenuKey is the activation character for the `:` fullscreen-preview menu
	// (empty = excluded). Letters only; case-sensitive (r vs R).
	PreviewMenuKey string
}

// HelpSectionOrder is the curated section display order for the F1 help dialog's browse
// mode (empty filter query). It is the single source of truth for section grouping order;
// a Section value absent from this list (e.g. a future addition here in specs.go that this
// list wasn't updated for) falls back to alphabetical order after the known sections rather
// than panicking or being dropped.
var HelpSectionOrder = []string{
	"File",
	"Selection",
	"Git",
	"View",
	"Tools",
	"Navigation",
	"Fileindex",
	"Display",
	"App",
	"Find",
	"Pin",
	"Text editing",
	"Find duplicates",
	"Jobs",
	"Commands",
	"Messages",
	"Preview",
	"Shell",
	"UI",
}

// HelpSectionPriority maps each HelpSectionOrder entry to its position, for sorting help
// entries into section-contiguous order. A Section absent from this map (i.e. not in
// HelpSectionOrder) is not present as a key; callers must handle that case themselves.
var HelpSectionPriority = func() map[string]int {
	m := make(map[string]int, len(HelpSectionOrder))
	for i, s := range HelpSectionOrder {
		m[s] = i
	}
	return m
}()

// DefaultActionSpecs returns all known configurable actions in display order.
func DefaultActionSpecs() []ActionSpec {
	specs := []ActionSpec{
		// ── App ──
		{
			ID:             ActionAppQuit,
			Views:          helpAllViews,
			Title:          "Quit",
			Section:        "App",
			DefaultKeys:    []string{"F10", "C-M-q"},
			PreferredKey:   "F10",
			Keywords:       []string{"exit", "close"},
			LeaderKey:      "q",
			PreviewMenuKey: "q",
		},
		{
			ID:           ActionAppQuitImmediate,
			Views:        helpAllViews,
			Title:        "Quit without confirmation",
			Section:      "App",
			DefaultKeys:  []string{"S-F10", "C-M-x"},
			PreferredKey: "S-F10",
			Keywords:     []string{"exit", "close", "force", "kill"},
		},
		{
			ID:           ActionAppOpenMenu,
			Views:        helpAllButPreview,
			Title:        "Open menu",
			Section:      "App",
			DefaultKeys:  []string{"F9", "M-m"},
			PreferredKey: "F9",
			Keywords:     []string{"menu bar"},
		},
		{
			ID:           ActionAppShowHelp,
			Title:        "Help",
			Section:      "App",
			DefaultKeys:  []string{"F1", "?"},
			PreferredKey: "F1",
			Keywords:     []string{"help screen"},
			LeaderKey:    "?",
		},
		{
			ID:           ActionAppUserMenu,
			Views:        helpAllButPreview,
			Title:        "User menu",
			Section:      "App",
			DefaultKeys:  []string{"F2", ";"},
			PreferredKey: "F2",
			Keywords:     []string{"menu.toml", "custom commands"},
			LeaderKey:    "X",
		},
		{
			ID:           ActionAppLeaderMenu,
			Views:        HelpBrowser,
			Title:        "Function menu",
			Section:      "App",
			DefaultKeys:  []string{":"},
			PreferredKey: ":",
			Keywords:     []string{"function menu", "colon", "shortcuts"},
		},
		{
			ID:           ActionAppCopyMenu,
			Views:        HelpBrowser,
			Title:        "Copy to clipboard menu",
			Section:      "App",
			DefaultKeys:  []string{"\""},
			PreferredKey: "\"",
			Keywords:     []string{"copy to clipboard menu", "copy menu", "clipboard", "quote"},
			LeaderKey:    "\"",
			LeaderLabel:  "Clipboard menu",
		},
		{
			ID:          ActionClipboardCopyFileURL,
			Views:       HelpBrowser,
			Title:       "Copy file URL",
			Section:     "App",
			Keywords:    []string{"clipboard", "path", "url", "copy"},
			CopyMenuKey: "c",
		},
		{
			ID:          ActionClipboardCopyDirURL,
			Views:       HelpBrowser,
			Title:       "Copy directory URL",
			Section:     "App",
			Keywords:    []string{"clipboard", "directory", "dirname", "url", "copy"},
			CopyMenuKey: "d",
		},
		{
			ID:          ActionClipboardCopyFilename,
			Views:       HelpBrowser,
			Title:       "Copy filename",
			Section:     "App",
			Keywords:    []string{"clipboard", "basename", "name", "copy"},
			CopyMenuKey: "f",
		},
		{
			ID:          ActionClipboardCopyFilenameWithoutExt,
			Views:       HelpBrowser,
			Title:       "Copy filename without extension",
			Section:     "App",
			Keywords:    []string{"clipboard", "stem", "name", "copy"},
			CopyMenuKey: "n",
		},
		{
			ID:          ActionClipboardCopyFileContents,
			Views:       HelpBrowser,
			Title:       "Copy file contents",
			Section:     "App",
			Keywords:    []string{"clipboard", "contents", "text", "copy"},
			CopyMenuKey: "o",
		},
		{
			ID:          ActionClipboardGitMenu,
			Views:       HelpBrowser,
			Title:       "Relative to git root",
			Section:     "App",
			Keywords:    []string{"clipboard", "git", "relative", "path", "copy"},
			CopyMenuKey: "g",
		},
		{
			ID:            ActionClipboardCopyGitFilePath,
			Views:         HelpBrowser,
			Title:         "Copy file path relative to git root",
			Section:       "App",
			Keywords:      []string{"clipboard", "git", "relative", "path", "copy"},
			CopyMenuKey:   "c",
			CopyMenuLabel: "Copy file URL",
		},
		{
			ID:            ActionClipboardCopyGitDirPath,
			Views:         HelpBrowser,
			Title:         "Copy directory path relative to git root",
			Section:       "App",
			Keywords:      []string{"clipboard", "git", "relative", "path", "directory", "copy"},
			CopyMenuKey:   "d",
			CopyMenuLabel: "Copy directory URL",
		},
		{
			ID:           ActionAppUserMenuEdit,
			Views:        helpAllButPreview,
			Title:        "Edit user menu",
			Section:      "App",
			DefaultKeys:  []string{"S-F2", "C-M-u"},
			PreferredKey: "S-F2",
			Keywords:     []string{"menu.toml", "editor", "custom commands"},
		},
		{
			ID:           ActionAppDropToShell,
			Views:        HelpBrowser,
			Title:        "Open shell",
			Section:      "Display",
			DefaultKeys:  []string{"C-o"},
			PreferredKey: "C-o",
			Keywords:     []string{"shell", "subshell", "ctrl-o", "terminal"},
			LeaderKey:    "O",
		},
		{
			ID:           ActionAppShellInsertPaths,
			Views:        HelpBrowser,
			Title:        "Send paths to shell",
			Section:      "Shell",
			DefaultKeys:  []string{"M-Enter", "S-Enter"},
			PreferredKey: "M-Enter",
			Keywords:     []string{"shell", "insert", "filename", "command line", "alt-enter", "shift-enter", "inject"},
		},

		// ── Shell panel ──
		{
			ID:           ActionTerminalTogglePanel,
			Views:        HelpBrowser,
			Title:        "Show/hide shell panel",
			Section:      "Shell",
			DefaultKeys:  []string{"C-M-p"},
			PreferredKey: "C-M-p",
			Keywords:     []string{"terminal", "shell", "panel", "strip", "embedded"},
		},
		{
			ID:           ActionTerminalFocus,
			Views:        HelpBrowser,
			Title:        "Focus shell",
			Section:      "Shell",
			DefaultKeys:  []string{"M-p"},
			PreferredKey: "M-p",
			Keywords:     []string{"terminal", "shell", "focus", "switch", "panel"},
		},
		{
			ID:           ActionTerminalGrow,
			Views:        HelpBrowser,
			Title:        "Grow shell panel",
			Section:      "Shell",
			DefaultKeys:  nil, // overlay: DefaultTerminalOverlayKeys
			PreferredKey: "C-k",
			Keywords:     []string{"terminal", "resize", "taller", "grow"},
		},
		{
			ID:           ActionTerminalShrink,
			Views:        HelpBrowser,
			Title:        "Shrink shell panel",
			Section:      "Shell",
			DefaultKeys:  nil, // overlay: DefaultTerminalOverlayKeys
			PreferredKey: "C-j",
			Keywords:     []string{"terminal", "resize", "shorter", "shrink"},
		},

		// ── Panel navigation ──
		{
			ID:          ActionPanelSwitch,
			Views:       HelpBrowser | HelpDedup | HelpCompare | HelpUnique | HelpCopies,
			Title:       "Switch panel",
			Section:     "Navigation",
			DefaultKeys: []string{"tab"},
			Keywords:    []string{"focus", "toggle panel"},
		},
		{
			ID:           ActionPanelFocusSelected,
			Views:        HelpBrowser | HelpDedup,
			Title:        "Focus selected panel",
			Section:      "Navigation",
			DefaultKeys:  []string{"C-s"},
			PreferredKey: "C-s",
			Keywords:     []string{"selections", "strip"},
		},
		{
			ID:           ActionPanelSelectedToggleTree,
			Views:        HelpBrowser | HelpDedup,
			Title:        "Toggle tree view",
			Section:      "Selection",
			DefaultKeys:  nil, // overlay: DefaultSelectedStripOverlayKeys
			PreferredKey: "M-t",
			LeaderKey:    "t",
			Keywords:     []string{"selected", "strip", "tree", "folders", "nested"},
		},
		{
			ID:           ActionPanelOpenSelectedRoot,
			Views:        HelpBrowser,
			Title:        "Go to selected common root",
			LeaderKey:    "g",
			Section:      "Navigation",
			DefaultKeys:  []string{"C-M-g"},
			PreferredKey: "C-M-g",
			Keywords:     []string{"selections", "root", "common", "navigate"},
		},
		{
			ID:           ActionPanelSelectParentDirs,
			Views:        HelpBrowser,
			Title:        "Select parent dirs",
			LeaderKey:    "p",
			Section:      "Navigation",
			PreferredKey: "F2",
			Keywords:     []string{"selections", "containing", "directories", "parent", "convert", "strip", "F2"},
		},
		{
			ID:          ActionPanelToggleHideInactive,
			Views:       HelpBrowser,
			Title:       "Hide inactive panel",
			Section:     "Navigation",
			DefaultKeys: []string{"S-tab"},
			Keywords:    []string{"shift-tab", "single panel", "hide panel"},
		},
		{
			ID:          ActionPanelViMotionToggle,
			Views:       helpAllViews,
			Title:       "Toggle vi-motion mode",
			Section:     "Navigation",
			DefaultKeys: []string{"`", "§"}, // same physical key on US and Nordic layouts
			Keywords:    []string{"vim", "vi", "hjkl", "modal", "normal mode"},
			LeaderKey:   "z",
		},
		{
			ID:          ActionNavUp,
			Views:       helpAllButPreview,
			Title:       "Cursor up",
			Section:     "Navigation",
			DefaultKeys: []string{"up"},
			Keywords:    []string{"previous"},
		},
		{
			ID:          ActionNavDown,
			Views:       helpAllButPreview,
			Title:       "Cursor down",
			Section:     "Navigation",
			DefaultKeys: []string{"down"},
			Keywords:    []string{"next"},
		},
		{
			ID:          ActionNavPageUp,
			Views:       helpAllButPreview,
			Title:       "Page up",
			Section:     "Navigation",
			DefaultKeys: []string{"pgup"},
			Keywords:    []string{"scroll"},
		},
		{
			ID:          ActionNavPageDown,
			Views:       helpAllButPreview,
			Title:       "Page down",
			Section:     "Navigation",
			DefaultKeys: []string{"pgdn"},
			Keywords:    []string{"scroll"},
		},
		{
			ID:          ActionNavTop,
			Views:       helpAllButPreview,
			Title:       "First entry",
			Section:     "Navigation",
			DefaultKeys: []string{"home"},
			Keywords:    []string{"top", "beginning"},
		},
		{
			ID:          ActionNavBottom,
			Views:       helpAllButPreview,
			Title:       "Last entry",
			Section:     "Navigation",
			DefaultKeys: []string{"end"},
			Keywords:    []string{"bottom"},
		},
		{
			ID:           ActionNavOpen,
			Views:        HelpBrowser | HelpCompare | HelpDedup,
			Title:        "Open directory or file",
			Section:      "Navigation",
			DefaultKeys:  []string{"enter"},
			PreferredKey: "Enter",
			Keywords:     []string{"open", "select", "xdg-open", "open file"},
		},
		{
			ID:           ActionNavOpenCurrent,
			Views:        HelpBrowser | HelpCompare | HelpDedup,
			Title:        "Open directory or highlighted file",
			Section:      "Navigation",
			DefaultKeys:  []string{"right"},
			PreferredKey: "→",
			Keywords:     []string{"open", "enter", "xdg-open", "open file", "highlighted", "cursor"},
		},
		{
			ID:           ActionNavParent,
			Views:        HelpBrowser,
			Title:        "Parent directory",
			Section:      "Navigation",
			DefaultKeys:  []string{"left", "backspace"},
			PreferredKey: "←",
			Keywords:     []string{"up", "back"},
		},
		{
			ID:           ActionNavHome,
			Views:        HelpBrowser,
			Title:        "Home directory",
			Section:      "Navigation",
			DefaultKeys:  []string{"~"},
			PreferredKey: "~",
			Keywords:     []string{"home", "~", "cd"},
		},
		{
			ID:           ActionNavNavigateTo,
			Views:        HelpBrowser,
			Title:        "Navigate to path",
			Section:      "Navigation",
			DefaultKeys:  []string{"/"},
			PreferredKey: "/",
			Keywords:     []string{"go to", "goto", "cd", "jump", "path", "location", "root"},
		},
		{
			ID:          ActionNavForward,
			Views:       HelpBrowser,
			Title:       "Forward history",
			Section:     "Navigation",
			DefaultKeys: []string{"M-right"},
			Keywords:    []string{"back", "re-enter"},
		},
		{
			ID:          ActionNavBackward,
			Views:       HelpBrowser,
			Title:       "Backward history",
			Section:     "Navigation",
			DefaultKeys: []string{"M-left"},
			Keywords:    []string{"forward", "re-enter", "timeline"},
		},
		{
			ID:          ActionPanelHistoryDialog,
			Views:       HelpBrowser,
			Title:       "Directory history",
			Section:     "Navigation",
			DefaultKeys: []string{"M-h"},
			Keywords:    []string{"history", "picker", "navigate"},
			LeaderKey:   "h",
		},
		{
			ID:           ActionPanelGitFilterMenu,
			Views:        HelpBrowser,
			Title:        "Git menu",
			Section:      "Navigation",
			DefaultKeys:  []string{"M-g"},
			PreferredKey: "M-g",
			LeaderKey:    "G",
			Keywords:     []string{"git", "filter", "staged", "unstaged", "tracked", "untracked", "stage", "untrack", "commit", "push", "pull"},
		},
		{
			ID:           ActionPanelFolderColorMenu,
			Views:        HelpBrowser,
			Title:        "Folder color menu",
			Section:      "View",
			DefaultKeys:  []string{"M-C"},
			PreferredKey: "M-C",
			Keywords:     []string{"folder", "color", "colour", "nemo", "icon", "tint"},
		},
		{
			ID:           ActionPanelHistoryBothPanels,
			Title:        "Both panels history",
			Section:      "Navigation",
			DefaultKeys:  nil, // overlay: DefaultHistoryDialogOverlayKeys
			PreferredKey: "F5",
			Keywords:     []string{"history dialog", "merge", "both panels", "toggle"},
		},
		{
			ID:           ActionHelpTextEditKeys,
			Title:        "Text edit keys",
			Section:      "Navigation",
			DefaultKeys:  nil, // overlay: DefaultHelpDialogOverlayKeys
			PreferredKey: "F2",
			Keywords:     []string{"help dialog", "text editing", "input", "readline"},
		},
		{
			ID:           ActionHelpLegend,
			Title:        "Icon legend",
			Section:      "Navigation",
			DefaultKeys:  nil, // overlay: DefaultHelpDialogOverlayKeys
			PreferredKey: "F1",
			Keywords:     []string{"help dialog", "icons", "legend", "file list"},
		},
		{
			ID:           ActionHelpFindByKey,
			Title:        "Find action by keypress",
			Section:      "Navigation",
			DefaultKeys:  nil, // overlay: DefaultHelpDialogOverlayKeys
			PreferredKey: "F4",
			Keywords:     []string{"help dialog", "what does this key do", "lookup", "reverse"},
		},
		{
			ID:           ActionUserMenuBack,
			Title:        "User menu: parent menu",
			Section:      "Navigation",
			DefaultKeys:  nil, // overlay: DefaultUserMenuOverlayKeys
			PreferredKey: "Left",
			Keywords:     []string{"user menu", "submenu", "back", "parent"},
		},
		{
			ID:           ActionEditConfig,
			Title:        "Edit config file",
			Section:      "Navigation",
			DefaultKeys:  nil, // overlays: DefaultUserMenuOverlayKeys, DefaultColumnsDialogOverlayKeys, DefaultConfigDialogOverlayKeys
			PreferredKey: "F4",
			Keywords:     []string{"menu.toml", "meta.toml", "config.toml", "editor", "user menu", "columns", "configuration"},
		},
		{
			ID:           ActionPanelFindDialog,
			Views:        HelpBrowser,
			Title:        "Find files",
			Section:      "Tools",
			DefaultKeys:  []string{"C-f"},
			PreferredKey: "C-f",
			Keywords:     []string{"find", "search", "recursive", "fuzzy", "locate"},
			LeaderKey:    "f",
		},
		{
			ID:           ActionPanelJumpDialog,
			Views:        HelpBrowser,
			Title:        "Jump to directory",
			Section:      "Tools",
			DefaultKeys:  []string{"M-c"},
			PreferredKey: "M-c",
			Keywords:     []string{"jump", "cd", "quick", "directory", "fuzzy", "change directory"},
			LeaderKey:    "t",
		},
		{
			ID:           ActionPanelPinDialog,
			Views:        HelpBrowser,
			Title:        "Pinned items",
			Section:      "Navigation",
			DefaultKeys:  []string{"M-n"},
			PreferredKey: "M-n",
			Keywords:     []string{"pin", "pinned", "bookmark", "jump", "quick access"},
			LeaderKey:    "N",
		},
		{
			ID:           ActionPanelRefresh,
			Views:        HelpBrowser | HelpDedup | HelpUnique,
			Title:        "Refresh panel",
			Section:      "Navigation",
			DefaultKeys:  []string{"C-y"},
			PreferredKey: "C-y",
			Keywords:     []string{"reload"},
			LeaderKey:    "y",
		},
		{
			ID:           ActionPanelExternalBrowser,
			Views:        HelpBrowser | HelpJobs | HelpCommands | HelpCompare | HelpDedup | HelpFilePreview | HelpUnique,
			Title:        "External browser",
			Section:      "Navigation",
			DefaultKeys:  []string{"M-x"},
			PreferredKey: "M-x",
			Keywords:     []string{"xdg-open", "gui", "file manager", "finder"},
			LeaderKey:    "e",
		},
		{
			ID:           ActionPanelOpenDirInOther,
			Views:        HelpBrowser,
			Title:        "Open directory in other panel",
			Section:      "Navigation",
			DefaultKeys:  []string{"M-o"},
			PreferredKey: "M-o",
			Keywords:     []string{"inactive", "split", "cd", "other panel"},
		},
		{
			ID:           ActionPanelOpenDirInOtherFocus,
			Views:        HelpBrowser,
			Title:        "Open directory in other panel and focus",
			Section:      "Navigation",
			DefaultKeys:  []string{"C-M-S-o"},
			PreferredKey: "C-M-S-o",
			Keywords:     []string{"inactive", "split", "cd", "other panel", "focus", "switch"},
		},
		{
			ID:           ActionPanelOpenDirInOtherNewTab,
			Views:        HelpBrowser,
			Title:        "Open directory in other panel in a new tab",
			Section:      "Navigation",
			DefaultKeys:  []string{"C-t", "C-Enter", "C-M-o"},
			PreferredKey: "C-t",
			Keywords:     []string{"inactive", "split", "cd", "other panel", "tab", "new tab"},
			LeaderKey:    "T",
			LeaderLabel:  "Open in new tab",
		},
		{
			ID:           ActionPanelOpenActivePathInOtherNewTab,
			Views:        HelpBrowser,
			Title:        "Open current path in other panel in a new tab",
			Section:      "Navigation",
			DefaultKeys:  []string{"C-M-i"},
			PreferredKey: "C-M-i",
			Keywords:     []string{"inactive", "split", "cd", "cwd", "other panel", "tab", "new tab"},
		},
		{
			ID:           ActionPanelOpenActivePathInOther,
			Views:        HelpBrowser,
			Title:        "Open current path in other panel",
			Section:      "Navigation",
			DefaultKeys:  []string{"S-down", "M-i"},
			PreferredKey: "M-i",
			Keywords:     []string{"inactive", "split", "cd", "cwd", "other panel"},
		},
		{
			ID:           ActionPanelOpenParentInOther,
			Views:        HelpBrowser,
			Title:        "Open parent directory in other panel",
			Section:      "Navigation",
			DefaultKeys:  []string{"S-up"},
			PreferredKey: "S-up",
			Keywords:     []string{"inactive", "split", "cd", "parent", "up", "other panel"},
		},
		{
			ID:           ActionPanelToggleSync,
			Views:        HelpBrowser,
			Title:        "Toggle panel sync",
			Section:      "Navigation",
			DefaultKeys:  []string{"M-y"},
			PreferredKey: "M-y",
			Keywords:     []string{"sync", "follow", "mirror", "latch", "other panel"},
		},
		{
			ID:           ActionPanelComparePanels,
			Views:        HelpBrowser,
			Title:        "Compare panels",
			Section:      "Tools",
			DefaultKeys:  []string{"C-M-c"},
			PreferredKey: "C-M-c",
			Keywords:     []string{"diff", "hash", "sync", "mirror", "relocated", "missing"},
			LeaderKey:    "C",
		},
		{
			ID:           ActionPanelFindDuplicates,
			Views:        HelpBrowser,
			Title:        "Find duplicates",
			Section:      "Tools",
			DefaultKeys:  []string{"C-M-f"},
			PreferredKey: "C-M-f",
			Keywords:     []string{"duplicate", "dedup", "dupes", "hash", "identical", "remove"},
			LeaderKey:    "P",
		},
		{
			ID:          ActionPanelFilterDialog,
			Views:       HelpBrowser,
			Title:       "Filter",
			Section:     "View",
			DefaultKeys: []string{"M-f"},
			Keywords:    []string{"regex", "glob", "pattern", "narrow", "hide", "shell"},
			LeaderKey:   "F",
		},
		{
			ID:          ActionCompareClose,
			Views:       HelpCompare,
			Title:       "Close compare view",
			Section:     "Navigation",
			DefaultKeys: nil, // overlay: DefaultCompareOverlayKeys
			Keywords:    []string{"back", "browser"},
			LeaderKey:   "c",
			LeaderLabel: "Close",
		},
		{
			ID:          ActionCompareCycleFilter,
			Views:       HelpCompare,
			Title:       "Compare category filter",
			Section:     "Navigation",
			DefaultKeys: nil, // overlay: DefaultCompareOverlayKeys
			Keywords:    []string{"equal", "relocated", "missing", "diff"},
			LeaderKey:   "C",
			LeaderLabel: "Choose categories",
		},
		{
			ID:          ActionCompareResetFilter,
			Views:       HelpCompare,
			Title:       "Reset compare filter to All",
			Section:     "Navigation",
			DefaultKeys: nil, // overlay: DefaultCompareOverlayKeys
			Keywords:    []string{"clear", "all", "show all"},
			LeaderKey:   "r",
			LeaderLabel: "Reset all filters",
		},
		{
			ID:          ActionCompareFilterDialog,
			Views:       HelpCompare,
			Title:       "Filter",
			Section:     "Navigation",
			DefaultKeys: nil, // overlay: DefaultCompareOverlayKeys
			Keywords:    []string{"regex", "glob", "pattern", "narrow", "hide", "name"},
			LeaderKey:   "f",
			LeaderLabel: "Filter by name",
		},
		{
			ID:          ActionCompareRefresh,
			Views:       HelpCompare,
			Title:       "Refresh compare",
			Section:     "Navigation",
			DefaultKeys: nil, // overlay: DefaultCompareOverlayKeys
			Keywords:    []string{"rescan", "rehash"},
			LeaderKey:   "R",
			LeaderLabel: "Refresh",
		},
		{
			ID:          ActionCompareMerge,
			Views:       HelpCompare,
			Title:       "Compare merge",
			Section:     "Navigation",
			DefaultKeys: nil, // overlay: DefaultCompareOverlayKeys
			Keywords:    []string{"sync", "reconcile", "copy", "duplicate"},
			LeaderKey:   "m",
			LeaderLabel: "Merge",
		},
		{
			ID:          ActionCompareToggleEmpty,
			Views:       HelpCompare,
			Title:       "Toggle empty files",
			Section:     "Navigation",
			DefaultKeys: nil, // overlay: DefaultCompareOverlayKeys
			Keywords:    []string{"empty", "zero", "hide", "ignore"},
			LeaderKey:   "t",
		},
		{
			ID:          ActionCompareRelocatedName,
			Views:       HelpCompare,
			Title:       "Merge relocated file with this column's name",
			Section:     "Navigation",
			DefaultKeys: nil, // overlay: DefaultCompareOverlayKeys
			Keywords:    []string{"relocated", "rename", "name", "merge", "moved"},
			LeaderKey:   "N",
			LeaderLabel: "Name from this column",
		},
		{
			ID:          ActionCompareRename,
			Views:       HelpCompare,
			Title:       "Rename file",
			Section:     "File",
			DefaultKeys: nil, // overlay: DefaultCompareOverlayKeys
			Keywords:    []string{"rename", "name"},
			LeaderKey:   "a",
		},
		{
			ID:          ActionCompareMassRename,
			Views:       HelpCompare,
			Title:       "Mass rename",
			Section:     "File",
			DefaultKeys: nil, // overlay: DefaultCompareOverlayKeys
			Keywords:    []string{"rename", "mass", "batch", "regex"},
			LeaderKey:   "M",
		},
		{
			ID:          ActionCompareFilterLeftOnly,
			Views:       HelpCompare,
			Title:       "Show left only category",
			Section:     "Navigation",
			DefaultKeys: nil, // overlay: DefaultCompareOverlayKeys
			Keywords:    []string{"category", "filter", "missing", "one-sided"},
			LeaderKey:   "l",
			LeaderLabel: "Left only",
		},
		{
			ID:          ActionCompareFilterRightOnly,
			Views:       HelpCompare,
			Title:       "Show right only category",
			Section:     "Navigation",
			DefaultKeys: nil, // overlay: DefaultCompareOverlayKeys
			Keywords:    []string{"category", "filter", "missing", "one-sided"},
			LeaderKey:   "i",
			LeaderLabel: "Right only",
		},
		{
			ID:          ActionCompareFilterModified,
			Views:       HelpCompare,
			Title:       "Show modified category",
			Section:     "Navigation",
			DefaultKeys: nil, // overlay: DefaultCompareOverlayKeys
			Keywords:    []string{"category", "filter", "content", "diff", "different"},
			LeaderKey:   "D",
			LeaderLabel: "Modified",
		},
		{
			ID:          ActionCompareFilterRelocated,
			Views:       HelpCompare,
			Title:       "Show relocated category",
			Section:     "Navigation",
			DefaultKeys: nil, // overlay: DefaultCompareOverlayKeys
			Keywords:    []string{"category", "filter", "moved", "renamed"},
			LeaderKey:   "o",
			LeaderLabel: "Relocated",
		},
		{
			ID:          ActionCompareFilterAll,
			Views:       HelpCompare,
			Title:       "Show all categories",
			Section:     "Navigation",
			DefaultKeys: nil, // overlay: DefaultCompareOverlayKeys
			Keywords:    []string{"category", "filter", "check", "every"},
			LeaderKey:   "A",
			LeaderLabel: "All",
		},
		{
			ID:          ActionCompareSelectSaveDefault,
			Title:       "Save compare select kinds as default",
			Section:     "View",
			DefaultKeys: nil, // overlay: DefaultCompareSelectDialogOverlayKeys
			Keywords:    []string{"compare", "select", "kind", "default", "save", "remember"},
		},
		{
			ID:          ActionDedupClose,
			Views:       HelpDedup,
			Title:       "Close view",
			Section:     "Find duplicates",
			DefaultKeys: nil, // overlay: DefaultDedupOverlayKeys
			Keywords:    []string{"back", "browser"},
			LeaderKey:   "x",
		},
		{
			ID:          ActionDedupToggleSort,
			Views:       HelpDedup,
			Title:       "Toggle sort order",
			Section:     "Find duplicates",
			DefaultKeys: nil, // overlay: DefaultDedupOverlayKeys
			Keywords:    []string{"sort", "path", "wasted", "order"},
			LeaderKey:   "t",
		},
		{
			ID:          ActionDedupToggleEmpty,
			Views:       HelpDedup,
			Title:       "Toggle empty files",
			Section:     "Find duplicates",
			DefaultKeys: nil, // overlay: DefaultDedupOverlayKeys
			Keywords:    []string{"empty", "zero", "hide", "ignore"},
			LeaderKey:   "T",
		},
		{
			ID:          ActionDedupFilterDialog,
			Views:       HelpDedup,
			Title:       "Filter",
			Section:     "Find duplicates",
			DefaultKeys: nil, // overlay: DefaultDedupOverlayKeys
			Keywords:    []string{"regex", "glob", "pattern", "narrow", "hide", "name"},
			LeaderKey:   "f",
		},
		{
			ID:          ActionDedupToggleNode,
			Views:       HelpDedup,
			Title:       "Expand/collapse directory",
			Section:     "Find duplicates",
			DefaultKeys: nil, // overlay: DefaultDedupOverlayKeys
			Keywords:    []string{"tree", "expand", "collapse", "fold", "node"},
			LeaderKey:   "e",
		},
		{
			ID:          ActionDedupCollapse,
			Views:       HelpDedup,
			Title:       "Collapse dir / go up",
			Section:     "Find duplicates",
			DefaultKeys: nil, // overlay: DefaultDedupOverlayKeys
			Keywords:    []string{"tree", "collapse", "fold", "parent"},
			LeaderKey:   "c",
		},
		{
			ID:          ActionDedupToggleTree,
			Views:       HelpDedup,
			Title:       "Groups / directory view",
			Section:     "Find duplicates",
			DefaultKeys: nil, // overlay: DefaultDedupOverlayKeys
			Keywords:    []string{"tree", "view", "mode", "directory", "group"},
			LeaderKey:   "G",
		},
		{
			ID:          ActionDedupCollapseAll,
			Views:       HelpDedup,
			Title:       "Collapse all",
			Section:     "Find duplicates",
			DefaultKeys: nil, // overlay: DefaultDedupOverlayKeys
			Keywords:    []string{"tree", "collapse", "fold", "all"},
			LeaderKey:   "C",
		},
		{
			ID:          ActionDedupExpandAll,
			Views:       HelpDedup,
			Title:       "Expand all",
			Section:     "Find duplicates",
			DefaultKeys: nil, // overlay: DefaultDedupOverlayKeys
			Keywords:    []string{"tree", "expand", "unfold", "all"},
			LeaderKey:   "a",
		},
		{
			ID:          ActionDedupExpandCopies,
			Views:       HelpDedup,
			Title:       "Expand folders to show copies",
			Section:     "Find duplicates",
			DefaultKeys: nil, // overlay: DefaultDedupOverlayKeys
			Keywords:    []string{"expand", "copies", "reveal", "related"},
			LeaderKey:   "s",
		},
		{
			ID:          ActionDedupCollapseCopies,
			Views:       HelpDedup,
			Title:       "Collapse folders holding copies",
			Section:     "Find duplicates",
			DefaultKeys: nil, // overlay: DefaultDedupOverlayKeys
			Keywords:    []string{"collapse", "copies", "hide", "related"},
			LeaderKey:   "H",
		},
		{
			ID:          ActionDedupPrevDir,
			Views:       HelpDedup,
			Title:       "Previous directory",
			Section:     "Find duplicates",
			DefaultKeys: nil, // overlay: DefaultDedupOverlayKeys
			Keywords:    []string{"directory", "folder", "up", "previous", "jump"},
			LeaderKey:   "p",
		},
		{
			ID:          ActionDedupNextDir,
			Views:       HelpDedup,
			Title:       "Next directory",
			Section:     "Find duplicates",
			DefaultKeys: nil, // overlay: DefaultDedupOverlayKeys
			Keywords:    []string{"directory", "folder", "down", "next", "jump"},
			LeaderKey:   "N",
		},
		{
			ID:          ActionDedupMarkKeep,
			Views:       HelpDedup,
			Title:       "Mark to keep",
			Section:     "Find duplicates",
			DefaultKeys: nil, // overlay: DefaultDedupOverlayKeys
			Keywords:    []string{"keep", "survivor", "duplicate", "dedup"},
			LeaderKey:   "m",
		},
		{
			ID:          ActionDedupPrevPane,
			Views:       HelpDedup,
			Title:       "Previous pane",
			Section:     "Find duplicates",
			DefaultKeys: nil, // overlay: DefaultDedupOverlayKeys
			Keywords:    []string{"pane", "focus", "previous", "shift-tab", "back"},
		},
		{
			ID:          ActionDedupCompare,
			Views:       HelpDedup,
			Title:       "Compare directories",
			Section:     "Find duplicates",
			DefaultKeys: nil, // overlay: DefaultDedupOverlayKeys
			Keywords:    []string{"compare", "diff", "directory", "merge"},
			LeaderKey:   "D",
		},
		{
			ID:          ActionDedupHashPotential,
			Views:       HelpDedup,
			Title:       "Fully hash potential duplicates",
			Section:     "Find duplicates",
			DefaultKeys: nil, // overlay: DefaultDedupOverlayKeys
			Keywords:    []string{"fileindex", "hash", "potential", "verify", "confirm", "fast"},
			LeaderKey:   "P",
		},

		// ── Find unique files ──
		{
			ID:          ActionUniqueClose,
			Views:       HelpUnique,
			Title:       "Close view",
			Section:     "Find unique files",
			DefaultKeys: nil, // overlay: DefaultUniqueOverlayKeys
			Keywords:    []string{"back", "browser"},
			LeaderKey:   "x",
		},
		{
			ID:          ActionUniqueToggleNode,
			Views:       HelpUnique,
			Title:       "Expand directory or step inside",
			Section:     "Find unique files",
			DefaultKeys: nil, // overlay: DefaultUniqueOverlayKeys
			Keywords:    []string{"expand", "tree", "open"},
			LeaderKey:   "n",
		},
		{
			ID:          ActionUniqueCollapse,
			Views:       HelpUnique,
			Title:       "Collapse directory or go to parent",
			Section:     "Find unique files",
			DefaultKeys: nil, // overlay: DefaultUniqueOverlayKeys
			Keywords:    []string{"collapse", "tree", "parent"},
			LeaderKey:   "p",
		},
		{
			ID:          ActionUniqueCollapseAll,
			Views:       HelpUnique,
			Title:       "Collapse all",
			Section:     "Find unique files",
			DefaultKeys: nil, // overlay: DefaultUniqueOverlayKeys
			Keywords:    []string{"collapse", "tree", "all"},
			LeaderKey:   "l",
		},
		{
			ID:          ActionUniqueExpandAll,
			Views:       HelpUnique,
			Title:       "Expand all",
			Section:     "Find unique files",
			DefaultKeys: nil, // overlay: DefaultUniqueOverlayKeys
			Keywords:    []string{"expand", "tree", "all"},
			LeaderKey:   "e",
		},
		{
			ID:          ActionUniquePrevDir,
			Views:       HelpUnique,
			Title:       "Previous directory",
			Section:     "Find unique files",
			DefaultKeys: nil, // overlay: DefaultUniqueOverlayKeys
			Keywords:    []string{"directory", "jump", "previous"},
			LeaderKey:   "P",
		},
		{
			ID:          ActionUniqueNextDir,
			Views:       HelpUnique,
			Title:       "Next directory",
			Section:     "Find unique files",
			DefaultKeys: nil, // overlay: DefaultUniqueOverlayKeys
			Keywords:    []string{"directory", "jump", "next"},
			LeaderKey:   "N",
		},
		{
			ID:          ActionUniquePrevPane,
			Views:       HelpUnique,
			Title:       "Previous pane",
			Section:     "Find unique files",
			DefaultKeys: nil, // overlay: DefaultUniqueOverlayKeys
			Keywords:    []string{"pane", "focus", "switch"},
		},
		{
			ID:          ActionUniqueHashUnverified,
			Views:       HelpUnique,
			Title:       "Fully hash unverified files",
			Section:     "Find unique files",
			DefaultKeys: nil, // overlay: DefaultUniqueOverlayKeys
			Keywords:    []string{"fileindex", "hash", "unverified", "verify", "confirm", "fast"},
			LeaderKey:   "h",
		},

		// ── Other copies ──
		{
			ID:           ActionCopiesClose,
			Views:        HelpCopies,
			Title:        "Close view",
			Section:      "Other copies",
			DefaultKeys:  nil, // overlay: DefaultCopiesOverlayKeys
			Keywords:     []string{"back", "browser"},
			PreferredKey: "esc",
			LeaderKey:    "x",
		},
		{
			ID:          ActionCopiesPrevPane,
			Views:       HelpCopies,
			Title:       "Previous pane",
			Section:     "Other copies",
			DefaultKeys: nil, // overlay: DefaultCopiesOverlayKeys
			Keywords:    []string{"pane", "focus", "switch"},
		},

		// ── Disk usage ──
		{
			ID:          ActionPanelDiskUsageScan,
			Views:       HelpBrowser,
			Title:       "Disk usage scan",
			Section:     "View",
			DefaultKeys: []string{"M-d"},
			Keywords:    []string{"size", "subtree"},
			LeaderKey:   "D",
		},
		{
			ID:          ActionPreviewGenerateVideoThumbs,
			Views:       HelpBrowser,
			Title:       "Generate video thumbnails",
			LeaderLabel: "Pre-generate thumbnails",
			Section:     "View",
			DefaultKeys: []string{"M-H"},
			Keywords:    []string{"preview", "movie", "cache", "ffmpeg", "recursive", "pregenerate"},
			LeaderKey:   "H",
		},
		{
			ID:          ActionPanelDiskUsageClear,
			Views:       HelpBrowser,
			Title:       "Abort and clear disk usage",
			Section:     "View",
			DefaultKeys: []string{"M-C-d"},
			Keywords:    []string{"abort", "cancel", "stop", "reset", "forget", "cache"},
		},
		{
			ID:          ActionPanelDirSize,
			Views:       HelpBrowser,
			Title:       "Calculate directory size",
			Section:     "View",
			DefaultKeys: []string{"M-space"},
			Keywords:    []string{"size", "du", "directory", "space"},
		},

		// ── Selection ──
		{
			ID:          ActionPanelSelectToggle,
			Views:       HelpBrowser | HelpCompare | HelpDedup | HelpUnique | HelpCopies,
			Title:       "Toggle selection",
			Section:     "Selection",
			DefaultKeys: []string{"insert", "space"},
			Keywords:    []string{"select", "mark"},
			LeaderKey:   "S",
		},
		{
			ID:          ActionPanelSelectRange,
			Views:       HelpBrowser | HelpCompare | HelpDedup | HelpUnique,
			Title:       "Select range",
			Section:     "Selection",
			DefaultKeys: []string{"M-k"},
			Keywords:    []string{"range", "mark", "shift", "block"},
			LeaderKey:   "k",
		},
		{
			ID:          ActionPanelSelectGroup,
			Views:       HelpBrowser | HelpCompare | HelpDedup,
			Title:       "Select group",
			Section:     "Selection",
			DefaultKeys: []string{"+"},
			Keywords:    []string{"pattern", "glob"},
			LeaderKey:   "g",
		},
		{
			ID:          ActionPanelUnselectGroup,
			Views:       HelpBrowser | HelpCompare | HelpDedup,
			Title:       "Unselect group",
			Section:     "Selection",
			DefaultKeys: []string{"-", "M-u"},
			Keywords:    []string{"pattern", "glob", "deselect"},
			LeaderKey:   "u",
		},
		{
			ID:          ActionPanelInvertSelection,
			Views:       HelpBrowser | HelpDedup | HelpCompare,
			Title:       "Invert selection",
			Section:     "Selection",
			DefaultKeys: []string{"*", "C-i"},
			Keywords:    []string{"reverse"},
			LeaderKey:   "i",
		},
		{
			ID:          ActionPanelClearSelection,
			Views:       HelpBrowser | HelpDedup | HelpCompare | HelpUnique | HelpCopies,
			Title:       "Unselect all",
			Section:     "Selection",
			DefaultKeys: []string{"C-u"},
			Keywords:    []string{"deselect", "unmark", "clear"},
			LeaderKey:   "U",
		},
		{
			ID:           ActionPanelStashToggle,
			Views:        HelpBrowser,
			Title:        "Toggle selection stash",
			Section:      "Selection",
			DefaultKeys:  []string{"C-M-insert"},
			PreferredKey: "C-M-insert",
			Keywords:     []string{"stash", "clipboard", "buffer", "selection"},
		},
		{
			ID:           ActionPanelPinToggle,
			Views:        HelpBrowser | HelpCompare | HelpDedup | HelpUnique,
			Title:        "Toggle pin",
			Section:      "Selection",
			DefaultKeys:  []string{"M-insert"},
			PreferredKey: "M-insert",
			Keywords:     []string{"pin", "bookmark", "mark", "quick access"},
			LeaderKey:    "n",
		},

		// ── Sort & display ──
		{
			ID:           ActionPanelSortDialog,
			Views:        HelpBrowser,
			Title:        "Sort dialog",
			Section:      "View",
			DefaultKeys:  []string{"M-s"},
			PreferredKey: "M-s",
			Keywords:     []string{"order"},
			LeaderKey:    "s",
		},
		{
			ID:          ActionPanelCycleSort,
			Views:       HelpBrowser,
			Title:       "Cycle sort mode",
			Section:     "View",
			DefaultKeys: nil, // unbound by default
			Keywords:    []string{"order"},
		},
		{
			ID:          ActionPanelCycleColumnProfile,
			Views:       HelpBrowser,
			Title:       "Cycle column profile",
			Section:     "View",
			DefaultKeys: []string{"M-t"},
			Keywords:    []string{"columns", "profile", "listing", "modified", "permissions", "owner", "group", "brief"},
		},
		{
			ID:          ActionPanelToggleCarousel,
			Views:       HelpBrowser,
			Title:       "Toggle carousel view",
			Section:     "View",
			DefaultKeys: []string{"M-v"},
			Keywords:    []string{"carousel", "columns", "preview", "parent", "child", "godu"},
		},
		{
			ID:          ActionPanelToggleTree,
			Views:       HelpBrowser,
			Title:       "Toggle tree view / expand directory",
			Section:     "View",
			DefaultKeys: nil,
			Keywords:    []string{"tree", "expand", "collapse", "directory", "nested"},
		},
		{
			ID:          ActionPanelTreeExpand,
			Views:       HelpBrowser,
			Title:       "Expand / deepen tree row",
			Section:     "View",
			DefaultKeys: []string{"C-right"},
			Keywords:    []string{"tree", "expand", "directory", "nested"},
		},
		{
			ID:          ActionPanelTreeCollapse,
			Views:       HelpBrowser,
			Title:       "Collapse tree row",
			Section:     "View",
			DefaultKeys: []string{"C-left"},
			Keywords:    []string{"tree", "collapse", "directory", "nested"},
		},
		{
			ID:          ActionPanelTreeCollapseAll,
			Views:       HelpBrowser,
			Title:       "Collapse all one level (tree)",
			Section:     "View",
			DefaultKeys: []string{"M-C-left"},
			Keywords:    []string{"tree", "collapse", "all", "shallow", "directory", "nested"},
		},
		{
			ID:          ActionPanelTreeCollapseAllFull,
			Views:       HelpBrowser,
			Title:       "Collapse all (tree)",
			Section:     "View",
			DefaultKeys: []string{"M-S-left"},
			Keywords:    []string{"tree", "collapse", "all", "full", "directory", "nested"},
		},
		{
			ID:          ActionPanelTreeExpandAllShallow,
			Views:       HelpBrowser,
			Title:       "Expand all one level (tree)",
			Section:     "View",
			DefaultKeys: []string{"M-C-right"},
			Keywords:    []string{"tree", "expand", "all", "shallow", "directory", "nested"},
		},
		{
			ID:          ActionPanelTreeExpandAllFull,
			Views:       HelpBrowser,
			Title:       "Expand all to max depth (tree)",
			Section:     "View",
			DefaultKeys: []string{"M-S-right"},
			Keywords:    []string{"tree", "expand", "all", "full", "max", "depth", "directory", "nested"},
		},
		{
			ID:          ActionPanelTreePrevSiblingDir,
			Views:       HelpBrowser,
			Title:       "Previous sibling directory (tree)",
			Section:     "View",
			DefaultKeys: []string{"M-up"},
			Keywords:    []string{"tree", "sibling", "directory", "previous", "jump"},
		},
		{
			ID:          ActionPanelTreeNextSiblingDir,
			Views:       HelpBrowser,
			Title:       "Next sibling directory (tree)",
			Section:     "View",
			DefaultKeys: []string{"M-down"},
			Keywords:    []string{"tree", "sibling", "directory", "next", "jump"},
		},
		{
			ID:          ActionPanelToggleZoomActivePanel,
			Views:       HelpBrowser,
			Title:       "Toggle zoom active panel",
			Section:     "View",
			DefaultKeys: []string{"M-z"},
			Keywords:    []string{"zoom", "layout", "wide", "column", "split"},
		},
		{
			ID:           ActionPanelToggleSplitOrientation,
			Views:        HelpBrowser | HelpDedup | HelpUnique | HelpCopies,
			Title:        "Toggle split orientation",
			Section:      "View",
			DefaultKeys:  []string{"C-M-space"},
			PreferredKey: "C-M-space",
			Keywords:     []string{"layout", "stacked", "horizontal", "vertical", "split", "orientation"},
		},
		{
			ID:           ActionPanelSwapPanes,
			Views:        HelpBrowser,
			Title:        "Swap panels",
			Section:      "View",
			DefaultKeys:  []string{"C-space"},
			PreferredKey: "C-space",
			Keywords:     []string{"swap", "order", "left", "right", "top", "bottom", "panes"},
		},
		{
			ID:          ActionPanelReverseSort,
			Views:       HelpBrowser,
			Title:       "Reverse sort",
			Section:     "View",
			DefaultKeys: nil, // unbound by default
			Keywords:    []string{"order", "direction"},
		},
		{
			ID:          ActionGitStage,
			Views:       HelpBrowser,
			Title:       "Git stage",
			Section:     "Git",
			DefaultKeys: []string{"M-+"},
			Keywords:    []string{"git", "add", "stage", "index"},
		},
		{
			ID:          ActionGitUnstage,
			Views:       HelpBrowser,
			Title:       "Git unstage",
			Section:     "Git",
			DefaultKeys: []string{"M--"},
			Keywords:    []string{"git", "reset", "unstage", "index"},
		},
		{
			ID:          ActionGitUntrack,
			Views:       HelpBrowser,
			Title:       "Git untrack",
			Section:     "Git",
			DefaultKeys: nil, // unbound by default; git menu letter R
			Keywords:    []string{"git", "rm", "untrack", "cached", "index"},
		},
		{
			ID:          ActionPanelToggleHidden,
			Views:       HelpBrowser | HelpUnique,
			Title:       "Toggle hidden files",
			Section:     "View",
			DefaultKeys: []string{"M-."},
			Keywords:    []string{"show", "hide", "dotfiles", "gitignore", "ignored"},
			LeaderKey:   ".",
		},
		{
			ID:          ActionPanelColumns,
			Views:       HelpBrowser,
			Title:       "Columns",
			Section:     "View",
			DefaultKeys: []string{"M-,"},
			Keywords:    []string{"meta", "column", "profile", "listing", "owner", "group", "permissions", "modified", "fileindex"},
			LeaderKey:   ",",
		},
		{
			ID:           ActionPanelMetaEdit,
			Views:        HelpBrowser,
			Title:        "Edit meta commands",
			Section:      "View",
			DefaultKeys:  []string{"S-M-,", "M-;"},
			PreferredKey: "S-M-,",
			Keywords:     []string{"meta", "meta.toml", "editor", "column", "command"},
		},

		{
			ID:          ActionColumnsSaveProfile,
			Title:       "Save column profile",
			Section:     "View",
			DefaultKeys: nil, // overlay: DefaultColumnsDialogOverlayKeys
			Keywords:    []string{"column", "profile", "save", "overwrite"},
		},
		{
			ID:          ActionColumnsLoadProfile,
			Title:       "Load column profile",
			Section:     "View",
			DefaultKeys: nil, // overlay: DefaultColumnsDialogOverlayKeys
			Keywords:    []string{"column", "profile", "load"},
		},
		{
			ID:          ActionColumnsDeleteProfile,
			Title:       "Delete column profile",
			Section:     "View",
			DefaultKeys: nil, // overlay: DefaultColumnsDialogOverlayKeys
			Keywords:    []string{"column", "profile", "delete"},
		},
		{
			ID:          ActionColumnsDefaultProfile,
			Title:       "Set startup column profile",
			Section:     "View",
			DefaultKeys: nil, // overlay: DefaultColumnsDialogOverlayKeys
			Keywords:    []string{"column", "profile", "default", "startup"},
		},
		{
			ID:          ActionPatternLoad,
			Title:       "Load saved filter / select pattern",
			Section:     "View",
			DefaultKeys: nil, // overlay: DefaultPatternDialogOverlayKeys
			Keywords:    []string{"filter", "select", "group", "pattern", "load", "saved"},
		},
		{
			ID:          ActionPatternSave,
			Title:       "Save filter / select pattern",
			Section:     "View",
			DefaultKeys: nil, // overlay: DefaultPatternDialogOverlayKeys
			Keywords:    []string{"filter", "select", "group", "pattern", "save", "overwrite"},
		},
		{
			ID:          ActionPatternHistory,
			Title:       "Filter / select pattern history",
			Section:     "View",
			DefaultKeys: nil, // overlay: DefaultPatternDialogOverlayKeys
			Keywords:    []string{"filter", "select", "group", "pattern", "history", "recent"},
		},
		{
			ID:          ActionPatternDelete,
			Title:       "Delete saved filter / select pattern",
			Section:     "View",
			DefaultKeys: nil, // overlay: DefaultPatternDialogOverlayKeys
			Keywords:    []string{"filter", "select", "group", "pattern", "delete", "remove"},
		},

		{
			ID:           ActionThemeToggleAutoReload,
			Title:        "Theme picker: toggle auto reload of the highlighted theme",
			Section:      "View",
			DefaultKeys:  nil, // overlay: DefaultThemeDialogOverlayKeys
			PreferredKey: "F5",
			Keywords:     []string{"theme", "reload", "watch", "disk", "auto"},
		},
		{
			ID:           ActionThemePrevPreview,
			Title:        "Theme picker: previous preview page",
			Section:      "View",
			DefaultKeys:  nil, // overlay: DefaultThemeDialogOverlayKeys
			PreferredKey: "pgup",
			Keywords:     []string{"theme", "preview", "page", "previous", "back", "menu", "jobs", "progress"},
		},
		{
			ID:           ActionThemeNextPreview,
			Title:        "Theme picker: next preview page",
			Section:      "View",
			DefaultKeys:  nil, // overlay: DefaultThemeDialogOverlayKeys
			PreferredKey: "pgdn",
			Keywords:     []string{"theme", "preview", "page", "next", "menu", "jobs", "progress"},
		},

		// ── Bookmarks ──
		{
			ID:           ActionBookmarkOpen,
			Views:        HelpBrowser,
			Title:        "Bookmarks",
			Section:      "Navigation",
			DefaultKeys:  []string{"M-b", "C-g", "C-e"},
			PreferredKey: "M-b",
			Keywords:     []string{"fzf-marks", "marks", "picker", "path-picker", "history", "destination"},
			LeaderKey:    "B",
		},
		{
			ID:          ActionBookmarkAdd,
			Views:       HelpBrowser,
			Title:       "Add bookmark",
			Section:     "Navigation",
			DefaultKeys: []string{"C-b"},
			Keywords:    []string{"mark", "save"},
			LeaderKey:   "b",
		},
		{
			ID:          ActionBookmarkDelete,
			Title:       "Delete bookmark",
			Section:     "Navigation",
			DefaultKeys: nil, // overlay: DefaultBookmarkDialogOverlayKeys
			Keywords:    []string{"fzf-marks", "mark", "remove", "delete"},
		},
		{
			ID:           ActionFindView,
			LeaderKey:    "v",
			Title:        "View",
			Section:      "Find",
			DefaultKeys:  nil, // overlay: DefaultFindDialogOverlayKeys
			PreferredKey: "F3",
			Keywords:     []string{"find dialog", "preview", "quick view", "fullscreen"},
		},
		{
			ID:           ActionFindEdit,
			LeaderKey:    "e",
			Title:        "Edit",
			Section:      "Find",
			DefaultKeys:  nil, // overlay: DefaultFindDialogOverlayKeys
			PreferredKey: "F4",
			Keywords:     []string{"find dialog", "editor", "$EDITOR", "open"},
		},
		{
			ID:           ActionFindUnselectAll,
			LeaderKey:    "U",
			Title:        "Unselect all",
			Section:      "Find",
			DefaultKeys:  nil, // overlay: DefaultFindDialogOverlayKeys
			PreferredKey: "S-F5",
			Keywords:     []string{"find dialog", "clear marks", "deselect all"},
		},
		{
			ID:           ActionFindSelectAll,
			LeaderKey:    "a",
			Title:        "Select all",
			Section:      "Find",
			DefaultKeys:  nil, // overlay: DefaultFindDialogOverlayKeys
			PreferredKey: "F5",
			Keywords:     []string{"find dialog", "mark all"},
		},
		{
			ID:           ActionFindSelectGroup,
			LeaderKey:    "g",
			Title:        "Select group",
			Section:      "Find",
			DefaultKeys:  nil, // overlay: DefaultFindDialogOverlayKeys
			PreferredKey: "F6",
			Keywords:     []string{"find dialog", "pattern", "glob", "mark"},
		},
		{
			ID:           ActionFindUnselectGroup,
			LeaderKey:    "u",
			Title:        "Unselect group",
			Section:      "Find",
			DefaultKeys:  nil, // overlay: DefaultFindDialogOverlayKeys
			PreferredKey: "S-F6",
			Keywords:     []string{"find dialog", "pattern", "glob", "deselect"},
		},
		{
			ID:           ActionFindSelectParentDirs,
			LeaderKey:    "p",
			Title:        "Select parent dirs",
			Section:      "Find",
			DefaultKeys:  nil, // overlay: DefaultFindDialogOverlayKeys
			PreferredKey: "F2",
			Keywords:     []string{"find dialog", "containing", "directories", "parent", "convert"},
		},
		{
			ID:           ActionFindToggleAdvanced,
			LeaderKey:    "d",
			Title:        "Advanced options",
			Section:      "Find",
			DefaultKeys:  nil, // overlay: DefaultFindDialogOverlayKeys
			PreferredKey: "M-a",
			Keywords:     []string{"find dialog", "advanced", "criteria", "age", "mtime", "size", "owner", "exclude"},
		},
		{
			ID:           ActionFindCycleMatchMode,
			LeaderKey:    "c",
			Title:        "Cycle match mode",
			Section:      "Find",
			DefaultKeys:  nil, // overlay: DefaultFindDialogOverlayKeys
			PreferredKey: "M-m",
			Keywords:     []string{"find dialog", "fuzzy", "glob", "regex", "regexp", "shell pattern", "mode"},
		},
		{
			ID:           ActionFindResetAdvanced,
			LeaderKey:    "r",
			Title:        "Reset advanced",
			Section:      "Find",
			DefaultKeys:  nil, // overlay: DefaultFindDialogOverlayKeys
			PreferredKey: "M-r",
			Keywords:     []string{"find dialog", "advanced", "criteria", "clear", "reset"},
		},
		{
			ID:           ActionCommandOutputToggleSelection,
			Title:        "Toggle path selection",
			Section:      "Commands",
			DefaultKeys:  nil, // overlay: DefaultCommandOutputDialogOverlayKeys
			PreferredKey: "Space",
			Keywords:     []string{"command output", "dialog", "path", "select", "mark"},
		},
		{
			ID:           ActionPinView,
			Title:        "View",
			Section:      "Pin",
			DefaultKeys:  nil, // overlay: DefaultPinDialogOverlayKeys
			PreferredKey: "F3",
			Keywords:     []string{"pin dialog", "preview", "quick view", "fullscreen"},
		},
		{
			ID:           ActionOpenInPrimary,
			LeaderKey:    "l",
			Title:        "Open in left/top panel",
			Section:      "Panels",
			Views:        HelpBrowser | HelpDedup | HelpUnique | HelpCopies,
			DefaultKeys:  DefaultOpenInPanelKeys()[ActionOpenInPrimary],
			PreferredKey: "S-left",
			Keywords:     []string{"find dialog", "pin dialog", "dedup", "left panel", "reveal", "cd", "copy dialog", "move dialog", "flatten dialog", "destination", "selected strip"},
		},
		{
			ID:           ActionOpenInSecondary,
			LeaderKey:    "o",
			Title:        "Open in right/bottom panel",
			Section:      "Panels",
			Views:        HelpBrowser | HelpDedup | HelpUnique | HelpCopies,
			DefaultKeys:  DefaultOpenInPanelKeys()[ActionOpenInSecondary],
			PreferredKey: "S-right",
			Keywords:     []string{"find dialog", "pin dialog", "dedup", "right panel", "reveal", "cd", "copy dialog", "move dialog", "flatten dialog", "destination", "selected strip"},
		},
		{
			ID:           ActionPinRemove,
			Title:        "Remove pin",
			Section:      "Pin",
			DefaultKeys:  nil, // overlay: DefaultPinDialogOverlayKeys
			PreferredKey: "F8",
			Keywords:     []string{"pin dialog", "unpin", "delete", "remove"},
		},
		{
			ID:           ActionPinRemoveAll,
			Title:        "Remove all pins",
			Section:      "Pin",
			DefaultKeys:  nil, // overlay: DefaultPinDialogOverlayKeys
			PreferredKey: "S-F8",
			Keywords:     []string{"pin dialog", "unpin", "delete", "remove", "clear all"},
		},
		{
			ID:          ActionRemoteSFTPLink,
			Views:       HelpBrowser,
			Title:       "SFTP ...",
			Section:     "Display",
			DefaultKeys: []string{"M-r"},
			Keywords:    []string{"ssh", "sftp", "remote", "connect"},
		},

		// ── fileindex ──
		{
			ID:           ActionFileIndexMenu,
			Views:        HelpBrowser,
			Title:        "Fileindex menu",
			Section:      "Fileindex",
			DefaultKeys:  []string{"<"},
			PreferredKey: "<",
			Keywords:     []string{"fileindex", "index", "tags", "menu"},
			LeaderKey:    "<",
		},
		{
			ID:               ActionFileIndexScan,
			Views:            HelpBrowser | HelpUnique,
			Title:            "Scan selection or directory",
			Section:          "Fileindex",
			DefaultKeys:      []string{"M-S"},
			PreferredKey:     "M-S",
			Keywords:         []string{"fileindex", "index", "hash", "scan"},
			FileIndexMenuKey: "s",
		},
		{
			ID:               ActionFileIndexScanFast,
			Views:            HelpBrowser,
			Title:            "Fast scan selection or directory",
			Section:          "Fileindex",
			DefaultKeys:      []string{"M-A"},
			PreferredKey:     "M-A",
			Keywords:         []string{"fileindex", "index", "hash", "scan", "fast", "quick"},
			FileIndexMenuKey: "S",
		},
		{
			ID:               ActionFileIndexPrune,
			Views:            HelpBrowser,
			Title:            "Prune index",
			Section:          "Fileindex",
			DefaultKeys:      []string{"M-P"},
			PreferredKey:     "M-P",
			Keywords:         []string{"fileindex", "index", "prune", "missing", "cleanup"},
			FileIndexMenuKey: "p",
		},
		{
			ID:               ActionFileIndexTags,
			Views:            HelpBrowser,
			Title:            "Tags",
			Section:          "Fileindex",
			DefaultKeys:      []string{"M-T"},
			PreferredKey:     "M-T",
			Keywords:         []string{"fileindex", "tag", "untag", "label"},
			FileIndexMenuKey: "t",
		},
		{
			ID:               ActionFileIndexManageTags,
			Views:            HelpBrowser,
			Title:            "Manage tags",
			Section:          "Fileindex",
			DefaultKeys:      []string{"M-M"},
			PreferredKey:     "M-M",
			Keywords:         []string{"fileindex", "tag", "rename", "delete", "remove", "manage", "label"},
			FileIndexMenuKey: "m",
		},
		{
			ID:               ActionFileIndexBrowseWith,
			Views:            HelpBrowser,
			Title:            "Browse with fileindex",
			Section:          "Fileindex",
			DefaultKeys:      []string{"M-I"},
			PreferredKey:     "M-I",
			Keywords:         []string{"fileindex", "index", "browse", "overlay", "status", "ghost"},
			FileIndexMenuKey: "i",
		},
		{
			ID:               ActionFileIndexBrowseTags,
			Views:            HelpBrowser,
			Title:            "Browse by tags",
			Section:          "Fileindex",
			DefaultKeys:      []string{"M-G"},
			PreferredKey:     "M-G",
			Keywords:         []string{"fileindex", "index", "tag", "browse", "view", "flat", "structure", "label"},
			FileIndexMenuKey: "g",
		},
		{
			ID:               ActionFileIndexTagViewMode,
			Views:            HelpBrowser,
			Title:            "Flat or structure",
			Section:          "Fileindex",
			DefaultKeys:      []string{"M-L"},
			PreferredKey:     "M-L",
			Keywords:         []string{"fileindex", "index", "tag", "view", "flat", "structure", "mode", "list", "toggle"},
			FileIndexMenuKey: "l",
		},
		{
			ID:               ActionFileIndexFind,
			Views:            HelpBrowser,
			Title:            "Find in index",
			Section:          "Fileindex",
			DefaultKeys:      []string{"M-F"},
			PreferredKey:     "M-F",
			Keywords:         []string{"fileindex", "index", "find", "search"},
			FileIndexMenuKey: "f",
		},
		{
			ID:               ActionFileIndexBrowse,
			Views:            HelpBrowser,
			Title:            "Browse fileindex",
			Section:          "Fileindex",
			DefaultKeys:      []string{"M-B"},
			PreferredKey:     "M-B",
			Keywords:         []string{"fileindex", "index", "browse", "fileindex://"},
			FileIndexMenuKey: "b",
		},
		{
			ID:               ActionFileIndexReveal,
			Views:            HelpBrowser,
			Title:            "Browse filesystem",
			Section:          "Fileindex",
			DefaultKeys:      []string{"M-R"},
			PreferredKey:     "M-R",
			Keywords:         []string{"fileindex", "reveal", "real", "location", "disk"},
			FileIndexMenuKey: "r",
		},
		{
			ID:               ActionFileIndexCopies,
			Views:            HelpBrowser,
			Title:            "Other copies",
			Section:          "Fileindex",
			DefaultKeys:      []string{"M-O"},
			PreferredKey:     "M-O",
			Keywords:         []string{"fileindex", "index", "copies", "duplicate", "same", "content"},
			FileIndexMenuKey: "o",
		},
		{
			ID:               ActionFileIndexCopiesInTabs,
			Views:            HelpBrowser,
			Title:            "Open copies in tabs",
			Section:          "Fileindex",
			DefaultKeys:      []string{"M-N"},
			PreferredKey:     "M-N",
			Keywords:         []string{"fileindex", "index", "copies", "tabs", "duplicate", "open"},
			FileIndexMenuKey: "n",
		},
		{
			ID:               ActionFileIndexCopiesOutside,
			Views:            HelpBrowser | HelpUnique,
			Title:            "Copies outside directory",
			Section:          "Fileindex",
			DefaultKeys:      []string{"M-D"},
			PreferredKey:     "M-D",
			Keywords:         []string{"fileindex", "index", "copies", "duplicate", "outside", "elsewhere", "delete"},
			FileIndexMenuKey: "d",
		},
		{
			ID:               ActionFileIndexReportDifferences,
			Views:            HelpBrowser,
			Title:            "Report differences",
			Section:          "Fileindex",
			DefaultKeys:      []string{"M-E"},
			PreferredKey:     "M-E",
			Keywords:         []string{"fileindex", "index", "differs", "differences", "changed", "new", "missing", "drift", "report"},
			FileIndexMenuKey: "e",
		},
		{
			ID:               ActionFileIndexFindDuplicates,
			Views:            HelpBrowser,
			Title:            "Find duplicates within index",
			Section:          "Fileindex",
			DefaultKeys:      []string{"M-W"},
			PreferredKey:     "M-W",
			Keywords:         []string{"fileindex", "index", "duplicate", "dedup", "dupes", "identical"},
			FileIndexMenuKey: "F", // uppercase of fileindex.find's letter
		},
		{
			ID:               ActionFileIndexFindUnique,
			Views:            HelpBrowser | HelpUnique,
			Title:            "Find unique files",
			Section:          "Fileindex",
			DefaultKeys:      []string{"M-U"},
			PreferredKey:     "M-U",
			Keywords:         []string{"fileindex", "index", "unique", "copies", "outside", "backup", "only", "safe", "delete"},
			FileIndexMenuKey: "u",
		},

		// ── File operations ──
		{
			ID:           ActionFileRename,
			Views:        HelpBrowser,
			Title:        "Rename",
			Section:      "File",
			DefaultKeys:  []string{"S-F6", "C-r"},
			PreferredKey: "S-F6",
			Keywords:     []string{"rename"},
			LeaderKey:    "r",
		},
		{
			ID:           ActionFileMkdir,
			Views:        HelpBrowser,
			Title:        "Create directory",
			Section:      "File",
			DefaultKeys:  []string{"F7", "C-M-m", "C-n"},
			PreferredKey: "F7",
			Keywords:     []string{"mkdir", "folder"},
			LeaderKey:    "M",
		},
		{
			ID:           ActionFileMkdirOpenInOther,
			Views:        HelpBrowser,
			Title:        "Create directory + open",
			Section:      "File",
			DefaultKeys:  []string{"S-F7", "C-M-n"},
			PreferredKey: "S-F7",
			Keywords:     []string{"mkdir", "folder", "other", "inactive"},
			LeaderKey:    "o",
		},
		{
			ID:             ActionFileDelete,
			Views:          HelpBrowser | HelpDedup | HelpCompare | HelpUnique | HelpCopies,
			Title:          "Delete",
			Section:        "File",
			DefaultKeys:    []string{"F8", "delete", "C-d"},
			PreferredKey:   "F8",
			Keywords:       []string{"remove", "trash"},
			LeaderKey:      "d",
			PreviewMenuKey: "d",
		},
		{
			ID:          ActionFileChmod,
			Views:       HelpBrowser,
			Title:       "Change mode",
			Section:     "File",
			DefaultKeys: nil, // unbound by default (menu only)
			Keywords:    []string{"permissions", "chmod"},
		},
		{
			ID:          ActionFileChown,
			Views:       HelpBrowser,
			Title:       "Change owner",
			Section:     "File",
			DefaultKeys: nil, // unbound by default (menu only)
			Keywords:    []string{"owner", "group", "chown"},
		},
		{
			ID:           ActionFileSymlink,
			Views:        HelpBrowser,
			Title:        "Symlink",
			Section:      "File",
			DefaultKeys:  []string{"C-l"},
			PreferredKey: "C-l",
			Keywords:     []string{"link", "symbolic"},
			LeaderKey:    "l",
		},
		{
			ID:          ActionFileHardlink,
			Views:       HelpBrowser,
			Title:       "Hard link",
			Section:     "File",
			DefaultKeys: nil, // unbound by default (menu only)
			Keywords:    []string{"link"},
		},
		{
			ID:           ActionFileView,
			Views:        HelpBrowser | HelpDedup | HelpUnique | HelpCopies,
			Title:        "Full screen preview",
			Section:      "File",
			DefaultKeys:  []string{"F3", "C-M-v"},
			PreferredKey: "F3",
			Keywords:     []string{"viewer", "view", "fullscreen", "bat"},
			LeaderKey:    "V",
		},
		{
			ID:          ActionPreviewMenu,
			Views:       HelpFilePreview,
			Title:       "Preview menu",
			Section:     "Preview",
			DefaultKeys: nil, // overlay: DefaultFilePreviewOverlayKeys
			Keywords:    []string{"preview menu", "colon", "menu"},
		},
		{
			ID:             ActionPreviewThemePicker,
			Views:          HelpFilePreview,
			Title:          "Theme picker in preview",
			Section:        "Preview",
			DefaultKeys:    nil, // overlay: DefaultFilePreviewOverlayKeys
			Keywords:       []string{"theme", "preview", "view", "f9"},
			PreviewMenuKey: "t",
		},
		{
			ID:             ActionPreviewToggleRaw,
			Views:          HelpFilePreview,
			Title:          "Toggle raw file view",
			Section:        "Preview",
			DefaultKeys:    nil, // overlay: DefaultFilePreviewOverlayKeys
			Keywords:       []string{"markdown", "diff", "raw", "render", "source", "f6"},
			PreviewMenuKey: "r",
		},
		{
			ID:             ActionPreviewReload,
			Views:          HelpFilePreview,
			Title:          "Reload preview",
			Section:        "Preview",
			DefaultKeys:    nil, // overlay: DefaultFilePreviewOverlayKeys
			Keywords:       []string{"reload", "refresh", "f5"},
			PreviewMenuKey: "R",
		},
		{
			ID:             ActionPreviewDiffNextHunk,
			Views:          HelpBrowser | HelpFilePreview,
			Title:          "Next diff change",
			Section:        "Preview",
			DefaultKeys:    []string{"C-M-j"},
			Keywords:       []string{"diff", "hunk", "change", "chunk", "jump"},
			PreviewMenuKey: "n",
		},
		{
			ID:             ActionPreviewDiffPrevHunk,
			Views:          HelpBrowser | HelpFilePreview,
			Title:          "Previous diff change",
			Section:        "Preview",
			DefaultKeys:    []string{"C-M-k"},
			Keywords:       []string{"diff", "hunk", "change", "chunk", "jump"},
			PreviewMenuKey: "p",
		},
		{
			ID:             ActionPreviewSearchStart,
			Views:          HelpFilePreview,
			Title:          "Search in preview",
			Section:        "Preview",
			DefaultKeys:    nil, // overlay: DefaultFilePreviewOverlayKeys
			Keywords:       []string{"search", "find", "incremental"},
			PreviewMenuKey: "s",
		},
		{
			ID:          ActionPreviewClose,
			Views:       HelpFilePreview,
			Title:       "Close preview",
			Section:     "Preview",
			DefaultKeys: nil, // overlay: DefaultFilePreviewOverlayKeys
			Keywords:    []string{"close", "quit", "back", "browser", "esc"},
		},
		{
			ID:          ActionPreviewSearchNext,
			Views:       HelpFilePreview,
			Title:       "Next search match",
			Section:     "Preview",
			DefaultKeys: nil, // overlay: DefaultFilePreviewOverlayKeys
			Keywords:    []string{"search", "find", "next", "match"},
		},
		{
			ID:          ActionPreviewSearchPrev,
			Views:       HelpFilePreview,
			Title:       "Previous search match",
			Section:     "Preview",
			DefaultKeys: nil, // overlay: DefaultFilePreviewOverlayKeys
			Keywords:    []string{"search", "find", "previous", "match"},
		},
		{
			ID:          ActionPreviewScrollDown,
			Views:       HelpFilePreview,
			Title:       "Scroll down one line",
			Section:     "Preview",
			DefaultKeys: nil, // overlay: DefaultFilePreviewOverlayKeys
			Keywords:    []string{"scroll", "down", "line", "vi", "helix"},
		},
		{
			ID:          ActionPreviewScrollUp,
			Views:       HelpFilePreview,
			Title:       "Scroll up one line",
			Section:     "Preview",
			DefaultKeys: nil, // overlay: DefaultFilePreviewOverlayKeys
			Keywords:    []string{"scroll", "up", "line", "vi", "helix"},
		},
		{
			ID:          ActionPreviewHalfPageDown,
			Views:       HelpFilePreview,
			Title:       "Scroll down half a page",
			Section:     "Preview",
			DefaultKeys: nil, // overlay: DefaultFilePreviewOverlayKeys
			Keywords:    []string{"scroll", "down", "half", "page", "vi", "helix"},
		},
		{
			ID:          ActionPreviewHalfPageUp,
			Views:       HelpFilePreview,
			Title:       "Scroll up half a page",
			Section:     "Preview",
			DefaultKeys: nil, // overlay: DefaultFilePreviewOverlayKeys
			Keywords:    []string{"scroll", "up", "half", "page", "vi", "helix"},
		},
		{
			ID:          ActionPreviewPageDown,
			Views:       HelpFilePreview,
			Title:       "Scroll down one page",
			Section:     "Preview",
			DefaultKeys: nil, // overlay: DefaultFilePreviewOverlayKeys
			Keywords:    []string{"scroll", "down", "page", "vi", "helix"},
		},
		{
			ID:          ActionPreviewPageUp,
			Views:       HelpFilePreview,
			Title:       "Scroll up one page",
			Section:     "Preview",
			DefaultKeys: nil, // overlay: DefaultFilePreviewOverlayKeys
			Keywords:    []string{"scroll", "up", "page", "vi", "helix"},
		},
		{
			ID:          ActionPreviewTop,
			Views:       HelpFilePreview,
			Title:       "Go to top of preview",
			Section:     "Preview",
			DefaultKeys: nil, // overlay: DefaultFilePreviewOverlayKeys
			Keywords:    []string{"top", "start", "first", "home", "vi"},
		},
		{
			ID:          ActionPreviewBottom,
			Views:       HelpFilePreview,
			Title:       "Go to bottom of preview",
			Section:     "Preview",
			DefaultKeys: nil, // overlay: DefaultFilePreviewOverlayKeys
			Keywords:    []string{"bottom", "end", "last", "vi"},
		},
		{
			ID:           ActionFileQuickView,
			Views:        HelpBrowser,
			Title:        "Quick view",
			Section:      "File",
			DefaultKeys:  []string{"S-F3", "C-v"},
			PreferredKey: "S-F3",
			Keywords:     []string{"preview", "inactive", "bat"},
			LeaderKey:    "v",
		},
		{
			ID:           ActionFileQuickViewPreviewPageUp,
			Views:        HelpBrowser | HelpFilePreview,
			Title:        "Quick view preview page up",
			Section:      "File",
			DefaultKeys:  []string{"C-k"},
			PreferredKey: "C-k",
			Keywords:     []string{"preview", "inactive", "scroll", "page"},
		},
		{
			ID:           ActionFileQuickViewPreviewPageDown,
			Views:        HelpBrowser | HelpFilePreview,
			Title:        "Quick view preview page down",
			Section:      "File",
			DefaultKeys:  []string{"C-j"},
			PreferredKey: "C-j",
			Keywords:     []string{"preview", "inactive", "scroll", "page"},
		},
		{
			ID:             ActionFileEdit,
			Views:          HelpBrowser | HelpFilePreview | HelpUnique | HelpCopies,
			Title:          "Edit file",
			Section:        "File",
			DefaultKeys:    []string{"F4", "M-e"},
			PreferredKey:   "F4",
			Keywords:       []string{"editor", "edit"},
			LeaderKey:      "e",
			PreviewMenuKey: "e",
		},
		{
			ID:          ActionMenuFileChattr,
			Views:       HelpBrowser,
			Title:       "Change file attributes",
			Section:     "File",
			DefaultKeys: nil,
			Keywords:    []string{"chattr", "menu"},
		},
		{
			ID:           ActionCopy,
			Views:        HelpBrowser | HelpUnique | HelpCopies,
			Title:        "Copy",
			Section:      "File",
			DefaultKeys:  []string{"F5", "C-c"},
			PreferredKey: "F5",
			Keywords:     []string{"duplicate"},
			LeaderKey:    "c",
		},
		{
			ID:           ActionFileDuplicate,
			Views:        HelpBrowser,
			Title:        "Duplicate",
			Section:      "File",
			DefaultKeys:  []string{"S-F5", "C-p"},
			PreferredKey: "S-F5",
			Keywords:     []string{"copy here", "directory", "same directory"},
			LeaderKey:    "p",
		},
		{
			ID:          ActionFileRsync,
			Views:       HelpBrowser,
			Title:       "Rsync",
			Section:     "File",
			DefaultKeys: []string{"C-M-s"},
			Keywords:    []string{"sync", "mirror", "backup", "incremental", "remote"},
			LeaderKey:   "S",
		},
		{
			ID:          ActionFileExtract,
			Views:       HelpBrowser,
			Title:       "Extract archives",
			Section:     "Tools",
			DefaultKeys: []string{"C-x"},
			Keywords:    []string{"unpack", "unzip", "tar", "archive", "decompress"},
			LeaderKey:   "x",
		},
		{
			ID:           ActionMove,
			Views:        HelpBrowser | HelpUnique | HelpCopies,
			Title:        "Move",
			Section:      "File",
			DefaultKeys:  []string{"F6", "C-m"},
			PreferredKey: "F6",
			Keywords:     []string{"move"},
			LeaderKey:    "m",
		},
		{
			ID:           ActionFileFlatten,
			Views:        HelpBrowser,
			Title:        "Flatten directories",
			Section:      "Tools",
			DefaultKeys:  []string{"C-z"},
			PreferredKey: "C-z",
			Keywords:     []string{"flatten", "hoist", "directory"},
			LeaderKey:    "z",
		},
		{
			ID:           ActionFileUnflatten,
			Views:        HelpBrowser,
			Title:        "Unflatten files",
			Section:      "Tools",
			DefaultKeys:  []string{"C-M-z"},
			PreferredKey: "C-M-z",
			Keywords:     []string{"unflatten", "wrap", "folder", "directory", "stem"},
			LeaderKey:    "Z",
		},

		// ── Commands ──
		{
			ID:           ActionCommandsOpen,
			Views:        helpAllViews,
			Title:        "Open commands view",
			Section:      "Display",
			DefaultKeys:  []string{"M-a"},
			PreferredKey: "M-a",
			Keywords:     []string{"shell", "stdout", "stderr"},
			LeaderKey:    "E",
		},
		{
			ID:          ActionCommandsClose,
			Views:       HelpCommands,
			Title:       "Close Commands view",
			Section:     "Commands",
			DefaultKeys: nil, // overlay: DefaultCommandsOverlayKeys
			Keywords:    []string{"back", "browser", "esc"},
			LeaderKey:   "x",
		},
		{
			ID:           ActionCommandsTerminate,
			Views:        HelpCommands,
			Title:        "Terminate command",
			Section:      "Commands",
			DefaultKeys:  nil, // overlay: DefaultCommandsOverlayKeys
			PreferredKey: "F8",
			Keywords:     []string{"sigterm", "stop", "process"},
			LeaderKey:    "t",
		},
		{
			ID:           ActionCommandsKill,
			Views:        HelpCommands,
			Title:        "Kill command",
			Section:      "Commands",
			DefaultKeys:  nil, // overlay: DefaultCommandsOverlayKeys
			PreferredKey: "S-F8",
			Keywords:     []string{"sigkill", "force", "stop", "process"},
			LeaderKey:    "k",
		},
		{
			ID:           ActionFileRunForEach,
			Views:        HelpBrowser,
			Title:        "Run for each",
			Section:      "Tools",
			DefaultKeys:  []string{"C-M-r"},
			PreferredKey: "C-M-r",
			Keywords:     []string{"exec", "subprocess", "batch"},
			LeaderKey:    "R",
		},

		// ── Messages (status / toast log) ──
		{
			ID:           ActionMessagesOpen,
			Views:        helpAllViews,
			Title:        "Open messages view",
			Section:      "Display",
			DefaultKeys:  []string{"M-l"},
			PreferredKey: "M-l",
			Keywords:     []string{"log", "toast", "status", "banner"},
			LeaderKey:    "L",
		},
		{
			ID:          ActionMessagesClose,
			Views:       HelpMessages,
			Title:       "Close Messages view",
			Section:     "Messages",
			DefaultKeys: nil, // overlay: DefaultMessagesOverlayKeys
			Keywords:    []string{"back", "browser", "esc"},
			LeaderKey:   "x",
		},
		{
			ID:          ActionMessagesClear,
			Views:       HelpMessages,
			Title:       "Clear messages",
			Section:     "Messages",
			DefaultKeys: nil,
			Keywords:    []string{"log", "toast", "status"},
			LeaderKey:   "c",
		},
		{
			ID:           ActionMessagesCopy,
			Views:        HelpMessages,
			Title:        "Copy message to clipboard",
			Section:      "Messages",
			DefaultKeys:  nil, // overlay: DefaultMessagesOverlayKeys
			PreferredKey: "\"",
			Keywords:     []string{"clipboard", "yank", "quote", "log", "toast"},
			LeaderKey:    "y",
		},

		{
			ID:           ActionUIStatusCommands,
			Views:        HelpBrowser,
			Title:        "Status commands",
			Section:      "Display",
			DefaultKeys:  []string{"C-M-y"},
			PreferredKey: "C-M-y",
			Keywords:     []string{"status.toml", "menu bar", "load average", "memory", "battery"},
		},

		// ── Jobs ──
		// jobs.open defaults belong in [main] (global). Other
		// jobs.* defaults live in DefaultJobsOverlayKeys ([jobs]).
		{
			ID:           ActionJobsOpen,
			Views:        helpAllViews,
			Title:        "Open jobs view",
			Section:      "Display",
			DefaultKeys:  []string{"M-j"},
			PreferredKey: "M-j",
			Keywords:     []string{"queue", "background"},
			LeaderKey:    "j",
		},
		{
			ID:           ActionDedupOpen,
			Views:        helpAllViews,
			Title:        "Duplicates view",
			Section:      "Display",
			DefaultKeys:  []string{"M-w"},
			PreferredKey: "M-w",
			Keywords:     []string{"find duplicates", "dedup", "wasted"},
			LeaderKey:    "w",
		},
		{
			ID:           ActionJobsAnswerBlocker,
			Views:        HelpBrowser | HelpJobs,
			Title:        "Answer job blocker",
			Section:      "Display",
			DefaultKeys:  []string{"C-q", "M-q"},
			PreferredKey: "C-q",
			Keywords:     []string{"blocker", "waiting", "conflict"},
			LeaderKey:    "a",
		},
		{
			ID:          ActionJobsCancel,
			Views:       HelpJobs,
			Title:       "Cancel job",
			Section:     "Jobs",
			DefaultKeys: nil,
			Keywords:    []string{"abort"},
			LeaderKey:   "j",
		},
		{
			ID:          ActionJobsSoftStop,
			Views:       HelpJobs,
			Title:       "Soft stop job",
			Section:     "Jobs",
			DefaultKeys: nil,
			Keywords:    []string{"stop", "finish", "graceful"},
			LeaderKey:   "s",
		},
		{
			ID:          ActionJobsPause,
			Views:       HelpJobs,
			Title:       "Pause queued job",
			Section:     "Jobs",
			DefaultKeys: nil,
			Keywords:    []string{"hold"},
			LeaderKey:   "p",
		},
		{
			ID:          ActionJobsResume,
			Views:       HelpJobs,
			Title:       "Resume / retry job",
			Section:     "Jobs",
			DefaultKeys: nil,
			Keywords:    []string{"unpause", "start", "retry", "failed", "canceled", "restart"},
			LeaderKey:   "r",
		},
		{
			ID:          ActionJobsQueueUp,
			Views:       HelpJobs,
			Title:       "Move job up in queue",
			Section:     "Jobs",
			DefaultKeys: nil,
			Keywords:    []string{"reorder"},
			LeaderKey:   "m",
		},
		{
			ID:          ActionJobsQueueDown,
			Views:       HelpJobs,
			Title:       "Move job down in queue",
			Section:     "Jobs",
			DefaultKeys: nil,
			Keywords:    []string{"reorder"},
			LeaderKey:   "M",
		},
		{
			ID:          ActionJobsClose,
			Views:       HelpJobs,
			Title:       "Close jobs view",
			Section:     "Jobs",
			DefaultKeys: nil, // overlay: DefaultJobsOverlayKeys
			Keywords:    []string{"back", "browser", "esc"},
			LeaderKey:   "x",
		},
		{
			ID:          ActionJobsMaximizePane,
			Views:       HelpJobs,
			Title:       "Maximize Operations, Messages or Output pane",
			Section:     "Jobs",
			DefaultKeys: nil, // overlay: DefaultJobsOverlayKeys
			Keywords:    []string{"fullscreen", "wrap", "operations", "messages", "warnings", "output", "zoom"},
		},
		{
			ID:          ActionJobsClearFinished,
			Views:       HelpJobs,
			Title:       "Clear finished jobs",
			Section:     "Jobs",
			DefaultKeys: nil,
			Keywords:    []string{"remove", "done"},
			LeaderKey:   "c",
		},
		{
			ID:          ActionJobsRateLimitIncrease,
			Views:       HelpJobs,
			Title:       "Increase transfer rate limit (+10MB/s)",
			Section:     "Jobs",
			DefaultKeys: nil,
			Keywords:    []string{"throttle", "bandwidth", "speed"},
		},
		{
			ID:          ActionJobsRateLimitDecrease,
			Views:       HelpJobs,
			Title:       "Decrease transfer rate limit (-10MB/s)",
			Section:     "Jobs",
			DefaultKeys: nil,
			Keywords:    []string{"throttle", "bandwidth", "speed"},
		},
		{
			ID:          ActionJobsRateLimitClear,
			Views:       HelpJobs,
			Title:       "Clear rate limit",
			Section:     "Jobs",
			DefaultKeys: nil,
			Keywords:    []string{"unlimited", "throttle", "bandwidth"},
			LeaderKey:   "u",
		},

		{
			ID:          ActionJobsUndo,
			Views:       HelpJobs,
			Title:       "Undo job",
			Section:     "Jobs",
			DefaultKeys: nil,
			Keywords:    []string{"revert", "rollback", "restore"},
			LeaderKey:   "z",
		},
		{
			ID:          ActionJobsShowResults,
			Views:       HelpJobs,
			Title:       "Show job results",
			Section:     "Jobs",
			DefaultKeys: nil, // overlay: DefaultJobsOverlayKeys
			Keywords:    []string{"differences", "report", "picker", "reopen"},
			LeaderKey:   "t",
		},
		{
			ID:          ActionJobsResultFilter,
			Views:       HelpJobs,
			Title:       "Filter operations by result",
			Section:     "Jobs",
			DefaultKeys: nil, // overlay: DefaultJobsOverlayKeys
			Keywords:    []string{"success", "failed", "errors", "operations"},
			LeaderKey:   "f",
		},
		{
			ID:          ActionJobsResetFilter,
			Views:       HelpJobs,
			Title:       "Reset operations filter",
			Section:     "Jobs",
			DefaultKeys: nil, // overlay: DefaultJobsOverlayKeys
			Keywords:    []string{"clear", "operations", "fuzzy"},
			LeaderKey:   "F",
		},
		{
			ID:          ActionJobsExpand,
			Views:       HelpJobs,
			Title:       "Expand job into its sources",
			Section:     "Jobs",
			DefaultKeys: nil, // overlay: DefaultJobsOverlayKeys
			Keywords:    []string{"expand", "sources", "selection", "tree", "items"},
		},
		{
			ID:          ActionJobsCollapse,
			Views:       HelpJobs,
			Title:       "Collapse job sources",
			Section:     "Jobs",
			DefaultKeys: nil, // overlay: DefaultJobsOverlayKeys
			Keywords:    []string{"collapse", "sources", "selection", "tree", "items"},
		},
		{
			ID:          ActionJobsToggleOperationsLayout,
			Views:       HelpJobs,
			Title:       "Toggle Operations pane at bottom",
			Section:     "Jobs",
			DefaultKeys: nil, // overlay: DefaultJobsOverlayKeys
			Keywords:    []string{"layout", "operations", "bottom", "full width", "split"},
			LeaderKey:   "o",
		},
		{
			ID:           ActionJobsCopyMessage,
			Views:        HelpJobs,
			Title:        "Copy selected job message to clipboard",
			Section:      "Jobs",
			DefaultKeys:  nil, // overlay: DefaultJobsOverlayKeys
			PreferredKey: "\"",
			Keywords:     []string{"clipboard", "yank", "quote", "warning", "messages"},
		},

		// ── Options dialogs ──
		{
			ID:          ActionUIOpenTheme,
			Views:       HelpBrowser,
			Title:       "Theme picker",
			Section:     "UI",
			DefaultKeys: nil,
			Keywords:    []string{"appearance", "colors"},
		},
		{
			ID:          ActionUIWelcome,
			Views:       HelpBrowser,
			Title:       "Welcome screen",
			Section:     "UI",
			DefaultKeys: nil,
			Keywords:    []string{"setup", "start", "intro", "first run"},
		},
		{
			ID:          ActionUICalibrateDebounce,
			Views:       HelpBrowser,
			Title:       "Calibrate debounce",
			Section:     "UI",
			DefaultKeys: nil,
			Keywords:    []string{"keyboard", "repeat", "debounce"},
		},
		{
			ID:          ActionUITestKeyboard,
			Views:       HelpBrowser,
			Title:       "Test keyboard",
			Section:     "UI",
			DefaultKeys: nil,
			Keywords:    []string{"keyboard", "terminal", "tmux", "extended keys", "shortcuts"},
		},
		{
			ID:          ActionUIOpenConfig,
			Views:       HelpBrowser,
			Title:       "Configuration editor",
			Section:     "UI",
			DefaultKeys: nil,
			Keywords:    []string{"settings", "toml"},
		},
		{
			ID:          ActionUIReloadConfig,
			Views:       HelpBrowser,
			Title:       "Reload configuration",
			Section:     "UI",
			DefaultKeys: nil,
			Keywords:    []string{"reload", "settings", "toml", "keybindings", "theme"},
		},
		{
			ID:          ActionPreviewSettingsDialog,
			Views:       HelpBrowser | HelpFilePreview,
			Title:       "Preview settings",
			Section:     "Preview",
			DefaultKeys: []string{"M-F3"},
			Keywords:    []string{"sixel", "kitty", "placeholder", "wezterm", "graphics", "image", "exif", "metadata"},
		},
		{
			ID:           ActionDialogOK,
			Title:        "Confirm dialog (OK)",
			Section:      "UI",
			DefaultKeys:  nil, // bound only via [dialog.input] (defaults M-o, M-Enter and C-Enter)
			PreferredKey: "M-o",
			Keywords:     []string{"ok", "confirm", "apply", "accept", "alt-enter", "ctrl-enter", "dialog"},
		},
		{
			ID:           ActionDialogCancel,
			Title:        "Cancel dialog",
			Section:      "UI",
			DefaultKeys:  nil, // bound only via [dialog.input] (defaults Esc and M-c)
			PreferredKey: "M-c",
			Keywords:     []string{"cancel", "close", "dismiss", "escape", "dialog"},
		},
		{
			ID:           ActionDialogInputRestoreDefault,
			Title:        "Restore default placeholder",
			Section:      "UI",
			DefaultKeys:  nil, // bound only via [dialog.input] (defaults C-r and C-d)
			PreferredKey: "C-r",
			Keywords:     []string{"restore", "default", "placeholder", "prefill", "suggested"},
		},
		{
			ID:           ActionDialogInputPathPickerAll,
			Title:        "All paths picker (bookmarks, tabs, history, pinned)",
			Section:      "UI",
			DefaultKeys:  nil, // bound only via [dialog.input] (defaults * and |)
			PreferredKey: "*",
			Keywords:     []string{"bookmarks", "tabs", "history", "pinned", "path", "picker", "all"},
		},
		{
			ID:           ActionDialogInputUnixFilenameRubout,
			Title:        "Delete previous path part in dialog input",
			Section:      "UI",
			DefaultKeys:  nil,
			PreferredKey: "C-w",
			Keywords:     []string{"backward", "kill", "word", "rubout", "space", "slash", "path", "input"},
		},
		{
			ID:           ActionDialogInputKillWordBackward,
			Title:        "Delete previous word in dialog input",
			Section:      "UI",
			DefaultKeys:  nil,
			PreferredKey: "M-backspace",
			Keywords:     []string{"backward", "kill", "word", "path", "input"},
		},
		{
			ID:           ActionDialogInputKillWordForward,
			Title:        "Delete next word in dialog input",
			Section:      "UI",
			DefaultKeys:  nil,
			PreferredKey: "M-d",
			Keywords:     []string{"forward", "kill", "word", "path", "input"},
		},
		{
			ID:           ActionDialogInputKillLine,
			Title:        "Delete whole line in dialog input",
			Section:      "UI",
			DefaultKeys:  nil,
			PreferredKey: "C-l",
			Keywords:     []string{"kill", "clear", "line", "delete", "input"},
		},
		{
			ID:           ActionDialogInputKillLineBackward,
			Title:        "Delete to line start in dialog input",
			Section:      "UI",
			DefaultKeys:  nil,
			PreferredKey: "C-u",
			Keywords:     []string{"kill", "backward", "line", "delete", "input"},
		},
		{
			ID:           ActionDialogInputKillLineForward,
			Title:        "Delete to line end in dialog input",
			Section:      "UI",
			DefaultKeys:  nil,
			PreferredKey: "C-k",
			Keywords:     []string{"kill", "forward", "line", "delete", "input"},
		},
		{
			ID:           ActionDialogInputYank,
			Title:        "Paste last deleted text in dialog input",
			Section:      "UI",
			DefaultKeys:  nil,
			PreferredKey: "C-y",
			Keywords:     []string{"yank", "paste", "kill", "word", "line", "input"},
		},
		{
			ID:           ActionDialogInputBackwardWord,
			Title:        "Move backward by word in dialog input",
			Section:      "UI",
			DefaultKeys:  nil,
			PreferredKey: "M-b",
			Keywords:     []string{"backward", "word", "path", "input"},
		},
		{
			ID:           ActionDialogInputForwardWord,
			Title:        "Move forward by word in dialog input",
			Section:      "UI",
			DefaultKeys:  nil,
			PreferredKey: "M-f",
			Keywords:     []string{"forward", "word", "path", "input"},
		},
		{
			ID:           ActionDialogInputLineStart,
			Title:        "Move to line start in dialog input",
			Section:      "UI",
			DefaultKeys:  nil,
			PreferredKey: "C-a",
			Keywords:     []string{"home", "beginning", "line", "input"},
		},
		{
			ID:           ActionDialogInputLineEnd,
			Title:        "Move to line end in dialog input",
			Section:      "UI",
			DefaultKeys:  nil,
			PreferredKey: "C-e",
			Keywords:     []string{"end", "line", "input"},
		},
		{
			ID:           ActionDialogInputUpcaseWord,
			Title:        "Uppercase word in dialog input",
			Section:      "UI",
			DefaultKeys:  nil,
			PreferredKey: "M-u",
			Keywords:     []string{"upper", "case", "capitalize", "word", "input"},
		},
		{
			ID:           ActionDialogInputDowncaseWord,
			Title:        "Lowercase word in dialog input",
			Section:      "UI",
			DefaultKeys:  nil,
			PreferredKey: "M-l",
			Keywords:     []string{"lower", "case", "word", "input"},
		},
		{
			ID:           ActionDialogInputCapitalizeWord,
			Title:        "Capitalize word in dialog input",
			Section:      "UI",
			DefaultKeys:  nil,
			PreferredKey: "M-t",
			Keywords:     []string{"capitalize", "title", "case", "word", "input"},
		},

		// ── Filter (unbound by default) ──
		{
			ID:          ActionPanelFilterOpen,
			Views:       HelpBrowser,
			Title:       "Open quick filter",
			Section:     "View",
			DefaultKeys: nil, // unbound by default
			Keywords:    []string{"search", "find", "fuzzy"},
		},
	}
	return append(specs, panelTabSpecs()...)
}

// panelTabSpecs are the tab slot actions, the move-to-other-panel actions and the close action.
// C-<digit> and C-M-<digit> need a terminal that reports extended keys (see
// docs/agents/recipes/add-keybinding.md).
func panelTabSpecs() []ActionSpec {
	specs := make([]ActionSpec, 0, len(PanelTabActions)+len(PanelMoveTabActions)+3)
	slotSpec := func(id, title, key string, keywords ...string) {
		specs = append(specs, ActionSpec{
			ID:          id,
			Views:       HelpBrowser,
			Title:       title,
			Section:     "Navigation",
			DefaultKeys: []string{key},
			Keywords:    keywords,
		})
	}
	for i := range PanelTabActions {
		n := strconv.Itoa(i + 1)
		slotSpec(PanelTabActions[i], "Panel tab "+n, "C-"+n, "tab", "slot", "switch", "new tab", "duplicate", "panel")
		slotSpec(PanelMoveTabActions[i], "Move tab to other panel slot "+n, "C-M-"+n, "tab", "slot", "move", "send", "other panel", "panel")
	}
	return append(specs, ActionSpec{
		ID:          ActionPanelCloseTab,
		Views:       HelpBrowser,
		Title:       "Close panel tab",
		Section:     "Navigation",
		DefaultKeys: []string{"C-w"},
		Keywords:    []string{"tab", "close", "panel"},
	}, ActionSpec{
		ID:          ActionPanelNextTab,
		Views:       HelpBrowser,
		Title:       "Next panel tab",
		Section:     "Navigation",
		DefaultKeys: []string{"M-S-pgdn"},
		Keywords:    []string{"tab", "next", "cycle", "panel"},
	}, ActionSpec{
		ID:          ActionPanelPrevTab,
		Views:       HelpBrowser,
		Title:       "Previous panel tab",
		Section:     "Navigation",
		DefaultKeys: []string{"M-S-pgup"},
		Keywords:    []string{"tab", "previous", "cycle", "panel"},
	})
}

var specByActionID map[string]ActionSpec

func init() {
	specs := DefaultActionSpecs()
	specByActionID = make(map[string]ActionSpec, len(specs))
	for _, s := range specs {
		specByActionID[s.ID] = s
	}
}

// SpecForAction returns the built-in ActionSpec for id, if any.
func SpecForAction(id string) (ActionSpec, bool) {
	s, ok := specByActionID[id]
	return s, ok
}
