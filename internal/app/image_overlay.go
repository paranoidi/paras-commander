package app

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/paranoidi/paras-commander/internal/preview"
	"github.com/paranoidi/paras-commander/internal/ui/previewpanel"
)

// imageOverlay tracks the currently locked/emitted terminal image on the tty, for the
// cursor-relative placement path (outside tmux, or non-Kitty protocols under tmux — see
// placeholderImage below for the tmux+Kitty path).
type imageOverlay struct {
	last        previewpanel.ImagePlacement
	lastSet     bool
	lastCols    int
	lastRows    int
	pendingEmit bool
	// pendingDelete is set when a previously emitted Kitty image must be deleted
	// before the next Show (plan cleared or replaced).
	pendingDelete bool
}

// placeholderImage tracks the Kitty image data most recently transmitted for tmux
// Unicode-placeholder display (previewpanel.ImagePlacement.UnicodePlaceholder). Positioning
// for this mode is handled entirely by normal screen cells that previewpanel.Draw writes, so
// unlike imageOverlay this only needs to track *data* transmission, independent of cursor
// position, geometry, or LockRegion.
type placeholderImage struct {
	sent    bool
	payload string
	// resend forces one retransmission of an unchanged payload: the terminal may have lost the
	// data (another program owned it, or tmux was re-attached elsewhere).
	resend bool
	// stale holds image ids to delete once Show has replaced the cells that reference them.
	// Deleting earlier lets a tmux redraw reprint those cells with no image behind them, which
	// WezTerm draws as text (docs/agents/terminal-graphics.md lesson 21).
	stale []uint32
}

func (a *App) imageOverlaySuppressed() bool {
	return a.model.ModalDialogOpen() || a.model.Menu.Open
}

// reconcileImageBeforeShow updates LockRegion state for the upcoming Show().
// Returns true when the locked region changed (forces Show past the hash cache).
func (a *App) reconcileImageBeforeShow(plan *previewpanel.ImagePlacement) (forceShow bool) {
	if plan != nil && plan.UnicodePlaceholder {
		changed := a.reconcilePlaceholderImage(plan)
		// Defensive: tear down any leftover cursor-relative overlay state. Not expected in
		// practice (protocol/tmux status doesn't change mid-session), but keeps the two
		// mechanisms from ever fighting over the same locked region.
		if a.image.lastSet {
			a.screen.LockRegion(a.image.last.X, a.image.last.Y, a.image.lastCols, a.image.lastRows, false)
			a.image = imageOverlay{}
			return true
		}
		return changed
	}
	if a.placeholderImg.sent {
		if a.reconcilePlaceholderImage(nil) {
			forceShow = true
		}
	}

	var cols, rows int
	if plan != nil {
		cw, ch := previewpanel.CellPixelDims(a.screen)
		cols = (plan.PxW + cw - 1) / cw
		rows = (plan.PxH + ch - 1) / ch
		if cols < 1 {
			cols = 1
		}
		if rows < 1 {
			rows = 1
		}
		if cols > plan.MaxCols || rows > plan.MaxRows {
			plan = nil
		}
	}

	if imageLog != nil {
		imageTrace("reconcile: plan=%v cols=%d rows=%d lastSet=%v suppressed=%v",
			plan != nil, cols, rows, a.image.lastSet, a.imageOverlaySuppressed())
	}

	// Path is ignored: during stale-while-revalidate the held payload is shown under the
	// new filename; tearing down the overlay for a path-only change flashes the cell buffer.
	if plan != nil && a.image.lastSet &&
		plan.Payload == a.image.last.Payload &&
		plan.Protocol == a.image.last.Protocol &&
		plan.X == a.image.last.X &&
		plan.Y == a.image.last.Y &&
		cols == a.image.lastCols &&
		rows == a.image.lastRows {
		a.image.last.Path = plan.Path
		if a.image.pendingEmit {
			// tmux freed the native image on resize; retransmit the cached payload once.
			imageTrace("reconcile: unchanged plan after resize, retransmit cached payload")
			return true
		}
		imageTrace("reconcile: unchanged plan, keeping locked region")
		return false
	}

	if a.image.lastSet {
		wasKitty := a.image.last.Protocol == previewpanel.ImageProtocolKitty
		if a.image.last.Protocol == previewpanel.ImageProtocolUeberzug &&
			(plan == nil || plan.Protocol != previewpanel.ImageProtocolUeberzug) {
			// A following Überzug++ add replaces the window in place, so only remove when
			// nothing replaces it.
			a.ueberzug.remove()
		}
		// Per the Kitty graphics spec, re-transmitting image data under the same id requires
		// deleting the existing image and its placements first; a bare re-transmit without
		// that delete is undefined behavior. Some terminals (Kitty itself) tolerate skipping
		// it, but others (WezTerm) do not: without the delete, successive replacements can
		// each remain visible and get flushed to the screen as a visible slideshow instead of
		// cleanly replacing in place. Always delete before installing a different Kitty image.
		imageTrace("unlock: x=%d y=%d cols=%d rows=%d (cells become dirty for tcell)",
			a.image.last.X, a.image.last.Y, a.image.lastCols, a.image.lastRows)
		a.screen.LockRegion(a.image.last.X, a.image.last.Y, a.image.lastCols, a.image.lastRows, false)
		a.image.lastSet = false
		a.image.last = previewpanel.ImagePlacement{}
		a.image.lastCols = 0
		a.image.lastRows = 0
		if wasKitty {
			a.image.pendingDelete = true
		}
		forceShow = true
	}

	if plan != nil {
		imageTrace("lock: x=%d y=%d cols=%d rows=%d", plan.X, plan.Y, cols, rows)
		a.screen.LockRegion(plan.X, plan.Y, cols, rows, true)
		a.image.last = *plan
		a.image.lastSet = true
		a.image.lastCols = cols
		a.image.lastRows = rows
		a.image.pendingEmit = true
		forceShow = true
	}
	return forceShow
}

