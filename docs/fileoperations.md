# File operations

Select files, press a key, confirm. The operation works on the selection, or on the highlighted entry when nothing is selected, and runs as a background [job](jobs.md).

| Operation | Key |
|---|---|
| [Copy](#copy-and-move) | `F5`, `C-c` |
| [Move](#copy-and-move) | `F6`, `C-t`, `C-m` ¹ |
| [Rename](#rename) | `S-F6`, `C-r` |
| [Duplicate](#duplicate) | `S-F5` |
| [New directory](#mkdir) | `F7`, `C-n`, `C-M-m` ¹ |
| New directory, opened in the other panel | `S-F7` |
| [Delete](#delete) | `F8`, `Delete` |
| [Symlink](#symlink) | `C-l` |
| Hard link | File menu |
| [Flatten](#flatten) / [Unflatten](#unflatten) | `C-z` / `C-M-z` |
| [Extract archive](archives.md#extract) | `C-x` |
| [Rsync](rsync.md) | `C-M-s` |

¹ Only in terminals with extended keys, such as kitty, WezTerm, foot or xterm.

All except Duplicate and "New directory, opened" are also in the File menu. In any dialog, `M-o` is OK and `Esc` is Cancel. Links, chmod and chown work only on local files. To undo, see [Undoing a job](jobs.md#undoing-a-job).

If you do not have permission, `pc` offers to retry [as root](elevation.md).

## Copy and move

The destination starts as the other panel's directory. The matching panel is outlined, in a warning color for a move.

Ways to fill the destination:

- Type a path, with [completion](path-completion.md). `~` is your home; a relative path starts from the active panel's directory.
- `S-←` / `S-→`: the left / right panel's directory.
- `C-1` to `C-9`: that [tab](tabs.md) of the inactive panel.
- `*`: pick from bookmarks, tabs, history and pins.

| Option | Key | Effect |
|---|---|---|
| Preserve permissions, Preserve timestamps | `M-r`, `M-t` | Copy only |
| Dereference symlinks | `M-d` | Copy only, local only: copy what a link points to |
| Flatten into destination | `M-i` | Put every item directly in the destination. Otherwise the structure below the sources' common parent is kept. |
| Advanced | `M-a` | Set [conflict rules](jobs.md#file-conflicts) in advance |

The Advanced screen also has **Add paused** (`M-a`), which queues the job without starting it, and for a move **Remove empty directories** (`M-r`), which removes emptied source directories without asking.

Copying one item onto itself asks for a new name. A directory cannot be copied into itself.

### When names collide

- **File over file:** `pc` asks, in the jobs view or a dialog. See [File conflicts](jobs.md#file-conflicts).
- **Moving a directory onto a directory:** they are merged. You are asked only about the files that collide. Skipped items stay in the source.
- **File against directory:** neither ever replaces the other. You can rename, skip or cancel. "Overwrite all" does not apply here.

### Empty directories after a move or delete

`pc` offers to remove directories that became empty, up to the one the panel showed. Only empty directories are removed. Turn the question off with `remove_dangling_directories`.

## Duplicate

Copies one file or directory in the same place under a new name, prefilled with the next free number such as `notes.txt.1`. **Focus after duplicate** moves the cursor to the copy.

## Rename

Renames within the same directory. With a selection, the same keys open [Mass rename](mass-rename.md).

| Key | Does |
|---|---|
| `F2` | Sanitize: remove awkward characters |
| `F3` | Slugify: lowercase with hyphens |
| `F4` | Encoding: repair a name in a legacy Japanese encoding, when one is detected |
| `M-a` | Focus after rename |
| `M-p` | For a directory: also open it in the other panel |

A warning appears if the name starts or ends with a space.

## Mkdir

The name starts from the highlighted entry. With a selection you can choose **Create**, **Create and copy** or **Create and move**, which put the selected items in the new directory.

With two or more selected items, `F7` in the name field fills in the words their names share: `foo.bar.S01E01.mkv` and `foo.bar.S01E02.mkv` give `foo.bar`.

## Delete

The dialog lists the entries and their total size. Answer with `M-y` or `M-n`. **Deleted files cannot be restored.**

Delete jobs start at once, unless a running transfer uses the same paths. To delete without asking, set `confirm_delete = false`.

## Symlink

Enter the link's target and path. Hard link works the same way.

## Flatten

Moves the files out of the selected directories into one directory. The selection must contain only directories.

- **Recursive** takes files from all levels, not only the first.
- **Remove empty directories** cleans up afterwards.
- The destination is created if needed, but its parent must exist.

## Unflatten

Moves each selected file into a new directory named after it, without asking first:

```
orchard.jpg      ->  orchard/orchard.jpg
orchard.txt      ->  orchard/orchard.txt
harbor.tar.gz    ->  harbor.tar/harbor.tar.gz
```

- Nothing moves if the selection has a directory or a file without an extension (`README`, `.bashrc`).
- An existing directory with that name is used.
- It cannot be undone, and is not available on `fileindex://` panels.

## Speed and safety

By default a file counts as done only when it is on the disk, not just in memory. A move deletes the source only after that, so a power cut or a pulled USB drive cannot cost you both copies. Midnight Commander and yazi do not wait for the disk.

A local copy uses the fastest method available:

1. **Clone**: instant on btrfs, XFS and ZFS when supported (`cow_file_cloning`).
2. **Copy in the kernel** (`copy_file_range`).
3. **Read and write** (`copy_buffer_kib`, `sparse_file_copy`).

A move on the same filesystem is an instant rename. Otherwise it is a copy followed by a delete.

To change the balance, set these in [`[operations]`](config.md#operations):

| Setting | Effect |
|---|---|
| `sync_after_each_file = false` | Faster, but a finished job may still have data in memory |
| `sync_at_job_end = true` | With the above: write everything to disk once, at the end |
| `sync_min_file_kib` | Do not wait for files smaller than this |
| `sync_write_behind_mib` | Write to disk every N MiB (default 64), so that the speed shown is the real disk speed. Raise it if a USB drive is slow; `0` writes once per file. |

On a ZFS dataset with `sync=disabled`, these waits have no effect.
