package dialog

import (
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/rsync"
	"github.com/paranoidi/paras-commander/internal/search"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
)

// FileDialogType identifies which file operation dialog is active.
type FileDialogType int

const (
	FileDialogNone FileDialogType = iota
	FileDialogRename
	FileDialogDuplicate
	FileDialogMkdir
	FileDialogDelete
	FileDialogChmod
	FileDialogChown
	FileDialogSymlink
	FileDialogHardlink
	FileDialogAddBookmark
	FileDialogRunForEach
	FileDialogMassRename
	FileDialogExtract
	// FileDialogRsync is the Rsync dialog (see RsyncOptions); its text inputs are the RsyncField*
	// indexes of Fields.
	FileDialogRsync
	FileDialogSFTPConnect
	FileDialogSFTPPassword
	// FileDialogIndexInit asks whether to create the missing fileindex database at Message, or
	// with IndexUpgrade whether to upgrade the outdated one there.
	FileDialogIndexInit
	// FileDialogNavigateTo asks for a directory path (Fields[0], directory completion) and
	// navigates the active panel there.
	FileDialogNavigateTo
)

// FileDialogHasDestinationField reports dialog types whose first text input (Fields[0]) is a
// destination path picker that follows the active or inactive panel (Extract, Rsync).
func FileDialogHasDestinationField(t FileDialogType) bool {
	return t == FileDialogExtract || t == FileDialogRsync
}

// FileDialogMarksDestinationPanel reports dialog types that mark the panel their destination
// points at while open: the destination-field dialogs, and Duplicate (the copy lands in the
// active panel's directory).
func FileDialogMarksDestinationPanel(t FileDialogType) bool {
	return t == FileDialogDuplicate || FileDialogHasDestinationField(t)
}

// MassRenameModeUI selects literal vs regexp transform in the mass rename dialog.
type MassRenameModeUI int

const (
	MassRenameModeUISimple MassRenameModeUI = iota
	MassRenameModeUIRegex
	MassRenameModeUIExternalEditor
	MassRenameModeUICapitalize
)

// MassRenameSource is one selected file (absolute path resolved when the dialog opens).
type MassRenameSource struct {
	Path string
	Name string // basename
	Type localfs.EntryType
}

// FileDialogField is a single input field in a file operation dialog.
type FileDialogField struct {
	Label   string
	Value   string
	Prefill string
	Cursor  int
	// PrefillPending is true while Value still shows the suggested default (Prefill).
	// The first printable character clears and replaces; Backspace/arrow/home/end/delete
	// commits the suggestion so the user edits it in place.
	PrefillPending bool
	// PathPicker enables filesystem-completion and the bookmarks/history path-picker
	// keyboard shortcut on this input row.
	PathPicker bool
	// InputInvalid paints the row with dialog.input.*.error (e.g. mass rename regexp compile error or no matches).
	InputInvalid bool
	// Completion holds the filesystem-completion dropdown state for a PathPicker field.
	Completion PathCompletion
	// CompletionDirsOnly limits Completion to directories (copy/move of a directory or a
	// multi-selection, flatten destination).
	CompletionDirsOnly bool
	// Scroll is the first visible rune offset for path rows with horizontal overflow.
	Scroll int
}

// MkdirAction identifies the post-mkdir action chosen via radio buttons in the mkdir dialog.
// Only meaningful when DialogType == FileDialogMkdir and MkdirShowActions == true.
type MkdirAction int

const (
	MkdirActionCreate           MkdirAction = iota // just create the directory
	MkdirActionCreateCopySelect                    // create and queue copy of current selection into it
	MkdirActionCreateMoveSelect                    // create and queue move of current selection into it
)

// RenamePhase selects the rename dialog screen (main name field vs tool sub-dialogs).
type RenamePhase int

const (
	RenamePhaseMain RenamePhase = iota
	RenamePhaseSanitize
	RenamePhaseSlugify
	RenamePhaseEncoding
)

// RenameEncodingCandidate is one legacy-encoding decode offered in the rename encoding tool.
type RenameEncodingCandidate struct {
	Label string
	UTF8  string
}

// MassRenamePhase selects the mass-rename dialog screen (main find/replace form vs the
// save-pattern prompt, load-pattern picker, pattern-history picker, and overwrite-pattern
// picker sub-screens).
type MassRenamePhase int

const (
	MassRenamePhaseMain MassRenamePhase = iota
	MassRenamePhaseSavePrompt
	MassRenamePhaseLoadPicker
	MassRenamePhaseHistoryPicker
	// MassRenamePhaseOverwritePicker is the save-pattern prompt's "Overwrite existing" picker:
	// the same saved-patterns list as MassRenamePhaseLoadPicker (and the same backing
	// MassRenameLoadPicker state), but activating an entry writes the current find/replace over
	// that entry instead of loading it into the form.
	MassRenamePhaseOverwritePicker
)

