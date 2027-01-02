# Terminal image previews

Images show in the preview without setup in Kitty, Ghostty, WezTerm and terminals that support Sixel. In tmux you must [allow passthrough](#required-tmux-configuration).

If images do not show or look wrong, go to [Troubleshooting](#troubleshooting).

## Supported terminals

| Terminal | Outside tmux | Inside tmux |
|---|---|---|
| **Kitty**, **Ghostty** | Kitty | Kitty |
| **WezTerm** | Kitty | Kitty; [confirm placeholders](#confirming-kitty-unicode-placeholders-under-tmux) for exact placement |
| Others with Sixel, such as foot | Sixel | Sixel |
| Others with neither, such as Alacritty | [Überzug++](#überzug) | Überzug++ |

## Required tmux configuration

Add this to `~/.tmux.conf`:

```tmux
set -g allow-passthrough on
set -ga update-environment TERM
set -ga update-environment TERM_PROGRAM
```

With Kitty placeholders, `pc` sets this option to `all` for its own pane while it runs, so that tmux does not lose parts of an image. It restores your value on exit.

Then reload it and check:

```sh
tmux source-file ~/.tmux.conf
tmux show-options -g | grep allow-passthrough    # allow-passthrough on
```

### Large Sixel images

tmux 3.5a and older drop Sixel images over about 1 MB. `pc` shrinks them, or shows `too large for tmux`. With tmux 3.6 or newer, raise the limit instead (older versions report an error for this line):

```tmux
set -g input-buffer-size 10485760
```

### Sixel images that disappear

If tmux does not know that your terminal supports Sixel, add it:

```tmux
set -as terminal-features ',your-terminal:sixel'
```

### Confirming Kitty Unicode placeholders under tmux

In tmux, an image can sometimes land in the top left corner or vanish. Placeholders prevent this. `pc` always uses them in Kitty and Ghostty. Only some WezTerm builds support them, so you must confirm it. Until you do, an "M-F3" hint shows on the preview's border.

1. Check that your WezTerm build supports Kitty Unicode placeholders (`U=1`).
2. Open an image in tmux and press `M-F3`.
3. Tick **Kitty placeholder supported** and press OK.
4. Switch tmux windows and back, to check that the image stays in place.

If you see scrambled colored text, your build does not support them. Untick the box.

## Troubleshooting

| Problem | Do this |
|---|---|
| No images | Press `M-F3`, then `F5` to detect what the terminal supports. Check that `images = true`. |
| No images in tmux | [Allow passthrough](#required-tmux-configuration) |
| Image in the wrong place in tmux | [Confirm placeholders](#confirming-kitty-unicode-placeholders-under-tmux) |
| Image flashes and disappears in tmux | [Raise the limit](#large-sixel-images) or [declare Sixel](#sixel-images-that-disappear) |
| Scrambled colored text | Untick **Kitty placeholder supported** in `M-F3` |
| You forced a protocol | Set `image_protocol` back to `"auto"` |

## Settings

In [`[preview]`](config.md#preview):

| Key | Default | Meaning |
|---|---|---|
| `images` | `true` | `false` shows only text details |
| `image_protocol` | `"auto"` | `"auto"`, `"kitty"`, `"sixel"` or `"ueberzug"`. Use `"auto"` unless detection is wrong. |
| `terminal_sixel`, `terminal_kitty`, `terminal_kitty_placeholder` | `"auto"` | What your terminal supports: `"yes"`, `"no"` or `"auto"`. Set these in the `M-F3` dialog. |
| `image_metadata` | `"essentials"` | [Details below the image](#image-metadata) |

With `"auto"`, `pc` uses Kitty in Kitty, Ghostty and WezTerm, also inside tmux. Elsewhere it uses Überzug++ if available, and otherwise Sixel. A `"yes"` or `"no"` in the `terminal_*` keys overrides the guess.

## Image metadata

| `image_metadata` | Shows |
|---|---|
| `"off"` | Image only |
| `"basic"` | Format, dimensions, file size, camera and date |
| `"essentials"` | Also lens, aperture, shutter speed, ISO, focal length and GPS position |
| `"full"` | Also software, 35 mm focal length, exposure compensation, flash, exposure program and white balance |

Camera data is read from JPEG, TIFF, PNG and WebP. Rotated photos show upright; the dimensions are those stored in the file.

## Video thumbnails

A video shows a grid of frames (2×2) with its details below: size, duration, video stream, subtitles and audio tracks. A track without a language shows `UND`.

`Subtitles (ext):` lists separate subtitle files next to the video or in `Subs/` or `Subtitles/`. The language comes from the file name, such as `Example.Movie.2015.en.srt`.

Set the grid with `video_thumb_cols` and `video_thumb_rows`, and hide the details with `video_metadata = false`. With `images = false`, only the details show. To prepare many videos at once, see [Video thumbnails](video-thumbnails.md).

## Überzug++

For terminals without Kitty or Sixel, [Überzug++](https://github.com/jstkdng/ueberzugpp) draws the image in a window on top of the terminal.

1. Install `ueberzugpp` so that it is on your `PATH`.
2. Use an X11 session, or Wayland with Niri, Sway, Hyprland or Wayfire.

`pc` then uses it by itself, unless you have confirmed Sixel. To force it, choose it in `M-F3`. It works in tmux. The image hides while a menu, dialog, editor or shell is open.
