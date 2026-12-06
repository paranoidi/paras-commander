package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/ui"
)

func expandUserPath(raw, homeDir string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("empty path")
	}
	switch {
	case raw == "~" && homeDir != "":
		return pathloc.Clean(homeDir), nil
	case strings.HasPrefix(raw, "~/") && homeDir != "":
		return pathloc.Clean(filepath.Join(homeDir, strings.TrimPrefix(raw, "~/"))), nil //nolint:forbidigo // a typed chooser path under the home directory is a disk path
	default:
		return pathloc.Clean(raw), nil
	}
}

// writePathFile writes path's absolute form plus a newline to file (--chooser-file, --cwd-file).
func writePathFile(file, path string) error {
	abs, err := filepath.Abs(path) //nolint:forbidigo // the --chooser-file / --cwd-file content is a disk path
	if err != nil {
		return err
	}
	if err := os.MkdirAll(pathloc.Dir(file), 0o755); err != nil {
		return fmt.Errorf("create directory for %s: %w", file, err)
	}
	return os.WriteFile(file, []byte(abs+"\n"), 0o600)
}

// writeCwdFile writes the active panel's directory to file (--cwd-file) so a shell wrapper
// can cd there. SFTP panels have no host directory: the file is left untouched.
func (a *App) writeCwdFile(file string) error {
	p := a.focusedPanel()
	dir, ok := p.Path.HostPath()
	if !ok {
		return nil
	}
	if !p.Path.IsLocal() {
		dir = existingHostDir(dir) // an indexed directory may be gone from disk
		if dir == "" {
			return nil
		}
	}
	return writePathFile(file, dir)
}

func (a *App) chooserMode() bool {
	return a.chooserFile != ""
}

func (a *App) applyChooserSelect(raw string) error {
	path, err := expandUserPath(raw, a.model.UserHomeDir)
	if err != nil {
		return err
	}
	vr := a.panelViewportRows(ui.PrimaryPanel)
	info, statErr := os.Stat(path)
	if statErr == nil {
		if info.IsDir() {
			return a.model.Primary.NavigateTo(path, "", vr)
		}
		return a.model.Primary.NavigateTo(pathloc.Dir(path), filepath.Base(path), vr)
	}
	if !os.IsNotExist(statErr) {
		return statErr
	}
	dir := pathloc.Dir(path)
	if err := a.model.Primary.NavigateTo(dir, "", vr); err != nil {
		return err
	}
	if base := filepath.Base(path); base != "" && base != "." {
		a.model.Primary.SelectVisibleEntry(base)
	}
	return nil
}

// handleNavOpen opens what Enter or Right targets. withSelection (nav.open) first opens the
// selected files when the cursor is on a file and the panel has a selection (openSelectedFiles);
// without it (nav.open-current), with the cursor on a directory (or ..), or when the selection
// holds no file, only the entry under the cursor is acted on (openCursor).
func (a *App) handleNavOpen(activePanel *panel.State, viewportRows int, withSelection bool) bool {
	if withSelection && a.selectionOpensExternally(activePanel) {
		// Opening the selection lists every selected entry: let the panel learn them off the UI
		// goroutine first, then open as if Enter had just been pressed.
		open := func() {
			if !a.openSelectedFiles(activePanel) {
				a.openCursor(activePanel, viewportRows)
			}
		}
		if a.dialogCtrl.AwaitSelectionResolve("Open", open) {
			return false
		}
		if a.openSelectedFiles(activePanel) {
			return false
		}
	}
	return a.openCursor(activePanel, viewportRows)
}

// openCursor enters the directory under the cursor via panel.Enter; when the entry is a
// POSIX-executable regular file and run_executables_on_enter is enabled, runs it in the Commands
// view; otherwise when open_files_externally is enabled, launches xdg-open on the path. In chooser
// mode, a regular file writes its absolute path to the chooser file and quits.
func (a *App) openCursor(activePanel *panel.State, viewportRows int) bool {
	entered, err := activePanel.Enter(viewportRows)
	if err != nil {
		a.setErrorMessage("Enter failed", err)
		return false
	}
	if entered {
		return false
	}
	if a.chooserMode() {
		return a.handleChooserOpen(activePanel)
	}
	if !a.fileListFocused() {
		return false
	}
	if path, ok := a.resolveExecutableOpenPath(activePanel); ok {
		a.runExecutableFromPanel(path)
		return false
	}
	entry, ok := activePanel.CurrentEntry()
	if !ok || entry.Type == localfs.EntryDirectory {
		return false
	}
	a.openFileExternally(entry.Path)
	return false
}

// selectionOpensExternally reports whether Enter may open the selection: open_files_externally is
// on, not in chooser mode, the file list has focus, the panel has a selection and the cursor is not
// on a directory (or ..), which Enter always enters.
func (a *App) selectionOpensExternally(activePanel *panel.State) bool {
	if !a.config.Panels.OpenFilesExternally || a.chooserMode() || !a.fileListFocused() ||
		len(activePanel.SelectedPaths) == 0 {
		return false
	}
	entry, ok := activePanel.CurrentEntry()
	return ok && !entry.ResolvesToDir()
}

// openSelectedFiles opens the selected non-directory entries together (asking first above
// config.OpenSelectedConfirmThreshold). It reports false when the selection holds no file, so the
// caller falls back to the cursor entry. A selection the panel cannot fully resolve (the caller
// skipped the selection gate) opens nothing and shows a warning, as opening only the known files
// would drop the rest.
func (a *App) openSelectedFiles(activePanel *panel.State) bool {
	entries, unresolved := activePanel.SelectedEntriesKnown()
	if len(unresolved) > 0 {
		a.setTransientMessage(ui.UnresolvedSelectionMessage, ui.MessageUrgencyWarn)
		return true
	}
	var paths []string
	for _, e := range entries {
		if !e.ResolvesToDir() {
			paths = append(paths, e.Path)
		}
	}
	if len(paths) == 0 {
		return false
	}
	a.openFilesConfirmed(paths)
	return true
}

func (a *App) handleChooserOpen(activePanel *panel.State) bool {
	if !a.fileListFocused() {
		return false
	}
	entry, ok := activePanel.CurrentEntry()
	if !ok || entry.Type == localfs.EntryDirectory {
		return false
	}
	p := pathloc.Clean(entry.Path)
	if p == "" || p == "." {
		a.setErrorMessage("Chooser", fmt.Errorf("no path"))
		return false
	}
	if _, err := os.Stat(p); err != nil {
		a.setErrorMessage("Chooser", err)
		return false
	}
	if err := writePathFile(a.chooserFile, p); err != nil {
		a.setErrorMessage("Chooser", err)
		return false
	}
	return a.handleQuitImmediate()
}
