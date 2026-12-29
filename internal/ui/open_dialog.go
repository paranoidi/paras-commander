package ui

// DialogID names a dialog that takes over the keyboard while it is open. OpenDialog and
// App.inputMode are the only places that know the full set.
type DialogID int

const (
	DialogNone DialogID = iota
	DialogArchivePassword
	DialogSFTPPassword
	DialogHostKey
	DialogCommandOutput
	DialogMessage
	DialogPathPicker
	DialogHistory
	DialogPin
	DialogSFTPConnect
	DialogGroupSelect
	DialogFilter
	DialogLeaderMenu
	DialogFind
	DialogIndexFind
	DialogJump
	DialogIndexTags
	DialogIndexTagBrowse
	DialogIndexTagManage
	DialogColumns
	DialogHelp
	DialogIconLegend
	DialogTheme
	DialogSort
	DialogStatusCommands
	DialogConfig
	DialogPreviewSettings
	DialogDebounceCalibrate
	DialogKeyTest
	DialogWelcome
	DialogFile
	DialogConflict
	DialogDedupProgress
	DialogDedupReturn
	DialogTransfer
	DialogFlatten
	DialogQuit
	DialogDedupEmptyDirs
	DialogDedupKeep
	DialogUndo
	DialogOpenFiles
	DialogDiskUsagePrompt
	DialogVideoThumbs
	DialogFindRelocate
	DialogStashRestore
	DialogCompareSelection
	// The dialogs below belong to one view: that view's key handler runs them.
	DialogCompareMerge
	DialogCompareFilter
	DialogJobsResultFilter
)

// OpenDialog is the open dialog that gets the keys (DialogNone without one): the single source of
// truth for which dialog is on top and for "is any dialog open". Several can be open at once (a
// dialog opened from another, a connection prompt arriving over one); the order of the cases
// decides. The pulldown menu and the inline preview style picker are not dialogs.
func (m *Model) OpenDialog() DialogID {
	return m.openDialog(true)
}

// openDialog is OpenDialog, without the leader menu when leaderMenu is false.
func (m *Model) openDialog(leaderMenu bool) DialogID {
	switch {
	// The connection prompts come from background work and are painted over everything.
	case m.ArchivePasswordDialog.Open:
		return DialogArchivePassword
	case m.SFTPPasswordDialog.Open:
		return DialogSFTPPassword
	case m.HostKeyDialog.Open:
		return DialogHostKey
	case m.GroupSelectOverOutput():
		return DialogGroupSelect
	case m.CommandOutputDialog.Open:
		return DialogCommandOutput
	case m.MessageDialog.Open:
		return DialogMessage
	case m.PathPicker.Vis.Open():
		return DialogPathPicker
	case m.HistoryDialog.Open:
		return DialogHistory
	case m.PinDialog.Open:
		return DialogPin
	case m.SFTPConnectDialog.Open:
		return DialogSFTPConnect
	case m.GroupSelect.Open:
		return DialogGroupSelect
	case m.FilterDialog.Open:
		return DialogFilter
	case leaderMenu && m.LeaderMenu.Open:
		return DialogLeaderMenu
	case m.FindDialog.Vis.Open():
		return DialogFind
	case m.IndexFindDialog.Vis.Open():
		return DialogIndexFind
	case m.JumpDialog.Open:
		return DialogJump
	case m.IndexTagsDialog.Open:
		return DialogIndexTags
	case m.IndexTagBrowseDialog.Open:
		return DialogIndexTagBrowse
	case m.IndexTagManageDialog.Open:
		return DialogIndexTagManage
	case m.ColumnsDialog.Open:
		return DialogColumns
	case m.HelpView.Open:
		return DialogHelp
	case m.IconLegendDialog.Open:
		return DialogIconLegend
	case m.ThemeDialog.Open:
		return DialogTheme
	case m.SortDialog.Open:
		return DialogSort
	case m.StatusCommandsDialog.Open:
		return DialogStatusCommands
	case m.ConfigDialog.Open:
		return DialogConfig
	case m.PreviewSettingsDialog.Open:
		return DialogPreviewSettings
	case m.DebounceCalibrateDialog.Open:
		return DialogDebounceCalibrate
	case m.KeyTestDialog.Open:
		return DialogKeyTest
	case m.WelcomeDialog.Open: // after the step dialogs it launches, which run on top of it
		return DialogWelcome
	case m.FileDialog.Open:
		return DialogFile
	case m.ConflictDialog.Open:
		return DialogConflict
	case m.DedupProgressDialog.Open:
		return DialogDedupProgress
	case m.DedupReturnDialog.Open:
		return DialogDedupReturn
	case m.TransferDialog.Open:
		return DialogTransfer
	case m.FlattenDialog.Open:
		return DialogFlatten
	case m.QuitConfirm.Open:
		return DialogQuit
	case m.DedupEmptyDirsConfirm.Open:
		return DialogDedupEmptyDirs
	case m.DedupKeepConfirm.Open:
		return DialogDedupKeep
	case m.UndoConfirm.Open:
		return DialogUndo
	case m.OpenFilesConfirm.Open:
		return DialogOpenFiles
	case m.DiskUsagePrompt.Open:
		return DialogDiskUsagePrompt
	case m.VideoThumbsDialog.Open:
		return DialogVideoThumbs
	case m.FindRelocate.Open:
		return DialogFindRelocate
	case m.StashRestoreDialog.Open:
		return DialogStashRestore
	case m.CompareSelection.Open:
		return DialogCompareSelection
	case m.ViewMode == ViewCompare && m.CompareMergeDialog.Open:
		return DialogCompareMerge
	case m.ViewMode == ViewCompare && m.CompareFilterDialog.Open:
		return DialogCompareFilter
	case m.ViewMode == ViewJobs && m.JobsResultFilterDialog.Open:
		return DialogJobsResultFilter
	}
	return DialogNone
}

// ModalDialogOpen reports that a dialog is open: it blocks normal navigation, hides the menu bar
// row and keeps background work from opening another dialog.
func (m *Model) ModalDialogOpen() bool {
	return m.OpenDialog() != DialogNone
}

// PanelsChromeBlocked reports when file/jobs panel chrome should use panel.blocked.*
// styles because a menu or modal has taken focus. The leader menu (Esc built-in / F2 user menu)
// on its own is excluded: it docks above the footer without taking over navigation context, so the
// active/inactive panel distinction must stay visible underneath it. A leader menu opened over
// another modal (e.g. the find dialog's Find menu) keeps that modal's blocked chrome. The compare
// category dialog is excluded too: it dims the sides it does not act on (compareDimmedSides).
func (m *Model) PanelsChromeBlocked() bool {
	if m.Menu.Open {
		return true
	}
	id := m.openDialog(false)
	return id != DialogNone && id != DialogCompareFilter
}
