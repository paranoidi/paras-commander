package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/ops"
	"github.com/paranoidi/paras-commander/internal/textutil"
	"github.com/paranoidi/paras-commander/internal/ui"
)

func (a *App) clearTransientMessage() {
	a.messageExpiryGen.Add(1)
	a.model.Message = ""
	a.model.MessageUrgency = ui.MessageUrgencyInfo
}

func (a *App) statusMessageTTL() time.Duration {
	sec := a.config.UI.Status.MessageTTLSeconds
	if sec <= 0 {
		return 0
	}
	return time.Duration(sec * float64(time.Second))
}

func (a *App) messageLogWrapCols() int {
	w, h := a.screen.Size()
	if w <= 0 || h <= 0 {
		return ui.MessageLogWrapRunes
	}
	return ui.MessageLogWrapColsForLayout(a.layoutForTerminalSize(w, h), a.effectivePaneSplitOrientation())
}

// statusMessageWrapCols is the max runes for one status-banner line (full terminal width).
func (a *App) statusMessageWrapCols() int {
	w, _ := a.screen.Size()
	if w < 1 {
		return ui.MessageLogWrapRunes
	}
	// drawStatusMessageOverlay applies FormatToastDisplay (+2 runes) then clips to rect.Width.
	if w > 2 {
		return w - 2
	}
	return 1
}

func toastWrapLines(msg string, maxCols int) []string {
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return nil
	}
	if maxCols < 1 {
		maxCols = ui.MessageLogWrapRunes
	}
	return ui.WrapWordsToWidth(msg, maxCols)
}

func (a *App) setTransientMessage(msg string, urgency ui.MessageUrgency) {
	a.setTransientMessageBanner(msg, "", urgency)
}

// setTransientMessageBanner logs logMsg (wrapped to the Messages column width) and shows bannerMsg
// on the status banner when non-empty, otherwise the first wrapped log line.
func (a *App) setTransientMessageBanner(logMsg, bannerMsg string, urgency ui.MessageUrgency) {
	lines := toastWrapLines(logMsg, a.messageLogWrapCols())
	if len(lines) == 0 {
		a.clearTransientMessage()
		return
	}
	banner := strings.TrimSpace(bannerMsg)
	if banner == "" {
		bannerLines := toastWrapLines(logMsg, a.statusMessageWrapCols())
		if len(bannerLines) > 0 {
			banner = bannerLines[0]
		}
	}
	gen := a.messageExpiryGen.Add(1)
	a.model.Message = banner
	a.model.MessageUrgency = urgency
	a.appendMessageLogLines(lines, strings.TrimSpace(logMsg), urgency)
	a.startToastSweep(gen)
	ttl := a.statusMessageTTL()
	if ttl <= 0 {
		return
	}
	go func(g uint64, d time.Duration) {
		time.Sleep(d)
		_ = a.screen.PostEvent(tcell.NewEventInterrupt(statusMessagePayload{gen: g}))
	}(gen, ttl)
}

// appendTransientMessageLines sets the status banner and prepends lines (as a single timestamped batch)
// to the message log. Handles TTL the same way as setTransientMessage.
func (a *App) appendTransientMessageLines(banner string, lines []string, urgency ui.MessageUrgency) {
	if len(lines) == 0 {
		a.clearTransientMessage()
		return
	}
	gen := a.messageExpiryGen.Add(1)
	a.model.Message = banner
	a.model.MessageUrgency = urgency
	a.appendMessageLogLines(lines, strings.Join(lines, "\n"), urgency)
	a.startToastSweep(gen)
	ttl := a.statusMessageTTL()
	if ttl <= 0 {
		return
	}
	go func(g uint64, d time.Duration) {
		time.Sleep(d)
		_ = a.screen.PostEvent(tcell.NewEventInterrupt(statusMessagePayload{gen: g}))
	}(gen, ttl)
}

