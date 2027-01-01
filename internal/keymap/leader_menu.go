package keymap

import (
	"strings"
	"unicode"
)

// Built-in leader menu group titles (display order).
const (
	LeaderMenuGroupFile       = "File"
	LeaderMenuGroupSelection  = "Selection"
	LeaderMenuGroupView       = "View"
	LeaderMenuGroupMenu       = "Menu"
	LeaderMenuGroupTools      = "Tools"
	LeaderMenuGroupNavigation = "Navigation"
	LeaderMenuGroupAddMark    = "Add mark"
	LeaderMenuGroupDisplay    = "Display"
	LeaderMenuGroupApp        = "App"
)

// Per-view leader-menu group titles (used by leaderMenuViewSpecs below), in addition to the
// shared LeaderMenuGroupApp/LeaderMenuGroupDisplay groups every per-view menu also carries.
const (
	LeaderMenuGroupCategories = "Categories"
	LeaderMenuGroupFilter     = "Filter"
	LeaderMenuGroupMerge      = "Merge"
	LeaderMenuGroupCompare    = "Compare"
	LeaderMenuGroupQueue      = "Queue"
	LeaderMenuGroupCommands   = "Commands"
	LeaderMenuGroupMessages   = "Messages"
	LeaderMenuGroupTree       = "Tree"
	LeaderMenuGroupDuplicates = "Duplicates"
	LeaderMenuGroupSelected   = "Selected"
	LeaderMenuGroupFind       = "Find"
)

// leaderMenuGroupColumn assigns each group to a macro column
// (0=File, 1=Selection+View, 2=Navigation+Tools, 3=Add mark+Display+App). The Menu group is
// not here: it is a bottom-row group (leaderMenuBottomGroups).
var leaderMenuGroupColumn = map[string]int{
	LeaderMenuGroupFile:       0,
	LeaderMenuGroupSelection:  1,
	LeaderMenuGroupView:       1,
	LeaderMenuGroupNavigation: 2,
	LeaderMenuGroupTools:      2,
	LeaderMenuGroupAddMark:    3,
	LeaderMenuGroupDisplay:    3,
	LeaderMenuGroupApp:        3,
}

// leaderMenuBottomGroups are groups drawn as one headerless row at the bottom of the menu, one
// item per macro column (item i in column i), instead of stacked in a column.
var leaderMenuBottomGroups = map[string]bool{LeaderMenuGroupMenu: true}

var leaderMenuGroupOrder = []string{
	LeaderMenuGroupFile,
	LeaderMenuGroupSelection,
	LeaderMenuGroupView,
	LeaderMenuGroupNavigation,
	LeaderMenuGroupTools,
	LeaderMenuGroupAddMark,
	LeaderMenuGroupDisplay,
	LeaderMenuGroupApp,
	LeaderMenuGroupMenu, // bottom row: keep last so a short terminal drops it first
}

// leaderMenuGroupActions is display order within each group (single source for row layout).
var leaderMenuGroupActions = map[string][]string{
	LeaderMenuGroupFile: {
		ActionCopy,
		ActionMove,
		ActionFileRsync,
		ActionFileRename,
		ActionFileDelete,
		ActionFileEdit,
		ActionFileMkdir,
		ActionFileMkdirOpenInOther,
		ActionFileSymlink,
		ActionFileDuplicate,
		ActionFileView,
		ActionFileQuickView,
	},
	LeaderMenuGroupSelection: {
		ActionPanelSelectRange,
		ActionPanelSelectGroup,
		ActionPanelUnselectGroup,
		ActionPanelInvertSelection,
		ActionPanelClearSelection,
	},
	LeaderMenuGroupView: {
		ActionPanelToggleHidden,
		ActionPanelColumns,
		ActionPanelSortDialog,
		ActionPanelFilterDialog,
		ActionPanelDiskUsageScan,
	},
	LeaderMenuGroupTools: {
		ActionPanelFindDialog,
		ActionPanelFindDuplicates,
		ActionPanelComparePanels,
		ActionFileRunForEach,
		ActionFileExtract,
		ActionFileFlatten,
		ActionFileUnflatten,
		ActionPreviewGenerateVideoThumbs,
	},
	LeaderMenuGroupNavigation: {
		ActionPanelJumpDialog,
		ActionPanelOpenDirInOtherNewTab,
		ActionPanelHistoryDialog,
		ActionPanelRefresh,
		ActionBookmarkOpen,
		ActionPanelPinDialog,
	},
	LeaderMenuGroupAddMark: {
		ActionPanelPinToggle,
		ActionBookmarkAdd,
	},
	LeaderMenuGroupDisplay: {
		ActionDedupOpen,
		ActionJobsOpen,
		ActionMessagesOpen,
		ActionCommandsOpen,
		ActionAppDropToShell,
	},
	LeaderMenuGroupMenu: {
		ActionAppUserMenu,
		ActionAppCopyMenu,
		ActionPanelGitFilterMenu,
		ActionFileIndexMenu,
	},
	LeaderMenuGroupApp: {
		ActionAppShowHelp,
		ActionAppQuit,
	},
}

