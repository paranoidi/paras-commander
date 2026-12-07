package keymap

// TOML table names for keybindings.toml shortcut sections.
const (
	MainShortcutsTable                = "main"
	JobsShortcutsTable                = "jobs"
	CommandsShortcutsTable            = "commands"
	MessagesShortcutsTable            = "messages"
	FilePreviewShortcutsTable         = "preview"
	FilePreviewSearchShortcutsTable   = "preview_search"
	DialogShortcutsGroup              = "dialog"
	DialogInputShortcutsTable         = "dialog.input"
	DialogRenameShortcutsTable        = "dialog.rename"
	DialogMassRenameShortcutsTable    = "dialog.mass_rename"
	DialogRunForEachShortcutsTable    = "dialog.run_for_each"
	DialogMkdirShortcutsTable         = "dialog.mkdir"
	DialogBookmarkShortcutsTable      = "dialog.bookmark"
	DialogFindShortcutsTable          = "dialog.find"
	DialogJumpShortcutsTable          = "dialog.jump"
	DialogHistoryShortcutsTable       = "dialog.history"
	DialogColumnsShortcutsTable       = "dialog.columns"
	DialogConfigShortcutsTable        = "dialog.config"
	DialogCompareSelectShortcutsTable = "dialog.compare_select"
	DialogThemeShortcutsTable         = "dialog.theme"
	DialogPatternShortcutsTable       = "dialog.pattern"
	DialogPinShortcutsTable           = "dialog.pin"
	DialogCommandOutputShortcutsTable = "dialog.command_output"
	DialogHelpShortcutsTable          = "dialog.help"
	DialogUserMenuShortcutsTable      = "dialog.user_menu"
	DialogFlattenShortcutsTable       = "dialog.flatten"
	DialogTransferShortcutsTable      = "dialog.transfer"
	CompareShortcutsTable             = "compare"
	DedupShortcutsTable               = "dedup"
	UniqueShortcutsTable              = "unique"
	CopiesShortcutsTable              = "copies"
	SelectedStripShortcutsTable       = "selected"
	TerminalShortcutsTable            = "terminal"
	LeaderKeyShortcutsTable           = "leader_key"
	CopyMenuShortcutsTable            = "copy_menu"
	PreviewMenuShortcutsTable         = "preview_menu"
	FileIndexMenuShortcutsTable       = "fileindex_menu"
)

var dialogShortcutSubtables = map[string]struct{}{
	"input":          {},
	"rename":         {},
	"mass_rename":    {},
	"mkdir":          {},
	"bookmark":       {},
	"find":           {},
	"jump":           {},
	"history":        {},
	"columns":        {},
	"config":         {},
	"compare_select": {},
	"theme":          {},
	"pattern":        {},
	"flatten":        {},
	"transfer":       {},
	"run_for_each":   {},
	"pin":            {},
	"command_output": {},
	"help":           {},
	"user_menu":      {},
}

// AllShortcutTablePaths returns every shortcut table path (top-level and dialog.*).
func AllShortcutTablePaths() []string {
	return []string{
		MainShortcutsTable,
		JobsShortcutsTable,
		CommandsShortcutsTable,
		MessagesShortcutsTable,
		FilePreviewShortcutsTable,
		FilePreviewSearchShortcutsTable,
		DialogInputShortcutsTable,
		DialogRenameShortcutsTable,
		DialogMassRenameShortcutsTable,
		DialogMkdirShortcutsTable,
		DialogBookmarkShortcutsTable,
		DialogFindShortcutsTable,
		DialogJumpShortcutsTable,
		DialogHistoryShortcutsTable,
		DialogColumnsShortcutsTable,
		DialogConfigShortcutsTable,
		DialogCompareSelectShortcutsTable,
		DialogThemeShortcutsTable,
		DialogPatternShortcutsTable,
		DialogFlattenShortcutsTable,
		DialogTransferShortcutsTable,
		DialogRunForEachShortcutsTable,
		DialogPinShortcutsTable,
		DialogCommandOutputShortcutsTable,
		DialogHelpShortcutsTable,
		DialogUserMenuShortcutsTable,
		CompareShortcutsTable,
		DedupShortcutsTable,
		UniqueShortcutsTable,
		CopiesShortcutsTable,
		SelectedStripShortcutsTable,
		TerminalShortcutsTable,
	}
}

// IsDialogShortcutSubtable reports whether name is a valid sub-table under [dialog].
func IsDialogShortcutSubtable(name string) bool {
	_, ok := dialogShortcutSubtables[name]
	return ok
}
