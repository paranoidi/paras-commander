package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/paranoidi/paras-commander/internal/cmdrun"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/shell"
	"github.com/paranoidi/paras-commander/internal/subshell"
	"github.com/paranoidi/paras-commander/internal/ui"
)

var dropToShellRunner = func(ctx context.Context, argv []string) error {
	return shell.RunInteractive(ctx, argv)
}

func (a *App) dropToShell() {
	if a.model.ModalDialogOpen() {
		return
	}
	if sub, _, ok := a.commandsCtrl.ActivePTYSession(); ok {
		a.runForEachSubshellVisible(sub)
		return
	}
	if a.config.Shell.Persistent && a.persistentShellToggle() {
		return
	}
	p := a.focusedPanel()
	panelDir, ok := p.Path.HostPath()
	if !ok {
		a.setErrorMessage("Shell", errors.New(pathloc.Unavailable("shell", p.Path)))
		return
	}
	if !p.Path.IsLocal() {
		panelDir = existingHostDir(panelDir) // an indexed directory may be gone from disk
	}
	panelDir = strings.TrimSpace(panelDir)
	if panelDir == "" || panelDir == "." {
		a.setErrorMessage("Shell", fmt.Errorf("no panel path"))
		return
	}
	if fi, statErr := os.Stat(panelDir); statErr != nil {
		a.setErrorMessage("Shell", statErr)
		return
	} else if !fi.IsDir() {
		a.setErrorMessage("Shell", fmt.Errorf("not a directory: %s", panelDir))
		return
	}

	argv, err := a.shellArgv()
	if err != nil {
		a.setErrorMessage("Shell", err)
		return
	}

	if err := a.withTerminalReleased(func() error {
		prevWd, wdErr := os.Getwd()
		if wdErr != nil {
			return fmt.Errorf("get working directory: %w", wdErr)
		}
		if chdirErr := os.Chdir(panelDir); chdirErr != nil {
			return fmt.Errorf("chdir to panel: %w", chdirErr)
		}
		defer func() { _ = os.Chdir(prevWd) }()

		// One-shot shells are a child process; their cwd is not visible to the
		// parent after exit. [shell].sync_cwd_on_return applies only to the
		// persistent PTY session (see syncPanelFromSubshellCwd).
		return dropToShellRunner(context.Background(), argv)
	}); err != nil {
		a.setErrorMessage("Shell", err)
	}
	a.refreshAfterDropToShell()
}

func (a *App) shellArgv() ([]string, error) {
	cmdLine := strings.TrimSpace(a.config.Shell.Command)
	if cmdLine != "" {
		return cmdrun.ParseCommandArgv(cmdLine)
	}
	return shell.ShellArgv(shell.ResolveShell()), nil
}

// syncActivePanelToDir navigates the active panel to shellWd unless it already shows it.
// The panel path is also compared symlink-resolved: /proc/<pid>/cwd is fully resolved while
// the panel may display a path through a symlink.
func (a *App) syncActivePanelToDir(shellWd string) {
	active := a.activeBrowserPanel()
	panelPath := pathloc.Canonical(active.PathString())
	if panelPath == pathloc.Canonical(shellWd) {
		return
	}
	if resolved, err := filepath.EvalSymlinks(panelPath); err == nil &&
		pathloc.Canonical(resolved) == pathloc.Canonical(shellWd) {
		return
	}
	if fi, statErr := os.Stat(shellWd); statErr != nil || !fi.IsDir() {
		return
	}
	if navErr := a.navigatePanelToDirectory(a.model.ActivePanel, shellWd, ""); navErr != nil {
		a.setErrorMessage("Shell", navErr)
	}
}

// persistentShellToggle shows the MC-style persistent subshell session. It reports false when
// the persistent path is unavailable (custom shell.command, non-Linux, PTY start failure) so
// dropToShell falls back to the one-shot shell.
func (a *App) persistentShellToggle() bool {
	if strings.TrimSpace(a.config.Shell.Command) != "" {
		return false
	}
	panelDir := a.localActivePanelDir()
	fresh, ok := a.ensureSubshell(panelDir)
	if !ok {
		return false
	}
	chdirBusy := false
	if !fresh && panelDir != "" {
		chdirBusy = errors.Is(a.subshellChdirIfNeeded(panelDir), subshell.ErrBusy)
	}
	a.runShellVisible(chdirBusy)
	return true
}

