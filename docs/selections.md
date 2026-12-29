# Selections

Press `Insert` or `Space` to select files. Copy, move, delete and other operations act on the selection, or on the cursor entry when nothing is selected. A selection survives directory changes, so you can collect files from several places first.

| Key | Does |
|---|---|
| `Insert`, `Space` | Select or unselect the cursor entry |
| `M-k` | Mark the start; again to select everything up to the cursor |
| `+` | [Select group](#select-and-unselect-group) |
| `-`, `M-u` | Unselect group |
| `*`, `C-i` | Invert the selection |
| `C-u` | Clear the selection |
| `C-s` | Focus the [Selected strip](#selected-strip) |
| `C-M-Insert` | [Stash](#stash) or restore |

The leader menu (`:`) has a Selection group. You can also drag with the [mouse](mouse.md). Range select works in the carousel, [Compare](compare-directories.md) and [Find duplicates](find-duplicates.md) too.

A directory and something inside it cannot both be selected. Adding one removes the other and shows "Removed conflicting selections".

## Select and unselect group

Type a pattern to select every match in the listing. `*.pdf` uses shell patterns; plain text matches any part of the name.

| Option | Choices |
|---|---|
| Match mode | Simple / auto shell (default), Shell patterns, Regular expression |
| Applies to | Both (default), Files, Dirs. Each shows how many entries it would change. |
| File types | Videos, Pictures, Archives, Audio, Documents, from `[filter.types]` |
| Case sensitive | Off by default |

- The pattern starts as a dimmed suggestion from the cursor file, such as `*.stl`. Enter accepts it; typing replaces it.
- File types limit files only; directories match on the pattern alone. With types and no pattern, every file of those types is selected.
- Red input means the pattern is invalid or matches nothing.
- `F5` saves a pattern, `F2` loads one and `F3` recalls recent ones. The [saved patterns](panel-filter.md#saved-patterns-and-history) are shared with the Filter dialog.

The dialog also works in Find results, [Find duplicates](find-duplicates.md) and the paths found in a menu command's output. Find and Find duplicates add "Match whole path".

## Selected strip

When some selected paths are outside the current directory, a strip lists them next to the panel, with a count and total size. Deleted items drop out of it.

`C-s` focuses the strip, and shows it even when everything is local. Then:

| Key | Does |
|---|---|
| typing | Filter the strip |
| `Enter` | Go to the directory of the highlighted path |
| `Insert`, `Delete` | Unselect the row |
| `S-←` / `S-→` | Open the entry in the left / right panel |
| `F7` (`C-M-g` from the panel) | Go to the common parent of everything selected |
| `F2`, `C-p` | Replace the selection with the parent directories |
| `M-t` | Tree view on or off |

**Tree view** groups the paths by folder. `Insert`, `Delete` or `Space` on a folder unselects everything under it, and `Enter` opens it. Expand and collapse with the same keys as the [panel tree view](panels.md#tree-view). Both panels and Find duplicates share the setting.

Copying or moving from several places keeps the directory structure below the common parent. See [File operations](fileoperations.md).

## Stash

Set a selection aside with `C-M-Insert`, and press it again to bring it back. Each panel has one stash, shared by its [tabs](tabs.md); the bottom border shows its count.

If you have both a selection and a stash, `pc` asks whether to replace, merge or drop.

Opening [Compare](compare-directories.md) with a selection offers to stash it, merging it into any existing stash.
