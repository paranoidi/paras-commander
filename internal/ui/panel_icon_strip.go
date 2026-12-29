package ui

import (
	devicons "github.com/epilande/go-devicons"
	"github.com/gdamore/tcell/v3"
	"github.com/mattn/go-runewidth"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/panellist"
	"github.com/paranoidi/paras-commander/internal/theme"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

// panelIconStripCells is the fixed terminal cell width reserved for devicons before the name column.
const panelIconStripCells = 2

// panelIconListLeadingGutter is blank cells between the left panel border and the icon strip when icons are on.
const panelIconListLeadingGutter = 1

// PanelIconStripContext carries panel state for painting one icon-strip cell.
type PanelIconStripContext struct {
	// CursorStyleKey is the row's own icon key (the cursor row's, "" otherwise).
	CursorStyleKey string
	// BarIconKey is Theme.DiskUsageBarIconKey when the disk-usage bar is behind this cell, else "".
	// The icon takes its group's bar color; a group the bar style does not list keeps CursorStyleKey's.
	BarIconKey    string
	ChromeBlocked bool
	Folder        panellist.FolderIconContext
	// PreviewLoading replaces the file icon with the prefetch-loading icon (colored
	// status.scanning). Ignored for directories.
	PreviewLoading bool
	// PreviewWarm tints the file icon bright magenta (warm/preloaded) vs standard magenta (not
	// yet preloaded) for image/video files — a prefetch-cache debugging aid. Ignored for
	// directories, non-image/video files, and while PreviewLoading is true.
	PreviewWarm bool
}

// panelIconStripContextFor builds the icon-strip context shared by every panel row painter
// (plain list row, tree row, carousel column row) so the preview-prefetch marks and the
// folder-icon context can't drift between them. Tree callers set Folder.TreeExpanded /
// Folder.TreeLoading on the result rather than threading them through every call site.
func panelIconStripContextFor(display PanelDisplayConfig, ctx PanelContext, state panel.State,
	entry localfs.Entry, cursorStyleKey, barIconKey string, diskPending, diskExcluded bool) PanelIconStripContext {
	_, previewLoading := display.PreviewPrefetchLoading[entry.Path]
	_, previewWarm := display.PreviewPrefetchWarm[entry.Path]
	return PanelIconStripContext{
		CursorStyleKey: cursorStyleKey,
		BarIconKey:     barIconKey,
		ChromeBlocked:  ctx.ChromeBlocked,
		PreviewLoading: previewLoading,
		PreviewWarm:    previewWarm,
		Folder: panellist.FolderIconContext{
			OtherPanelPath:         ctx.OtherPanelPath,
			DescendIntoMountPoints: display.DiskUsageDescendIntoMountPoints,
			ListingDev:             state.ListingDevice,
			ListingDevValid:        state.ListingDeviceValid,
			DiskPending:            diskPending,
			DiskExcluded:           diskExcluded,
			DiskUsageChrome:        display.ShowDiskUsage,
		},
	}
}

// fileDeviconForeground picks the file-icon color: cursor override, else devicon hex, else row FG.
// When chromeBlocked is true, devicon hex is skipped so icons match panel.blocked.row.* foreground.
func fileDeviconForeground(rowStyle tcell.Style, deviconHex string, th *theme.Theme, cursorStyleKey string, chromeBlocked bool) tcell.Color {
	rowFG, _, _ := tcellshim.StyleParts(rowStyle)
	if c, ok := th.CursorIconForeground(cursorStyleKey); ok {
		return c
	}
	if !chromeBlocked && deviconHex != "" {
		if c, ok := deviconHexForeground(deviconHex); ok {
			return c
		}
	}
	return rowFG
}

// previewIconForeground picks the warm/cold prefetch-debug tint color: cursor override, else the
// theme's panel.icon.preview.{warm,cold} color.
func previewIconForeground(warm bool, th *theme.Theme, cursorStyleKey string) tcell.Color {
	if warm {
		return th.PanelRowIconForeground(cursorStyleKey, th.PanelIconPreviewWarm)
	}
	return th.PanelRowIconForeground(cursorStyleKey, th.PanelIconPreviewCold)
}

// folderIconText is a folder's icon. Without Nerd Font icons (only the tree view paints the strip
// then) it is the expander of the row: closed, expanded or loading. The other kinds, an open or
// mounted folder say, still color it.
func folderIconText(kind theme.FolderIconKind, folder panellist.FolderIconContext, th *theme.Theme) string {
	if !th.UseNerdfontIcons && kind != theme.FolderIconScanning {
		kind = theme.FolderIconDefault
		if folder.TreeExpanded {
			kind = theme.FolderIconTreeExpanded
		}
	}
	return th.FolderIcon(kind)
}

func paintPanelIconStrip(
	screen tcell.Screen,
	x, y int,
	entry localfs.Entry,
	rowStyle tcell.Style,
	th *theme.Theme,
	ctx PanelIconStripContext,
) {
	var icon string
	var fg tcell.Color
	group := theme.BarIconFile
	if entry.Type == localfs.EntryDirectory {
		kind, ok := panellist.ResolveFolderIconKind(entry, ctx.Folder)
		group = theme.BarIconGroupForFolder(kind)
		if !ok {
			icon = " "
			fg, _, _ = tcellshim.StyleParts(rowStyle)
		} else {
			icon = folderIconText(kind, ctx.Folder, th)
			if ctx.ChromeBlocked {
				fg = fileDeviconForeground(rowStyle, "", th, ctx.CursorStyleKey, true)
			} else {
				fg = th.FolderIconForeground(kind, ctx.CursorStyleKey, rowStyle)
			}
		}
	} else if ctx.PreviewLoading {
		group = theme.BarIconPreviewLoading
		if r := th.IconFilelistPreviewLoading(); r != 0 {
			icon = string(r)
		}
		if ctx.ChromeBlocked {
			fg = fileDeviconForeground(rowStyle, "", th, ctx.CursorStyleKey, true)
		} else {
			// The shared work-in-progress color (status.scanning).
			fg = th.FolderIconForeground(theme.FolderIconScanning, ctx.CursorStyleKey, rowStyle)
		}
	} else {
		st := devicons.IconForInfo(fileInfoFromEntry(entry))
		if th.UseNerdfontIcons {
			icon = st.Icon
		}
		switch {
		case ctx.ChromeBlocked:
			fg = fileDeviconForeground(rowStyle, "", th, ctx.CursorStyleKey, true)
		case entry.BrokenLink:
			fg = th.PanelRowIconForeground(ctx.CursorStyleKey, th.PanelIconBrokenLink)
		case localfs.IsImagePath(entry.Path) || localfs.IsVideoPath(entry.Path):
			fg = previewIconForeground(ctx.PreviewWarm, th, ctx.CursorStyleKey)
		default:
			fg = fileDeviconForeground(rowStyle, st.Color, th, ctx.CursorStyleKey, ctx.ChromeBlocked)
		}
	}
	_, themed := th.CursorIconForeground(ctx.CursorStyleKey)
	if !ctx.ChromeBlocked {
		if c, ok := th.DiskUsageBarIconColor(ctx.BarIconKey, group); ok {
			fg, themed = c, true
		}
	}
	iconStyle := rowStyle.Foreground(fg)
	if themed {
		// A themed icon color must not inherit the row's bold: terminals that render bold as
		// bright turn an icon = "black" into bright black, the disk-usage bar's own grey.
		iconStyle = iconStyle.Bold(false)
	}

	col := 0
	for _, r := range icon {
		w := runewidth.RuneWidth(r)
		if w < 1 {
			w = 1
		}
		if col+w > panelIconStripCells {
			break
		}
		screen.SetContent(x+col, y, r, nil, iconStyle)
		col += w
	}
	for col < panelIconStripCells {
		screen.SetContent(x+col, y, ' ', nil, rowStyle)
		col++
	}
}

func paintPanelIconStripBlank(screen tcell.Screen, x, y int, rowStyle tcell.Style) {
	for col := 0; col < panelIconStripCells; col++ {
		screen.SetContent(x+col, y, ' ', nil, rowStyle)
	}
}