// leaderMenuViewSpec is one view's leader-menu group order/membership table. column assigns
// each of the view's groups to a macro column: the view's own group(s) come first (column 0,
// 1, ...), with the shared Display/App group(s) always last (rightmost), mirroring the
// browser leader menu's Navigation/Display/App column order.
type leaderMenuViewSpec struct {
	order   []string
	actions map[string][]string
	column  map[string]int
}

// leaderMenuViewSpecs is the per-view source of truth for `:` leader-menu content in the
// Compare, Dedup, Jobs, Commands, and Messages views and the browser's Selected strip —
// parallel to leaderMenuGroupActions for the browser's leader menu. Every view carries the same App/Display actions (Quit and
// links to the other auxiliary views) plus its own view-specific group(s). The F2 user menu
// (ActionAppUserMenu) only opens from the browser view, so it is omitted from every per-view
// menu rather than listed as a dead entry.
var leaderMenuViewSpecs = map[HelpViews]leaderMenuViewSpec{
	HelpFindDialog: {
		order: []string{LeaderMenuGroupFind, LeaderMenuGroupSelection, LeaderMenuGroupApp},
		actions: map[string][]string{
			LeaderMenuGroupFind: {
				ActionFindView, ActionFindEdit, ActionOpenInPrimary, ActionOpenInSecondary, ActionPanelPinToggle,
				ActionFindToggleAdvanced, ActionFindCycleMatchMode, ActionFindResetAdvanced,
			},
			LeaderMenuGroupSelection: {
				ActionFindSelectAll,
				ActionFindUnselectAll,
				ActionFindSelectGroup,
				ActionFindUnselectGroup,
				ActionFindSelectParentDirs,
			},
			LeaderMenuGroupApp: {ActionAppQuit},
		},
		column: map[string]int{
			LeaderMenuGroupFind:      0,
			LeaderMenuGroupSelection: 1,
			LeaderMenuGroupApp:       2,
		},
	},
	HelpSelectedStrip: {
		order: []string{LeaderMenuGroupSelected, LeaderMenuGroupFile, LeaderMenuGroupApp},
		actions: map[string][]string{
			LeaderMenuGroupSelected: {
				ActionFileView,
				ActionFileEdit,
				ActionPanelSelectToggle,
				ActionPanelSelectParentDirs,
				ActionPanelOpenSelectedRoot,
				ActionPanelClearSelection,
				ActionPanelSelectedToggleTree,
			},
			LeaderMenuGroupFile: {ActionCopy, ActionMove, ActionFileDelete, ActionFileFlatten, ActionFileUnflatten, ActionFileRunForEach},
			LeaderMenuGroupApp:  {ActionAppShowHelp, ActionAppQuit},
		},
		column: map[string]int{
			LeaderMenuGroupSelected: 0,
			LeaderMenuGroupFile:     1,
			LeaderMenuGroupApp:      2,
		},
	},
	HelpCompare: {
		order: []string{
			LeaderMenuGroupFile, LeaderMenuGroupSelection,
			LeaderMenuGroupCategories, LeaderMenuGroupFilter,
			LeaderMenuGroupMerge, LeaderMenuGroupCompare,
			LeaderMenuGroupAddMark, LeaderMenuGroupDisplay, LeaderMenuGroupApp,
		},
		actions: map[string][]string{
			LeaderMenuGroupFile:      {ActionCompareRename, ActionCompareMassRename, ActionFileDelete},
			LeaderMenuGroupSelection: {ActionPanelSelectRange, ActionPanelSelectGroup, ActionPanelUnselectGroup, ActionPanelClearSelection},
			LeaderMenuGroupCategories: {
				ActionCompareCycleFilter,
				ActionCompareFilterAll,
				ActionCompareFilterLeftOnly,
				ActionCompareFilterRightOnly,
				ActionCompareFilterModified,
				ActionCompareFilterRelocated,
			},
			LeaderMenuGroupFilter:  {ActionCompareFilterDialog, ActionCompareToggleEmpty, ActionCompareResetFilter},
			LeaderMenuGroupMerge:   {ActionCompareMerge, ActionCompareRelocatedName},
			LeaderMenuGroupCompare: {ActionCompareRefresh, ActionPanelExternalBrowser, ActionCompareClose},
			LeaderMenuGroupAddMark: {ActionPanelPinToggle},
			LeaderMenuGroupDisplay: {ActionDedupOpen, ActionJobsOpen, ActionMessagesOpen, ActionCommandsOpen},
			LeaderMenuGroupApp:     {ActionAppShowHelp, ActionAppQuit},
		},
		column: map[string]int{
			LeaderMenuGroupFile:       0,
			LeaderMenuGroupSelection:  0,
			LeaderMenuGroupCategories: 1,
			LeaderMenuGroupFilter:     1,
			LeaderMenuGroupMerge:      2,
			LeaderMenuGroupCompare:    2,
			LeaderMenuGroupAddMark:    3,
			LeaderMenuGroupDisplay:    3,
			LeaderMenuGroupApp:        3,
		},
	},
	HelpDedup: {
		order: []string{LeaderMenuGroupTree, LeaderMenuGroupSelection, LeaderMenuGroupDuplicates, LeaderMenuGroupDisplay, LeaderMenuGroupApp},
		actions: map[string][]string{
			LeaderMenuGroupSelection: {ActionPanelSelectRange, ActionPanelSelectGroup, ActionPanelUnselectGroup, ActionPanelInvertSelection, ActionPanelClearSelection},
			LeaderMenuGroupApp:       {ActionAppQuit},
			LeaderMenuGroupDisplay:   {ActionJobsOpen, ActionMessagesOpen, ActionCommandsOpen},
			LeaderMenuGroupTree: {
				ActionDedupToggleNode,
				ActionDedupCollapse,
				ActionDedupToggleTree,
				ActionDedupCollapseAll,
				ActionDedupExpandAll,
				ActionDedupExpandCopies,
				ActionDedupCollapseCopies,
				ActionDedupPrevDir,
				ActionDedupNextDir,
				ActionDedupToggleSort,
				ActionDedupToggleEmpty,
				ActionDedupFilterDialog,
			},
			LeaderMenuGroupDuplicates: {
				ActionFileView,
				ActionPanelRefresh,
				ActionFileDelete,
				ActionDedupMarkKeep,
				ActionDedupCompare,
				ActionDedupHashPotential,
				ActionDedupClose,
			},
		},
		column: map[string]int{
			LeaderMenuGroupTree:       0,
			LeaderMenuGroupSelection:  1,
			LeaderMenuGroupDuplicates: 1,
			LeaderMenuGroupDisplay:    2,
			LeaderMenuGroupApp:        2,
		},
	},
	HelpUnique: {
		order: []string{LeaderMenuGroupTree, LeaderMenuGroupSelection, LeaderMenuGroupFile, LeaderMenuGroupDisplay, LeaderMenuGroupApp},
		actions: map[string][]string{
			LeaderMenuGroupTree: {
				ActionUniqueToggleNode,
				ActionUniqueCollapse,
				ActionUniqueCollapseAll,
				ActionUniqueExpandAll,
				ActionUniquePrevDir,
				ActionUniqueNextDir,
				ActionPanelToggleHidden,
			},
			LeaderMenuGroupSelection: {ActionPanelSelectRange, ActionPanelClearSelection},
			LeaderMenuGroupFile: {
				ActionFileView,
				ActionPanelRefresh,
				ActionCopy,
				ActionMove,
				ActionFileDelete,
				ActionUniqueHashUnverified,
				ActionUniqueClose,
			},
			LeaderMenuGroupDisplay: {ActionJobsOpen, ActionMessagesOpen, ActionCommandsOpen},
			LeaderMenuGroupApp:     {ActionAppQuit},
		},
		column: map[string]int{
			LeaderMenuGroupTree:      0,
			LeaderMenuGroupSelection: 1,
			LeaderMenuGroupFile:      1,
			LeaderMenuGroupDisplay:   2,
			LeaderMenuGroupApp:       2,
		},
	},
	HelpCopies: {
		order: []string{LeaderMenuGroupSelection, LeaderMenuGroupFile, LeaderMenuGroupDisplay, LeaderMenuGroupApp},
		actions: map[string][]string{
			LeaderMenuGroupSelection: {ActionPanelClearSelection},
			LeaderMenuGroupFile: {
				ActionFileView,
				ActionCopy,
				ActionMove,
				ActionFileDelete,
				ActionCopiesClose,
			},
			LeaderMenuGroupDisplay: {ActionJobsOpen, ActionMessagesOpen, ActionCommandsOpen},
			LeaderMenuGroupApp:     {ActionAppQuit},
		},
		column: map[string]int{
			LeaderMenuGroupSelection: 0,
			LeaderMenuGroupFile:      0,
			LeaderMenuGroupDisplay:   1,
			LeaderMenuGroupApp:       1,
		},
	},
	HelpJobs: {
		order: []string{LeaderMenuGroupQueue, LeaderMenuGroupDisplay, LeaderMenuGroupApp},
		actions: map[string][]string{
			LeaderMenuGroupApp:     {ActionAppQuit},
			LeaderMenuGroupDisplay: {ActionDedupOpen, ActionMessagesOpen, ActionCommandsOpen},
			LeaderMenuGroupQueue: {
				ActionPanelExternalBrowser,
				ActionJobsAnswerBlocker,
				ActionJobsCancel,
				ActionJobsSoftStop,
				ActionJobsPause,
				ActionJobsResume,
				ActionJobsQueueUp,
				ActionJobsQueueDown,
				ActionJobsClose,
				ActionJobsClearFinished,
				ActionJobsUndo,
				ActionJobsShowResults,
				ActionJobsResultFilter,
				ActionJobsResetFilter,
				ActionJobsToggleOperationsLayout,
			},
		},
		column: map[string]int{
			LeaderMenuGroupQueue:   0,
			LeaderMenuGroupDisplay: 1,
			LeaderMenuGroupApp:     1,
		},
	},
	HelpCommands: {
		order: []string{LeaderMenuGroupCommands, LeaderMenuGroupDisplay, LeaderMenuGroupApp},
		actions: map[string][]string{
			LeaderMenuGroupApp:     {ActionAppQuit},
			LeaderMenuGroupDisplay: {ActionDedupOpen, ActionJobsOpen, ActionMessagesOpen},
			LeaderMenuGroupCommands: {
				ActionPanelExternalBrowser,
				ActionCommandsClose,
				ActionCommandsTerminate,
				ActionCommandsKill,
			},
		},
		column: map[string]int{
			LeaderMenuGroupCommands: 0,
			LeaderMenuGroupDisplay:  1,
			LeaderMenuGroupApp:      1,
		},
	},
	HelpMessages: {
		order: []string{LeaderMenuGroupMessages, LeaderMenuGroupDisplay, LeaderMenuGroupApp},
		actions: map[string][]string{
			LeaderMenuGroupApp:     {ActionAppQuit},
			LeaderMenuGroupDisplay: {ActionDedupOpen, ActionJobsOpen, ActionCommandsOpen},
			LeaderMenuGroupMessages: {
				ActionMessagesClose,
				ActionMessagesCopy,
				ActionMessagesClear,
			},
		},
		column: map[string]int{
			LeaderMenuGroupMessages: 0,
			LeaderMenuGroupDisplay:  1,
			LeaderMenuGroupApp:      1,
		},
	},
}

