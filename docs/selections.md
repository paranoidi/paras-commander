# Selections

A panel keeps a set of selected paths. File operations (copy, move, delete, run for each, and so on) act on the selection, or on the cursor entry when nothing is selected. Selections survive directory changes, so you can collect files from several places before one operation.

## Selecting

| Key | Action |
|---|---|
| `Insert` / `Space` | Toggle the cursor entry |
| `+` | Select group dialog |
| `-` / `M-u` | Unselect group dialog |
| `*` / `C-i` | Invert the selection |
| `M-k` | First press sets the start, second press selects everything between it and the cursor |
| `C-u` | Clear the selection |

All are rebindable in `keybindings.toml`. Leader menu (`:`) Selection group: `k` range, `g` group, `i` invert, `U` clear. While a range start is pending, its row shows a marker, the cursor row turns yellow and the rows in between are tinted. With [mouse support](mouse.md) on, dragging with the left button selects a range too, or unselects one when the row you started on is already selected. Range select also works in the carousel, [Compare](compare-directories.md) and [Find duplicates](find-duplicates.md).

Selecting a directory and one of its descendants cannot both stay selected: adding one removes the other and shows "Removed conflicting selections".

## Select and unselect group

The dialog has the same mode radios and type checkboxes as the [panel Filter](panel-filter.md): Simple / auto shell (the default: substring, or a shell pattern once it contains `*` or `?`), Shell patterns, Regular expression; Videos, Pictures, Archives, Audio, Documents (from `[filter.types]`); Files, Dirs, Both; Case sensitive. Option letters match Filter. Matching is on the file name. There is no Invert.

The Both, Files and Dirs options decide what can be selected: Both (the default) selects files and directories alike; Files selects only files, so `*` marks every file and leaves the directories alone; Dirs selects only directories.

The pattern opens prefilled with the extension of the file under the cursor (e.g. `*.stl`), shown dimmed: Enter uses it, typing replaces it, editing keys keep it. Directories and files without an extension open empty.

Each of the Both / Files / Dirs radios shows a live count of the files and folders that choosing it would newly select (or unselect), whichever scope is chosen now. The input turns red when the pattern is invalid or matches nothing. With Dirs the type checkboxes are disabled. Types narrow files only, so directories are selected by the pattern alone. An empty pattern with types checked selects every file of those types; an empty pattern and no types selects nothing. The dialog also works inside Find results (with "Match whole path"), in the [Find duplicates](find-duplicates.md) results (marking duplicates, also with "Match whole path") and on the paths detected in a user-menu output dialog.

Patterns can be saved and loaded (`F5` / `F2`) and recalled from the session history (`F3`), sharing the saved list with the Filter dialog. See [Saved patterns and history](panel-filter.md#saved-patterns-and-history).

## Selected strip

When selected paths lie outside the current directory, a Selected strip lists them, sorted by path, under (or beside) the panel with paths relative to the common root; a path whose relative form would climb up further than its full path shows as the full path (`~` for home). A bottom-border label shows `N item(s) (size)`; sizes of selected directories are computed in the background (see [Disk usage](disk-usage.md)), and an icon on the strip's border marks a selection that spans several locations.

| Key | Action |
|---|---|
| `C-s` | Focus the strip (shows it even when everything is local) |
| `C-M-g` (`F7` in strip) | Change to the common root of the selection |
| `Enter` (in strip) | Go to the directory containing the highlighted path |
| `Insert` / `Delete` (in strip) | Unselect the row |
| typing (in strip) | Fuzzy filter the strip |
| `F2` / `C-p` (in strip) | Replace the selection with the parent directories |
| `M-t` (in strip) | Toggle tree view (also `t` in the strip's `:` menu) |
| `S-→` (in strip) | Open the entry under the cursor in the panel drawn on the right (bottom); when that is the inactive panel, the active panel and strip focus stay |
| `S-←` (in strip) | Open the entry under the cursor in the panel drawn on the left (top); when that is the active panel this is the same as `Enter` |

**Tree view:** `M-t` in the focused strip (the footer shows it as "Tree", and as "Flat" while the tree is shown) lists the selections as a folder tree instead of one path per row. A folder that holds only another folder is merged with it, so a single selected `foo/bar/asdf/file.txt` shows as the folder `foo/bar/asdf` with `file.txt` under it; folders with several entries or with files stay as they are, and a selected directory is a plain entry. The mode is shared by both panels and by the [find duplicates](find-duplicates.md) strip. In tree view, `Insert`, `Delete` or `Space` on a folder row unselects everything under that folder, and `Enter` on it opens that folder in the panel. `C-←` / `C-→` (the same keys as the main file list's tree view) collapse or expand the folder under the cursor; `C-←` on a file or a collapsed folder moves to its parent folder. `C-M-←` / `C-M-→` collapse or expand every folder by one level, and `M-S-←` / `M-S-→` collapse or expand them all, the same keys as the main file list's tree view.

Copying or moving a multi-location selection shows every source in the transfer dialog and keeps the directory structure below the common root ([File operations](fileoperations.md)). Selected items deleted in the background drop out of the selection.

## Stash

Each panel has one stash slot, shared by all its [tabs](tabs.md). `C-M-Insert`:

- selection and empty stash: save the selection and clear it;
- no selection and a stash: restore it;
- both: a dialog offers Replace, Merge, Drop stash, Drop all or Cancel.

Opening [Compare](compare-directories.md) with a selection offers to stash it; a panel that already has a stash gets the selection merged into it.

A stash count appears on the panel's bottom border.
