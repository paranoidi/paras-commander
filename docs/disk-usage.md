# Disk usage

Press `M-d` to see where the space goes. `pc` scans the active panel's directory in the background and draws a bar behind each row, relative to the largest entry.

![Disk usage sizes sorted by size](assets/disk-usage.png)

| Key | Does |
|---|---|
| `M-d` | Scan the directory (leader `D`, or the Left/Right menu) |
| `M-Space` | Scan only the directory under the cursor, then move down |
| `C-M-d` | Stop the scan and clear all sizes |

Pressing `M-d` again asks whether to **Rescan** or **Clear**. To see the largest entries first, [sort by size](panels.md#sorting); the panel then sorts again whenever the cursor is idle.

## What is counted

- Totals include hidden files, also when the panel hides them.
- Other mounted filesystems are skipped unless `descend_into_mount_points` is on.
- Directories listed in `~/.goduignore` are skipped and shown dimmed.
- SFTP panels cannot be scanned.
- [Index views](fileindex.md#browsing-the-index) use the sizes in the index. In a [tag view](fileindex.md#browsing-by-tags), a partly shown directory counts only its matching entries.

## Keeping sizes current

Bars return when you come back to a scanned directory. Changes made in `pc` update the sizes without a rescan. Changes made by other programs need a rescan.

Automatic scans pause while a job uses the same volume. `M-d` always runs. See [Background scan throttle](background-scan-throttle.md).

The same sizes appear for [selected directories](selections.md#selected-strip), in the [tree view](panels.md#tree-view), and in the copy and delete dialogs. The panel's top row shows the volume's free and total space.

## Settings

See [`[disk_usage]`](config.md#disk_usage) for sorting and mount points, and [`[adaptive_io]`](config.md#adaptive_io) for scan speed. `pending_marker_delay_ms` in [`[panels]`](config.md#panels) sets when a slow directory shows the working icon.
