package dialog

import (
	"github.com/gdamore/tcell/v2"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/menu"
)

// DestinationShortcutFooterKeys builds the "Path ◄"/"Path ►" footer hints shared by every dialog
// overlay that binds ActionOpenInPrimary/ActionOpenInSecondary as destination shortcuts (the panel
// drawn left/top and right/bottom). Shared by the transfer, flatten, and extract dialogs.
func DestinationShortcutFooterKeys(keys *keymap.Map, eligible bool) []menu.FunctionKey {
	if keys == nil || !eligible {
		return nil
	}
	var out []menu.FunctionKey
	if lbl := keys.MenuBindingLabel(keymap.ActionOpenInPrimary); lbl != "" {
		out = append(out, menu.FunctionKey{KeyLabel: lbl, Hint: "Path ◄"})
	}
	if lbl := keys.MenuBindingLabel(keymap.ActionOpenInSecondary); lbl != "" {
		out = append(out, menu.FunctionKey{KeyLabel: lbl, Hint: "Path ►"})
	}
	return out
}

// tryDestinationShortcut calls apply with the path of the panel drawn in the first (left/top) or
// second (right/bottom) slot when ev matches a chord bound to ActionOpenInPrimary/
// ActionOpenInSecondary in keys, gated by eligible. Shared by the transfer, flatten, and extract dialogs.
func (h *Handler) tryDestinationShortcut(ev *tcell.EventKey, keys *keymap.Map, eligible bool, apply func(path string)) bool {
	if keys == nil || !eligible {
		return false
	}
	id, ok := keys.Lookup(ev)
	if !ok {
		return false
	}
	switch id {
	case keymap.ActionOpenInPrimary:
		apply(h.host.PanelByID(h.model.FirstSlotPanel()).PathString())
		return true
	case keymap.ActionOpenInSecondary:
		apply(h.host.PanelByID(h.model.SecondSlotPanel()).PathString())
		return true
	default:
		return false
	}
}

func (h *Handler) transferDialogDestinationFooterEligible() bool {
	d := h.model.TransferDialog
	return d.Open && d.FocusOnDest()
}

// TransferDialogOverlayFooterKeys builds the transfer dialog's "Path ◄"/"Path ►"
// footer hints when its destination field is focused.
func (h *Handler) TransferDialogOverlayFooterKeys(keys *keymap.Map) []menu.FunctionKey {
	return DestinationShortcutFooterKeys(keys, h.transferDialogDestinationFooterEligible())
}

// TryTransferDialogDestinationShortcut sets the transfer (copy/move) destination to the path of
// the left/top or right/bottom panel when the user presses a chord from [dialog.transfer]
// while the destination row is focused.
func (h *Handler) TryTransferDialogDestinationShortcut(ev *tcell.EventKey) bool {
	return h.tryDestinationShortcut(ev, h.keysTransferDialog, h.transferDialogDestinationFooterEligible(),
		h.applyTransferDestination)
}

func (h *Handler) applyTransferDestination(path string) {
	d := &h.model.TransferDialog
	d.Destination = TransferPrefilledDestination(path)
	h.SyncPathFieldCompletion(&d.Destination, h.TransferDestinationTextWidth())
	h.ArmTransferDestinationValidateTimer()
}

func (h *Handler) flattenDialogDestinationFooterEligible() bool {
	return h.model.FlattenDialog.Open && h.model.FlattenDialog.FocusOnDest()
}

// FlattenDialogOverlayFooterKeys builds the flatten dialog's "Path ◄"/"Path ►"
// footer hints when its destination field is focused.
func (h *Handler) FlattenDialogOverlayFooterKeys(keys *keymap.Map) []menu.FunctionKey {
	return DestinationShortcutFooterKeys(keys, h.flattenDialogDestinationFooterEligible())
}

// TryFlattenDialogDestinationShortcut sets the flatten destination to the left/top or right/bottom
// panel path when the user presses a chord from [dialog.flatten] while the destination row is
// focused.
func (h *Handler) TryFlattenDialogDestinationShortcut(ev *tcell.EventKey) bool {
	return h.tryDestinationShortcut(ev, h.keysFlattenDialog, h.flattenDialogDestinationFooterEligible(),
		h.applyFlattenDestination)
}

func (h *Handler) applyFlattenDestination(path string) {
	d := &h.model.FlattenDialog
	d.Destination = TransferPrefilledDestination(path)
	h.SyncPathFieldCompletion(&d.Destination, h.TransferDestinationTextWidth())
	h.ArmFlattenDestinationValidateTimer()
}

// destinationDialogFooterEligible reports whether the open dialog has a destination field
// (Extract, Rsync) and it is focused, so the destination chords of [dialog.transfer] apply.
func (h *Handler) destinationDialogFooterEligible() bool {
	d := h.model.FileDialog
	return d.Open && dialog.FileDialogHasDestinationField(d.DialogType) && d.FileDialogFocusedField() == 0
}

// DestinationDialogOverlayFooterKeys builds the destination-field dialogs' "Path ◄"/"Path ►"
// footer hints when the destination field is focused. They reuse the [dialog.transfer] overlay.
func (h *Handler) DestinationDialogOverlayFooterKeys(keys *keymap.Map) []menu.FunctionKey {
	return DestinationShortcutFooterKeys(keys, h.destinationDialogFooterEligible())
}

// tryDestinationDialogShortcut sets the destination field to the left/top or right/bottom panel
// path when the user presses a chord from [dialog.transfer] while the destination row is focused.
func (h *Handler) tryDestinationDialogShortcut(ev *tcell.EventKey) bool {
	return h.tryDestinationShortcut(ev, h.keysTransferDialog, h.destinationDialogFooterEligible(),
		h.applyDialogDestination)
}

func (h *Handler) applyDialogDestination(path string) {
	f := &h.model.FileDialog.Fields[0]
	*f = DialogDestinationField(path, f.CompletionDirsOnly)
	if extra := h.fileDialogExtra(); extra != nil {
		extra()
	}
	h.SyncFocusedFileDialogPathFieldCompletion()
}