// LeaderMenuEntry is one built-in leader menu row (action or group title).
type LeaderMenuEntry struct {
	GroupTitle  string // non-empty = cyan group header row
	GroupColumn int    // macro column 0..3 when GroupTitle set or action row
	Bottom      bool   // drawn in the single bottom row (headerless group), column = GroupColumn
	ActionID    string
	Key         rune
	Label       string
}

// DefaultLeaderKeys returns built-in default leader-menu letters per action.
func DefaultLeaderKeys() map[string]string {
	out := make(map[string]string)
	for _, spec := range DefaultActionSpecs() {
		if k := strings.TrimSpace(spec.LeaderKey); k != "" {
			out[spec.ID] = k
		}
	}
	return out
}

func validLeaderKeyRune(r rune) bool {
	return unicode.IsLetter(r) || r == '?' || r == ',' || r == '.' || r == '<' || r == '"'
}

func validateLeaderKeys(keys map[string]string) error {
	return validateMenuKeys("leader_key", keys, validLeaderKeyRune, "a letter, ?, comma, period, < or \"")
}

func leaderMenuEntryForAction(keys map[string]string, actionID string) (LeaderMenuEntry, bool) {
	key, ok := parseMenuKeyRune(keys, actionID)
	if !ok {
		return LeaderMenuEntry{}, false
	}
	label := actionSpecTitle(actionID)
	if spec, ok := SpecForAction(actionID); ok && spec.LeaderLabel != "" {
		label = spec.LeaderLabel
	}
	return LeaderMenuEntry{
		ActionID: actionID,
		Key:      key,
		Label:    label,
	}, true
}