// emitImageAfterShow writes pending Kitty deletes and/or the image payload to the tty for the
// cursor-relative placement path (Überzug++ instead sends its add command to the daemon).
// No-op for tmux Unicode-placeholder images: those are transmitted synchronously in reconcilePlaceholderImage (before Show, since the terminal
// must know the image data before Show draws the placeholder cells that reference it) and
// displayed via normal screen cells, not an out-of-band write here.
//
// This path is still reachable under tmux: Sixel always uses it (no placeholder equivalent
// exists for Sixel), and so does Kitty when the outer terminal isn't confirmed to support
// Unicode placeholders — Kitty and Ghostty always are; other terminals (e.g. WezTerm) only if
// the user has confirmed it via [preview].terminal_kitty_placeholder = "yes" (the M-F3
// image-capabilities dialog), since client_termtype alone can't confirm placeholder support
// for them.
// tmux has no native understanding of Kitty's escape sequences — it must be told to forward
// them verbatim via passthrough (writeImagePayload/writeKittyDelete below). Sixel is different:
// when the attached outer terminal's tmux-resolved features include sixel
// (preview.TmuxSupportsNativeSixel), tmux parses a bare sixel DCS itself, stores the image, and
// redraws it after every tmux-side invalidate — so it is sent unwrapped, exactly like the
// no-tmux path below, instead of passthrough-wrapped.
func (a *App) emitImageAfterShow() {
	a.deleteStalePlaceholderImages()
	if a.image.lastSet && a.image.last.Protocol == previewpanel.ImageProtocolUeberzug {
		// Überzug++ draws its own window: no tty writes, no cursor ceremony, no tmux handling.
		a.image.pendingDelete = false
		if a.image.pendingEmit {
			a.image.pendingEmit = false
			p := a.image.last
			a.ueberzug.show(p.X, p.Y, a.image.lastCols, a.image.lastRows, p.Payload)
		}
		return
	}
	tty, ok := a.screen.Tty()
	if !ok {
		a.image.pendingEmit = false
		a.image.pendingDelete = false
		return
	}
	if a.image.pendingDelete {
		a.image.pendingDelete = false
		writeKittyDelete(tty, previewpanel.KittyGraphicsImageID)
	}
	if !a.image.pendingEmit {
		return
	}
	a.image.pendingEmit = false
	p := a.image.last
	bareNativeSixel := a.nativeSixelTransport(p.Protocol)
	tmux := inTmux()
	imageTrace("emit: x=%d y=%d cols=%d rows=%d bytes=%d proto=%d native=%v tmux=%v",
		p.X, p.Y, a.image.lastCols, a.image.lastRows, len(p.Payload), p.Protocol,
		bareNativeSixel, tmux)
	if tmux && !bareNativeSixel {
		// tmux only positions the *outer* terminal's cursor when the pane cursor is visible,
		// and does so from its own event loop — while a passthrough-wrapped payload bypasses
		// that loop and reaches the outer terminal directly. A tcell app runs with the cursor
		// hidden, so without this ceremony the image lands at a stale outer-cursor position
		// (Sixel at the bottom row scrolls the whole screen). Match yazi's Emulator::move_lock
		// tmux path: save cursor, then move + show repeatedly (each write hits the tty
		// unbuffered), give tmux a moment to redraw the outer cursor, send the payload, then
		// hide + restore. Synchronized output (?2026) must NOT wrap this under tmux — it
		// defers exactly the redraw the sleep is waiting for.
		_, _ = fmt.Fprintf(tty, "\x1b7\x1b[%d;%dH\x1b[?25h", p.Y+1, p.X+1)
		_, _ = fmt.Fprintf(tty, "\x1b[%d;%dH\x1b[?25h", p.Y+1, p.X+1)
		_, _ = fmt.Fprintf(tty, "\x1b[%d;%dH\x1b[?25h", p.Y+1, p.X+1)
		time.Sleep(time.Millisecond)
		writeImagePayload(tty, p.Payload, p.Protocol, false)
		_, _ = fmt.Fprint(tty, "\x1b[?25l\x1b8")
		return
	}
	// Bare native sixel under tmux takes this branch too: tmux parses it inline as normal pane
	// content via its own screen cursor, the same as a real terminal would, so no passthrough
	// cursor ceremony is needed — plain CUP positions tmux's pane cursor correctly. Synchronized
	// output is used outside tmux only (it prevents flicker there); under tmux it tells tmux to
	// defer its own redraws, which for a bare sixel means deferring the very redraw that paints
	// the image tmux just stored — pure added latency at best. yazi never wraps its tmux writes
	// in it either.
	if tmux {
		if bareNativeSixel {
			blankImageCellsForTmux(tty, p, a.image.lastCols, a.image.lastRows)
		}
		_, _ = fmt.Fprintf(tty, "\x1b7\x1b[%d;%dH", p.Y+1, p.X+1)
		writeImagePayload(tty, p.Payload, p.Protocol, true)
		_, _ = fmt.Fprint(tty, "\x1b8")
		return
	}
	_, _ = fmt.Fprintf(tty, "\x1b[?2026h\x1b7\x1b[%d;%dH", p.Y+1, p.X+1)
	writeImagePayload(tty, p.Payload, p.Protocol, false)
	_, _ = fmt.Fprint(tty, "\x1b8\x1b[?2026l")
}

