# Video thumbnails

The preview of a video shows a grid of frames. The first time takes a moment; after that it comes from a cache. Press `M-H` to make the grids for a whole directory tree in advance.

You need `ffmpeg` and `ffprobe`, and a local panel.

With [quick view](quick-view-preview.md) or the [carousel view](layout.md#carousel-view) on, grids near the cursor are made in the background. When the cursor is on a directory, this includes the videos you land on when you enter it. To turn that part off, set `prefetch_previewed_directory = false` in [`[preview]`](config.md#preview).

## Generate in advance

1. Select files or directories, or select nothing to use the current directory. Subdirectories are always included.
2. Press `M-H` (leader `H`, or Command -> Video thumbnails...). The dialog counts the videos, how many are missing a grid, and the space they need.
3. Choose **Generate**. You do not have to wait for the count to finish.

The work runs as a [job](jobs.md) at low priority. You can cancel it and continue later; finished grids are kept. The Operations panel shows each video, and errors are under Messages.

Hidden and git-ignored files are skipped unless the panel shows them. Other mounted file systems and linked directories are skipped.

**If the job fails with "thumbnail cache is full"**, raise `video_thumb_cache_max_mb` and run it again.

## The cache

| Key in `[preview]` | Default | Meaning |
|---|---|---|
| `video_thumb_cache_max_mb` | `1024` | Largest size in MiB. The least recently used grids are deleted first. |
| `video_thumb_cache_dir` | `""` | Location. Empty means `~/.cache/pc/video-thumbs/` (or under `$XDG_CACHE_HOME`). |

A moved, renamed or copied video keeps its grid, because `pc` recognizes the content from its size and a few samples.

Generate again if you change the grid size (`video_thumb_cols`, `video_thumb_rows`), or browse in a different setup, such as Sixel under tmux.

**If a grid is wrong**, for example one made while the video was still downloading, delete the files in the cache directory.

## Settings

`images` and `prefetch` in [`[preview]`](config.md#preview) must be on, as they are by default. `prefetch_workers` (4) sets how many videos are handled at once. For what is shown with the grid, see [Terminal graphics](graphics.md#video-thumbnails).
