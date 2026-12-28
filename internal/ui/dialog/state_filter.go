package dialog

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
)

// File-type preset indexes for FilterDialogState.Types (order matches config [filter.types]).
const (
	FilterTypeVideos = iota
	FilterTypePictures
	FilterTypeArchives
	FilterTypeAudio
	FilterTypeDocuments
	FilterTypeCount
)

// Alt+letter mnemonics shared by the Filter and Select group dialogs: the single source for
// both renderers and key handlers. Invert and DirOnly are Filter-only; FullPath is Select group-only.
const (
	PatternMnemonicShell       = 'S'
	PatternMnemonicRegex       = 'R'
	PatternMnemonicSimple      = 'L'
	PatternMnemonicScopeFiles  = 'I'
	PatternMnemonicScopeDirs   = 'D'
	PatternMnemonicScopeBoth   = 'H'
	PatternMnemonicCase        = 'E'
	PatternMnemonicIncludeMeta = 'M'
	PatternMnemonicOnlyMeta    = 'N'
	PatternMnemonicInvert      = 'X'
	PatternMnemonicFullPath    = 'W'
	PatternMnemonicDirOnly     = 'Y'
	// PatternMnemonicClear is the Filter dialog's "Clear filter" button. It is left out of
	// PatternAltIsMnemonic: Alt+F stays forward-word in the pattern input while the button is
	// hidden (no active filter) and in Select group, which has no such button.
	PatternMnemonicClear = 'F'
)

// PatternAltIsMnemonic reports whether r (any case) is an Alt mnemonic of the Filter or Select
// group dialog, so the pattern input leaves Alt+r to the dialog instead of readline editing.
func PatternAltIsMnemonic(r rune) bool {
	r = unicode.ToUpper(r)
	switch r {
	case PatternMnemonicShell, PatternMnemonicRegex, PatternMnemonicSimple,
		PatternMnemonicScopeFiles, PatternMnemonicScopeDirs, PatternMnemonicScopeBoth, PatternMnemonicCase, PatternMnemonicIncludeMeta, PatternMnemonicOnlyMeta,
		PatternMnemonicInvert, PatternMnemonicFullPath, PatternMnemonicDirOnly:
		return true
	}
	return slices.Contains(FilterTypeMnemonics[:], r)
}

// FilterTypeLabels are the type checkbox labels; FilterTypeMnemonics their Alt+letter shortcuts.
var (
	FilterTypeLabels    = [FilterTypeCount]string{"Videos", "Pictures", "Archives", "Audio", "Documents"}
	FilterTypeMnemonics = [FilterTypeCount]rune{'V', 'P', 'A', 'U', 'T'}
)

// PatternTypesDisabled reports whether the file-type checkboxes render disabled (and ignore
// toggles and matching) in the Filter and Select group dialogs: a Dirs-scoped pattern can never
// match a file.
func PatternTypesDisabled(scope panel.PatternScope) bool { return scope == panel.ScopeDirs }

// FilterTypesRegexp OR-joins the [filter.types] regexps of the checked presets into one regexp
// and returns it with a comma-joined label of the checked names. It is the single builder for
// the Filter and Select group dialogs. Returns (nil, "") when nothing is checked; the config
// is validated, so a compile failure also drops the restriction. Types are ignored (nil, "")
// while PatternTypesDisabled(scope).
func FilterTypesRegexp(scope panel.PatternScope, checked [FilterTypeCount]bool, t config.FilterTypesConfig) (*regexp.Regexp, string) {
	if PatternTypesDisabled(scope) {
		return nil, ""
	}
	rx := [FilterTypeCount]string{t.Videos, t.Pictures, t.Archives, t.Audio, t.Documents}
	var alts, labels []string
	for i, on := range checked {
		if on {
			alts = append(alts, "(?:"+rx[i]+")")
			labels = append(labels, FilterTypeLabels[i])
		}
	}
	if len(alts) == 0 {
		return nil, ""
	}
	re, err := regexp.Compile(strings.Join(alts, "|"))
	if err != nil {
		return nil, ""
	}
	return re, strings.Join(labels, ", ")
}

// FilterTarget selects what the Filter dialog narrows.
type FilterTarget int

const (
	FilterTargetPanel   FilterTarget = iota // the active panel's entries
	FilterTargetCompare                     // Compare view result rows (basename match)
	FilterTargetDedup                       // Find duplicates groups (any copy's basename matches)
)

// FilterDialogState is the renderable state for the panel Filter modal, which narrows the
// active panel's visible entries via a shell-glob/regexp/simple-substring pattern (installed as
// a panel.EntryFilter). The hint text shown under the pattern row on an invalid pattern is
// computed live from Text/PatternMode/CaseSensitive on every render rather than cached here.
type FilterDialogState struct {
	Open       bool
	Text       string
	TextCursor int // rune offset of caret within Text (0..len(runes))
	TextScroll int // first visible rune offset for horizontal scrolling
	// PrefillPending is true while Text still shows the suggested "*.ext" pattern from the cursor
	// row (see GhostExtPattern): drawn as a placeholder until typed over or edited.
	PrefillPending bool
	PatternMode    panel.GroupPatternMode
	// Scope is which entries the pattern applies to (the Files / Dirs / Both radios).
	Scope         panel.PatternScope
	CaseSensitive bool
	// MetaColumnCount is the active panel's meta column count at dialog-open time; 0 hides the
	// meta checkbox row entirely.
	MetaColumnCount    int
	IncludeMetaColumns bool
	OnlyMetaColumns    bool
	// Types are the checked file-type presets (indexed FilterTypeVideos..); Invert negates the match.
	Types  [FilterTypeCount]bool
	Invert bool
	// DirOnly limits a panel filter to the directory it is set in; TreeLeaves (only with DirOnly)
	// extends that to folders expanded in tree view. Both say where the filter applies, not what it
	// matches, so saved patterns do not hold them.
	DirOnly, TreeLeaves bool
	// Target is what the dialog filters: the active panel, Compare rows or dedup groups.
	Target FilterTarget
	// FilterActive is whether the target had a filter at open (any panel entry filter, or the
	// Compare / dedup name filter); it shows the "Clear filter" button.
	FilterActive bool
	// Focus is the focused widget of the main screen: PatternInput, a radio, checkbox, dlg.OK or
	// dlg.Cancel (see the Pattern* IDs in pattern_dialog_view.go).
	Focus dlg.ID
	SavedPatternScreens

	// Live match-count preview, recomputed on every state change: on each scope radio (the count
	// that scope would match), or right-aligned on the Pattern row when the dialog has no scope
	// radios. PreviewShow is false while the pattern is empty or fails to compile.
	Preview     ScopeCounts
	PreviewShow bool
}
