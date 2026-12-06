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

// handleNavOpen enters directories via panel.Enter; when the selection is a POSIX-executable
// regular file and run_executables_on_enter is enabled, runs it in the Commands view; otherwise
// when open_files_externally is enabled, launches xdg-open on the path. In chooser mode,
// Enter on a regular file writes the absolute path to the chooser file and quits. withSelection
// (nav.open) lets a selected cursor file open the whole selection; without it (nav.open-current)
// only the entry under the cursor opens.
func (a *App) handleNavOpen(activePanel *panel.State, viewportRows int, withSelection bool) bool {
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
	// Opening the selection lists every selected entry: let the panel learn them off the UI
	// goroutine first, then open as if Enter had just been pressed.
	if withSelection && a.selectionOpensExternally(activePanel) &&
		a.dialogCtrl.AwaitSelectionResolve("Open", func() { a.openCurrentFile(activePanel, true) }) {
		return false
	}
	return a.openCurrentFile(activePanel, withSelection)
}

// openCurrentFile opens the selected files (withSelection only), runs the executable, or opens the
// file under the cursor (Enter on a file entry). Opening more than config.OpenSelectedConfirmThreshold
// selected files asks first.
func (a *App) openCurrentFile(activePanel *panel.State, withSelection bool) bool {
	if withSelection {
		paths, unresolved := a.selectedFilesToOpen(activePanel)
		if unresolved {
			a.setTransientMessage(ui.UnresolvedSelectionMessage, ui.MessageUrgencyWarn)
			return false // opening just the cursor file would drop the rest of the selection
		}
		if paths != nil {
			a.openFilesConfirmed(paths)
			return false
		}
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
// on and the cursor is on a selected file.
func (a *App) selectionOpensExternally(activePanel *panel.State) bool {
	if !a.config.Panels.OpenFilesExternally {
		return false
	}
	cur, ok := activePanel.CurrentEntry()
	return ok && cur.Type != localfs.EntryDirectory && activePanel.SelectedPaths[pathloc.Clean(cur.Path)]
}

// selectedFilesToOpen returns the selected paths when selectionOpensExternally and at least two
// entries are selected; otherwise nil. unresolved is true when the panel has no entry for some
// selected path (the caller did not wait on the selection gate).
func (a *App) selectedFilesToOpen(activePanel *panel.State) (paths []string, unresolved bool) {
	if !a.selectionOpensExternally(activePanel) {
		return nil, false
	}
	entries, unresolvedPaths := activePanel.SelectedEntriesKnown()
	if len(unresolvedPaths) > 0 {
		return nil, true
	}
	if len(entries) < 2 {
		return nil, false
	}
	paths = make([]string, len(entries))
	for i, e := range entries {
		paths[i] = e.Path
	}
	return paths, false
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
