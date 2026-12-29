# Archives

Press `F3` on an archive to see what is in it, and `C-x` to extract it.

Both use command-line tools that you install yourself. If one is missing, a message names it.

| Format | Tool | List | Extract |
|---|---|---|---|
| `.tar`, `.tar.gz`, `.tgz`, `.tar.bz2`, `.tbz2`, `.tar.xz`, `.tar.zst` | `tar` | yes | yes |
| `.zip`, `.jar` | `unzip` | yes | yes |
| `.7z` | `7z`, `7za` or `7zz` | yes | yes |
| `.rar` | `unrar` | yes | yes |
| `.gz`, `.bz2`, `.xz`, `.Z` (one file each) | `gzip`, `bzip2`, `xz`, `uncompress` | no | yes |

## Archive preview

The contents show as a tree in the fullscreen preview, [quick view](quick-view-preview.md) and the carousel. A very long list ends with `[listing truncated]`.

## Extract

1. Highlight an archive, or select several.
2. Press `C-x` (leader `x`, or File -> Extract).
3. Check the destination. It starts as the other panel's directory; `*` opens the [path picker](navigation.md#bookmarks-and-the-path-picker).
4. Press OK. A [job](jobs.md) starts, and its **Output** panel shows what the tool prints.

| Option | Key | Effect |
|---|---|---|
| Extract as directory (on) | `M-e` | Puts `foo.tar.gz` in its own directory `foo` |
| Remove archive afterwards (off) | `M-r` | Deletes each archive once all are done. An archive is kept if anything failed, was skipped or could not be confirmed. Only the selected parts of a multi-part archive are deleted. |

**Existing files are kept**, not overwritten. For single-file formats (`.gz` and similar), and when extracting to a remote host, `pc` asks as for any [conflict](jobs.md#file-conflicts).

**Passwords:** `pc` asks when a zip, jar, 7z or rar archive needs one, and tries the same password on the rest of the batch. Cancel skips that archive. A zip password is visible to other local users in the process list while the archive extracts.

**Remote files:** archives and destinations can be on [SFTP](sftp.md). `pc` copies through a local temporary directory, which needs enough free space.
