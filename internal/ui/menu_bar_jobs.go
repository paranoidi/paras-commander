package ui

import (
	"math"
	"strconv"

	"github.com/gdamore/tcell/v3"
	"github.com/mattn/go-runewidth"
	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/tcellshim"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui/previewpanel"
)

// MenuBarJobGroup is one status group in the menu-bar jobs strip: a icon plus a decimal count.
type MenuBarJobGroup struct {
	Status string
	Count  int
}

// MenuBarJobsStrip is a snapshot for the menu-bar jobs gap (status groups, progress bar, speed and ETA).
type MenuBarJobsStrip struct {
	Groups       []MenuBarJobGroup
	ProgressFrac float64
	HasProgress  bool
	// ProgressIndeterminate means totals are unknown or still provisional (streaming pre-scan), so
	// ProgressFrac is meaningless; the bar renders indeterminate: an empty track with the gradient
	// ping-ponging across it.
	ProgressIndeterminate bool
	// Deleting means the bar represents a delete job: the light-bar gradient uses
	// MenuProgressDeleteGfx (falling back to MenuProgressDoneGfx when the theme defines none).
	Deleting bool
	// Removing means a move is removing the sources it copied: the light-bar gradient uses
	// MenuProgressRemoveGfx (falling back to MenuProgressDeleteGfx, then MenuProgressDoneGfx);
	// the fill and layout are unchanged.
	Removing bool
	// SpeedSlot reserves the fixed-width speed left of the bar (a running transfer, not a delete),
	// whether or not Speed is set, so the bar keeps its position.
	SpeedSlot bool
	// LightbarHead is the light-bar gradient's frame counter: the done-span cell index of the
	// head (MenuProgressDoneGfx[0]), trailing gradient cells behind it. The caller advances it
	// one per animation frame and resets it to 0 when DrawMenuBarJobsGap reports lightbarExited.
	LightbarHead int
	// Speed is the formatted transfer throughput (e.g. "120MB/s"); empty leaves the slot blank.
	Speed string
	// ETASlot reserves the fixed-width queue ETA right of the bar (a running job).
	ETASlot bool
	// ETA is the formatted time until the queue is done (jobs.QueueETA).
	ETA string
}

const menuBarJobsProgressMinWidth = 3

// barCells is a run of the jobs strip's glyphs, laid out before it is painted.
type barCells []AnsiCell

// width is the number of cells previewpanel.DrawCells paints c into.
func (c barCells) width() int {
	w := 0
	for _, cell := range c {
		w += max(runewidth.RuneWidth(cell.R), 1)
	}
	return w
}

func (c barCells) glyph(r rune, style tcell.Style) barCells {
	return append(c, AnsiCell{R: r, St: style})
}

func (c barCells) text(s string, style tcell.Style) barCells {
	for _, r := range s {
		c = c.glyph(r, style)
	}
	return c
}

// slot adds s left-padded to w cells after a space.
func (c barCells) slot(s string, w int, style tcell.Style) barCells {
	return c.text(" "+runewidth.FillLeft(runewidth.Truncate(s, w, ""), w), style)
}

// menuBarStatusIsAlert reports whether a status needs the user's attention: it gets a pill filled
// with the status colour.
func menuBarStatusIsAlert(status string) bool {
	switch jobs.Status(status) {
	case jobs.StatusFailed, jobs.StatusWaitingDecision, jobs.StatusPaused:
		return true
	default:
		return false
	}
}

// menuBarGroupCells is a "<icon> <count>" group.
func menuBarGroupCells(g MenuBarJobGroup, iconStyle, countStyle tcell.Style, styles *theme.Theme) barCells {
	return barCells(nil).glyph(styles.IconMenuJob(g.Status), iconStyle).text(" "+strconv.Itoa(g.Count), countStyle)
}

// menuBarPill puts round caps in the colour of fill's background around inner.
func menuBarPill(inner barCells, fill tcell.Style, styles *theme.Theme) barCells {
	_, bg, _ := tcellshim.StyleParts(fill)
	capStyle := styles.MenuBarInactive.Foreground(bg)
	out := make(barCells, 0, len(inner)+2).glyph(styles.IconMenuPillLeft(), capStyle)
	return append(out, inner...).glyph(styles.IconMenuPillRight(), capStyle)
}

// menuBarJoin puts a divider between the parts of a grey pill.
func menuBarJoin(parts []barCells, styles *theme.Theme) barCells {
	pill := styles.MenuPillText
	var out barCells
	for i, part := range parts {
		if i > 0 {
			out = out.text(" ", pill).glyph(styles.IconMenuPillDivider(), styles.MenuPillOn(styles.MenuPillDivider)).text(" ", pill)
		}
		out = append(out, part...)
	}
	return out
}

