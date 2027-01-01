# Panel tabs

Press `C-2` to open a second tab in the active panel, and `C-1` to go back. Each panel has up to nine tabs. They last for the session.

| Action | Default key |
|---|---|
| Show tab 1 to 9; an empty slot opens as a copy of the current tab | `C-1` to `C-9` |
| Next / previous tab | `Alt+Shift+PgDn` / `Alt+Shift+PgUp` |
| Close the tab | `C-w` |
| Move the tab to slot 1 to 9 of the other panel | `C-M-1` to `C-M-9` |
| Open the highlighted directory in a new tab of the other panel | `C-t`, `C-Enter`, `C-M-o` |
| Open the current path in a new tab of the other panel | `C-M-i` |

Close tab is also in the Command menu, and opening a directory in a new tab is leader `T`. With the [mouse](mouse.md), click a tab to show it, or middle click a directory to open it in a new tab of the other panel. If the keys do nothing, see [Terminal support](#terminal-support).

## How tabs behave

- **Slots keep their numbers.** Closing tab 2 does not renumber tab 3. The last remaining tab returns to slot 1.
- **Closing** shows the nearest lower tab, or else the next higher one. `C-w` is ignored while you type a quick filter.
- **Moving** also moves the focus. A tab already in the target slot moves to the other panel's lowest free slot. If there is none, nothing changes.
- **Opening in the other panel** keeps the focus where it is and turns panel sync off.
- **A deleted directory** moves its tab up to the nearest parent that still exists, and a warning tells you where it went. This also happens when another program deletes the directory. SFTP tabs are not checked.
- **In a dialog's path field**, `C-1` to `C-9` insert the directory of that tab of the inactive panel, and `*` lists the tabs of both panels. If the directory was deleted, the field stays as it is and a warning appears.
- **Tabs work only in the file browser**, not in views such as Jobs or Compare.

[Open copies in tabs](fileindex.md#open-copies-in-tabs) fills the inactive panel's free slots with other copies of a file.

## What a tab keeps

| Own to each tab | Shared |
|---|---|
| Directory, cursor, scroll position, history | Hidden-file setting, scroll settings |
| Sort order, [filter](panel-filter.md), tree and carousel view | [Stash](selections.md#stash), pins |
| [Columns](columns.md), browse with fileindex | Zoom, split orientation |
| [Selection](selections.md) | Panel sync, quick view |

A new tab copies the current one, without its selection and quick filter. Use the stash to carry a selection between tabs. Switching to a tab reloads its directory.

## Tab bar

A row of tabs appears above a panel that has more than one tab or shows quick view:

```
◢ 1 projects ◣ ◢ 2 docs ◣ ◢ 5 / ◣
```

Each tab shows its number and directory name. A [tag view](fileindex.md#browsing-by-tags) shows its tags instead: `beach|holiday` for the flat list, `beach&holiday /summer` for the directory structure. When space runs out, names are shortened first, then dropped, and last tabs are left out; the active tab always stays.

To show only numbers, set `tab_labels = false` in [`[ui]`](config.md#ui). Colors are under `[panel.tab]` in the [theme](themes.md).

### Quick view tab

While [quick view](quick-view-preview.md#quick-view) is on, the preview is an extra tab with a green picture icon (`Q` without Nerd Font icons) and the previewed name:

```
◢ 1 projects ◣ ◢  readme.md ◣
```

The numbered tab in bold is the one files are copied or moved to. When you move into that panel, quick view pauses and its tab shrinks to a dim icon; click it to resume. The tab keys do not reach this tab.

A theme sets the bold style with `covered` in `[panel.tab]` and the icon with `quick_view` in `[icons.panel.tab]`.

### Tab shape

The theme sets the ends of each tab. Spaces in them are padding inside the tab.

```toml
# Slanted (default)
[icons.panel.tab]
start = "\ue0ba "
end = " \ue0b8"

# Pill
# start = "\ue0b6 "
# end = " \ue0b4"

# Square
# start = " "
# end = " "
```

Without Nerd Font icons, or when a tab color has no background, the ends are plain spaces.

## Terminal support

`C-1` to `C-9` and `C-M-1` to `C-M-9` need a terminal with extended keys, such as xterm or WezTerm. `pc` turns the mode on itself. In tmux, add this to `tmux.conf`:

```
set -g extended-keys on
```

Other terminals send different keys (`C-3` arrives as `Esc`), so bind other chords in [`keybindings.toml`](keybindings.md). `C-Enter` also needs extended keys and arrives as Enter without them; use `C-t`. Rebind also when:

- the terminal uses Shift+PgUp and Shift+PgDn for scrollback, or
- the terminal sends `C-w` for Ctrl+Backspace, which would close a tab.
