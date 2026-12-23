package dialog

import (
	"path/filepath"
	"strings"
	"unicode"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/archive"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/ops"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
)

// mkdirPrefillName is the suggested directory name from the cursor entry: files drop the
// last extension; directories keep the full basename. Names that are only an extension
// (".gitignore") stay unchanged so the field is not emptied, and so do names whose last dot
// is punctuation ("01. river stone").
func mkdirPrefillName(entry localfs.Entry) string {
	name := entry.Name
	if entry.IsDir() {
		return name
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	if stem == "" || strings.ContainsFunc(ext, unicode.IsSpace) {
		return name
	}
	return stem
}

// commonNameStem is mkdirPrefillName without a remaining archive suffix, so "river.tar.gz" and
// the split part "river.7z.001" both give "river".
func commonNameStem(entry localfs.Entry) string {
	stem := mkdirPrefillName(entry)
	if entry.IsDir() {
		return stem
	}
	format, _ := archive.FormatForName(stem)
	return archive.OutputBasename(stem, format)
}

// tryMkdirDialogShortcut handles [dialog.mkdir] while the mkdir dialog is open.
// Returns true when the event was consumed.
func (h *Handler) tryMkdirDialogShortcut(ev *tcell.EventKey) bool {
	if h.keysMkdirDialog == nil {
		return false
	}
	d := &h.model.FileDialog
	if !d.Open || d.DialogType != dialog.FileDialogMkdir {
		return false
	}
	id, ok := h.keysMkdirDialog.Lookup(ev)
	if !ok {
		return false
	}
	switch id {
	case keymap.ActionFileMkdirExtractCommonName:
		return h.applyMkdirExtractCommonName()
	default:
		return false
	}
}

// MkdirDialogExtractFooterEligible reports whether the footer should show the "Extract common
// name" shortcut hint.
func (h *Handler) MkdirDialogExtractFooterEligible() bool {
	if h.keysMkdirDialog == nil {
		return false
	}
	d := &h.model.FileDialog
	if !d.Open || d.DialogType != dialog.FileDialogMkdir {
		return false
	}
	if len(h.host.FocusedPanel().SelectedPaths) < 2 {
		return false
	}
	return h.keysMkdirDialog.MenuBindingLabel(keymap.ActionFileMkdirExtractCommonName) != ""
}

func (h *Handler) applyMkdirExtractCommonName() bool {
	p := h.host.FocusedPanel()
	source, err := ops.ResolveSource(p)
	if err != nil || len(source.Entries) < 2 {
		h.host.SetErrorMessage("Mkdir", ops.SourceError("select at least two entries to extract a common name"))
		return true
	}
	names := make([]string, len(source.Entries))
	for i, e := range source.Entries {
		names[i] = commonNameStem(e)
	}
	extracted := dialog.ExtractLongestCommonName(names)
	if extracted == "" {
		h.host.SetErrorMessage("Mkdir", ops.SourceError("no common name found in selection"))
		return true
	}
	d := &h.model.FileDialog
	if len(d.Fields) < 1 {
		return true
	}
	f := &d.Fields[0]
	f.Value = extracted
	f.Prefill = extracted
	f.Cursor = len([]rune(extracted))
	f.PrefillPending = true
	return true
}