// menuBarJobsParts selects what the jobs strip shows.
type menuBarJobsParts struct {
	quiet, alerts, running, speed, bar, eta bool
}

// menuBarJobsLayouts lists what to show from most to least; the first that fits is used.
var menuBarJobsLayouts = []menuBarJobsParts{
	{quiet: true, alerts: true, running: true, speed: true, bar: true, eta: true},
	{quiet: true, alerts: true, running: true, speed: true, bar: true},
	{quiet: true, alerts: true, running: true, bar: true},
	{quiet: true, alerts: true, running: true},
	{alerts: true, running: true},
	{alerts: true},
	{bar: true},
}

// menuBarAlertSpan is the extent of one alert status's pill, from the strip's start.
type menuBarAlertSpan struct {
	menuBarLabelSpan
	Status string
}

// menuBarJobsCells lays the strip out as pills with a barW-wide progress bar: the quiet counts,
// one pill per alert status, then the main pill (running count, speed, bar, ETA). alerts
// are the extents of the alert pills.
func menuBarJobsCells(strip MenuBarJobsStrip, show menuBarJobsParts, barW int, styles *theme.Theme) (cells barCells, alerts []menuBarAlertSpan, lightbarExited bool) {
	pill := styles.MenuPillText
	var quiet, active []barCells
	var pills []barCells
	var alertStatuses []string // of the alert pills, which end pills until the main pill joins
	for _, g := range strip.Groups {
		switch {
		case g.Status == string(jobs.StatusRunning):
			if show.running {
				active = append(active, menuBarGroupCells(g, styles.StatusStyleOn(g.Status, pill), pill, styles))
			}
		case menuBarStatusIsAlert(g.Status):
			if show.alerts {
				statusColor, _, _ := tcellshim.StyleParts(styles.StatusStyle(g.Status))
				fill := styles.MenuPillAlert.Background(statusColor)
				alertStatuses = append(alertStatuses, g.Status)
				pills = append(pills, menuBarPill(menuBarGroupCells(g, fill, fill, styles), fill, styles))
			}
		case show.quiet:
			quiet = append(quiet, menuBarGroupCells(g, styles.StatusStyleOn(g.Status, pill), pill, styles))
		}
	}
	if len(quiet) > 0 {
		pills = append([]barCells{menuBarPill(menuBarJoin(quiet, styles), pill, styles)}, pills...)
	}
	firstAlert := len(pills) - len(alertStatuses)
	if show.speed && strip.SpeedSlot {
		speed := barCells(nil).slot(strip.Speed, jobs.ThroughputWholeMaxWidth, pill)
		if icon := styles.IconMenuPillSpeed(); icon != 0 {
			speed = append(barCells(nil).glyph(icon, styles.MenuPillOn(styles.MenuPillSpeed)), speed...)
		} else {
			speed = speed[1:] // no icon to keep a space from
		}
		active = append(active, speed)
	}
	main := menuBarJoin(active, styles)
	if show.bar {
		if len(main) > 0 {
			main = main.text(" ", pill)
		}
		var bar barCells
		bar, lightbarExited = menuBarProgressCells(strip, barW, styles)
		main = append(main, bar...)
		if show.eta && strip.ETASlot {
			main = main.slot(strip.ETA, jobs.QueueETAMaxWidth, pill)
		}
	}
	if len(main) > 0 {
		pills = append(pills, menuBarPill(main, pill, styles))
	}
	for i, p := range pills {
		if i > 0 {
			cells = cells.text(" ", styles.MenuBarInactive)
		}
		if k := i - firstAlert; k >= 0 && k < len(alertStatuses) {
			alerts = append(alerts, menuBarAlertSpan{menuBarLabelSpan{X: cells.width(), Width: p.width()}, alertStatuses[k]})
		}
		cells = append(cells, p...)
	}
	return cells, alerts, lightbarExited
}

