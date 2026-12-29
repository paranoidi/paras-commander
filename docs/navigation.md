# Navigation

Besides typing paths and pressing Enter, Paras Commander has several ways to get back to places: [navigate to a path](#navigate-to-a-path), directory history, pinned items, bookmarks, [jump to directory](#jump-to-directory), [Find](find-files.md) and a latched panel sync. All dialogs are fuzzy-filtered by typing.

## Navigate to a path

`/` in the file list opens the **Navigate to** dialog instead of starting the quick filter. Its path field starts with `/` and has the usual directory [autocomplete](path-completion.md); `~` expands to your home directory and a relative path is taken from the panel's current directory. Enter (or OK) changes the active panel to that directory; Esc closes the dialog. If the directory does not exist, the panel stays where it was and an error is shown.

## Directory history

| | |
|---|---|
| Back / forward | `M-←` / `M-→` |
| History dialog | `M-h`; Left/Right -> History...; leader `h` |
| Both panels | `F5` inside the dialog |

Each panel tab remembers every directory it visited (most recent first, up to 200); a new [tab](tabs.md) starts with a copy of the history of the tab it was opened from. Back and forward move through that list without adding entries. A directory that no longer exists is skipped and a warning toast says so. Returning to a directory restores the previously highlighted entry.

The dialog lists the target panel's history, without its current directory. `F5` merges both panels (other panel first). Every row has a source prefix (history or zoxide) and rows whose directory has disappeared are shown in the invalid colour with a missing icon. Enter opens the highlighted directory in the panel; `S-←` / `S-→` open it in the left or right panel and keep the dialog open.

If [zoxide](https://github.com/ajeetdsouza/zoxide) is installed, an **Include zoxide** checkbox (`M-i`) appends its ranked directories after the panel history. The initial state is `[history].zoxide` (default on). Without zoxide the checkbox stays disabled. The dialog opens immediately at its final size; zoxide rows and missing-path dimming arrive together a moment later.

## Pinned items

`M-Insert` pins or unpins the file or directory under the cursor; a pinned entry shows a pin icon and the menu bar shows a pin count. The same key pins the highlighted row in the Find, History, Bookmarks, Compare and Duplicates views. `M-n` opens the pinned list.

Pins last for the session and are not saved to disk. A pinned file or directory that gets deleted is unpinned automatically. In the pin dialog Enter opens the entry in the active panel, `Insert` adds it to that panel's [selection](selections.md) or takes it out (selected rows are highlighted), `S-←` / `S-→` open it in a panel and keep the dialog open, `F3` previews it fullscreen and returns to the dialog on close, `F8` unpins and `S-F8` clears all.

## Latched panel sync

`M-y` makes the active panel the driver: moving the cursor onto a directory shows that directory in the other panel. The status line shows ` Sync -> ` or ` <- Sync `. Only one panel drives; pressing `M-y` on the other panel moves the role. Following does not touch the other panel's history. Cursor on a file does nothing.

Sync turns itself off when you use "open directory in other panel" (`M-o`), "open directory in other panel and focus" (`C-M-S-o`), the two "in a new tab" variants (`C-M-o`, `C-M-i`), "open current path in other panel" (`M-i`, `S-↓`), or "open parent directory in other panel" (`S-↑`), when you enable quick view, and when you hide the inactive panel. Turning sync on while the inactive panel is hidden shows it again.

## Bookmarks and the path picker

`M-b` (also `C-g`, `C-e`) opens the bookmarks list. `C-b` adds the current directory under a name you type (empty names are rejected).

Bookmarks are compatible with [fzf-marks](https://github.com/urbainvaes/fzf-marks): marks are read from `[bookmarks].file`, else `$FZF_MARKS_FILE`, else `~/.fzf-marks`, as `name : path` lines, and new marks are appended there. GTK 3 bookmarks (`~/.config/gtk-3.0/bookmarks`) are listed after them, read-only. The Source column shows which one each row came from. `F8` deletes a mark (fzf-marks only). Enter opens in the active panel; `S-←` / `S-→` open in a panel and keep the dialog open.

The same list serves as a **path picker** in path fields (copy and move destinations, flatten, extract, symlink): while such a field is focused, the footer offers All, Bookmarks, History and Pinned. `*` or `|` opens the combined list (bookmarks, the [tabs](tabs.md) of both panels when they have more than one, history and pins; a path that is also a bookmark is listed once, as the bookmark); `M-b`, `M-h` and `M-n` open the single-source ones (in the Rsync dialog `M-h` is the Checksum compare checkbox, so use `*` there for history). Typing a path in these fields has its own [autocomplete](path-completion.md).

## Jump to directory

`M-c` (Left/Right menu "Jump to directory", leader `t`) changes the panel's directory by typing part of its name: fuzzy-type, press Enter, the panel changes to that directory. It is a dialog of its own, separate from [Find](find-files.md): a Find you have hidden stays hidden, untouched, while you jump.

Every Jump to directory scans the disk afresh, so it always shows what is there now. The scan reads only directories, breadth-first: every directory directly under the panel's path first, then the next level down, and so on, so shallow targets show up immediately even in very large trees. With an empty query the list shows the directories in that order. Symbolic links to directories are listed too, but the scan does not follow them further.

Enter changes the panel to the highlighted directory. `S-←` / `S-→` point the left or right panel at it and keep the dialog open. `M-Insert` pins it. `Esc` or `M-c` cancels the scan and closes the dialog.

- **Depth** (the input beside the query): a digit 1-9 limits the scan to that many levels below the panel's path; 0, Backspace or Delete clear it.
- **Include hidden** (`M-i`, default off) adds dot-directories and git-ignored directories.
- **Stay on current volume** (`M-v`, default on) does not descend into other mounted file systems.

On an [index view](fileindex.md) Jump to directory searches the directories the index records instead of the disk, so directories that have gone from disk are found too; it lists nothing until you type, and Enter shows the directory in the index view. In a [tag view](fileindex.md#browsing-by-tags) it searches the index below the panel's directory (the whole index from the flat list), not only the tagged directories, and Enter shows the directory in the plain index.

## Other ways to move

- [Find](find-files.md) (`C-f`): recursive search for files and directories.
- [SFTP](sftp.md) (`M-r`): remote hosts.
- `M-o` / `M-i`: open the highlighted directory, or the current path, in the other panel.
- `C-M-S-o`: open the highlighted directory in the other panel and move focus to it. It needs a terminal that reports extended keys; elsewhere it arrives as `C-M-o`.
- `C-M-o` / `C-M-i`: open the highlighted directory, or the current path, in a new [tab](tabs.md) of the other panel; focus stays where it is. `C-M-i` needs a terminal that reports extended keys; most others send it as `Alt+Tab`, which is not bound.
- `S-↑`: open the parent directory in the other panel, with the cursor on the current directory.
- `S-←` / `S-→`: open the highlighted directory in the panel drawn on that side (left/top or right/bottom), following a panel swap. Pointing at the active panel's own side does nothing.

## Options

[`[history]`](config.md#history), [`[bookmarks]`](config.md#bookmarks), and key-repeat debounce in [`[ui]`](config.md#ui) (Options -> Calibrate Debounce) for smooth cursor-driven sync and previews. All keys are rebindable in `keybindings.toml`.
