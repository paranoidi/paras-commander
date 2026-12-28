package ui

import (
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gdamore/tcell/v3"
	"github.com/mattn/go-runewidth"

	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/primitive"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

// TabBar is what a panel's tab bar needs: the active slot (1-based, 0 before the app publishes
// one) and the directory of every other used slot (zero Path = unused slot). The active tab's
// label reads the live panel path, so navigation needs no republish; App.syncTabBar is the only
// writer.
type TabBar struct {
	Active int
	Paths  [config.TabSlots]pathloc.Path
	// preview is the mark of the quick-view tab drawn after the slots ("" = none) and
	// previewShown whether the preview, not the active slot, is what the panel shows. Only
	// Model.panelTabBar sets them, on its copy.
	preview      string
	previewShown bool
}

// PreviewTabSlot is the slot number tabSpans and PanelTabAt give the quick-view tab. It is not a
// slot of the panel: nothing is stored there and no tab action reaches it.
const PreviewTabSlot = config.TabSlots + 1

// previewTabPlainMark is the quick-view tab's mark without Nerd Font icons.
const previewTabPlainMark = "Q"

const previewTabIcon = "\uf03e"

func (b TabBar) used(i int) bool { return i == b.Active-1 || !b.Paths[i].IsZero() }

// Count is the number of used slots.
func (b TabBar) Count() int {
	n := 0
	for i := range b.Paths {
		if b.used(i) {
			n++
		}
	}
	return n
}

// highlighted is the slot drawn as the active tab.
func (b TabBar) highlighted() int {
	if b.previewShown {
		return PreviewTabSlot
	}
	return b.Active
}

// previewTabPanel is the panel holding the quick-view tab, the one opposite the driver, or -1. The
// tab stays while quick view is paused, so moving the focus does not move the panels.
func (m *Model) previewTabPanel() int {
	driver := m.QuickViewDriverPanelID()
	if driver < 0 {
		return -1
	}
	return PrimaryPanel + SecondaryPanel - driver
}

// previewTabLabel is the name of what quick view previews: the directory (the one being loaded,
// while it loads) or the file. While nothing names itself (paused, an empty file) it is the
// driver's cursor entry, "" when that is ".." or the driver's Selected strip has the focus.
func (m *Model) previewTabLabel() string {
	if m.QuickViewDisplayActive() {
		if ov := &m.QuickViewDirOverlay; m.QuickViewDirOverlayActive {
			path := ov.PathString()
			if ov.ListingPending && ov.ListingPendingPath != "" {
				path = ov.ListingPendingPath
			}
			return filepath.Base(path)
		}
		if name := strings.TrimSpace(m.FilePreviewDraw.TitleBase); name != "" {
			return name
		}
		if m.ActiveSubFocus == SubFocusSelectedStrip {
			return ""
		}
	}
	driver := &m.Primary
	if m.QuickViewDriverPanelID() == SecondaryPanel {
		driver = &m.Secondary
	}
	if entry, ok := driver.CurrentEntry(); ok && entry.Name != ".." {
		return entry.Name
	}
	return ""
}

// hasTabBar reports whether panelID has more than one tab, the quick-view tab included.
func (m *Model) hasTabBar(panelID int) bool {
	return m.Tabs[panelID].Count() > 1 || m.previewTabPanel() == panelID
}

// TabRows reports which browser panels have a tab-bar row (hasTabBar), in the
// browser only. The one source for ui.Render and App's layout; it must not depend on whether the
// inactive panel is hidden (geom gives a pane with no area no row).
func (m *Model) TabRows() (primary, secondary bool) {
	if m.ViewMode != ViewBrowser {
		return false, false
	}
	return m.hasTabBar(PrimaryPanel), m.hasTabBar(SecondaryPanel)
}

// tabSpan is one drawn tab: its slot (1-based), the first cell relative to the bar's left edge,
// its text (start cap, "N" or "N label", end cap), the rune index of the slot digit or quick-view mark (the start
// cap is the runes before it), the rune index where the end cap begins, and the rune index of
// the cut mark in text (-1 when the label is whole or absent).
type tabSpan struct {
	Slot  int
	X, W  int
	Text  string
	Num   int
	EndAt int
	Cut   int
}

// tabCaps is [start, end] of the applied theme ([icons.panel.tab]).
type tabCaps struct{ start, end string }

// squareTabCaps are the caps of the " N " tab the layout falls back to before it drops tabs.
var squareTabCaps = tabCaps{theme.PanelTabSquareCap, theme.PanelTabSquareCap}

func tabCapsOf(styles *theme.Theme) tabCaps {
	start, end := styles.PanelTabCaps()
	return tabCaps{start, end}
}

// TabPath is the directory of slot (1-based) of panelID's bar; the zero Path is an unused slot
// (or a slot out of range).
func (m *Model) TabPath(panelID, slot int) pathloc.Path {
	if slot < 1 || slot > config.TabSlots {
		return pathloc.Path{}
	}
	if slot != m.Tabs[panelID].Active {
		return m.Tabs[panelID].Paths[slot-1]
	}
	if panelID == SecondaryPanel {
		return m.Secondary.Path
	}
	return m.Primary.Path
}

// tabLabel is the label of slot (1-based) of panelID's bar: the directory name, "/" at a root. A
// tag view shows the database icon (with Nerd Font icons) and its tags ("beach|holiday"), and
// in structure mode the last path element after them ("beach&holiday /summer"). The quick-view
// tab's is previewTabLabel.
func (m *Model) tabLabel(styles *theme.Theme, panelID, slot int) string {
	if slot == PreviewTabSlot {
		return m.previewTabLabel()
	}
	loc := m.TabPath(panelID, slot)
	if loc.IsZero() {
		return ""
	}
	q, ok := loc.TagQuery()
	if !ok {
		return loc.Base()
	}
	label := q.Text("")
	if icon := styles.IconFileIndex(); icon != "" { // "" without Nerd Font icons
		label = icon + " " + label
	}
	if !q.Flat {
		label += " /" + strings.TrimPrefix(loc.Base(), "/") // Base is "/" at the root
	}
	return label
}

// tabSpans is the one layout of a tab bar width cells wide, shared by the painter and the click
// hit test. A tab is the start cap, "N" or "N label" and the end cap, the caps counted in cells,
// one blank cell apart; the caps are part of the tab (and of its click area). The fit, in order:
// full labels; the longest labels shrunk to a common cap (primitive.TruncateRight, cells not
// runes) of at least config.TabLabelMinCells; slot numbers; slot numbers in square " N " tabs;
// then the tabs after the last that fits are dropped, keeping the highlighted one. The quick-view
// tab comes last, its mark in place of the slot number.
func tabSpans(width int, bar TabBar, labels bool, caps tabCaps, labelOf func(slot int) string) []tabSpan {
	var slots []int
	for i := range bar.Paths {
		if bar.used(i) {
			slots = append(slots, i+1)
		}
	}
	if bar.preview != "" {
		slots = append(slots, PreviewTabSlot)
	}
	if len(slots) == 0 || width <= 0 {
		return nil
	}
	full := make([]string, len(slots))
	if labels {
		for i, slot := range slots {
			full[i] = labelOf(slot)
		}
	}
	build := func(caps tabCaps, limit int) ([]tabSpan, int) {
		out := make([]tabSpan, 0, len(slots))
		x := 0
		for i, slot := range slots {
			head := bar.preview
			if slot != PreviewTabSlot {
				head = strconv.Itoa(slot)
			}
			sp := tabText(caps, head, full[i], limit)
			sp.Slot = slot
			sp.X = x
			out = append(out, sp)
			x += sp.W + 1
		}
		return out, x - 1
	}
	longest := 0
	for _, l := range full {
		longest = max(longest, runewidth.StringWidth(l))
	}
	if longest > 0 {
		if out, total := build(caps, longest); total <= width {
			return out
		}
		// The bar never grows as the limit shrinks, so the widest limit that fits is searchable.
		shrunk := func(i int) ([]tabSpan, int) { return build(caps, longest-1-i) }
		limits := longest - config.TabLabelMinCells
		i := sort.Search(limits, func(i int) bool {
			_, total := shrunk(i)
			return total <= width
		})
		if i < limits {
			out, _ := shrunk(i)
			return out
		}
	}
	if out, total := build(caps, 0); total <= width {
		return out
	}
	out, total := build(squareTabCaps, 0)
	if total <= width {
		return out
	}
	return dropTabsToFit(out, width, bar.highlighted())
}

// tabText lays out one tab (Slot and X unset): the caps around head, the one-rune slot number or
// mark, (limit 0 or no label) or "head label" with label cut to limit cells.
func tabText(caps tabCaps, head, label string, limit int) tabSpan {
	body := head
	cut := -1
	if label != "" && limit > 0 {
		shown := primitive.TruncateRight(label, limit)
		body += " " + shown
		if shown != label {
			cut = utf8.RuneCountInString(caps.start+body) - 1 // the ellipsis is TruncateRight's last rune
		}
	}
	text := caps.start + body + caps.end
	return tabSpan{
		W:     runewidth.StringWidth(text),
		Text:  text,
		Num:   utf8.RuneCountInString(caps.start),
		EndAt: utf8.RuneCountInString(caps.start + body),
		Cut:   cut,
	}
}

// dropTabsToFit keeps the leading tabs that fit width; when the active one is not among them, the
// last kept tabs give way to it. The kept tabs are re-spaced.
func dropTabsToFit(spans []tabSpan, width, active int) []tabSpan {
	total := func(set []tabSpan) int {
		n := len(set) - 1
		for _, s := range set {
			n += s.W
		}
		return n
	}
	var keep []tabSpan
	for _, s := range spans {
		if total(append(keep[:len(keep):len(keep)], s)) > width {
			break
		}
		keep = append(keep, s)
	}
	if !slices.ContainsFunc(keep, func(s tabSpan) bool { return s.Slot == active }) {
		if i := slices.IndexFunc(spans, func(s tabSpan) bool { return s.Slot == active }); i >= 0 {
			for len(keep) > 0 && total(append(keep[:len(keep):len(keep)], spans[i])) > width {
				keep = keep[:len(keep)-1]
			}
			keep = append(keep, spans[i])
		}
	}
	x := 0
	for i := range keep {
		keep[i].X = x
		x += keep[i].W + 1
	}
	return keep
}

// panelTabBar returns panelID's tab-bar row, its laid-out tabs, none when the panel shows no bar,
// and the slot drawn as the active tab. The one source for the painter and the click hit test.
func (m *Model) panelTabBar(layout Layout, styles *theme.Theme, panelID int) (rect Rect, tabs []tabSpan, highlighted int) {
	rect = layout.PrimaryTabs
	if panelID == SecondaryPanel {
		rect = layout.SecondaryTabs
	}
	bar := m.Tabs[panelID]
	if rect.Width <= 0 || rect.Height <= 0 || !m.hasTabBar(panelID) {
		return rect, nil, 0
	}
	if m.previewTabPanel() == panelID {
		bar.preview, bar.previewShown = previewTabPlainMark, m.QuickViewDisplayActive()
		if styles.UseNerdfontIcons {
			bar.preview = previewTabIcon
		}
	}
	tabs = tabSpans(rect.Width, bar, m.TabLabels, tabCapsOf(styles), func(slot int) string { return m.tabLabel(styles, panelID, slot) })
	return rect, tabs, bar.highlighted()
}

// tabKeysInsertPath reports that the open dialog has a path field the tab keys fill with a tab
// path of panelID, the inactive panel. It does not follow the focus inside the dialog: file
// dialogs repaint only their own area on a focus move.
func (m *Model) tabKeysInsertPath(panelID int) bool {
	if panelID != m.inactivePanelID() || m.PathPicker.Open {
		return false
	}
	if t := &m.TransferDialog; t.Open {
		return t.Phase == dialog.TransferPhaseDestination && !t.Advanced
	}
	return m.FlattenDialog.Open ||
		m.FileDialog.Open && slices.ContainsFunc(m.FileDialog.Fields, func(f dialog.FileDialogField) bool { return f.PathPicker })
}

// drawPanelTabs paints the tab bar of every panel in scope that has one, in the
// row geom reserved for it. A pane without tabs leaves its row as the screen background.
func drawPanelTabs(screen tcell.Screen, layout Layout, model Model, styles *theme.Theme, chromeBlocked bool, inScope func(panelID int) bool) {
	for _, id := range [...]int{PrimaryPanel, SecondaryPanel} {
		if !inScope(id) {
			continue
		}
		rect, tabs, highlighted := model.panelTabBar(layout, styles, id)
		if len(tabs) == 0 {
			continue
		}
		active, inactive := styles.PanelTabActive, styles.PanelTabInactive
		if chromeBlocked {
			active, inactive = styles.PanelTabBlocked, styles.PanelTabBlocked
		}
		numbersLit := model.tabKeysInsertPath(id)
		// The gaps keep the screen background (as Render fills it), so each tab stands out.
		_, gapBG, _ := tcellshim.StyleParts(styles.PanelInactiveSurface)
		gapStyle := tcell.StyleDefault.Background(gapBG)
		primitive.Fill(screen, primitive.Rect{X: rect.X, Y: rect.Y, Width: rect.Width, Height: 1}, ' ', gapStyle)
		for _, sp := range tabs {
			isPreview := sp.Slot == PreviewTabSlot
			isActive := sp.Slot == highlighted
			st := inactive
			if isActive {
				st = active
			}
			// A blocked bar stays one colour, without digit style and cut mark, except for the
			// digits whose keys work in the open dialog.
			var spans []primitive.Span
			switch {
			case isPreview && !chromeBlocked:
				spans = append(spans, primitive.Span{Start: sp.Num, End: sp.Num + 1, Style: styles.PanelTabQuickViewOn(st)})
			case !isPreview && (!chromeBlocked || numbersLit):
				spans = append(spans, primitive.Span{Start: sp.Num, End: sp.Num + 1, Style: styles.PanelTabNumberOn(isActive && !chromeBlocked, st)})
			}
			if !chromeBlocked && sp.Cut >= 0 {
				spans = append(spans, primitive.Span{Start: sp.Cut, End: sp.Cut + 1, Style: theme.CutMarkStyle(st)})
			}
			// Cap glyphs take the tab's background as foreground on the gap; spaces stay in the
			// tab's style. A tab with no background of its own cannot do that (a default
			// foreground would show a stray wedge), so its glyph cells are blanked afterwards.
			_, tabBG, _ := tcellshim.StyleParts(st)
			runes := []rune(sp.Text)
			var blanks []int // cells of glyph runes to blank
			cell := 0
			for i, r := range runes {
				if (i < sp.Num || i >= sp.EndAt) && r != ' ' {
					if tabBG == tcell.ColorDefault {
						blanks = append(blanks, cell)
					} else {
						spans = append(spans, primitive.Span{Start: i, End: i + 1, Style: gapStyle.Foreground(tabBG)})
					}
				}
				cell += runewidth.RuneWidth(r)
			}
			w := min(sp.W, rect.Width-sp.X)
			primitive.StyledText(screen, rect.X+sp.X, rect.Y, w, sp.Text, st, spans)
			for _, c := range blanks {
				if c < w {
					screen.SetContent(rect.X+sp.X+c, rect.Y, ' ', nil, gapStyle)
				}
			}
		}
	}
}
