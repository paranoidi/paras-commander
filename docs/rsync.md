# Rsync

Press `C-M-s` (leader `S`, or File -> Rsync...) to sync the selection to another directory with `rsync`. Use it instead of Copy to transfer only what changed, mirror a directory or preview a sync. `rsync` must be installed.

1. Select what to sync, or highlight one entry.
2. Press `C-M-s` and choose a mode and destination.
3. Check the command shown at the bottom. A mistake in the fields shows there instead.
4. Press OK. It runs as a [job](jobs.md).

**Try Mirror with Dry run first**, because it deletes files.

## Modes

| Mode | Key | Effect |
|---|---|---|
| **Update** | `M-u` | Copies new and changed files. Deletes nothing. |
| **Mirror** | `M-m` | Also **deletes** destination files that are not in the source |
| **Move** | `M-v` | Deletes each source file after its transfer. Empty source directories stay. |

## Options

| Option | Key | Effect |
|---|---|---|
| **Archive** (on) | `M-a` | Keep permissions, times, owners and symlinks |
| **Checksum compare** | `M-h` | Compare contents instead of size and time. Slower but exact. |
| **Only newer** | `M-n` | Skip files that are newer at the destination |
| **Skip existing** | `M-s` | Never touch existing files |
| **Copy dir contents** | `M-d` | Copy what is in the directory, not the directory itself. Without it, `orchard` synced to `/srv/meadow` becomes `/srv/meadow/orchard`. Directories only. |
| **Compress** | `M-z` | Useful on a slow network |
| **Dry run** | `M-r` | Change nothing; list what would change |
| **Exclude** | | Patterns separated by spaces |
| **Bandwidth limit (KiB/s)** | | Empty for no limit |
| **Extra arguments** | | Any other rsync options; quotes work |

The destination is a directory and is created if needed, but its parent must exist. Add `--mkpath` to the extra arguments to create the whole path. Fill the field as in [Copy and move](fileoperations.md#copy-and-move). Options are remembered until you quit.

## Results

- **Dry run:** choose **Show results** in the jobs view. `>f+++++++++` is a new file and `*deleting` a deletion. To do it for real, run again without Dry run.
- **Errors:** the job shows rsync's reason, and its Messages pane lists the files.
- **Cancel** stops cleanly. **Retry** transfers only what is still missing.
- An rsync job cannot be paused or undone, and does not ask about conflicts.
- Rsync older than 3.1 shows no byte progress or ETA.

## Remote locations

One side can be on an [SFTP](sftp.md) panel. Rsync then makes its own ssh connection using `~/.ssh/config`. It cannot ask for a password, so you need key or agent login and a known host key. Remote paths with spaces may need rsync 3.2.4 or newer. `rsync://` addresses are not supported.