// nativeSixelTransport reports whether this placement is a Sixel image that should be written
// bare under tmux (tmux stores and renders it) instead of passthrough-wrapped (the outer terminal
// renders it, and tmux's next per-line repaint erases it — see graphics lesson 19).
func (a *App) nativeSixelTransport(proto previewpanel.ImageProtocol) bool {
	if proto != previewpanel.ImageProtocolSixel {
		return false
	}
	return preview.TmuxSupportsNativeSixel(os.Getenv)
}

// blankImageCellsForTmux overwrites the cells a bare (native) Sixel image is about to occupy with
// spaces, before the payload.
//
// tmux keeps one image "span" per cell per placement and does not evict the spans of an older
// image when a new one is placed over the same cells: both stay, and every later redraw of that
// region paints all of them, in placement order, so an image drawn earlier can be painted over
// the current one. The visible result is a preview that shows the wrong image or nothing at all,
// getting worse the more images have been shown in that spot — and a re-display of an image
// already in the stack looking fine, which is what made it look intermittent.
//
// A plain text write is the one thing that makes tmux drop the spans under those cells
// (image_grid_damage), so blanking the rect first leaves the new image as the only placement
// there. The blanks are immediately covered by the payload in the same write, so nothing flashes.
// Not needed for passthrough (tmux stores no image at all) or outside tmux (the terminal has no
// placement bookkeeping to confuse).
func blankImageCellsForTmux(w io.Writer, p previewpanel.ImagePlacement, cols, rows int) {
	if cols < 1 || rows < 1 {
		return
	}
	imageTrace("blank: x=%d y=%d cols=%d rows=%d (spaces over the image cells)", p.X, p.Y, cols, rows)
	blank := strings.Repeat(" ", cols)
	var b strings.Builder
	b.WriteString("\x1b7")
	for row := 0; row < rows; row++ {
		fmt.Fprintf(&b, "\x1b[%d;%dH%s", p.Y+1+row, p.X+1, blank)
	}
	b.WriteString("\x1b8")
	_, _ = io.WriteString(w, b.String())
}