// ensureSubshell lazily (re)starts the persistent session; a fresh child starts in panelDir.
// ok is false when the persistent path is unavailable (a warning is shown unless the platform
// simply does not support it).
func (a *App) ensureSubshell(panelDir string) (fresh, ok bool) {
	if a.subshell != nil && !a.subshell.Alive() {
		a.closeSubshell()
	}
	if a.subshell != nil {
		return false, true
	}
	sub, err := subshell.Start(subshell.StartOptions{Dir: panelDir})
	if err != nil {
		if !errors.Is(err, subshell.ErrUnsupportedPlatform) {
			a.setTransientMessage(fmt.Sprintf("Shell: persistent session unavailable (%v)", err), ui.MessageUrgencyWarn)
		}
		return false, false
	}
	a.subshell = sub
	// Start the emulator feed with the shell (not with the panel) so no output
	// is ever lost: a full-screen session's content is captured even when the
	// embedded panel has never been opened.
	if cols, rows := a.screen.Size(); cols > 0 && rows > 0 {
		if feed, feedErr := sub.StartPanelFeed(cols, rows, a.postTerminalWake); feedErr == nil {
			a.terminalFeed = feed
		}
	}
	return true, true
}

// runShellVisible shows the persistent shell session and reconciles the TUI afterwards.
func (a *App) runShellVisible(chdirBusy bool) {
	a.resetImageOverlay() // an Überzug++ window would float over the shell
	a.clearProgramStatus()
	restoreMouse := a.releaseMouse()
	_, err := a.subshell.RunVisible(a.screen)
	restoreMouse()
	// Same post-Resume housekeeping as withTerminalReleased: force a full repaint.
	a.lastScreenContentHash = 0
	a.screen.HideCursor()
	if err != nil {
		a.setErrorMessage("Shell", err)
	}
	if chdirBusy {
		// Only visible now: transient messages render in the TUI, not in the shell.
		a.setTransientMessage("Shell is busy — panel directory was not sent to the shell", ui.MessageUrgencyWarn)
	}
	if !a.subshell.Alive() {
		a.closeSubshell()
	} else {
		a.syncPanelFromSubshellCwd()
		// Restore the embedded panel's grid after the full-screen session (RunVisible
		// restarted the feed reader at full-screen dims; the resize WINCH repaints).
		if a.terminalFeed != nil {
			if cols, rows, ok := a.terminalPanelContentDims(); ok {
				a.terminalFeed.Resize(cols, rows)
			}
		}
	}
	a.refreshAfterDropToShell()
	a.render()
}

// runForEachSubshellVisible shows a run-for-each PTY session fullscreen (Ctrl-O), independent of
// the persistent shell singleton. The session's own panel feed is paused/resumed by RunVisible
// exactly like the persistent shell's, so returning restores the embedded panel view at the
// correct size. The session's lifecycle (exit detection, cleanup) stays owned by
// commands.Handler.runEntryPTY — this function only handles the fullscreen round-trip.
func (a *App) runForEachSubshellVisible(sub *subshell.Subshell) {
	a.resetImageOverlay()
	a.clearProgramStatus()
	restoreMouse := a.releaseMouse()
	_, err := sub.RunVisible(a.screen)
	restoreMouse()
	a.lastScreenContentHash = 0
	a.screen.HideCursor()
	if err != nil {
		a.setErrorMessage("Shell", err)
	}
	if cols, rows, ok := a.terminalPanelContentDims(); ok {
		if _, feed, ptyOK := a.commandsCtrl.ActivePTYSession(); ptyOK && feed != nil {
			feed.Resize(cols, rows)
		}
	}
	a.render()
}

