package keymap

// Bundle holds the global keymap plus optional full-screen view overlays.
// When resolving keys in the jobs, Commands, Messages, or file preview view, consult the matching overlay first, then Global.
type Bundle struct {
	Global              *Map
	Jobs                *Map // may be nil when no overlay chords are configured
	Commands            *Map // Commands-view overlay; may be nil
	Messages            *Map // Messages-view overlay; may be nil
	FilePreview         *Map // F3 full-screen file view overlay; may be nil
	DialogInput         *Map // dialog input field actions (e.g. restore default placeholder)
	RenameDialog        *Map // main rename dialog (sanitize/slugify shortcuts)
	MkdirDialog         *Map // mkdir dialog (extract common name from selection)
	BookmarkDialog      *Map // bookmarks path picker (delete fzf-marks entry)
	FindDialog          *Map // find dialog (select all ranked results)
	HistoryDialog       *Map // history dialog (toggle both panels)
	FlattenDialog       *Map // flatten dialog (destination active/inactive panel)
	TransferDialog      *Map // copy/move dialog (destination active/inactive panel)
	Compare             *Map // Compare-view overlay; may be nil
	Dedup               *Map // find-duplicates view overlay; may be nil
	Unique              *Map // Find unique files view overlay; may be nil
	Copies              *Map // Other copies view overlay; may be nil
	SelectedStrip       *Map // Selected strip overlay (consulted first while a strip has focus); may be nil
	Terminal            *Map // embedded terminal panel overlay; may be nil
	MassRenameDialog    *Map // mass-rename dialog (save/load/delete pattern shortcuts)
	RunForEachDialog    *Map // run-for-each dialog (command history shortcut)
	PinDialog           *Map // pin dialog (open-primary/open-secondary/remove shortcuts)
	HelpDialog          *Map // F1 help dialog (switch to text-edit keys page)
	UserMenu            *Map // F2 user menu strip (back to parent submenu)
	CommandOutputDialog *Map // user-menu command output dialog (toggle path selection)
	ColumnsDialog       *Map // Columns dialog (column profiles)
	ThemeDialog         *Map // theme picker (toggle the extra preview samples)
	PatternDialog       *Map // Filter and Select group dialogs (saved patterns and history)
	JumpDialog          *Map // Jump to directory (open-primary/open-secondary)
	ConfigDialog        *Map // Configuration dialog (edit config.toml)
	CompareSelect       *Map // Compare view Select dialog (save checked kinds as default)
	FilePreviewSearch   *Map // F3 preview search match-jump chords, consulted only while typing the search query; may be nil
	// LeaderKey maps action ID → single-letter Esc function-menu leader key (merged defaults + user).
	LeaderKey map[string]string
	// CopyMenuKey maps action ID → single-letter `"` copy-menu key (merged defaults + user).
	CopyMenuKey map[string]string
	// PreviewMenuKey maps action ID → single-letter `:` fullscreen-preview-menu key (merged defaults + user).
	PreviewMenuKey map[string]string
	// FileIndexMenuKey maps action ID → single-letter fileindex-menu key (merged defaults + user).
	FileIndexMenuKey map[string]string
}

// Overlays returns every overlay map, in overlayRegistry order; an unset overlay is nil, which
// Map.Lookup treats as empty.
func (b *Bundle) Overlays() []*Map {
	return []*Map{
		b.Jobs, b.Commands, b.Messages, b.FilePreview, b.DialogInput, b.RenameDialog, b.MkdirDialog,
		b.BookmarkDialog, b.FindDialog, b.HistoryDialog, b.FlattenDialog, b.TransferDialog,
		b.Compare, b.Dedup, b.Terminal, b.MassRenameDialog, b.RunForEachDialog, b.PinDialog,
		b.HelpDialog, b.UserMenu, b.CommandOutputDialog, b.ColumnsDialog, b.FilePreviewSearch, b.Unique,
		b.ThemeDialog, b.PatternDialog, b.JumpDialog, b.ConfigDialog, b.SelectedStrip, b.Copies, b.CompareSelect,
	}
}

// ActionForLeaderKey returns the action ID bound to the Esc function-menu leader key r,
// if any (reverse lookup over LeaderKey, which maps action ID → letter). Only considers
// actions in the browser's built-in leader menu (leaderMenuGroupActions) — the sole caller is
// vi-motion mode's browser-only "every leader-menu letter fires directly" shortcut (see
// internal/app/input.go), and per-view leader-menu actions (Compare/Dedup/Jobs/Commands/
// Messages) may legally reuse the same letter for a different action in their own closed
// scope, so an unscoped reverse lookup here would resolve ambiguously.
func (b *Bundle) ActionForLeaderKey(r rune) (string, bool) {
	if b == nil {
		return "", false
	}
	return b.actionForLeaderKeyInScope(r, flattenGroupActions(leaderMenuGroupActions))
}

