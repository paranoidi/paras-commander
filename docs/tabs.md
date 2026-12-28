# Panel tabs

Each file panel has up to nine tabs, so one panel can hold several directories at once. With a single tab and no quick view nothing extra is shown; the panel simply occupies slot 1.

| Action | Default key |
|---|---|
| Switch to tab 1 to 9, or open that slot as a copy of the current tab | `C-1` to `C-9` |
| Move the active tab to slot 1 to 9 of the other panel | `C-M-1` to `C-M-9` |
| Show the next / previous tab of the panel | `Alt+Shift+PgDn` / `Alt+Shift+PgUp` |
| Close the active tab | `C-w` |
| Open the highlighted directory in a new tab of the other panel | `C-M-o` |
| Open the current path in a new tab of the other panel | `C-M-i` |

All of these act on the active panel. Close tab is also in the Command menu. All keys are rebindable in `keybindings.toml` ([Keybindings](keybindings.md)); run `pc --config-stub` for the action names.

- **Switching.** A key whose slot is in use shows that tab. A key whose slot is empty opens a new tab there, a copy of the current one, and shows it. The key of the current slot does nothing.
- **Cycling.** Next and Previous tab show the next or previous used slot, skipping empty ones and wrapping around from the last tab to the first and back. With a single tab they show "No other tab". Some terminals intercept Shift+PgUp and Shift+PgDn for scrollback; if the tab keys do nothing, rebind them in `keybindings.toml`.
- **Closing.** The nearest lower used slot is shown, else the next higher one. Slots are not renumbered, so tabs 1 and 5 can exist with nothing between; once a single tab is left it goes back to slot 1. Closing the only tab shows "No other tab". While you type a [quick filter](panel-filter.md) `C-w` is ignored; a tab key cancels the filter first, then switches.
- **Moving.** The move keys take the active tab out of the active panel and put it in that slot of the other panel, which shows it and gets the focus. The active panel shows the tab Close would. A tab already in the target slot of the other panel (shown or not) moves to its lowest free slot and a message names both slots. The moved tab keeps its directory, cursor, sort, columns and the rest of what a tab keeps; hidden-file visibility and the other shared settings follow the other panel. With a single tab ("No other tab") or when the other panel has no free slot for the displaced tab ("No free tab in the other panel") nothing changes.
- **Opening in the other panel.** The two open-in-new-tab keys put the directory in the lowest free slot of the other panel and show it there; focus stays on the active panel and latched sync turns off. With no free slot "No free tab in the other panel" is shown and nothing changes.
- **Deleted directories.** When the directory of a tab is deleted, the tab closes and a message names it; the nearest remaining tab is shown as with Close. A panel's only tab instead goes to the nearest parent that still exists. Tabs on remote (SFTP) directories are not checked.
- **Mouse.** A left click on a tab focuses that panel and switches to it ([Mouse](mouse.md)).
- **In dialogs.** In a path field of the copy, move, flatten, extract, rsync, symlink, hard link and Navigate to dialogs a tab key inserts the directory of that tab of the inactive panel, the one the operation targets. While such a dialog is open that panel's tab numbers keep their color instead of being dimmed, and when the destination is the directory a panel shows, that panel's tab takes the color of its highlighted title. `*` lists the tabs of both panels. If the panel has no such tab the text stays as it is and a warning says so.
- **Copies.** [Open copies in tabs](fileindex.md#open-copies-in-tabs) fills free slots of the inactive panel with the other copies of the file under the cursor.
- **Both panels.** The panels have separate tabs. Opening, switching and closing tabs affects the active panel only.
- **Session only.** Tabs are not saved; `pc` starts with one tab per panel.
- **Views.** Tabs exist in the file browser. In the jobs, messages, compare and other views the tab keys do nothing.

## What a tab keeps

A new tab copies the current one, then the two diverge. Each tab has its own:

- directory, cursor and scroll position, and navigation history
- sort order, entry filter ([Panel filter](panel-filter.md)), tree view and carousel view
- browse with fileindex, file columns and meta columns ([Columns](columns.md))
- selection and pending range select (a new tab starts with neither, and without the quick filter)

These are shared by all tabs of a panel (or by the whole program): hidden-file visibility and scroll settings, the selection stash (so a stash can carry a selection from one tab to another, see [Selections](selections.md)), pins, zoom, split orientation, latched sync and quick view.

Switching to a tab re-reads its directory, so a tab always shows the current contents. If a directory was still loading when you left the tab, it loads again when you return.

## Tab bar

When a panel has more than one tab, or shows [quick view](quick-view-preview.md#quick-view), a row of tabs appears above its frame:

```
◢ 1 projects ◣ ◢ 2 docs ◣ ◢ 5 / ◣
```

The slanted ends are Nerd Font glyphs (drawn here with similar plain triangles); without Nerd Font icons the tabs are square, ` 1 projects   2 docs   5 / `.

- **Side by side:** one row between the menu bar and the panels, shown whenever a visible panel has a tab bar. The tabs of each panel sit over its own column, and both panels move down one row so their frames stay aligned.
- **Stacked:** the row sits directly above each panel that has one.
- A tab is a start cap, its slot number and, with `tab_labels` on, its directory name (`/` at the root), and an end cap. The tab of a [tag view](fileindex.md) shows the database icon (with Nerd Font icons) and the tags it filters on, `beach|holiday` in the flat list and `beach&holiday /summer` in the directory structure, where the last directory follows the tags after a `/`. The active tab is highlighted. A click anywhere on a tab, caps included, selects it.
- When the labels do not fit, the longest are cut from the right with `…` until they share one width. Below four cells a label is dropped and only the numbers remain. If the numbers with their caps do not fit, the tabs become square (` 1 `); if even those do not fit, the tabs after the last one that fits are left out. The active tab always stays.

`tab_labels` in [`[ui]`](config.md#ui) turns the labels off. Colors are in the `[panel.tab]` theme section ([Themes](themes.md)).

### Quick view tab

While quick view is on, the panel showing the preview has one more tab after the numbered ones. In place of a number it has a green picture icon (`Q` without Nerd Font icons), followed by the name of the previewed directory or file:

```
◢ 1 projects ◣ ◢  readme.md ◣
```

The preview tab is highlighted while the preview is shown, and the numbered tab it covers, the one files are copied or moved to, stands out from the other tabs in bold. A theme sets that style with `covered` in `[panel.tab]`. When you move into that panel, quick view pauses, the panel's own tab is highlighted and the preview tab stays; a click on it returns to the other panel and shows the preview again. A theme sets the icon with `quick_view` in `[icons.panel.tab]`. It is not one of the nine tabs: the tab keys do not reach it, and it goes away when quick view is turned off.

### Tab shape

The caps come from the theme's `[icons.panel.tab]` `start` and `end`. Their spaces are part of the tab, so they are also its padding. The default theme draws slanted tabs; a theme can change that:

```toml
# Slanted (default): lower-right and lower-left triangles
[icons.panel.tab]
start = "\ue0ba "
end = " \ue0b8"

# Pill: half circles
# start = "\ue0b6 "
# end = " \ue0b4"

# Square
# start = " "
# end = " "
```

A cap glyph is drawn in the tab's own background color on the gap between tabs, so the tab's colors need no extra keys; the spaces in a cap keep the tab's colors. A tab color without a background of its own gets a blank instead of the glyph. With `use_nerdfont_icons = false` in [`[ui]`](config.md#ui) the caps are plain spaces.

## Terminal support

`C-1` to `C-9` and `C-M-1` to `C-M-9` are not control characters, so a terminal only reports them when it speaks an extended keyboard protocol. `pc` requests xterm's modifyOtherKeys mode itself at startup, so they work in xterm, WezTerm and other terminals that implement it, and in tmux once extended keys are allowed:

```
set -g extended-keys on
```

Terminals without extended keys send other keys for these chords (for example `C-2` arrives as `C-Space` and `C-3` as `Esc`), so the tab keys cannot work there; bind other chords in `keybindings.toml`. `C-w` is a plain control character and works everywhere, but some terminal setups map Ctrl+Backspace to it, which would close a tab in the file list.