// buildLeaderMenuEntries returns grouped menu rows in display order, shared by
// BuildLeaderMenuEntries (browser) and BuildLeaderMenuEntriesForView (per-view menus).
func buildLeaderMenuEntries(keys map[string]string, order []string, actions map[string][]string, column map[string]int) []LeaderMenuEntry {
	if len(keys) == 0 {
		return nil
	}
	var out []LeaderMenuEntry
	for _, group := range order {
		var groupItems []LeaderMenuEntry
		for _, actionID := range actions[group] {
			if ent, ok := leaderMenuEntryForAction(keys, actionID); ok {
				groupItems = append(groupItems, ent)
			}
		}
		if len(groupItems) == 0 {
			continue
		}
		if leaderMenuBottomGroups[group] {
			for i := range groupItems {
				groupItems[i].GroupColumn = i
				groupItems[i].Bottom = true
				out = append(out, groupItems[i])
			}
			continue
		}
		col := column[group]
		out = append(out, LeaderMenuEntry{GroupTitle: group, GroupColumn: col})
		for i := range groupItems {
			groupItems[i].GroupColumn = col
			out = append(out, groupItems[i])
		}
	}
	return out
}

// BuildLeaderMenuEntries returns grouped built-in menu rows in display order.
func BuildLeaderMenuEntries(keys map[string]string) []LeaderMenuEntry {
	return buildLeaderMenuEntries(keys, leaderMenuGroupOrder, leaderMenuGroupActions, leaderMenuGroupColumn)
}