// startToastSweep starts the toast sweep-in and posts sweep-frame statusMessagePayloads until it
// completes; a newer message (gen bump) stops the frames. Info toasts appear at once; only
// warn/error/critical/success sweep.
func (a *App) startToastSweep(gen uint64) {
	if !a.config.UI.Status.Sweep || a.model.MessageUrgency == ui.MessageUrgencyInfo {
		a.model.MessageSweepStart = time.Time{}
		return
	}
	start := time.Now()
	a.model.MessageSweepStart = start
	go func() {
		for time.Since(start) < ui.ToastSweepDuration && a.messageExpiryGen.Load() == gen {
			time.Sleep(toastSweepFrame)
			_ = a.screen.PostEvent(tcell.NewEventInterrupt(statusMessagePayload{gen: gen, sweepFrame: true}))
		}
	}()
}

// applyStatusMessagePayload applies a banner TTL expiry (full render) or a sweep frame.
func (a *App) applyStatusMessagePayload(p statusMessagePayload) {
	if !p.sweepFrame {
		a.applyStatusMessageExpiry(p)
		a.render()
		return
	}
	if p.gen != a.messageExpiryGen.Load() {
		return
	}
	// Sweep frames repaint only the toast row.
	if time.Since(a.model.MessageSweepStart) >= ui.ToastSweepDuration {
		a.model.MessageSweepStart = time.Time{}
	}
	w, h := a.screen.Size()
	ui.PaintTransientStatusMessage(a.screen, a.layoutForTerminalSize(w, h), a.model, &a.styles)
	a.emitScreenAfterPartialPaint()
}

func (a *App) applyStatusMessageExpiry(p statusMessagePayload) {
	if p.gen != a.messageExpiryGen.Load() {
		return
	}
	if strings.TrimSpace(a.model.Message) == "" {
		return
	}
	a.model.Message = ""
	a.model.MessageUrgency = ui.MessageUrgencyInfo
}

// appendMessageLogLines prepends lines to the message log as one timestamped message; full is the
// unwrapped text, kept on its head row (MessageLogEntry.Full).
func (a *App) appendMessageLogLines(lines []string, full string, urgency ui.MessageUrgency) {
	if len(lines) == 0 {
		return
	}
	max := a.config.UI.Status.LogMaxEntries
	if max <= 0 {
		max = config.DefaultMessageLogMaxEntries
	}
	wasAtTop := a.model.ViewMode == ui.ViewMessages && len(a.model.MessageLog) > 0 &&
		a.model.MessagesView.Selected == 0

	ts := time.Now().Format("15:04:05")
	batch := make([]ui.MessageLogEntry, len(lines))
	for i, line := range lines {
		batch[i] = ui.MessageLogEntry{Text: line, Urg: urgency}
		if i == 0 {
			batch[i].Time, batch[i].Full = ts, full
		}
	}
	a.model.MessageLog = append(batch, a.model.MessageLog...)
	if !wasAtTop {
		a.model.MessagesView.Selected += len(batch)
	}
	for len(a.model.MessageLog) > max {
		a.model.MessageLog = a.model.MessageLog[:max]
	}
	if wasAtTop && len(a.model.MessageLog) > 0 {
		a.model.MessagesView.Selected = 0
		a.model.MessagesView.ListScroll = 0
	}
	a.ensureMessagesViewSelectionVisible()
}

func (a *App) setUnsupportedMessage(label string) {
	a.setTransientMessage(label+" is not implemented yet", ui.MessageUrgencyWarn)
}

func (a *App) setErrorMessage(prefix string, err error) {
	if err == nil {
		return
	}
	if prefix == "Enter failed" {
		if msg, ok := enterFailedMessage(err); ok {
			a.setTransientMessage(msg, ui.MessageUrgencyError)
			return
		}
	}
	if short := transientErrorText(err); short != err.Error() {
		a.setTransientMessage(short, ui.MessageUrgencyError)
		return
	}
	if shouldOmitErrorPrefix(prefix, err) {
		a.setTransientMessage(err.Error(), ui.MessageUrgencyError)
		return
	}
	a.setTransientMessage(fmt.Sprintf("%s: %v", prefix, err), ui.MessageUrgencyError)
}

