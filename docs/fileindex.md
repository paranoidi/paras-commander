# fileindex

fileindex is a catalogue of your files. After a scan you can find files, tags and copies without reading the disk, even files that are gone.

**To start:** go to a directory and press `M-S` (`Alt+Shift+S`) to [scan](#scan-and-prune) it. The first time, `pc` offers to create the database.

| Question | Use | Key |
|---|---|---|
| Where is it? | [Find in index](#finding-in-the-index) | `M-F` |
| What has changed since the scan? | [Browse with fileindex](#browsing-with-fileindex) | `M-I` |
| What did I have here? | [Browse the index](#browsing-the-index) | `M-B` |
| Do I have this file elsewhere? | [Other copies](#other-copies) | `M-O` |
| Do these files exist elsewhere? | [Copies outside directory](#copies-outside-directory) | `M-D` |
| What would I lose if I deleted this? | [Find unique files](#find-unique-files) | `M-U` |
| What have I tagged? | [Browse by tags](#browsing-by-tags) | `M-G` |

**Answers come from the last scan.** Before you delete anything based on them, [scan and prune](#scan-and-prune) the places you rely on.

## All actions

`<` opens the Fileindex menu, which also explains the icons. Every shortcut is `Alt+Shift` plus a letter.

| Key | Menu | Action |
|---|---|---|
| `M-F` | `f` | [Find in index](#finding-in-the-index) |
| `M-I` | `i` | [Browse with fileindex](#browsing-with-fileindex) on or off |
| `M-B` | `b` | Show this directory in the index; again to return to the disk |
| `M-R` | `r` | Return to the disk |
| `M-G` | `g` | [Browse by tags](#browsing-by-tags) |
| `M-L` | `l` | Tag view: flat list or directory structure |
| `M-T` | `t` | [Edit tags](#tags) |
| `M-M` | `m` | [Manage tags](#managing-tags) |
| `M-S` | `s` | [Scan](#scan-and-prune) the selection or current directory |
| `M-A` | `S` | [Fast scan](#scan-and-prune) |
| `M-P` | `p` | [Prune](#scan-and-prune): remove what is gone from disk |
| `M-E` | `e` | [Report differences](#report-differences) |
| `M-O` | `o` | [Other copies](#other-copies) |
| `M-N` | `n` | [Open copies in tabs](#open-copies-in-tabs) |
| `M-D` | `d` | [Copies outside directory](#copies-outside-directory) |
| `M-U` | `u` | [Find unique files](#find-unique-files) |
| `M-W` | `F` | [Find duplicates within index](find-duplicates.md#duplicates-in-the-fileindex) |

## Scan and prune

| Action | Key | What it does |
|---|---|---|
| **Scan** | `M-S` | Records new and changed files, removes what is gone, then hashes the contents |
| **Fast scan** | `M-A` | The same, but reads only samples of files over 24 KB |
| **Prune** | `M-P` | Only removes what is gone, below the current directory |

They act on the selection (prune does not), and run as [jobs](jobs.md). You can find files by name before hashing is finished. If you cancel, finished work is kept. One fileindex job runs at a time.

After a fast scan, files show as [potential duplicates](find-duplicates.md#duplicates-in-the-fileindex) only. A normal scan later hashes them fully.

While a scan works on an entry, its row shows a scanning icon. With `hash = false` in [`[fileindex]`](config.md#fileindex), a scan does not hash, so copies and duplicates are not known.

A [user menu command](commands.md#updating-the-fileindex) can start a scan when it is done.

### Automatic scan

Set `auto_scan = true` in [`[fileindex]`](config.md#fileindex) to scan an indexed directory when you open it and something has changed. It needs Browse with fileindex, scans at most once per visit, and skips directories over `auto_scan_max_size` (8 GiB).

## Browsing with fileindex

Press `M-I` to see how the disk differs from the index. The panel stays a normal panel, and file operations work on the disk. An icon replaces the git status:

| State | Meaning |
|---|---|
| indexed | Same size and time as in the index |
| changed | Size or time differs |
| not in index | New on disk |
| only in index | Gone from disk: a **ghost row** |
| differs below | Something in this directory is new, changed or missing |
| browser scan depth exceeded | No difference found, but deeper folders were not checked |
| not hashed yet | Indexed without a hash |
| fast hashed | Only a sample is hashed |
| excluded | Skipped by the scan rules |
| tagged | Indexed and tagged |
| scanning, checking | Work is in progress |

When several apply, the most important shows.

**Directories** are checked three levels deep (`browser_scan_max_depth`). To check a directory fully, ask for its [size](disk-usage.md) (`M-Space`), select it, or use [Report differences](#report-differences).

**Ghost rows** open from the index. If the directory is back on disk, `Enter` opens the real one instead and the mode stays on. Opening the row in the other panel or in a new tab there also opens the real directory. Ghost rows can be deleted, which removes them from the index only. You cannot copy, move, view or edit them, or [run commands](commands.md#local-panels-only) on them. In a mixed selection, Delete removes the real files from disk.

**A stamp icon** at the end of a row means that another visible row, in either panel, has the same content. A magenta stamp marks copies of the file under the cursor.

The mode turns off when the panel leaves local directories. To start with it on, set `start_browse_with = true`. Links show the state of the file they point to; links to directories show none.

## Browsing the index

`M-B` shows the current directory as the index recorded it, including files that are gone from disk. The path starts with `fileindex://`. `M-B` or `M-R` returns to the disk.

| In an index view | Effect |
|---|---|
| View, edit, copy out, run, shell | Uses the real file, if it still exists |
| Rename, move, delete | Changes **the index only**. Files on disk stay. |
| Create, copy in, extract into, move out, flatten, links | Not possible |
| [Disk usage](disk-usage.md) | Adds up the sizes in the index |
| [Find duplicates](find-duplicates.md) | Compares stored hashes. Deleting there **does** delete the files from disk. |

Git status and folder colors are not shown.

## Finding in the index

`M-F` searches the whole index as you type. On an index view, `C-f` does the same. `Enter` shows the result on disk, or in the index if it is gone.

The keys are the same as in [Find](find-files.md#work-with-results), including marking, preview, opening in a panel, and hiding the dialog to return later.

Options: Only directories, Only files, Include hidden, and depth. **Advanced** (`M-a`) adds:

- **Search in:** Whole index, Current directory or Selected directories. Setting a depth switches to Current directory.
- **Match:** how the query is read. `M-m` changes it.

`M-r` resets both.

### Terms (default)

Finds file and directory names. All words must match, in any order, ignoring case.

| Query | Finds names |
|---|---|
| `beach 2019` | with both |
| <code>beach &#124; lake</code> | with either |
| `!2019` | without it |
| `^img`, `.jpg$` | that start or end with it |
| `*.jpg`, `report-??` | that match as a whole |
| `"summer beach"` | with exactly this text |

`a | b c` means (a or b) and c.

### Pattern

Plain text finds names that contain it. With `*` or `?`, the whole name must match, such as `report-??.pdf`.

### Boolean

Finds whole words in file names, ignoring case and accents: `(beach OR lake) NOT 2019`. Write `AND`, `OR` and `NOT` in capitals. `holi*` matches the start of a word. Quote text with punctuation: `"report.pdf"`.

## Other copies

`M-O` lists where else the file under the cursor exists. Next to the list, a file panel shows the directory of the highlighted copy.

| Key | Does |
|---|---|
| `Tab` | Move between the list and the panel |
| `Insert`, `Space` / `C-u` | Mark a copy / unmark all |
| `F5` / `F6` | Copy / move to the other file panel |
| `F8` | Delete |
| `Enter`, `F3`, `F4` | Open, view, edit |
| `S-Left` / `S-Right` | Show in the left / right file panel |
| `C-M-Space` | Stacked or side by side |
| `Esc` | Close |

Actions apply to the marked copies, or to the one under the cursor. Set the starting layout with `other_copies_orientation` in [`[ui]`](config.md#ui).

A copy has the same content. JPEGs that differ only in metadata count as copies. If you see a message instead:

| Message | Meaning |
|---|---|
| Not in the index | Scan it first |
| Not fully hashed yet | Run a normal scan |
| Empty file, copies not tracked | All empty files are the same |
| No other copies | The index knows of none |

### Copies tooltip

In Browse with fileindex, or with the Copies column shown, rest the cursor on a file to see its other copies. Turn this off with `tooltips` in [`[ui]`](config.md#ui).

### Open copies in tabs

`M-N` opens each copy's directory in a new [tab](tabs.md) of the other panel. If there are not enough free tabs, none opens.

## Copies outside directory

`M-D` lists the files below the current directory that also exist elsewhere, in the [Find duplicates](find-duplicates.md) view. Use it to see what is safe to delete.

- **Copies are checked on disk** each time the list is made. A file is listed only if a separate copy, unchanged since the last scan, is there. A message says how many files were left out because no copy was found. To see them, use [Find unique files](#find-unique-files).
- Their content is not read again, so a damaged disk is not detected.
- Groups that are entirely inside the directory are not listed; use Find duplicates for those.
- **Deleting removes files from disk** and from the index.
- Folders are not compared as a whole.
- A match with a partly hashed file shows as a potential duplicate.

## Find unique files

`M-U` lists the files that have no copy outside the directory: what you would lose by deleting it. Mark what matters and copy it to a backup.

It checks the current directory, or the selected directories together. A copy in another selected directory does not count as outside. Do not select files and directories at the same time.

The other file panel stays beside the list so that you can choose the destination. Actions apply to the marked files, or to the file or directory under the cursor.

| Key | Does |
|---|---|
| `Insert`, `Space` | Mark a file, or everything in a directory |
| `F5` / `F6` | Copy / move to the other panel |
| `F8` | Delete. **The index knows no other copy.** |
| `M-H` | Fully hash the files that are uncertain |
| `M-S` | Scan the checked directories, then refresh |
| `M-D` | Close and show [where the copies are](#copies-outside-directory) (one directory only) |
| `F3` / `F4` | View / edit |
| `S-Left` / `S-Right` | Show in the left / right panel |
| `M-Insert` | Pin |
| `Tab` | Go to the other panel |
| `C-y` | Refresh and verify the copies again |
| `Esc`, `M-U` | Close, keeping results and marks. `M-U` brings them back. |

**To check a backup:** copy the files, scan the destination and refresh. Files that now have a copy disappear from the list.

**When the list is empty,** the view says why:

| Message | Means |
|---|---|
| No unique files | Every indexed file has a copy elsewhere. The mark before it appears once the copies are found on disk. Directories that are not in the index are named. |
| Not in the index | Nothing is known yet. Press `M-S` to scan. |
| No files to compare | The index has no files here, or only empty ones. |
| Unique files are hidden | Show them with the hidden-files key. |
| No files left in the list | You queued the last ones for a move or delete. Refresh to check again. |

### Are the copies really there?

pc checks. The index may name a copy that was deleted after the last scan, or whose disk is not connected. So each time the list is made, pc looks for the copies on disk. The title shows the progress. Files without a copy on disk then join the list with their own icon.

Before you delete a directory:

1. Press `M-S` to include files added or changed in it since the last scan.
2. Wait for the scan and for "verifying copies" in the title to end.
3. Check that the list shows "No unique files" with the completed mark.

- A copy counts if its size and modification time are the same as when it was scanned. Its content is not read again, so a damaged disk is not detected.
- A hard link, or the same file reached through a symbolic link, does not count as a copy.
- If a backup disk was not connected, connect it and refresh. The index is not changed.
- Reopening the kept list does not check again. Refresh if time has passed.

Files with the "not hashed yet" icon may have a copy; `M-H` finds out. Empty files are not listed. Hidden files are listed until you hide them with the hidden-files key.

## Tags

`M-T` edits the tags of the selection, or of the entry under the cursor. In an empty directory it edits the tags of the directory itself. The first line of the dialog shows what you are tagging. Nothing changes until you press OK.

- **Toggle a tag** with Space or Enter. Type to jump to one. `[-]` means that only some of the entries have it.
- **Add new tags** in the field below, separated by spaces or commas, and press Enter.
- **Recursive** applies your changes to everything in the directory. Only tags you change are applied: to spread a tag the directory already has, remove it first and add it again.

You can tag files that are not indexed yet. A quick scan records them first, reading only samples of large files. Files that the scan rules exclude cannot be tagged.

**Tags follow the content.** A moved, renamed or copied file gets its tags back at the next scan. A tagged directory gets its tags back when a scan or prune finds most of the same files in another place. Very small directories, and directories without files, may not be recognized.

### Managing tags

`M-M` lists every tag with the number of files and directories that have it. Press Enter on a tag, then:

- **Rename** (`R`): one word. You cannot use the name of another tag.
- **Delete** (`D`): removes the tag everywhere. Your files are not touched.

Neither can be undone. Bookmarks and history that use the old name stop working.

## Browsing by tags

1. Press `M-G` and tick one or more tags.
2. Choose **All tags** or **Any tag**.
3. Choose a view and press OK.

| View | Shows |
|---|---|
| **Flat list** | Every match in one list, from all directories |
| Flat list with **Group files by folder** (default) | The folders that hold matching files. Open one to see its matches. |
| **Directory structure** | The directory tree with only the matches |

`M-L` switches between the list and the structure. `M-B` opens the plain index at the entry, and `M-R` opens it on disk.

An entry matches by its own tags. A tagged directory shows everything inside it.

What to know in a tag view:

- **Copying** a folder that is only partly shown copies only the matches.
- **Rename, move and delete** change the index only. They are refused on partly shown folders ("Not tagged itself").
- **Find** and [Jump to directory](navigation.md#jump-to-directory) search the whole index, not only the matches. Find duplicates also covers everything below the directory.
- **In the flat list** there is no current directory, so select something before you scan or edit tags. Prune, Copies outside directory and Find duplicates do not work there.

### Tag paths

You can type a tag view as a path or bookmark it:

| Path | Shows |
|---|---|
| `fileindex(beach&holiday):///home/me` | structure, with **all** the tags |
| <code>fileindex@(beach&#124;holiday):///</code> | flat list, with **any** of the tags |
| `fileindex#(beach):///` | flat list grouped by folder |
| `fileindex@(beach):///home/me/Trip//2019` | inside the row `/home/me/Trip`; `//` marks where the row ends |

Use `&` or `|`, not both. Write a space or any of `% / : ( ) & |` in a tag name as `%XX`; a space is `%20`.

## Columns

Add these in the [Columns dialog](columns.md) (`M-,`). They work on local panels and in index views, and you can sort and filter by them.

| Column | Name | Shows |
|---|---|---|
| Status | `fileindex.status` | How the entry compares with the index |
| Tags | `fileindex.tags` | Its tags |
| Copies | `fileindex.copies` | How many indexed files have this content, including this one. More than 1 and more than 2 are [colored](meta-columns.md#alert-colors). `-` for an empty file. |
| First seen | `fileindex.first-seen` | When it was first indexed at this path |
| Last seen | `fileindex.last-seen` | When a scan last saw it |
| Tree files | `fileindex.tree-files` | Number of indexed files below a directory |
| Hash | `fileindex.hash` | The first 12 digits of the SHA-256 |
| Directory | `fileindex.directory` | The directory it is in |

An index view turns on the [profile](columns.md#profiles) in `default_profile` (`index`: Size and Tags) if the panel has no meta columns. A flat tag view uses `tag-list` instead. Your own columns come back when you leave.

## Report differences

`M-E` lists every difference between the disk and the index below the directory under the cursor, hidden files included. Use it to find out why a directory shows "differs below".

It runs as a job. Quick results open by themselves; for others, select the job and choose **Jobs → Show results**.

| State | Meaning |
|---|---|
| `new` | on disk, not in the index |
| `changed` | size or time differs |
| `missing` | in the index, gone from disk |

`Enter` goes to the path. `Insert` marks paths, and OK then selects them in the panel. `F3`, `F4`, `M-Insert` and `S-Left` / `S-Right` work as in [Find](find-files.md#work-with-results).

## Operations and the index

When you move, rename or delete files in `pc`, the index follows. New and copied files, and changes made by other programs, wait for the next scan. A file moved to another file system also needs a scan there, which brings back its tags.

## Database and configuration

`database` in [`[fileindex]`](config.md#fileindex) sets the location. If it is empty, `pc` uses the one in `~/.config/fileindex/config.ini`, shared with the separate [`fileindex`](https://github.com/paranoidi/fileindex) command. You do not need to install that command.

That `config.ini` also sets which files a scan skips (`exclude_dirs`, `exclude_files` and patterns).

### Creating the database

The first time you use fileindex, `pc` asks whether to create an empty database. **No** changes nothing, and it asks again next time.

### Upgrading the database

A database from an older version must be upgraded, and `pc` asks first. If you answered No, tick any fileindex column in the [Columns dialog](columns.md) and press OK to be asked again. A large index can take minutes; fileindex actions wait until it is done.

A database from a newer version needs a newer `pc`.