// fitMenuBarJobs lays the strip out in totalWidth cells with the first of menuBarJobsLayouts that
// fits; the progress bar takes the width the rest leaves. cells is empty when none fits.
func fitMenuBarJobs(strip MenuBarJobsStrip, totalWidth int, styles *theme.Theme) (cells barCells, alerts []menuBarAlertSpan, lightbarExited bool) {
	wantProgress := strip.HasProgress && strip.ProgressFrac >= 0 && strip.ProgressFrac <= 1
	for _, show := range menuBarJobsLayouts {
		show.bar = show.bar && wantProgress
		cells, alerts, lightbarExited = menuBarJobsCells(strip, show, menuBarJobsProgressMinWidth, styles)
		spare := totalWidth - cells.width()
		if spare < 0 {
			continue
		}
		if show.bar && spare > 0 {
			return menuBarJobsCells(strip, show, menuBarJobsProgressMinWidth+spare, styles)
		}
		return cells, alerts, lightbarExited
	}
	return nil, nil, false
}

// DrawMenuBarJobsGap clears the span with the menu bar background, then paints the job pills
// (fitMenuBarJobs).
// It returns lightbarExited: the light-bar gradient has completed its pass (slid past the done
// edge, or bounced back to cell 0 when indeterminate); the caller resets LightbarHead to 0 and
// repaints.
func DrawMenuBarJobsGap(screen tcell.Screen, y, startX, totalWidth int, strip MenuBarJobsStrip, styles *theme.Theme) bool {
	if totalWidth <= 0 {
		return false
	}
	for i := 0; i < totalWidth; i++ {
		screen.SetContent(startX+i, y, ' ', nil, styles.MenuBarInactive)
	}
	cells, _, exited := fitMenuBarJobs(strip, totalWidth, styles)
	previewpanel.DrawCells(screen, startX, y, cells.width(), cells, styles.MenuBarInactive)
	return exited
}

// menuBarProgressCells is the progress bar, progW glyphs on the grey pill's fill. See
// DrawMenuBarJobsGap for lightbarExited.
func menuBarProgressCells(strip MenuBarJobsStrip, progW int, styles *theme.Theme) (cells barCells, lightbarExited bool) {
	doneSym := styles.IconMenuProgressDone()
	remSym := styles.IconMenuProgressRemaining()
	doneStyle := styles.MenuProgressDone
	gfx := styles.MenuProgressDoneGfx
	if (strip.Deleting || strip.Removing) && len(styles.MenuProgressDeleteGfx) > 0 {
		gfx = styles.MenuProgressDeleteGfx
	}
	if strip.Removing && len(styles.MenuProgressRemoveGfx) > 0 {
		gfx = styles.MenuProgressRemoveGfx
	}
	cells = make(barCells, 0, progW)
	add := func(sym rune, style tcell.Style) {
		cells = cells.glyph(sym, styles.MenuPillOn(style))
	}

	if strip.ProgressIndeterminate {
		// Empty track; the gradient (gfx colours, then the done colour as the last trail cell —
		// so a theme without gfx still gets a single bouncing done-coloured cell) ping-pongs
		// between the bar's ends.
		grad := append(append(make([]tcell.Style, 0, len(gfx)+1), gfx...), doneStyle)
		period := max(2*(progW-1), 1)
		p := strip.LightbarHead % period
		head, right := p, true
		if p >= progW {
			head, right = period-p, false
		}
		for i := 0; i < progW; i++ {
			k := head - i
			if !right {
				k = i - head
			}
			if k >= 0 && k < len(grad) {
				add(doneSym, grad[k])
			} else {
				add(remSym, styles.MenuProgressRemaining)
			}
		}
		// Exited once the head is back at cell 0 after a full bounce; the caller resets to 0
		// (the same frame), keeping the counter bounded.
		return cells, strip.LightbarHead >= period
	}

	cutoff := menuBarProgressCutoff(strip.ProgressFrac, progW)
	for i := 0; i < progW; i++ {
		switch k := strip.LightbarHead - i; {
		case i < cutoff && k >= 0 && k < len(gfx):
			add(doneSym, gfx[k])
		case i < cutoff:
			add(doneSym, doneStyle)
		default:
			add(remSym, styles.MenuProgressRemaining)
		}
	}
	// Exited once no gradient cell is over the done span any more; the wrap is the caller's so
	// the head never jumps when cutoff grows (a modulus on cutoff would).
	return cells, len(gfx) > 0 && strip.LightbarHead >= cutoff+len(gfx)-1
}

// menuBarProgressCutoff returns the number of filled (done) cells for frac across progW cells.
func menuBarProgressCutoff(frac float64, progW int) int {
	if progW <= 0 {
		return 0
	}
	if frac <= 0 {
		return 0
	}
	if frac >= 1 {
		return progW
	}
	cutoff := int(math.Round(frac * float64(progW)))
	if cutoff < 0 {
		cutoff = 0
	}
	if cutoff > progW {
		cutoff = progW
	}
	return cutoff
}
