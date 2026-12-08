# Compare directories

Compare shows how two directory trees differ: files that exist on only one side, identical files, files that moved to a different path, and files with different content. Files at the same path are compared byte for byte and the comparison stops at the first difference; files without a partner are hashed with SHA-256, so renamed or relocated copies are recognised. Local directories only.

![Compare results with every class](assets/compare.png)

## Open

`C-M-c` (leader `C`, Command menu, Compare panels) compares the left panel's directory with the right panel's. The directories must not contain one another. It is also reachable from [Find duplicates](find-duplicates.md) (`C-M-c`), where it compares the selected file's directory with the directory under the Copies cursor and returns to the duplicates view on `Esc`. Keys are rebindable in `keybindings.toml` (`[compare]` for the keys below).

## Results

Two columns, one per side, list the path of each file (only the differing part when both roots share a prefix). A status icon and the bottom-border legend say what the row is:

| Class | Meaning |
|---|---|
| Identical | same path and content |
| Relocated | same content, different path; an extra copy within one side is shown against a file with that content on the other side |
| Only on one side | exists in one tree only |
| Content differs | same path, different content |

Files are compared in parallel; the number of concurrent reads adapts to the disk, climbing while throughput improves up to `adaptive_io.max_workers`, and the border shows it next to the hash count (`hash 120/400, 6 workers`). Rows show Pending or Hashing until settled. Same-path files of different size are marked as different without being read. Same-path files of equal size are read side by side, `read_buffer_kib` at a time, and stop at the first differing block, the same check the [conflict rules](jobs.md#verify-both-to-see-if-identical) use. The Hashed count in the border counts both files of a pair. Zero-byte files are hidden by default (`N empty hidden` in the border).

Compare includes hidden files and folders and gitignored files regardless of the panel's hidden-files setting; folders excluded from disk usage are still skipped.

When every file is identical, the bottom border says **All files are identical** instead of describing the row, whichever filters are active. If folders were left out (excluded from disk usage, or unreadable) it says **Compared files are identical, some folders were skipped**. Only files are compared: empty directories, permissions and timestamps do not count.

## Keys

| Key | Action |
|---|---|
| `Left` / `Right`, `Tab` | choose the focused column |
| `Up` / `Down`, `PgUp` / `PgDn` | move through rows |
| `Enter` | go to the file in the browser and close |
| `F3` | Category dialog, show any mix of the classes |
| `C-Left` | show only the Left only category |
| `C-Right` | show only the Right only category |
| `C-Down` | show only the Content diff category (modified files) |
| `C-M-Down` | show only the Relocated category |
| `C-Up` | show all categories, keeping the name filter |
| `S-F3` | reset the filters, including the name filter |
| `M-f` | filter by name, see [Panel filter](panel-filter.md#compare-view) |
| `M-e` | show or hide empty files |
| `M-r` | rescan, keeping cursor and filters |
| `F5` | merge dialog, see [Merge](#merge) |
| `M-n` | choose the focused column's name for a relocated file when merging; press again to drop the choice |
| `F6` | rename the focused column's file, see [Renaming](#renaming) |
| `S-F6` | mass rename the focused column's selection or file, see [Renaming](#renaming) |
| `F8` | delete the focused column's file(s) |
| `Esc` | close the view |

## Selecting in results

Selection acts on the focused column's panel: `Insert` / `Space` toggle the row's path, `M-k` selects a range, `*` inverts, `C-u` clears. `+` and `-` open the category dialog in select or unselect mode, choosing every visible row of the ticked classes (including one-sided classes). Selections persist in the panels after leaving the view and feed copy, move and delete as usual ([Selections](selections.md)).

In the select dialog, `F5` (Save as default) remembers the ticked classes; later select dialogs open with them ticked. "Only this side" and "Only other side" are saved relative to the focused column. The choice is stored as `select_default` under [`[compare]`](config.md#compare) in `config.toml`; the key can be rebound under `[dialog.compare_select]` in `keybindings.toml`.

Because delete in the view acts on the whole panel selection, opening Compare (from the panels or from Find duplicates) while either panel has selected paths first asks what to do with the selection: **Drop** clears it, **Stash** (the default) moves it into each panel's stash (merging with a stash already there) so the stash toggle (`C-M-Insert`) brings it back later, and **Cancel** leaves the selection and does not open Compare. Deleted files drop out of the results without a rescan.

## Renaming

Both commands act on the focused column and are also in the Actions menu.

- **Rename** (`F6`) renames the file under the cursor, even when files are selected. If that file is selected, it stays selected under its new name.
- **Mass rename** (`S-F6`) opens the [Mass rename](mass-rename.md) dialog for that column's selected files, or for the file under the cursor when nothing is selected. The files may be in different directories; each keeps its own directory.

A row with no file on the focused side has nothing to rename. After a rename the view rescans, because a new name changes how a file compares: an identical pair becomes a relocated file, or a file on each side only. Filters and column focus are kept.

In the browser `F6` stays Move. Rebind these keys in the `[compare]` table of `keybindings.toml`.

## Merge

`F5` opens the merge dialog. Pick the destination side (left or right); the other side is the source. Merge acts on the selected rows of either panel, or on every visible row when nothing is selected, and runs as jobs.

- **Transfer**: copy files missing from the destination, and files whose content differs (overwriting asks through the usual [conflict](jobs.md) prompt).
- **Operation**: copy, or move (delete the source after transfer).
- **Relocated files**: a relocated file already exists in the destination under a different path. *Keep destination names* leaves it alone; *Rename to source names* renames the destination's copy to the source's path inside the destination tree (no data is copied, missing directories are created). An extra copy that exists only in the source is copied to the destination under its source path instead, because the destination's matching file also backs another row; an extra copy already in the destination needs nothing.

To decide per file, put the cursor on a relocated row, focus the column whose name should win and press `M-n` (Actions menu, Name from this column). The row's icon turns into an arrow pointing away from the winning column (`→` left name, `←` right name) and the legend says which name merge uses; pressing it again in the same column returns the row to the dialog's choice. Per-file choices override the dialog and survive a refresh.

The preview line counts the files to copy or move and the files to rename.

## Options

`[adaptive_io]` in [config.md](config.md#adaptive_io) sizes the parallel reads. `[compare]` in [config.md](config.md#compare): `read_buffer_kib`, `stay_on_volume_default` (`chunk_bytes` applies to find duplicates only).