// shellInsertPaths (app.shell-insert-paths, Alt+Enter) puts the selected — or focused — paths
// on the persistent shell's command line as quoted absolute paths and enters the shell.
func (a *App) shellInsertPaths() {
	if a.model.ModalDialogOpen() || a.model.ViewMode != ui.ViewBrowser {
		return
	}
	if !a.config.Shell.Persistent || strings.TrimSpace(a.config.Shell.Command) != "" {
		a.setTransientMessage("Send paths to shell requires the persistent shell", ui.MessageUrgencyWarn)
		return
	}
	p := a.focusedPanel()
	if _, ok := p.Path.HostPath(); !ok {
		a.setTransientMessage(pathloc.Unavailable("Send paths to shell", p.Path), ui.MessageUrgencyWarn)
		return
	}
	paths := shellInsertPathList(p)
	if len(paths) == 0 {
		a.setTransientMessage("Send paths to shell: no file selected", ui.MessageUrgencyWarn)
		return
	}
	panelDir := a.localActivePanelDir()
	fresh, ok := a.ensureSubshell(panelDir)
	if !ok {
		// ensureSubshell already warned about real failures; non-Linux is out of scope.
		return
	}
	if !fresh && panelDir != "" {
		if errors.Is(a.subshellChdirIfNeeded(panelDir), subshell.ErrBusy) {
			a.setTransientMessage("Shell is busy — paths not sent", ui.MessageUrgencyWarn)
			return
		}
	}
	quoted := make([]string, len(paths))
	for i, pth := range paths {
		quoted[i] = subshell.QuoteArg(pth)
	}
	if err := a.subshell.InsertText(strings.Join(quoted, " ") + " "); err != nil {
		if errors.Is(err, subshell.ErrBusy) {
			a.setTransientMessage("Shell is busy — paths not sent", ui.MessageUrgencyWarn)
		} else {
			a.setErrorMessage("Shell", err)
		}
		return
	}
	if a.model.TerminalPanel.Visible && a.terminalFeed != nil {
		a.model.TerminalPanel.Focused = true
		a.render()
		return
	}
	a.runShellVisible(false)
}

// shellInsertPathList returns the sorted selected paths, or the focused entry, as absolute
// cleaned real local paths (a fileindex:// entry yields its host path). The parent (..) row
// yields nothing.
func shellInsertPathList(p *panel.State) []string {
	paths := panelTargetPaths(p)
	out := paths[:0]
	for _, s := range paths {
		if host, ok := pathloc.HostOf(s); ok {
			out = append(out, host)
		}
	}
	return out
}

// localActivePanelDir returns the active panel's real directory, or "" when it is remote or
// unavailable (the persistent shell then keeps its current cwd). A fileindex panel yields the
// nearest existing ancestor of its indexed directory.
func (a *App) localActivePanelDir() string {
	p := a.focusedPanel()
	dir, ok := p.Path.HostPath()
	if !ok {
		return ""
	}
	dir = strings.TrimSpace(dir)
	if dir == "" || dir == "." {
		return ""
	}
	if p.Path.IsLocal() {
		if fi, statErr := os.Stat(dir); statErr != nil || !fi.IsDir() {
			return ""
		}
		return dir
	}
	return existingHostDir(dir)
}

// subshellChdirIfNeeded injects cd into the idle subshell when its cwd differs from dir.
// A busy shell keeps its cwd (same as MC: no injection while a foreground command runs);
// that surfaces as [subshell.ErrBusy].
func (a *App) subshellChdirIfNeeded(dir string) error {
	if cwd, err := a.subshell.Cwd(); err == nil {
		if pathloc.Canonical(cwd) == pathloc.Canonical(dir) {
			return nil
		}
		if resolved, rerr := filepath.EvalSymlinks(dir); rerr == nil &&
			pathloc.Canonical(cwd) == pathloc.Canonical(resolved) {
			return nil
		}
	}
	return a.subshell.Chdir(dir)
}

// closeSubshell terminates the persistent shell session; the next toggle starts a fresh one.
// The embedded terminal panel is a view of that session, so it closes with it.
func (a *App) closeSubshell() {
	a.closeTerminalPanel()
	a.terminalFeed = nil // subshell.Close() kills the feed internally
	if a.subshell == nil {
		return
	}
	_ = a.subshell.Close()
	a.subshell = nil
}

// refreshAfterDropToShell re-lists the active panel's directory after returning from the shell,
// in case files changed while the user was away. Persistent-shell cwd sync
// (syncPanelFromSubshellCwd) may already have scheduled a navigation; State.Refresh is a no-op
// while that's still in flight — see its doc comment.
func (a *App) refreshAfterDropToShell() {
	if a.model.ViewMode != ui.ViewBrowser {
		return
	}
	if err := a.focusedPanel().Refresh(a.focusedViewportRows()); err != nil {
		a.setErrorMessage("Shell", err)
	}
}
