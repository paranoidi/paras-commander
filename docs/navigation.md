# Navigation

Choose the way that fits what you know about the place:

| You want | Use | Key |
|---|---|---|
| A path you can type | [Navigate to a path](#navigate-to-a-path) | `/` |
| A directory below this one, by part of its name | [Jump to directory](#jump-to-directory) | `M-c` |
| Where you were before | [Directory history](#directory-history) | `M-←` / `M-→`, `M-h` |
| A place for this session | [Pinned items](#pinned-items) | `M-n` |
| A place you saved | [Bookmarks](#bookmarks-and-the-path-picker) | `M-b` |
| A file, by name or content | [Find files](find-files.md) | `C-f` |
| A remote host | [SFTP](sftp.md) | `M-r` |
| The other panel to follow this one | [Panel sync](#latched-panel-sync) | `M-y` |

Typing filters the list in every dialog. In the list dialogs, `S-←` / `S-→` open the highlighted entry in the left or right panel and keep the dialog open.

## Navigate to a path

Press `/`, type a path and press Enter. `~` is your home directory; a relative path starts from the panel's directory. The field has [autocomplete](path-completion.md). If the directory does not exist, the panel stays where it was.

## Jump to directory

Press `M-c` (leader `t`, or the Left/Right menu), type part of a directory name and press Enter.

The disk is scanned afresh each time, nearest levels first, so close directories show up at once even in very large trees. Links to directories are listed but not followed.

| Option | Effect |
|---|---|
| Depth (beside the query) | A digit 1-9 limits how many levels down to scan. 0, Backspace or Delete removes the limit. |
| Include hidden (`M-i`, off) | Adds dot-directories and git-ignored directories. |
| Stay on current volume (`M-v`, on) | Skips other mounted file systems. |

`M-Insert` pins the highlighted directory. `Esc` or `M-c` closes the dialog.

On an [index view](fileindex.md) it searches the directories in the index instead of the disk, so it also finds ones that are gone. It lists nothing until you type. In a [tag view](fileindex.md#browsing-by-tags) it searches the whole index below the panel's directory, not only tagged directories, and opens the result in the plain index.

## Directory history

`M-←` and `M-→` go back and forward. `M-h` (leader `h`) opens the list.

Each [tab](tabs.md) remembers up to 200 directories. Returning to a directory puts the cursor back where it was. Directories that no longer exist are skipped, and marked in the list.

In the dialog:

- `F5` adds the other panel's history.
- **Include zoxide** (`M-i`) adds directories from [zoxide](https://github.com/ajeetdsouza/zoxide) when it is installed. Its default is `zoxide` in [`[history]`](config.md#history).

## Pinned items

`M-Insert` pins or unpins the entry under the cursor, also in the Find, History, Bookmarks, Compare and Duplicates views. `M-n` opens the list. Pins last for the session, and a deleted file is unpinned automatically.

| Key in the list | Does |
|---|---|
| `Enter` | Open in the active panel |
| `Insert` | Add to or remove from the panel's [selection](selections.md) |
| `F3` | Preview |
| `F8` / `S-F8` | Unpin / unpin all |

## Bookmarks and the path picker

`M-b` (also `C-g`, `C-e`) opens the bookmarks. `C-b` saves the current directory under a name you type. `F8` in the list deletes a bookmark.

Bookmarks are shared with [fzf-marks](https://github.com/urbainvaes/fzf-marks). The file is the first of these that is set: `file` in [`[bookmarks]`](config.md#bookmarks), `$FZF_MARKS_FILE`, `~/.fzf-marks`. GTK 3 bookmarks are listed too, read-only.

**Path picker.** In a dialog's path field, such as a copy destination, press `*` or `|` to pick from bookmarks, open tabs, history and pins. `M-b`, `M-h` and `M-n` open one source only. In the Rsync dialog `M-h` is a checkbox, so use `*` for history.

## Latched panel sync

Press `M-y` to make the other panel show each directory you move the cursor onto. The status line shows ` Sync -> ` or ` <- Sync `. Press `M-y` in the other panel to swap roles. The other panel's history is not affected.

Sync turns off when you open a directory in the other panel or turn on quick view. It pauses while the inactive panel is hidden (`S-Tab`) and catches up when you show it. Turning sync on while the inactive panel is hidden shows it again.

## Open in the other panel

| Key | Opens | Focus |
|---|---|---|
| `M-o` | the highlighted directory | stays |
| `C-M-S-o` | the highlighted directory | moves |
| `M-i`, `S-↓` | the current directory | stays |
| `S-↑` | the parent directory | stays |
| `C-t`, `C-Enter`, `C-M-o` | the highlighted directory, in a new [tab](tabs.md) (also leader `T`, or middle click) | stays |
| `C-M-i` | the current directory, in a new tab | stays |

`S-←` / `S-→` open the highlighted directory in the panel on that side, and do nothing toward the active panel's own side.

`C-Enter`, `C-M-S-o` and `C-M-i` need a terminal that reports extended keys. Elsewhere `C-Enter` acts as Enter, `C-M-S-o` acts as `C-M-o`, and `C-M-i` arrives as `Alt+Tab`, which is not bound.
