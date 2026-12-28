package ui

import (
	"github.com/paranoidi/paras-commander/internal/primitive"
)

// LeaderMenuItem is one row in the bottom leader menu (group title or action shortcut).
type LeaderMenuItem struct {
	GroupTitle  string // non-empty = group header row (built-in leader menu)
	GroupColumn int    // macro column 0..2 for grouped menu; ignored for F2 user menu
	Key         rune   // pinned activation letter, or 0 for auto-assignment
	Label       string
	Bottom      bool   // drawn in the single bottom row, in macro column GroupColumn (grouped menu)
	Disabled    bool   // drawn dimmed (still activatable)
	DirectKey   string // compact global binding, e.g. "C-s"; built-in leader menu only
}

// LeaderMenuKind says which menu the leader-menu strip is showing.
type LeaderMenuKind int

const (
	LeaderMenuBuiltin     LeaderMenuKind = iota // app.leader-menu, per-view and find menus
	LeaderMenuUser                              // app.user-menu (menu.toml)
	LeaderMenuCopy                              // app.copy-menu
	LeaderMenuPreview                           // preview.menu (ui.ViewFilePreview only)
	LeaderMenuGitFilter                         // panel.git-filter-menu
	LeaderMenuFolderColor                       // panel.folder-color-menu
	LeaderMenuFileIndex                         // fileindex.menu
)

// LeaderMenuState is the renderable bottom function menu strip.
type LeaderMenuState struct {
	Open    bool
	Kind    LeaderMenuKind
	CopyGit bool // with LeaderMenuCopy: the "Relative to git root" submenu
	Items   []LeaderMenuItem
	Legend  []primitive.LegendItem // optional; drawn below the items, wrapped; clicks on it do nothing
	Hover   LeaderMenuHover        // the entry under the mouse pointer (set by App each render)
}

// LeaderMenuHover is the leader menu entry under the mouse pointer, where a click would run it:
// Action is its action index (as LeaderMenuActionAt reports). The zero value is no hover.
type LeaderMenuHover struct {
	Active bool
	Action int
}