// FileDialogState holds state for any file operation dialog.
type FileDialogState struct {
	Open       bool
	DialogType FileDialogType
	Fields     []FileDialogField
	// Focus is the focused widget of the dialog's current screen (FileFieldID, a checkbox or radio
	// ID, dlg.OK, dlg.Cancel); empty is the first widget. The picker sub-screens keep their own.
	Focus   dlg.ID
	Message string
	// RunForEachEntries applies when DialogType == FileDialogRunForEach (targets resolved at dialog open).
	RunForEachEntries []localfs.Entry
	// RunForEachPools is the configured pool list; when non-empty, the dialog renders a pool selector.
	RunForEachPools []string
	// RunForEachPool is the selected pool name; empty means no pool (unlimited parallelism).
	RunForEachPool string
	// RunForEachCommandError is shown under the Command input when validation fails.
	RunForEachCommandError string
	// RunForEachPreview is the expanded command line for the first selected item, shown under
	// the Command input while it is valid (mutually exclusive with RunForEachCommandError).
	RunForEachPreview string
	// RunForEachInDirs runs the command with cwd set to each selected directory itself instead
	// of the panel's fixed directory with %f as an argument. Selection must be directories-only
	// when set.
	RunForEachInDirs bool
	// RunForEachPTY runs each entry attached to a live pseudo-TTY, shown interactively in the
	// Commands view, instead of capturing stdout/stderr non-interactively. Lets tools that
	// open /dev/tty for prompts (e.g. chezmoi) work under run-for-each.
	RunForEachPTY bool
	// RunForEachHistoryOpen is true while the F3 command-history picker sub-screen is shown
	// instead of the main run-for-each form.
	RunForEachHistoryOpen bool
	// RunForEachHistoryPicker holds the fuzzy-filtered in-memory recently-run command list
	// while RunForEachHistoryOpen is true. Same widget shape as MassRenamePatternPickerState,
	// backed by a different, session-only item source (see apphandler/commands's
	// runForEachHistory).
	RunForEachHistoryPicker RunForEachHistoryPickerState
	// ExtractSources apply when DialogType == FileDialogExtract (archive paths resolved at dialog open).
	ExtractSources []string
	// ExtractAsDirectory extracts each container archive into its own subdirectory of the
	// destination (the "Extract as directory" checkbox).
	ExtractAsDirectory bool
	// ExtractDeleteArchive deletes each archive that was extracted completely.
	ExtractDeleteArchive bool
	// RsyncSources are the local paths rsync sends (resolved at dialog open) and RsyncAllDirs is
	// true when every one is a directory, which enables the Copy dir contents checkbox.
	RsyncSources []pathloc.Path
	RsyncAllDirs bool
	// RsyncOptions holds the Rsync dialog's mode and checkboxes; the rest of an rsync.Options is
	// built from Fields when the dialog runs.
	RsyncOptions rsync.Options
	// RsyncPreview is the command the dialog would run, one display token per argument
	// (rsync.DisplayArgs of rsync.BuildArgv; the view wraps them between arguments) and
	// RsyncError says why the options do not build one (a bad bandwidth limit, a destination that
	// rsync cannot reach); the preview row shows the error in its place.
	RsyncPreview []string
	RsyncError   string
	// MkdirShowActions enables the extra "Create / Create and copy selected / Create and move selected" radio
	// rows below the directory-name input. Set by openMkdirDialog when the active panel has selections.
	MkdirShowActions bool
	// MkdirAction is the currently selected mkdir post-action (only meaningful when MkdirShowActions is true).
	MkdirAction MkdirAction
	// MkdirOpenInInactive opens the new directory in the inactive panel after a successful create.
	MkdirOpenInInactive bool

	// DuplicateSource is the directory path copied by FileDialogDuplicate.
	DuplicateSource string
	// RenameSource is the file or directory path renamed by FileDialogRename
	// (canonical path snapshotted when the dialog opens).
	RenameSource string

	// RenamePhase and the following fields apply when DialogType uses rename-like phases
	// (FileDialogRename, FileDialogDuplicate).
	RenamePhase               RenamePhase
	RenameSanitizeDots        bool
	RenameSanitizeUnderscores bool
	RenameSlugifySep          RenameSlugifySep
	// RenameFocusAfter selects and centers the renamed entry after OK (single-file rename main dialog only).
	RenameFocusAfter bool
	// RenameSourceIsDir is true when the single-file rename source resolves to a directory;
	// it gates the open-in-other-panel checkbox.
	RenameSourceIsDir bool
	// RenameOpenInOther navigates the inactive panel to the renamed directory after OK.
	RenameOpenInOther bool
	// RenameEncodingCandidates / RenameEncodingSelected apply when opening rename with detectable legacy encodings.
	RenameEncodingCandidates []RenameEncodingCandidate
	RenameEncodingSelected   int

	// Mass rename (DialogType == FileDialogMassRename).
	MassRenameMode        MassRenameModeUI
	MassRenameCaseFold    bool
	MassRenameStripSpaces bool
	MassRenameIgnoreExt   bool
	// MassRenameMarkerWidth is the theme's radio/checkbox marker width, cached at open so
	// fileDialogWidth (which has no theme) sizes the option columns to the drawn icons.
	MassRenameMarkerWidth      int
	MassRenameShowOnlyModified bool
	// MassRenameCapEachWord / MassRenameCapPunctSep apply when MassRenameMode ==
	// MassRenameModeUICapitalize: capitalize every word (vs. only the first letter of the
	// whole name) and treat ',', '.', '_' as word separators in addition to whitespace/'-'.
	MassRenameCapEachWord   bool
	MassRenameCapPunctSep   bool
	MassRenamePreviewScroll int
	MassRenameSources       []MassRenameSource
	// MassRenameComputeError, when non-empty, replaces the before/after preview with a
	// full-width warning line (set when ops.MassRenameCompute fails). Must not be encoded
	// into MassRenamePreviewBefore — basenames can legitimately start with '!'.
	MassRenameComputeError string
	// MassRenamePreviewBefore / After are paired basename preview columns (recomputed in app).
	MassRenamePreviewBefore         []string
	MassRenamePreviewAfter          []string
	MassRenamePreviewBeforeRemoved  [][]search.Range
	MassRenamePreviewBeforeReplaced [][]search.Range
	// MassRenamePreviewBeforeIgnored is one range per row: the extension find/replace ignores.
	MassRenamePreviewBeforeIgnored []search.Range
	MassRenamePreviewAfterAdded    [][]search.Range
	// MassRenamePreviewAfterError marks after-column rows with a validation conflict (per-row).
	MassRenamePreviewAfterError []bool
	// MassRenameMatchCount is the number of source files whose basename matches the current
	// pattern (Simple/Regex modes only; recomputed in RecomputeMassRenamePreview).
	MassRenameMatchCount int
	// MassRenamePatternCompileHint is a short regexp compile error shown under the Pattern field (regex mode).
	MassRenamePatternCompileHint string
	// MassRenameExternalNames holds the per-file basenames returned by the external editor (ExternalEditor mode).
	// Nil means the editor has not been run yet.
	MassRenameExternalNames []string
	// MassRenameApplied is set once an Apply pass renamed files; closing the dialog then
	// clears the active panel's selection (Apply re-selects the renamed batch).
	MassRenameApplied bool
	// MassRenamePhase selects between the main find/replace form and the save/load/history
	// pattern sub-screens (see MassRenamePhase).
	MassRenamePhase MassRenamePhase
	// MassRenameSavedFields stashes d.Fields while the save-pattern prompt owns Name/Description.
	MassRenameSavedFields []FileDialogField
	// MassRenameLoadPicker holds the fuzzy-filtered saved-patterns list while
	// MassRenamePhase == MassRenamePhaseLoadPicker or MassRenamePhaseOverwritePicker (both read
	// patterns.toml; they differ only in what activating an entry does).
	MassRenameLoadPicker MassRenamePatternPickerState
	// MassRenameHistoryPicker holds the fuzzy-filtered in-memory recently-used pattern list while
	// MassRenamePhase == MassRenamePhaseHistoryPicker. Same widget shape as MassRenameLoadPicker,
	// backed by a different, session-only item source (see apphandler/dialog's massRenameHistory).
	MassRenameHistoryPicker MassRenamePatternPickerState

	// IndexUpgrade turns the FileDialogIndexInit prompt from "create" into "upgrade".
	IndexUpgrade bool

	// Note says what a rename or delete really changes when that is not the disk (an index-only
	// panel); empty otherwise.
	Note string

	// Delete confirmation (DialogType == FileDialogDelete).
	DeleteSummary        string
	DeleteWarning        string
	DeleteEntries        []DeleteListEntry
	DeleteListScroll     int
	DeleteLayoutMinWidth int // cached at open; avoids scanning all entries each frame
	// DeleteDanglingDirs marks this delete confirmation as the post-move/delete
	// "remove directories left empty" prompt, routed in executeDelete before the
	// normal ViewMode branches (entries are already-resolved directory paths, not
	// a fresh panel selection).
	DeleteDanglingDirs bool
}

// DeleteListEntry is one row in the delete confirmation name list.
type DeleteListEntry struct {
	Name string
	Path string
	Type localfs.EntryType
}