// enterFailedMessage formats missing-directory enter failures as:
// Enter failed: no such directory "/path"
func enterFailedMessage(err error) (string, bool) {
	if err == nil || !errors.Is(err, fs.ErrNotExist) {
		return "", false
	}
	path := quotedPathFromError(err)
	if path == "" {
		return "", false
	}
	return fmt.Sprintf(`Enter failed: no such directory %q`, path), true
}

func quotedPathFromError(err error) string {
	var pathErr *os.PathError
	if errors.As(err, &pathErr) && pathErr.Path != "" {
		return pathErr.Path
	}
	msg := err.Error()
	for _, prefix := range []string{`stat directory "`, `read directory "`, `resolve directory "`} {
		if rest, ok := strings.CutPrefix(msg, prefix); ok {
			if path, _, ok := strings.Cut(rest, `"`); ok && path != "" {
				return path
			}
		}
		if i := strings.Index(msg, prefix); i >= 0 {
			rest := msg[i+len(prefix):]
			if path, _, ok := strings.Cut(rest, `"`); ok && path != "" {
				return path
			}
		}
	}
	return ""
}

// shouldOmitErrorPrefix reports whether err.Error() already identifies the operation
// named in prefix (e.g. ops.Error, localfs mkdir/rename wrappers, mass-rename stages).
func shouldOmitErrorPrefix(prefix string, err error) bool {
	var opErr *ops.Error
	if errors.As(err, &opErr) {
		return true
	}
	msg := strings.ToLower(err.Error())
	for _, verb := range errorPrefixVerbs(prefix) {
		if strings.HasPrefix(msg, verb) {
			return true
		}
	}
	return false
}

func errorPrefixVerbs(prefix string) []string {
	p := strings.TrimSpace(strings.ToLower(prefix))
	p = strings.TrimSuffix(p, " failed")
	p = strings.TrimSuffix(p, " source")
	switch p {
	case "mkdir":
		return []string{"mkdir"}
	case "rename":
		return []string{"rename"}
	case "chmod":
		return []string{"chmod"}
	case "chown":
		return []string{"chown"}
	case "symlink":
		return []string{"symlink"}
	case "hardlink":
		return []string{"hardlink", "link"}
	case "mass rename":
		return []string{"mass rename", "mass-rename"}
	case "delete":
		return []string{"delete", "remove"}
	default:
		return nil
	}
}

// transientErrorText maps common filesystem errors to compact status-banner text.
func transientErrorText(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, fs.ErrPermission) {
		return "permission denied"
	}
	return err.Error()
}

// jobFailureLogDetail returns full text for the Messages log on job failure.
func jobFailureLogDetail(err error, fallback string) string {
	if err != nil {
		return textutil.FirstLine(err.Error())
	}
	return textutil.FirstLine(fallback)
}

// jobFailureBannerDetail returns short text for the status banner on job failure.
func jobFailureBannerDetail(err error, fallback string) string {
	if err != nil {
		if short := transientErrorText(err); short != err.Error() {
			return short
		}
		var opErr *ops.Error
		if errors.As(err, &opErr) && opErr.Err != nil {
			if inner := ops.NestedErrorText(opErr.Err); inner != "" {
				if short := transientErrorText(errors.New(inner)); short != inner {
					return short
				}
				return textutil.TruncateBannerRunes(inner, textutil.BannerMaxRunes)
			}
		}
		return textutil.TruncateBannerRunes(textutil.FirstLine(err.Error()), textutil.BannerMaxRunes)
	}
	line := textutil.FirstLine(fallback)
	if strings.Contains(strings.ToLower(line), "permission denied") {
		return "permission denied"
	}
	return textutil.TruncateBannerRunes(line, textutil.BannerMaxRunes)
}
