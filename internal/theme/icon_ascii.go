package theme

// iconASCII is the text shown instead of a Nerd Font icon when UseNerdfontIcons is false, by
// [icons] key; "" draws nothing. It is the single source of these fallbacks: icon and iconRune
// (its first rune) consult it before the theme. A key missing here is plain Unicode in
// themes/default.toml and is drawn either way.
//
// Row marks that can share a row must differ, since panellist.SuffixSpanStyle picks their color by
// rune (TestIconASCIIRowMarksDiffer).
var iconASCII = map[string]string{
	// Row marks.
	IconKeyFilelistNew:              "+",
	IconKeyFilelistRenamed:          "~",
	IconKeyWorking:                  "...", // row mark "."
	IconKeyPin:                      "pin", // row mark "p"
	IconKeyFilelistRangeAnchor:      "[",
	IconKeyFilelistOtherMatch:       "=",
	IconKeyFilelistDuplicate:        "&",
	IconKeyFilelistSelectionSubtree: "#",
	IconKeyFilelistNoPermission:     "!",
	IconKeyFilelistJob:              "@",
	IconKeyFilelistMove:             ">",
	IconKeyFilelistDelete:           "x",
	IconKeyFilelistMoveRemoving:     "X",

	// Duplicates view marks.
	IconKeyDedupFullDir:       "=",
	IconKeyDedupHidden:        "h",
	IconKeyDedupPotential:     "?",
	IconKeyDedupLastCopy:      "!",
	IconKeyDedupRelated:       "+",
	IconKeyDedupRelatedWithin: ">",
	IconKeyDedupKeep:          "k",

	// Folders and files. Folder icons double as tree expanders.
	IconKeyFoldersFolder:          "+",
	IconKeyFoldersOpen:            "-",
	IconKeyFoldersScanning:        ".",
	IconKeyFoldersMount:           "",
	IconKeyFoldersExcluded:        "",
	IconKeyFilelistPreviewLoading: "",
	IconKeyFile:                   "",
	IconKeyFolder:                 "",

	// Panel header, borders and paths.
	IconKeyGit:                   "gt",
	IconKeyHiddenDotfiles:        ".*",
	IconKeyStash:                 "",
	IconKeySelectedMultiLocation: "multi-dir",
	IconKeyFileIndex:             "", // the path is shown in full

	// Job states; the menu bar uses the same marks.
	IconKeyJobsListScanning:         ".",
	IconKeyJobsListQueued:           "q",
	IconKeyJobsListRunning:          ">",
	IconKeyJobsListPaused:           "=",
	IconKeyJobsListCanceling:        "-",
	IconKeyJobsListCanceled:         "-",
	IconKeyJobsListFailed:           "x",
	IconKeyJobsListDecision:         "?",
	IconKeyJobsListCompleted:        "*",
	IconKeyJobsListSourcesCollapsed: "+",
	IconKeyJobsListSourcesExpanded:  "-",
	IconKeyMenuJobScanning:          ".",
	IconKeyMenuJobQueued:            "q",
	IconKeyMenuJobRunning:           ">",
	IconKeyMenuJobPaused:            "=",
	IconKeyMenuJobCanceling:         "-",
	IconKeyMenuJobFailed:            "x",
	IconKeyMenuJobDecision:          "?",
	IconKeyMenuJobCompleted:         "*",

	"jobs.operations." + JobsOperationSuccess:       "*",
	"jobs.operations." + JobsOperationFailed:        "x",
	"jobs.operations." + JobsOperationSkipped:       "-",
	"jobs.operations." + JobsOperationSourceDeleted: "X",

	// Menu bar pills: blank caps keep the pill's width.
	IconKeyMenuPillLeft:    " ",
	IconKeyMenuPillRight:   " ",
	IconKeyMenuPillDivider: "|",
	IconKeyMenuPillSpeed:   "",

	IconKeyLeaderMenuArrow:  ">",
	IconKeyLeaderMenuScreen: "",
	IconKeyComparePending:   ".",
	IconKeyCommandsCommand:  "$",
	IconKeySearchIcon:       "/",
	IconKeyMessageSuccess:   "",

	// Dialogs.
	IconKeyDialogInfo:              IconDialogInfoASCII,
	IconKeyDialogMissing:           "!",
	IconKeyDialogHistory:           "h",
	IconKeyDialogZoxide:            "z",
	IconKeyDialogDepth:             "Depth",
	IconKeyDialogCriteria:          "Criteria:",
	IconKeyDialogUntested:          "?",
	IconKeyDialogCompletionCreate:  "",
	IconKeyDialogCompletionEnter:   "(Enter)",
	IconKeyDialogCheckboxChecked:   "[x]",
	IconKeyDialogCheckboxUnchecked: "[ ]",
	IconKeyDialogCheckboxMixed:     "[-]",
	IconKeyDialogRadioSelected:     "(*)",
	IconKeyDialogRadioUnselected:   "( )",
}
