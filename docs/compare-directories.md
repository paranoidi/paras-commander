# Compare directories

Press `C-M-c` (leader `C`, or the Command menu) to compare the left panel's directory with the right panel's. You see which files are missing, moved, different or identical, and can then merge the two sides.

Both directories must be local, and neither may contain the other. If files are selected, `pc` first asks whether to drop or [stash](selections.md#stash) the selection.

![Compare results with every class](assets/compare.png)

## Results

Each side has a column. An icon and the bottom border say what a row is:

| Class | Meaning |
|---|---|
| Identical | same path and content |
| Relocated | same content, different path. An extra copy on one side is shown against a match on the other. |
| Only on one side | exists in one tree only |
| Content differs | same path, different content |

Hidden and git-ignored files are always included. Folders excluded from [disk usage](disk-usage.md) are skipped, and the bottom border says so. Empty directories, permissions and timestamps are not compared. Empty files are hidden until you press `M-e`.

## Keys

**Move and show**

| Key | Does |
|---|---|
| `Left` / `Right`, `Tab` | Choose the column that actions apply to |
| `Enter` | Go to the file in the browser |
| `F3` | Choose which classes to show |
| `C-Left` / `C-Right` | Show only files missing from the other side: left only / right only |
| `C-Down` / `C-M-Down` | Show only different content / only relocated |
| `C-Up` | Show all classes |
| `S-F3` | Reset all filters |
| `M-f` | [Filter by name](panel-filter.md#compare-view) |
| `M-r` | Compare again |
| `Esc` | Close |

**Act on files in the chosen column**

| Key | Does |
|---|---|
| `Insert`, `Space` | Select the file |
| `M-k`, `*`, `C-u` | Select a range, invert, clear |
| `+` / `-` | Select / unselect whole classes. `F5` there saves the ticked classes as the default. |
| `F5` | [Merge](#merge) |
| `F6` / `S-F6` | [Rename](#renaming) / mass rename |
| `F8` | Delete |

The selection stays in the panels after you close the view.

## Merge

`F5` copies or moves files from one side to the other. It acts on the selected rows, or on every visible row when nothing is selected, and runs as jobs.

1. Pick the destination side.
2. Choose copy or move. Move deletes the source after the transfer.
3. Choose what to do with relocated files: **Keep destination names**, or **Rename to source names** in the destination.
4. Check the preview line and press OK.

Missing and different files are transferred. Overwriting asks as for any [conflict](jobs.md#file-conflicts). With "Rename to source names", an extra copy that exists only in the source is copied to the destination.

To choose the name for one relocated file, select the column with the right name and press `M-n`. An arrow points away from the winning name. Press `M-n` again to undo the choice.

## Renaming

`F6` renames the file under the cursor. `S-F6` opens [Mass rename](mass-rename.md) for the column's selected files, or for the cursor file. Both compare again afterwards, because a new name can change a file's class.

## How it works

Files at the same path are compared byte by byte up to the first difference. Files without a partner are matched by SHA-256. Reads run in parallel, and the border shows progress.

Settings: [`[compare]`](config.md#compare) and [`[adaptive_io]`](config.md#adaptive_io).
