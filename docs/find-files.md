# Find files

Press `C-f` and type to search everything below the active panel's directory. Results appear while the scan runs, nearest first. Press `Enter` to go to the result.

To change to a directory by name, [Jump to directory](navigation.md#jump-to-directory) is quicker.

## Work with results

| Key | Does |
|---|---|
| `Enter` | Open the directory, or show the file in its directory. With marked rows, add them to the panel's selection instead. |
| `S-←` / `S-→` | Open in the left / right panel and keep Find open |
| `F3`, `C-v`, `C-M-v` | View the file |
| `F4`, `M-e` | Edit the file |
| `Insert`, `Space` | Mark or unmark the row |
| `F5`, `C-s` / `S-F5`, `C-M-s` | Mark / unmark all matches |
| `F6`, `C-g` / `S-F6`, `C-M-g` | Mark / unmark by pattern |
| `F2`, `C-p` | Replace the selection with the parent directories of the marked results |
| `M-Insert` | Pin the row |
| `C-f` | [Hide Find](#hide-find-and-return) and keep it |
| `Esc` | Stop and close |

The list shows the best 200 results (`max_results`), but the whole tree is searched and "mark all" marks every match. The marked files' total size is shown above the list. A red query means nothing matches, or the pattern is invalid.

## Limit the search

| Option | Key | Default |
|---|---|---|
| Depth: levels below the start. A digit 1-9 sets it; 0 or Backspace removes it. | `Tab` from the query | no limit |
| Include hidden and git-ignored paths | `M-i` | off |
| Stay on current volume | `M-v` | on |
| Only directories / only files | `M-n` / `M-y` | off |
| Search only from selected directories, when some are selected | `M-s` | on |
| [Advanced criteria](#advanced-criteria) | `M-a` | hidden |

## Match modes

`M-m` changes how the query is read. `M-r` resets the mode and all advanced criteria.

| Mode | Query | Order |
|---|---|---|
| Fuzzy (default) | `^start`, `end$`, `'exact`, `!exclude`; a space means AND, <code>&#124;</code> means OR, `\ ` is a space | best match first |
| Glob | `*`, `?`, `[a-z]` on the name. With a `/` it matches the relative path, and `*` crosses directories (`src/*_test.go`). A plain word finds names containing it. | nearest first |
| Regex | Go regular expression on the name, then on the relative path (`_test\.go$`, `^docs/`) | nearest first |

Case is ignored when `case_insensitive` is on in [`[filter]`](config.md#filter), unless you tick **Case sensitive**.

## Advanced criteria

`M-a` opens the section. A result must meet every field you fill in. A line above the results lists the criteria in effect while the section is closed.

| Field | Keeps | Example |
|---|---|---|
| Modified, Changed, Accessed: `newer` / `older` | entries at or after / before a time | `30m`, `2h`, `3d`, `2w`, `6mo`, `1y`, `1w3d`, `2026-10-01`, `2026-10-01 14:30` |
| Size: `min` / `max` | files of at least / at most this size | `512`, `10k`, `4M`, `1.5G` |
| Owner | entries of this user | name or uid |
| Not mine | entries of anyone else | |
| Exclude | everything else; excluded paths are not scanned | `node_modules, *.o`, `build/*` |
| Kind | any ticked kind: Empty, Symlinks, Broken symlinks, Executables | |
| Types | files of the ticked [types](panel-filter.md) | |

Text fields apply on Enter or when you leave them. A field turns red and is ignored when it cannot be read. Criteria last for the session. Some need file details, so the first use scans again.

## Hide Find and return

`C-f` inside Find hides it with its results and marks. A yellow search icon at the panel's bottom right shows that it is waiting. Press `C-f` on the same panel and directory to return. Elsewhere, `pc` asks whether to **Restore** it or start a **New search here**.

## Settings

See [`[ui.find]`](config.md#uifind). `descend_into_mount_points` in [`[disk_usage]`](config.md#disk_usage) also applies.
