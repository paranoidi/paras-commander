# Panels

A panel lists one directory. Type to jump to a name, press `Enter` to open it, and use these keys to change the view:

| Key | Does |
|---|---|
| `M-,` | Choose [columns](columns.md) |
| `M-s` | [Sort](#sorting) |
| `M-.` | Show or hide [hidden and ignored files](#hidden-and-ignored-files) |
| `M-g` | [Git](#git) menu |
| `C-y` | Reload, and recalculate [meta columns](meta-columns.md) |

![Panel with git status column](assets/panels.png)

See also [Layout](layout.md), [Navigation](navigation.md), [Selections](selections.md) and [Disk usage](disk-usage.md).

## Opening files

| Key | Does |
|---|---|
| `Enter` | Enter a directory or open the file, or all selected files |
| `Right` | The same, but always only the entry under the cursor |
| `F3` | [Preview](quick-view-preview.md) |
| `F4`, `M-e` | Edit in `$EDITOR` |

- **Executables** run when `run_executables_on_enter` is on. Output goes to the Commands view, or the program runs in the background if it matches `panels.execute_rules` (AppImages by default).
- **Other files** open in the desktop's default application when `open_files_externally` is on. Without `xdg-open` they open in the preview.
- **Selected files** open together when the cursor is on a file and they share a default application; otherwise an error shows and nothing opens. Selected directories are skipped. `pc` asks first for more than 5 files.

## Quick filter

Type letters to move the cursor to the best match. All rows stay visible by default. To hide the rest, turn on **Quick filter hides non-matching rows** in Options -> Configuration, or set `hide_unmatched = true` in [`[filter]`](config.md#filter). Esc restores the full listing and keeps the cursor on the same entry.

For patterns and file types, use the [panel filter](panel-filter.md).

## Sorting

`M-s` (leader `s`) opens the Sort dialog: name, extension, size, modified time or an active [meta column](meta-columns.md), plus reverse and directories first. The header arrow marks the sorted column and points toward larger values.

Set the startup order with `default_sort`, `sort_reverse` and `directories_first`.

## Hidden and ignored files

`M-.` (leader `.`) shows or hides dotfiles and git-ignored files in both panels. Set `respect_gitignore = false` to hide only dotfiles. A "Gitignore" label on the bottom border shows when ignore rules apply.

Hiding affects only the listing. Copy, move, delete and scans always include hidden files.

## Tree view

Choose Tree view from the Left/Right menu; it has no default key. It cannot be combined with the carousel.

| Key | Does |
|---|---|
| `C-→` / `C-←` | Expand / collapse. Again on an open directory expands one more level; on a file or closed directory `C-←` goes to the parent. |
| `C-M-→` / `C-M-←` | Expand / collapse everything by one level |
| `M-S-→` / `M-S-←` | Expand / collapse everything fully |
| `M-↑` / `M-↓` | Previous / next sibling directory |

Expanding everything stops at a depth or row limit. Open directories are remembered for the session. If restoring them takes longer than `tree_restore_timeout_ms` (1500 ms), the slow ones stay collapsed and a message says so.

## Git

Inside a local git repository, two cells before each name show its status: staged first, then unstaged. A directory summarizes its contents.

| Letter | Meaning | Letter | Meaning |
|---|---|---|---|
| `N` | new or untracked | `T` | type change |
| `M` | modified | `I` | ignored |
| `D` | deleted | `U` | conflicted |
| `R` | renamed | `-` | unchanged, or still loading |

| To | Use |
|---|---|
| Stage / unstage the selection or cursor entry | `M-+` / `M--` |
| Show only staged, unstaged, tracked or untracked files | `M-g`, then the filter letter |
| Untrack: remove from git, keep on disk | `M-g`, then `R` |
| Commit staged changes in your editor | `M-g`, Commit |
| Push / pull | `M-g`, then `P` / `p` |
| See the changes in a file | `F3` or quick view; `C-M-j` / `C-M-k` jump between changes |

Push and pull run in the background and cannot ask for a password, so set up an SSH agent or credential helper. A git filter ends when you leave the repository.

## Marks and counts

After a name you may see:

- **New file:** created by the last copy, move or flatten here. Older batches are dimmer. Cleared when you leave or refresh.
- **Open folder:** the other panel shows this directory.
- **Name match:** the other panel has an entry with the same name (`other_panel_match_marks`).
- **Job, queued, pinned or no permission.** A broken link has a red link icon instead.

The bottom border counts the files and folders shown. Turn this off with **Show file and folder counts** in Options -> Configuration (`panel_entry_counts` in [`[ui]`](config.md#ui)). On a narrow panel the count is the first thing dropped.

After a copy or move, the other panel's cursor goes to the first new entry unless you have moved it (`focus_other_panel_after_transfer` in [`[operations]`](config.md#operations)).

## Long names

A name that does not fit is shortened by whole words, from the middle. The extension stays, and words with digits are never abbreviated. A different shade marks each cut.

```
Garden.Lantern.Whisper.2019.Pebble.Draft.odt
Garden.Lantern.Whisper…Pebble.Draft.odt
Garden.Lantern…Draft.odt
Garden…Draft.odt
Garden….odt
```

## Staying current

Panels update by themselves and keep your cursor, selection and scroll position. `C-y` forces a reload. While a slow directory loads, the old listing stays and the target row shows a working icon.

### Directory watching

On Linux, changes in a local directory show within a fraction of a second. Turn this off with `[panels] watch_directories = false`.

A periodic refresh covers what watching cannot see: other machines' changes on NFS or SMB mounts, SFTP, `fileindex://` panels, and parts of very large trees. It runs every `refresh_interval_ms` (2500; `0` turns it off), and less often for slow directories.