// BuildLeaderMenuEntriesForView returns grouped `:` leader-menu rows for one auxiliary view
// (Compare, Dedup, Jobs, Commands, or Messages), or nil when vm has no per-view menu.
func BuildLeaderMenuEntriesForView(keys map[string]string, vm HelpViews) []LeaderMenuEntry {
	spec, ok := leaderMenuViewSpecs[vm]
	if !ok {
		return nil
	}
	return buildLeaderMenuEntries(keys, spec.order, spec.actions, spec.column)
}

// LeaderMenuEntries returns built-in leader menu rows from the bundle's merged keys.
func (b *Bundle) LeaderMenuEntries() []LeaderMenuEntry {
	if b == nil || len(b.LeaderKey) == 0 {
		return nil
	}
	return BuildLeaderMenuEntries(b.LeaderKey)
}

// LeaderMenuEntriesForView returns per-view `:` leader-menu rows from the bundle's merged keys.
func (b *Bundle) LeaderMenuEntriesForView(vm HelpViews) []LeaderMenuEntry {
	if b == nil || len(b.LeaderKey) == 0 {
		return nil
	}
	return BuildLeaderMenuEntriesForView(b.LeaderKey, vm)
}

// flattenGroupActions flattens a group-title -> action-ID-list table into the set of action IDs.
func flattenGroupActions(actions map[string][]string) map[string]struct{} {
	out := make(map[string]struct{})
	for _, ids := range actions {
		for _, id := range ids {
			out[id] = struct{}{}
		}
	}
	return out
}

// scopedLeaderKeys filters keys down to the action IDs present in scope.
func scopedLeaderKeys(keys map[string]string, scope map[string]struct{}) map[string]string {
	out := make(map[string]string, len(scope))
	for actionID, key := range keys {
		if _, ok := scope[actionID]; ok {
			out[actionID] = key
		}
	}
	return out
}

// validateLeaderKeysPerScope validates leader-menu key uniqueness independently within each
// rendered menu (the browser menu plus every per-view menu) rather than across the whole flat
// action set. Each rendered menu is a closed set — a keypress only resolves against that menu's
// own item list — so the same letter may legally activate different actions in different views
// (e.g. Compare's `c` = Close vs. Dedup's `c` = Collapse) as long as it is unique within any one
// menu.
func validateLeaderKeysPerScope(keys map[string]string) error {
	if err := validateLeaderKeys(scopedLeaderKeys(keys, flattenGroupActions(leaderMenuGroupActions))); err != nil {
		return err
	}
	for _, spec := range leaderMenuViewSpecs {
		if err := validateLeaderKeys(scopedLeaderKeys(keys, flattenGroupActions(spec.actions))); err != nil {
			return err
		}
	}
	return nil
}