func inTmux() bool {
	return os.Getenv("TMUX") != ""
}

// writeImagePayload writes an already-encoded image payload (Sixel or Kitty) to w. Outside
// tmux, or for Sixel when the attached outer terminal's tmux-resolved features include sixel
// (preview.TmuxSupportsNativeSixel, passed in as nativeSixel), it's written bare — tmux then parses and stores the sixel
// image itself, same as any other terminal would. Otherwise, under tmux, it's split into its
// individual ST-terminated escape sequences and each is wrapped separately in tmux's
// passthrough envelope (see splitTerminatedSequences/tmuxPassthroughWrap for why: several
// ST-terminated sequences inside one outer wrap is a documented tmux bug). Sixel payloads are a
// single DCS sequence with no internal ESC bytes besides its own introducer/terminator, so
// splitting yields exactly one piece — this still wraps the whole thing in one envelope, just
// via the same general-purpose path Kitty's chunks use.
func writeImagePayload(w io.Writer, payload string, proto previewpanel.ImageProtocol, nativeSixel bool) {
	if !inTmux() {
		_, _ = io.WriteString(w, payload)
		return
	}
	if proto == previewpanel.ImageProtocolSixel && nativeSixel {
		_, _ = io.WriteString(w, payload)
		return
	}
	for _, chunk := range splitTerminatedSequences(payload) {
		_, _ = io.WriteString(w, tmuxPassthroughWrap(chunk))
	}
}

func writeKittyDelete(w io.Writer, imageID uint32) {
	seq := kittyDeleteSequence(imageID)
	if inTmux() {
		seq = tmuxPassthroughWrap(seq)
	}
	_, _ = io.WriteString(w, seq)
}

// resetImageOverlay unlocks any locked region, deletes a cursor-relative Kitty image if needed,
// and clears the cursor-relative overlay state. A Unicode-placeholder image is only marked for
// retransmission (Suspend/Resume and Sync can wipe the terminal's graphics registry): its cells
// are still on screen and get reprinted by tmux and tcell before the next render, so its data
// must stay until then.
func (a *App) resetImageOverlay() {
	imageTrace("resetImageOverlay: lastSet=%v placeholder=%v", a.image.lastSet, a.placeholderImg.sent)
	if a.image.lastSet {
		a.screen.LockRegion(a.image.last.X, a.image.last.Y, a.image.lastCols, a.image.lastRows, false)
	}
	if a.image.lastSet && a.image.last.Protocol == previewpanel.ImageProtocolUeberzug {
		a.ueberzug.remove()
	}
	if tty, ok := a.screen.Tty(); ok {
		if a.image.lastSet && a.image.last.Protocol == previewpanel.ImageProtocolKitty {
			writeKittyDelete(tty, previewpanel.KittyGraphicsImageID)
		}
	}
	a.image = imageOverlay{}
	a.placeholderImg.resend = a.placeholderImg.sent
}

// resetImageOverlayForResize is resetImageOverlay's resize call site. Plain resetImageOverlay
// unconditionally clears the tracked placement, which forces the next reconcileImageBeforeShow
// to treat the image as brand new and always retransmit it — even when its content and
// position turn out to be unchanged by the resize. For a bare-native-sixel image under tmux,
// the cached placement is kept (refreshPreviewTargetAfterResize skips re-decode for the same
// reason) but pendingEmit is set: tmux frees every natively-stored sixel on pane resize
// (screen_resize_cursor → image_free_all), so the next reconcile/emit must retransmit that
// cached payload once. An unchanged placement is otherwise the documented no-retransmit
// case. Passthrough Sixel and Kitty always reset here regardless: tmux never stores those,
// and a resize-driven Sync can otherwise leave them undisplayed.
func (a *App) resetImageOverlayForResize() {
	if a.image.lastSet && a.nativeSixelTransport(a.image.last.Protocol) {
		a.image.pendingEmit = true
		return
	}
	a.resetImageOverlay()
}

