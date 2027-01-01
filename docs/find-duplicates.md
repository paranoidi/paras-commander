# Find duplicates

Press `C-M-f` to find files with identical content below the active panel's directory. In the results, mark copies with `Insert` and press `F8` to delete them. A file whose row turns red would have no copy left.

If directories are selected, `pc` asks whether to search only those.

<video src="assets/find-duplicates.webm" autoplay loop muted playsinline></video>

Find duplicates is also in the Command menu (leader `P`). SFTP is not supported.

## Decide what to delete

| Key | Does |
|---|---|
| `Insert` | Mark the file or folder for deletion |
| `Space`, `C-k` | Keep the file or folder, protecting it from marking |
| `M-k` | Mark a range: once at the start, once at the end |
| `+` / `-` | Mark / unmark [by pattern](selections.md#select-and-unselect-group), including files in collapsed folders |
| `C-s` | Go to the list of marked files |
| `F8` | Delete the marked files |

**Keep a folder** to keep every duplicate in it and mark the other copies. If some groups already keep a copy elsewhere, `pc` asks: **Keep previous** (`Alt+P`, default) leaves those groups alone; **Keep this** (`Alt+T`) moves the keep to this folder.

If deleting would leave directories empty, `pc` offers to remove those too, never above the scanned directory. Cancel deletes nothing.

## Look around

The results are on the left. The right side shows the copies of the file under the cursor, and below them a working file panel of its directory. Related rows are highlighted.

| Key | Does |
|---|---|
| `Tab` / `S-Tab` | Next / previous pane |
| `Enter`, `Right` on a file | Open it in its default application |
| `F3` | Preview |
| `M-x` | Open its folder in the desktop file manager |
| `S-←` / `S-→` | Show it in the left / right file panel |
| typing | Jump to a file by name |
| `M-f` | [Filter](panel-filter.md#find-duplicates-view) by name |
| `M-e` | Show or hide empty files (hidden by default) |
| `C-M-c` | [Compare](compare-directories.md) the directories of the file and its copy |
| `C-←` / `C-→` | Collapse / expand the folder |
| `C-M-←` / `C-M-→` | Collapse / expand all by one level |
| `M-S-←` / `M-S-→` | Collapse / expand all |
| `M-→` / `M-←` | Expand / collapse only the folders with copies of this file (**View: Dirs**) |

The file panel has the usual keys to copy, move, delete, rename and sort. `F5` and `F6` there use the inactive panel from the file browser as the destination. Its selection is separate from the marks.

**Marked files strip.** It lists every marked file with the total size you would free. `Space` or `Insert` unmarks, `Enter` goes to the file in the results, `C-u` unmarks everything and `M-t` switches to a [tree view](selections.md#selected-strip).

## Duplicate directories

In **View: Dirs**, an icon marks a folder whose whole contents also exist in another folder:

- **Exact copy**: names, structure and contents match.
- **Same content** (yellow): contents match but names or layout differ.
- **Skipped items** (red, extra): the folder holds things that were not compared, such as hidden or ignored files, links, unreadable folders or empty subfolders. Check before you delete it.

Put the cursor on such a folder to see its twins in the Copies pane. Marking or keeping a twin there covers everything in it. The bottom border explains the icons on the current row.

A folder that contains only one other folder shares a row with it, such as `photos/2019/raw`. Actions apply to the last folder.

## Leave and return

Results are kept until the next scan or until you quit. `Esc` closes the view and `M-w` (leader `w`) brings it back. Files deleted meanwhile are dropped.

If you run Find duplicates on the same directory again, choose **Show** or **Rescan**. **Refresh** inside the view also rescans.

## How it works

1. Files with a unique size are skipped without being read. Symbolic links are skipped.
2. If a lot of data remains (`hash_confirm_bytes`), `pc` asks before reading it.
3. Files of the same size are compared piece by piece and dropped at the first difference. The rest are confirmed by SHA-256.

`Esc` cancels. Hashes of unchanged files are reused later, also after a restart or cancelled scan. To clear them, delete `~/.cache/pc/dedup-hashes.gob`. Settings: [`[dedup]`](config.md#dedup), [`[compare]`](config.md#compare) and [`[adaptive_io]`](config.md#adaptive_io).

## Duplicates in the fileindex

On a `fileindex://` panel, or with Find duplicates within index (`M-W`) from any local panel, `pc` compares the hashes stored in the [fileindex](fileindex.md) instead of reading the files.

- Each time the list is made, `pc` checks on disk that the duplicates are still there. Files that are gone, or changed since the last scan, are left out, and a message says how many. Rescan to include changed files.
- Contents are not read again, so a damaged disk is not detected.
- Hard links to one file, or one file reached through several paths, are not listed as duplicates of each other.
- Only indexed files with a stored hash are included. Rescan to refresh the index.
- A folder holding a file that is not fully hashed is not shown as a duplicate folder.
- Photos that differ only in their JPEG metadata count as duplicates.
- Deleting a copy deletes the file and its index entry.
- To check whether files exist elsewhere, use [Copies outside directory](fileindex.md#copies-outside-directory).

**Potential duplicates** have a yellow question mark. A [fast scan](fileindex.md#scan-and-prune) read only parts of them, so the contents may still differ, and `pc` warns before deleting any. Press `M-H` (leader `P`) to hash them fully as a job; the results then update and keep your marks.