// ActionForLeaderKeyInView returns the action ID bound to leader-menu letter r within vm's own
// per-view leader menu (leaderMenuViewSpecs[vm]), if any. Parallel to ActionForLeaderKey but
// scoped to one auxiliary view's closed letter set instead of the browser's — the sole caller is
// vi-motion mode's per-view "every leader-menu letter fires directly" shortcut (see
// internal/app/leader_menu.go), and different views may legally reuse the same letter for a
// different action in their own scope (e.g. Compare's `c` = Close vs. Dedup's `c` = Collapse), so
// an unscoped or browser-scoped reverse lookup would resolve ambiguously or miss entirely.
func (b *Bundle) ActionForLeaderKeyInView(r rune, vm HelpViews) (string, bool) {
	if b == nil {
		return "", false
	}
	spec, ok := leaderMenuViewSpecs[vm]
	if !ok {
		return "", false
	}
	return b.actionForLeaderKeyInScope(r, flattenGroupActions(spec.actions))
}

// ActionForPreviewMenuKey returns the action ID bound to fullscreen-preview-menu letter r, if
// any (reverse lookup over PreviewMenuKey, which maps action ID → letter).
func (b *Bundle) ActionForPreviewMenuKey(r rune) (string, bool) {
	if b == nil {
		return "", false
	}
	for actionID, letter := range b.PreviewMenuKey {
		if letter == string(r) {
			return actionID, true
		}
	}
	return "", false
}

// actionForLeaderKeyInScope is the shared reverse lookup behind ActionForLeaderKey and
// ActionForLeaderKeyInView: the action ID within scope bound to leader-menu letter r, if any.
func (b *Bundle) actionForLeaderKeyInScope(r rune, scope map[string]struct{}) (string, bool) {
	for actionID, letter := range b.LeaderKey {
		if _, ok := scope[actionID]; !ok {
			continue
		}
		if letter == string(r) {
			return actionID, true
		}
	}
	return "", false
}

// mapFields returns a pointer to every *Map field (Global first, then the overlays in Overlays
// order), so ReplaceFrom can pair fields of two bundles.
func (b *Bundle) mapFields() []**Map {
	return []**Map{
		&b.Global,
		&b.Jobs, &b.Commands, &b.Messages, &b.FilePreview, &b.DialogInput, &b.RenameDialog, &b.MkdirDialog,
		&b.BookmarkDialog, &b.FindDialog, &b.HistoryDialog, &b.FlattenDialog, &b.TransferDialog,
		&b.Compare, &b.Dedup, &b.Terminal, &b.MassRenameDialog, &b.RunForEachDialog, &b.PinDialog,
		&b.HelpDialog, &b.UserMenu, &b.CommandOutputDialog, &b.ColumnsDialog, &b.FilePreviewSearch, &b.Unique,
		&b.ThemeDialog, &b.PatternDialog, &b.JumpDialog, &b.ConfigDialog, &b.SelectedStrip, &b.Copies, &b.CompareSelect,
	}
}

// ReplaceFrom makes b resolve what src resolves. Existing maps are replaced in place
// (Map.ReplaceWith) so pointers already handed out keep working; a map b does not have yet is
// taken from src. The single-letter menu tables are replaced outright.
func (b *Bundle) ReplaceFrom(src *Bundle) {
	if b == nil || src == nil {
		return
	}
	dst, from := b.mapFields(), src.mapFields()
	for i, field := range dst {
		if *field == nil {
			*field = *from[i]
			continue
		}
		(*field).ReplaceWith(*from[i])
	}
	b.LeaderKey = src.LeaderKey
	b.CopyMenuKey = src.CopyMenuKey
	b.PreviewMenuKey = src.PreviewMenuKey
	b.FileIndexMenuKey = src.FileIndexMenuKey
}

// OverlayFor picks the map that handles vm's keys before Global (nil when the view has none).
// The view is a HelpViews bit because internal/ui imports keymap.
func (b *Bundle) OverlayFor(vm HelpViews) *Map {
	switch vm {
	case HelpCommands:
		return b.Commands
	case HelpCompare:
		return b.Compare
	case HelpDedup:
		return b.Dedup
	case HelpUnique:
		return b.Unique
	case HelpCopies:
		return b.Copies
	case HelpJobs:
		return b.Jobs
	case HelpMessages:
		return b.Messages
	case HelpFilePreview:
		return b.FilePreview
	default:
		return nil
	}
}
