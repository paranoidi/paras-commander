# Getting started

Install `pc`, run it, and press `F1` whenever you need the keys for the current view.

## Install

You need Linux and Go 1.26 or newer. A [Nerd Font](https://www.nerdfonts.com/) in your terminal is highly recommended, but not required.

```sh
go install github.com/paranoidi/paras-commander/cmd/pc@latest
```

The binary goes to `$GOBIN`, or to `$(go env GOPATH)/bin` (often `~/go/bin`) when `GOBIN` is unset. Put that directory on your `PATH`. To pin a version, replace `@latest` with a tag or commit such as `@v0.1.0`.

To build from a checkout, run `go build -o pc ./cmd/pc`.

Without a Nerd Font, set `use_nerdfont_icons = false` in [`[ui]`](config.md#ui): [plain text marks](themes.md#without-a-nerd-font) then replace the icons, and file icons are hidden.

## Run

```sh
pc                         # both panels at the current directory
pc ~/projects              # left panel opens the directory
pc ~/projects ~/Downloads  # left, then right
pc notes.txt               # opens the file in fullscreen preview
pc notes.txt ~/Downloads   # one file and one directory
```

- **One file:** `Esc` closes the preview and shows the file's directory in the left panel.
- **A file and a directory:** quick view starts on, showing the file. The argument order decides which is left.
- **Errors:** two files, more than two paths, or a missing path.

## First steps

The screen has two directory panels. The active one takes your keys; copy, move and similar commands use the other panel as the destination.

| Key | Does |
|---|---|
| `Tab` | Switch the active panel |
| Arrow keys, `Enter` | Move, open |
| Any letters | Jump to the best match in the listing |
| `F1` or `?` | [Help](messages.md#help): every key for this view, searchable |
| `F9` | [Menu bar](menus.md) |
| `:` | Function menu: all commands by letter |
| `` ` `` or `§` | [Vi-motion mode](menus.md#vi-motion-mode) on or off |

The bottom row shows the function keys. Copy, move and delete run as background [jobs](jobs.md), so you can keep working. More keys are in [Shortcuts](shortcuts.md).

The first start opens a [welcome screen](welcome.md) with two short setup steps.

## Configure

Every setting has a default, so configuration files are optional. To write a complete, commented set, run:

```sh
pc --config-stub
```

Files go to `$XDG_CONFIG_HOME/pc/`, or `~/.config/pc/` when that is unset. Existing files are kept. See [Config](config.md), [Keybindings](keybindings.md) and [Themes](themes.md).

Inside `pc`, use Options -> Configuration. `F4` there opens `config.toml` in your editor.

## Flags

| Flag | Effect |
|---|---|
| `-v`, `--version` | Print the version and exit. |
| `--config-stub [DIR]` | Write example config files into `DIR` (default: the config directory) and exit. |
| `--carousel` | Start the left panel in [carousel view](layout.md#carousel-view). Not with `--chooser-file`. |
| `-qp` | Start with [quick view](quick-view-preview.md) on. Needs a path argument. |
| `--chooser-file=PATH` | [Chooser mode](chooser-mode.md): Enter on a file writes its path to `PATH` and exits. Not with path arguments. |
| `--select=PATH` | Chooser mode only: open at this file or directory. |
| `--no-carousel` | Chooser mode only: start without the carousel view. |
| `-dev` | Add a Dev menu with test toasts. |