// reconcilePlaceholderImage (re)transmits the Kitty image data backing a tmux
// Unicode-placeholder display when the payload changed or resend is set. plan == nil (or a
// non-placeholder plan) clears the tracked state. An image no longer shown is queued in stale
// and deleted by emitImageAfterShow, after Show has replaced its cells.
// This is purely about registering image *data* with the terminal — position-independent, so
// unlike emitImageAfterShow it runs synchronously here, before Show, since the terminal must
// already know the image data by the time Show draws the placeholder cells referencing it.
// Returns true when the image changed or was sent, so the caller can force Show()
// past the render hash-cache. Show() then reprints the placeholder cells because the image id in
// their color differs per image (previewpanel.KittyPlaceholderImageID). Without that reprint
// WezTerm leaves them blank (see docs/agents/terminal-graphics.md lesson 20).
func (a *App) reconcilePlaceholderImage(plan *previewpanel.ImagePlacement) (changed bool) {
	img := &a.placeholderImg
	if plan == nil || !plan.UnicodePlaceholder {
		if !img.sent {
			return false
		}
		img.stale = append(img.stale, previewpanel.KittyPayloadImageID(img.payload))
		img.sent, img.payload, img.resend = false, "", false
		return true
	}
	if img.sent && !img.resend && img.payload == plan.Payload {
		return false
	}
	tty, ok := a.screen.Tty()
	if !ok {
		return false
	}
	if img.sent {
		img.stale = append(img.stale, previewpanel.KittyPayloadImageID(img.payload))
	}
	id := previewpanel.KittyPayloadImageID(plan.Payload)
	img.stale = slices.DeleteFunc(img.stale, func(old uint32) bool { return old == id })
	for _, chunk := range splitTerminatedSequences(plan.Payload) {
		_, _ = io.WriteString(tty, tmuxPassthroughWrap(chunk))
	}
	img.sent, img.payload, img.resend = true, plan.Payload, false
	return true
}

// deleteStalePlaceholderImages frees the placeholder images whose cells the last Show replaced.
func (a *App) deleteStalePlaceholderImages() {
	if len(a.placeholderImg.stale) == 0 {
		return
	}
	if tty, ok := a.screen.Tty(); ok {
		for _, id := range a.placeholderImg.stale {
			writeKittyDelete(tty, id)
		}
	}
	a.placeholderImg.stale = nil
}

func kittyDeleteSequence(imageID uint32) string {
	return fmt.Sprintf("\x1b_Ga=d,d=I,i=%d\x1b\\", imageID)
}

// tmuxPassthroughWrap wraps a single already-terminated escape sequence in tmux's DCS
// passthrough envelope (`set -g allow-passthrough on` in tmux.conf) so tmux forwards it
// verbatim to the outer terminal instead of interpreting it as pane content. Every ESC byte
// in the wrapped sequence must be doubled per the tmux passthrough format.
func tmuxPassthroughWrap(seq string) string {
	return "\x1bPtmux;" + strings.ReplaceAll(seq, "\x1b", "\x1b\x1b") + "\x1b\\"
}

// splitTerminatedSequences splits payload into its individual ST-terminated (`\x1b\\`)
// escape sequences, e.g. the concatenated per-chunk Kitty APC transmit sequences. Each one
// needs its own tmux passthrough wrap: wrapping several ST-terminated inner sequences inside
// one outer wrap is a documented tmux bug (spurious characters in the output).
func splitTerminatedSequences(payload string) []string {
	const st = "\x1b\\"
	var out []string
	for {
		idx := strings.Index(payload, st)
		if idx < 0 {
			if payload != "" {
				out = append(out, payload)
			}
			return out
		}
		out = append(out, payload[:idx+len(st)])
		payload = payload[idx+len(st):]
	}
}
