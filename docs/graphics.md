# Terminal image previews

Paras Commander can show inline image previews in quick view, fullscreen (F3), and
carousel. Images are drawn with **Sixel**, the **Kitty graphics protocol**, or an
**Überzug++** overlay window, depending on your terminal and configuration.

See [Quick view and file preview](quick-view-preview.md) for the preview features themselves.

This page covers what you need for previews to work reliably — especially under
**tmux**.

## Enable images

In `config.toml`:

```toml
[preview]
images = true
image_protocol = "auto"   # recommended: "auto", "sixel", "kitty", or "ueberzug"
```

| Key | Default | Meaning |
|---|---|---|
| `images` | `true` | When `false`, image files show format / dimensions / size text only. |
| `image_protocol` | `"auto"` | Which graphics protocol to use (see below). |
| `terminal_sixel` / `terminal_kitty` / `terminal_kitty_placeholder` | `"auto"` | Tri-state (`"auto"`/`"yes"`/`"no"`) user confirmations for graphics capabilities detection can't always answer on its own — set via the **M-F3** Preview settings dialog (also reachable from the top menu: **Options → Preview settings**), not by hand. **F5** in that dialog writes detected radios as `"yes"` and undetected as `"auto"` from a fresh best-guess (same environment/tmux introspection `image_protocol = "auto"` itself uses) without touching the Active protocol radios and never writes `"no"`; it never guesses `terminal_kitty_placeholder` for anything but Kitty/Ghostty, since that's precisely the capability this dialog exists to let you confirm by hand. `terminal_kitty_placeholder` is the WezTerm-under-tmux case; see [Confirming Kitty Unicode placeholders under tmux](#confirming-kitty-unicode-placeholders-under-tmux) below. |

Leave `image_protocol` at `"auto"` unless you have a reason to force a protocol.
Forcing `"kitty"` on a terminal that only speaks Sixel (or that lacks Kitty Unicode
placeholders under tmux) often produces missing or misplaced images.

## Supported terminals

| Terminal | Outside tmux | Inside tmux (with config below) |
|---|---|---|
| **Kitty** | Kitty protocol, cursor-relative | Kitty protocol, Unicode placeholders (always trusted) |
| **Ghostty** | Kitty protocol, cursor-relative | Kitty protocol, Unicode placeholders (always trusted) |
| **WezTerm** | Kitty protocol, cursor-relative | Kitty protocol, cursor-relative by default; Unicode placeholders once confirmed via the M-F3 Preview settings dialog (see below) |
| Other Sixel-capable terminals (e.g. foot, many iTerm2 builds) | Sixel | Sixel, native if tmux recognizes the terminal as sixel-capable, else passthrough |

With `image_protocol = "auto"`:

- Outside tmux: Kitty/Ghostty/WezTerm are detected from `TERM_PROGRAM` / `TERM`;
  everything else uses Sixel.
- Inside tmux: those env vars no longer describe the real terminal (`TERM` is
  typically `tmux-256color`, and tmux sets `TERM_PROGRAM` to `tmux`). Paras Commander
  asks tmux for `#{client_termtype}` instead and picks Kitty when that looks like
  Kitty, Ghostty, or WezTerm; otherwise Sixel.
- Kitty protocol under tmux still needs a *separate* check to decide **how** to send
  it: Unicode placeholders (race-free) for a confirmed placeholder-capable terminal, or
  cursor-relative-via-passthrough otherwise. Kitty and Ghostty are always trusted for
  this; other terminals (WezTerm included) are trusted only once confirmed via
  `terminal_kitty_placeholder` (see next section). Whenever a capability is still
  unconfirmed and detection can't settle it either, a hint appears at the bottom-left
  of the preview panel's border — press **M-F3** to open the Preview settings dialog and confirm it.

## Required tmux configuration

tmux does not understand the Kitty graphics protocol at all — Kitty images are always
forwarded to the outer terminal with tmux **DCS passthrough**. Without passthrough
enabled, Kitty escape sequences are dropped or mishandled and Kitty previews will not
work.

Sixel is different: when tmux reports (via `#{client_termfeatures}`) that the
currently attached outer terminal supports sixel — true for WezTerm out of the box,
since tmux ships WezTerm in its built-in terminal-features database, so this applies
whenever `image_protocol = "sixel"` is forced or the attached terminal isn't
Kitty-capable at all — Paras Commander sends Sixel **unwrapped**. tmux parses it
natively, keeps track of the image, and
redraws it itself after every tmux-side screen invalidate (status line tick, window
switch, etc.), which is more robust than passthrough: a passthrough-wrapped image is
invisible to tmux, so tmux's own next full-screen redraw paints over it and it never
comes back. When tmux doesn't report sixel support for the attached terminal, Sixel
falls back to passthrough like Kitty.

Add to `~/.tmux.conf`:

```tmux
# Forward Kitty/Sixel graphics to the outer terminal (off by default).
set -g allow-passthrough on

# Keep client TERM / TERM_PROGRAM available in the session environment.
set -ga update-environment TERM
set -ga update-environment TERM_PROGRAM
```

Reload the config (or restart the tmux server) after editing:

```sh
tmux source-file ~/.tmux.conf
```

Confirm passthrough is on for the running server:

```sh
tmux show-options -g | grep allow-passthrough
```

You should see `allow-passthrough on`.

### Confirming Kitty Unicode placeholders under tmux

Under tmux, Kitty-protocol images normally use **cursor-relative placement**: Paras
Commander moves the cursor, then writes the image right after. tmux only forwards the
outer terminal's real cursor position on its own redraw cycle, so this has a known,
unfixed race — the image can occasionally land at `0,0` or vanish.

Kitty and Ghostty avoid this entirely: they support an alternative **Unicode
placeholder** mode (ordinary colored text cells that reference the image), which goes
through tmux's normal redraw pipeline instead and has no position race. Paras Commander
always uses it for Kitty/Ghostty.

WezTerm can support Unicode placeholders too, but only in specific builds — it's not a
guarantee for "WezTerm" as a name, and `#{client_termtype}` can't tell a
placeholder-capable build from an older/stock one that will only render garbage
diacritic glyphs if placeholder mode is forced on it. So Paras Commander does **not**
assume WezTerm (or any terminal beyond Kitty/Ghostty) supports placeholders by default.
While unconfirmed, an "M-F3" hint appears at the bottom-left of the preview panel's
border (plain border color, no highlight) whenever an image preview is shown; confirm it
explicitly once you've verified your attached build actually supports it:

1. Confirm support in your WezTerm build (check your WezTerm release notes/changelog
   for Kitty Unicode-placeholder / `U=1` virtual placement support, or test it with
   `kitten icat` directly against WezTerm under tmux).
2. Open an image preview under tmux, press **M-F3** to open the Preview settings
   dialog, and check **Kitty placeholder supported**, then OK.
   This sets `[preview].terminal_kitty_placeholder = "yes"` in memory and persists it
   to `config.toml` immediately — no restart needed.
3. Confirm it renders and repositions cleanly (resize the pane, switch windows and
   back).

If images render as scrambled colored text instead of a picture, your attached WezTerm
build doesn't actually support placeholders — reopen the M-F3 Preview settings dialog and uncheck
**Kitty placeholder supported** again.

### Optional: large Sixel previews (tmux 3.6+)

tmux versions through **3.5a** have a hardcoded ~1 MB limit on a single escape
sequence. Oversized Sixel payloads are **silently discarded** (images may flash and
disappear). Kitty payloads are chunked and are not affected by this limit.

**tmux 3.6+** exposes `input-buffer-size`. If `tmux -V` reports 3.6 or newer, you can
raise it:

```tmux
# tmux >= 3.6 only — older tmux will error on this option at startup.
set -g input-buffer-size 10485760
```

Check whether your server supports it (read-only):

```sh
tmux show-options -s | grep input-buffer-size
```

On tmux older than 3.6, Paras Commander shrinks Sixel under tmux (smaller palette and
a size cap) and falls back to a text summary (`… / too large for tmux`) when a preview
would still exceed the safe limit. Upgrading tmux and raising `input-buffer-size`
removes that ceiling.

`terminal-features ...:sixel` (and tmux's built-in per-terminal database, which already
covers WezTerm) is what Paras Commander relies on to send Sixel unwrapped under tmux —
see above. If your terminal isn't recognized, add it explicitly, e.g.
`set -as terminal-features ',your-terminal:sixel'`.

## Protocol choice (`image_protocol`)

| Value | Behavior |
|---|---|
| `"auto"` | Best default. Also consults `terminal_sixel`/`terminal_kitty`: an explicit `"yes"` on one settles the choice outright, and an explicit `"no"` on the guessed protocol falls through to the other. Otherwise Kitty on Kitty/Ghostty/WezTerm, Sixel elsewhere (Überzug++ instead of that Sixel guess when available and `terminal_sixel` is not `"yes"`). Under tmux, Unicode placeholders are used for a confirmed placeholder-capable terminal (Kitty/Ghostty always, others via `terminal_kitty_placeholder`); otherwise cursor-relative Kitty. |
| `"sixel"` | Always encode as Sixel. Needs a Sixel-capable outer terminal. |
| `"ueberzug"` | Always use the Überzug++ overlay (see [Überzug++](#überzug)). |
| `"kitty"` | Always encode with the Kitty protocol. Under tmux, Unicode placeholders are used only when the outer terminal is confirmed placeholder-capable (same rule as `"auto"`); otherwise cursor-relative Kitty is used (can misplace images under tmux on terminals without placeholder support, e.g. an unconfirmed WezTerm). |

Prefer `"auto"`. It already picks Kitty for WezTerm both outside and under tmux;
whether that's cursor-relative or Unicode-placeholder under tmux is controlled by
`terminal_kitty_placeholder` (see [Confirming Kitty Unicode placeholders under
tmux](#confirming-kitty-unicode-placeholders-under-tmux) above). The Active protocol
radio in the M-F3 Preview settings dialog writes this same `image_protocol` key directly.

## Image metadata

A still-image preview draws a metadata caption **below** the image: the format,
dimensions, and file size, plus EXIF detail read directly from the file (no external
tools). The detail level is `[preview].image_metadata`:

| Level | Shows |
|---|---|
| `"off"` | Image only — no caption at all. |
| `"basic"` | Format/dimensions/size, then camera (make + model) and the date taken. |
| `"essentials"` (default) | + lens, aperture, shutter speed, ISO, focal length, and GPS coordinates (when present). |
| `"full"` | + software, 35mm-equivalent focal length, exposure-compensation (EV) bias, flash, exposure program, and white balance. |

EXIF is read in-process (JPEG, TIFF, PNG, WebP); a file with no EXIF data, or a format
without EXIF support, still shows the base format/dimensions/size line at any level
above `"off"`. Reading EXIF never fails a preview — a decode error just means no extra
detail lines are shown.

Rotated camera photos display upright: the EXIF Orientation tag is read and applied to the
decoded image before it's shown, independently of the metadata caption level above (this
happens even when `image_metadata` is `"off"`). The caption's "W × H px" always reports the
file's stored pixel dimensions, not the displayed (possibly rotated) ones.

The panel reserves the caption's wrapped row count (plus one blank separator row) out of
the image's pixel budget before rendering, so the image shrinks to make room rather than
overlapping the text. Set the level from the M-F3 Preview settings dialog, or write
`image_metadata` directly in `config.toml`.

## Checklist

1. Terminal supports Sixel and/or Kitty graphics.
2. `[preview].images = true` (default).
3. Prefer `[preview].image_protocol = "auto"`.
4. If you use tmux: `allow-passthrough on`, plus the `update-environment` lines above.
5. For large/detailed photos under tmux: prefer tmux ≥ 3.6 and a higher `input-buffer-size`.
6. On WezTerm under tmux, press M-F3 and check **Kitty placeholder supported** only
   after confirming your build actually supports Kitty Unicode placeholders —
   otherwise leave it unconfirmed and watch for the bottom-left hint on the preview panel.

## Video thumbnails

Video files show a thumbnail grid (default 2×2, configurable via `video_thumb_cols` /
`video_thumb_rows`) when graphics are enabled, with ffprobe text metadata below it —
same layout as a still image's EXIF caption. The metadata lists container size/duration/
bitrate, the video stream, a `Subtitles:` line of embedded subtitle languages (repeats
collapsed, e.g. `EN×2, FI`), a `Subtitles (ext):` line for sidecar subtitle files
(see below), and an `Audio:` list with one row per track
(`- EN / eac3 / 6 ch / 640 kbps — Atmos`); tracks with no language tag show `UND`.

Sidecar subtitles are picked up from the video's own directory and from a `Subs/` or
`Subtitles/` subdirectory, in srt, ass, ssa, vtt, sub, sup, smi, ttml and dfxp format,
and are shown with their format: `Subtitles (ext): EN (srt), FI×2 (ass)`. The
language is read from the filename — `Example.Movie.2015.en.srt` or
`Subs/2_English.srt`; files that name no language show `UND`. While frames are extracted, a `Generating
thumbnails…` line appears where the metadata will land. Set `[preview].video_metadata =
false` to show the grid only, with no metadata line at all. Grids are downscaled to
`image_max_edge_px` (default 1024) before the final cell-budget fit. Composed thumbnails
are kept in an on-disk cache. With `prefetch` enabled (default), nearby videos are warmed
in the background before the caret lands on them. To generate the thumbnails of a whole
directory tree ahead of time, and for the cache's size and location, see
[Video thumbnails](video-thumbnails.md).

| Condition | Thumbnails |
|---|---|
| `[preview].images = false` | Metadata only |
| No TTY | Metadata only |
| otherwise | Same protocol as still images (`ResolveImageProtocol`: Kitty on Kitty/Ghostty/WezTerm, sixel elsewhere) |

Audio files always show metadata text only (no cover art).

## Related

- Preview settings: [config.md](config.md) — `[preview]`

## Überzug++

For terminals with neither Kitty nor Sixel (xterm without Sixel, alacritty, urxvt, ...),
Paras Commander can draw images with [Überzug++](https://github.com/jstkdng/ueberzugpp),
which shows them in a separate overlay window placed over the preview pane.

- Install `ueberzugpp` and make sure it is on `PATH`.
- It needs an X11 session (`DISPLAY`) or a Wayland session on Niri, Sway, Hyprland or
  Wayfire.
- With `image_protocol = "auto"`, it is used instead of the Sixel fallback guess when
  both conditions hold and `terminal_sixel` is not `"yes"`. Set
  `image_protocol = "ueberzug"` (or pick Überzug++ in the **M-F3** dialog) to force it.
- The overlay is removed while a menu or dialog is open and while an external editor or
  the C-o shell has the terminal. Temporary PNGs are deleted on exit.
- Works under tmux; `ueberzugpp` handles the pane offset itself.
