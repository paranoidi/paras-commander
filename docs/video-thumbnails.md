# Video thumbnails

The preview of a video shows a grid of frames made with ffmpeg. The first time that takes a moment; the finished grid is kept in a cache on disk, so the next preview is immediate. You can also generate the grids of a whole directory tree ahead of time.

How a grid looks in the preview, and what is shown with it, is described in [Terminal graphics](graphics.md#video-thumbnails).

## Generating ahead of time

Press `M-V` (`Alt+Shift+V`), or use **Command -> Video thumbnails...** or leader `T`. It works on the selected files and directories, or on the active panel's directory when nothing is selected, and always includes all subdirectories.

A dialog opens and counts while it searches:

- **Videos**: how many were found.
- **Already cached**: how many of them have a thumbnail already.
- **To generate**: how many are missing, with an estimate of the space they need.
- **Cache**: how full the cache is. A warning appears when the cache is too small for all the missing thumbnails.

**Generate** queues a background job, also while the search is still running: the job then finishes the search first. **Cancel** or `Esc` stops the search and changes nothing.

The first search of a large collection takes a while, because it reads a little of every video to recognize it (see [The cache](#the-cache)), several at once. Later searches are much faster.

The search follows the panel's hidden-files setting: with hidden files off, dot files and git-ignored files are left out (a directory you selected yourself is not). It does not enter other mounted file systems or symlinked directories.

## The job

The job is listed in the [jobs view](jobs.md) with its progress and can be canceled there. It handles several videos at once (`prefetch_workers` in `[preview]`, default 4, the same setting the previews use to prepare nearby files), at low CPU and disk priority, next to any copies and moves that are running. Thumbnails finished before a cancel are kept, so running it again continues where it stopped.

- The Details panel shows the job's two steps. **Find videos** finishes the search, with the number of videos found so far and the directory being searched. **Generate thumbnails** starts when the search is done, and counts towards the total found; videos that already have a thumbnail count as done.
- The Operations panel shows every video being worked on with the running icon, and lists each one as it is finished, like a copy does: green when its thumbnail was generated, yellow when it was already cached, red with the reason when ffmpeg could not read it. A video that fails does not stop the job; the full error output of ffprobe or ffmpeg is in the job's Messages panel.
- The job fails with "thumbnail cache is full" when the thumbnails of the videos it covers fill the cache, because each new one would push out another. Raise `video_thumb_cache_max_mb` and run it again.

## The cache

| Key in `[preview]` | Default | Meaning |
|---|---|---|
| `video_thumb_cache_max_mb` | `1024` | Size cap in MiB. The least recently used thumbnails are deleted to make room |
| `video_thumb_cache_dir` | `""` | Where it is. Empty means `$XDG_CACHE_HOME/pc/video-thumbs/`, normally `~/.cache/pc/video-thumbs/` |

A thumbnail belongs to the content of a video, not to its path: a video that is moved, renamed or copied keeps its thumbnail, and copies share one. The content is recognized by the file size and five small samples spread over the file (80 KiB in all), which are read the first time a video is seen. The search remembers them on disk, in `fingerprints.gob` in the cache directory, so searching again reads only videos that are new or whose size or modification time changed. A change that touches none of the samples and keeps the size goes unnoticed. This can happen with a download that reserves its full size up front: a thumbnail made while it is incomplete may stay after it finishes. Delete the files in the cache directory to start over.

Another grid size (`video_thumb_cols`, `video_thumb_rows`) or resolution needs a new thumbnail. The resolution differs between Sixel under tmux and other setups: generate in the terminal setup you browse in.

## Requirements

- `ffmpeg` and `ffprobe` on `PATH`.
- `images` and `prefetch` enabled in `[preview]` (both are by default).
- A local panel; SFTP and `fileindex://` panels are refused.
