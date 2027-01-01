# Quick view and file preview

Press `F3` to view the highlighted file on the whole screen, or `S-F3` to preview each file in the other panel as you move.

| Preview | Key |
|---|---|
| [Fullscreen preview](#fullscreen-preview-f3) | `F3`, `C-M-v` |
| [Quick view](#quick-view) | `S-F3`, `C-v` |
| [Carousel view](#carousel-view) | `M-v` |
| [Preview settings](#settings) | `M-F3` |

From the command line: `pc <file>`, `pc -qp <path>` and `pc --carousel`.

![Quick view showing a git diff](assets/quick-view.png)

## Quick view

Press `S-F3` to preview the highlighted file or directory in the other panel as you move. Press it again to turn it off; the other panel's own directory and selection come back. The preview shows as an extra [tab](tabs.md#quick-view-tab).

- `C-k` / `C-j` scroll the preview by page while you stay in the file list.
- Each panel has its own quick view. Turn it on in both, and the preview always shows what your cursor is on.
- `Tab` moves to the other panel and pauses the quick view of the panel you leave. Go back to resume.
- `S-Tab` hides the other panel and pauses quick view. Press `S-Tab` again, or `S-F3`, to bring the preview back.
- During a copy or move into the other panel's directory, that panel shows its files instead of the preview.
- Turning on [panel sync](navigation.md#latched-panel-sync) turns quick view off in both panels. Zoom has no effect while a preview shows.
- Empty files are not previewed; use `F3`.

## Fullscreen preview (F3)

| Key | Does |
|---|---|
| Arrows, `j` / `k` | Scroll a line |
| `Space`, `PgDn` / `PgUp`, `C-f` / `C-b` | Scroll a page |
| `C-d` / `C-u` | Scroll half a page |
| `Home` / `End`, `g` / `G` | Start / end |
| `/` | [Search](#search) |
| `C-M-j` / `C-M-k` | Next / previous change in a git diff |
| `F4` | Edit |
| `F5` | Reload the file |
| `F6` | Switch between the raw file and the diff or rendered Markdown |
| `F9` | Choose the syntax colors |
| `:` | Menu with all of these, and delete |
| `Esc`, `q`, `h` | Close |

### Search

Press `/`, type and press Enter. Upper and lower case do not matter. `n` and `N` go to the next and previous match; while you type, `Down` and `Up` do. The scrollbar marks where the matches are. Images cannot be searched.

## What you see

| File | Preview |
|---|---|
| Text and code | With syntax colors. Large files open at once; colors may appear a moment later. |
| Markdown | Rendered. `F6` shows the source. |
| File with uncommitted git changes | The diff, with the whole file visible. `F6` shows the file. |
| Image | The picture with size and camera data. See [Terminal graphics](graphics.md). |
| Video | A grid of frames and details. See [Video thumbnails](video-thumbnails.md). |
| Audio | Details only |
| Archive | A tree of its contents. See [Archives](archives.md). |
| Directory | Its listing, in quick view and the carousel |
| Other binary file | A short message |

Text that is not UTF-8 is read as Windows-1252. Formats such as `.psd` need ImageMagick (`magick` or `convert`). Audio and video need `ffprobe`, and video frames need `ffmpeg`.

## Carousel view

`M-v` shows the parent directory, the current directory and a preview of the highlighted item in three columns. You work in the center column; the side columns are read-only. `C-k` / `C-j` scroll the preview by page. Tree view is not available. See [Layout](layout.md#carousel-view).

## External preview commands

Use your own program for some files:

```toml
[[preview.commands]]
when = ["t d"]
command = "eza --tree --level=2 %f"
```

`pc` tries the rules from the top. If a command fails, the next rule is tried, and finally the built-in preview. `%f` is the file and `%w` the width. See [Predicates](predicates.md) for `when`.

Commands that print Sixel or Kitty graphics, such as `chafa`, show as images.

To replace the built-in text preview completely, set `mode = "external"` and `command` (default `bat`) in `[preview]`.

## Settings

`M-F3` (Options -> Preview settings) sets the image protocol and how much image and video information to show. `F5` there detects what your terminal supports.

- **Syntax colors:** `style` in [`[preview]`](config.md#preview). Add your own Chroma styles to `~/.config/pc/themes/preview/*.xml`. See [Themes](themes.md#preview-syntax-highlighting-themes).
- **Line numbers:** `line_numbers`.
- **Slow while a key is held:** run Options -> Calibrate Debounce.
- **Everything else:** [`[preview]`](config.md#preview).
