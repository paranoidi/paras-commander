package theme

import (
	"github.com/gdamore/tcell/v2"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

// FolderIconKind identifies which directory icon-strip icon and color apply to a listing row.
type FolderIconKind int

const (
	FolderIconDefault FolderIconKind = iota
	FolderIconOpen
	FolderIconMount
	FolderIconScanning
	FolderIconExcluded
	FolderIconTreeExpanded
)

// FolderIcon returns the icon-strip icon for the given folder icon kind.
func (t *Theme) FolderIcon(kind FolderIconKind) string {
	switch kind {
	case FolderIconExcluded:
		return t.icon(IconKeyFoldersExcluded)
	case FolderIconScanning:
		return t.icon(IconKeyFoldersScanning)
	case FolderIconOpen, FolderIconTreeExpanded:
		return t.icon(IconKeyFoldersOpen)
	case FolderIconMount:
		return t.icon(IconKeyFoldersMount)
	default:
		return t.icon(IconKeyFoldersFolder)
	}
}

// FolderIconForeground picks the directory icon-strip color: cursor PanelFileIconFG override,
// then kind-specific style, then row foreground (for Default and as final fallback).
func (t *Theme) FolderIconForeground(kind FolderIconKind, cursorStyleKey string, rowStyle tcell.Style) tcell.Color {
	rowFG, _, _ := tcellshim.StyleParts(rowStyle)
	if c, ok := t.CursorIconForeground(cursorStyleKey); ok {
		return c
	}
	switch kind {
	case FolderIconScanning:
		dfg, _, _ := tcellshim.StyleParts(t.StatusScanning)
		if dfg != tcell.ColorDefault {
			return dfg
		}
	case FolderIconOpen:
		return t.PanelRowIconForeground(cursorStyleKey, t.PanelIconFolderOpen)
	case FolderIconMount:
		return t.PanelRowIconForeground(cursorStyleKey, t.PanelIconFolderMount)
	case FolderIconExcluded:
		efg, _, _ := tcellshim.StyleParts(t.PanelIconFolderExcluded)
		if efg != tcell.ColorDefault {
			return efg
		}
	case FolderIconDefault:
		return rowFG
	}
	return rowFG
}
