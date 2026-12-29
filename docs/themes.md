# Themes

To change the theme, choose Options -> Theme, move to one and press `Enter`. To make your own, put a small TOML file in `~/.config/pc/themes/`.

Built in: `default`, `catppuccin-latte`, `catppuccin-frappe`, `catppuccin-macchiato`, `catppuccin-mocha`, `nord-default` and `nordic-default`.

## Theme picker

The highlighted theme is previewed at once. `Enter` saves it; `Esc` goes back to the old one.

| Key | Does |
|---|---|
| typing | Filter the list |
| `PgDn` / `PgUp` | Next / previous preview page: file panel, disk usage, range select, jobs, dialogs |
| `F5` | Reload the theme when its file changes (on by default) |

You can also set `theme = "default"` in `config.toml`.

## Make a theme

1. Create a file such as `~/.config/pc/themes/mine.toml` (or under `$XDG_CONFIG_HOME/pc/themes/`).
2. Give it a name, and set only what you want to change. The rest comes from the default theme:

    ```toml
    name = "mine"

    [palette]
    blue = "#8caaee"
    red = "#e78284"

    [roles]
    bg = "#303446"
    surface = "bright_black"

    [panel.row]
    directory = { fg = "directory", bold = true }
    ```

3. Open the theme picker, highlight it and leave the picker open. Each save shows at once.

The `name` identifies the theme, not the file name. A theme with a built-in name replaces that one. If a file has an error, the picker cannot list themes until you fix or move it.

[`themes/default.toml`](https://github.com/paranoidi/paras-commander/blob/main/themes/default.toml) lists every key.

## Structure

Colors have three layers. Change the first two and you rarely need the third.

| Layer | Holds | Values |
|---|---|---|
| `[palette]` | The 16 ANSI colors, `black` to `bright_white` | 0-255, `"#RRGGBB"` or `"default"` |
| `[roles]` | What a color is for | A palette name, `"#RRGGBB"` or `"default"` |
| Styles, such as `[panel.row]` | How one element looks | `fg`, `bg` and `icon` take **a role only**; also `bold` and similar |

- A style you define replaces the default style completely, including its bold and background.
- Gradients (`menu.progress.done.gfx.0` to `gfx.9`, and the `delete` and `remove` ones) are replaced as a set.
- If a style has child styles, such as `dropdown` and `dropdown.frame`, write it as `dropdown.base = { ... }`.
- An unknown key is an error.

### Roles

| Role | Default | Used for |
|---|---|---|
| `bg` | `default` | background everywhere; `default` keeps the terminal's own |
| `surface` | `bright_black` | dialogs, chips, bar tracks, speed |
| `bar_bg` | `bright_black` | active panel tab, disk usage bars |
| `header_bg` / `inactive_header_bg` | `blue` / `bright_black` | panel headers |
| `menu_bg` / `leader_bg` | `blue` / `black` | pulldown menus / leader menu |
| `focus_bg` / `focus_fg` | `cyan` / `black` | focused item: menu title or entry, completion entry, hovered footer entry. `focus_fg` is also the focused button's text. |
| `button_bg` / `button_focus_bg` | `black` / `cyan` | dialog button / focused button |
| `file_cursor_bg` / `file_cursor_fg` | `cyan` / `black` | cursor row in the active list |
| `file_cursor_dim` | `black` | cursor row in an inactive panel |
| `row_hover_bg` | `black` | row under the mouse |
| `highlight_bg` | `bright_blue` | clickable part of a footer entry, disk usage cursor on a selected row, mount mark |
| `usage_cursor_bg` | `bright_cyan` | disk usage bar on the cursor row |
| `range_bg` / `range_unselect_bg` | `bright_black` / `red` | pending range select / unselect |
| `inverse_bg` | `white` | tooltips, info messages |
| `fg` / `fg_strong` | `white` / `bright_white` | text / emphasized text |
| `muted` / `faint` | `bright_black` / `black` | dimmed text / disabled options |
| `info_columns` | `bright_black` | size, date, permissions and meta columns |
| `git_unchanged` | `bright_black` | git mark of an unchanged file |
| `ink` | `black` | dark text on a colored fill |
| `accent` / `accent_alt` | `magenta` | shortcut letters and matches / dialog letters that need Alt |
| `dialog_title` | `default` | dialog title; `default` uses the frame color |
| `primary` / `inactive_frame` | `blue` / `bright_black` | active / inactive panel frame |
| `directory` / `symlink` / `selected` | `blue` / `bright_cyan` / `yellow` | file names |
| `info` / `success` / `success_strong` | `cyan` / `green` / `bright_green` | information, completed, running |
| `warning` / `attention` | `yellow` / `bright_yellow` | paused, canceling |
| `danger` / `error` / `special` | `red` / `bright_red` / `magenta` | deleted, failed, queued |

### Sections

| Section | Styles |
|---|---|
| `[status]` | One color per job state; `scanning` also colors other scans and spinners |
| `[panel.*]` | Panels: `[panel.tab]` ([tab shape](tabs.md#tab-shape)), rows, marks, git, `[panel.fileindex]`, `[panel.meta]` ([alert colors](meta-columns.md#alert-colors)), `[panel.usage]` ([disk usage](#icons-on-the-disk-usage-bar)) |
| `[menu.*]` | Menu bar, pulldowns, status commands, job progress |
| `[dialog.*]` | Frame, buttons, inputs, options, progress |
| `[preview]` | Search icon in the fullscreen preview |
| `[jobs.*]`, `[compare]`, `terminal.text` | Jobs, Compare, terminal panel |
| `message.info`, `message.warn`, `message.error` | Messages |
| `[icons.*]` | [Icons](#icons) |

## Icons

| Section | Icons |
|---|---|
| `[icons.jobs.list]`, `[icons.menu.job]` | Job states, in the jobs view and the menu bar |
| `[icons.menu.pill]` | Job display in the menu bar: `left` and `right` ends, `divider`, `speed` |
| `[icons.jobs.operations]` | `success`, `failed`, `skipped` |
| `[icons.dialog.button]` | [Button ends](#button-shape) |
| `[icons.filelist]` | Marks after a name: new, renamed, selected, pinned |
| `[icons.menu.status]` | `separator` between status commands |
| `[icons.dialog]`, `[icons.tree]`, `[icons.scrollbar]` | Dialogs, tree lines, scrollbar |

### Without a Nerd Font

Set `use_nerdfont_icons = false` in [`[ui]`](config.md#ui). Plain text marks then replace the Nerd Font icons, whatever the theme sets. Tree lines, arrows and scrollbars stay as they are.

| Where | Marks |
|---|---|
| After a file name | `+` new, `~` renamed, `.` loading, `p` pinned, `[` range start, `=` also in the other panel, `&` same content on another row, `#` selection inside, `!` no permission |
| After a file name, for a job | `@` reading or writing, `q` queued, `>` will move, `x` will delete, `X` removing the moved source |
| Folders in a tree | `+` closed, `-` expanded, `.` loading or sizing |
| Find duplicates | `=` exact duplicate folder, `~` different names, `h` has skipped items, `?` potential duplicate, `!` no copy left, `+` copy of the cursor file, `>` contains copies, `k` contains kept files |
| Jobs and commands | `.` scanning, `q` queued, `>` running, `=` paused, `-` canceled, `x` failed, `?` needs a decision, `*` completed |
| Operations in a job | `*` success, `x` failed, `-` skipped, `X` source deleted |

### Button shape

`start` and `end` in `[icons.dialog.button]` are drawn around each label. The default makes a pill, or `[ OK ]` without Nerd Font icons. Set both to `" "` for no ends.

In `[dialog.button]`, color the ends for each state (`active`, `active_destructive`, `inactive`) with keys such as `active.start` and `inactive.end`. `active.accent` and `active.accent_alt` color the shortcut letter on the focused button; `active_destructive` has the same two keys.

### Icons on the disk usage bar

If icons are hard to read on the disk usage bar, give a bar style other icon colors:

```toml
[panel.usage]
normal = { fg = "fg", bg = "surface", icon.file = "faint", icon.git = "faint" }
```

This works for `normal` and `selected` in `[panel.usage]`, and for `usage.cursor` and `usage.cursor.selected` in `[panel.active]` and `[panel.inactive]`. Each value is a role.

| Group | Icons |
|---|---|
| `folder`, `folder_expanded`, `folder_scanning` | Plain, expanded and scanning folders |
| `folder_open`, `folder_mount`, `folder_excluded` | Open in the other panel, mount point, excluded |
| `file` | All file icons |
| `preview_loading` | Shown while a preview loads |
| `fileindex`, `git` | Fileindex and git status |
| `suffix` | Marks after the name |

Icons you leave out keep their usual color. Your style replaces the default one, so list every group you want.

## Preview (syntax highlighting) themes

Colors in file previews are separate. Press `F9` in the fullscreen preview to choose a style, or set `style` in [`[preview]`](config.md#preview). Add Chroma XML styles to `themes/preview/` in the config directory. A style there with a built-in name replaces it; the name `default` is reserved.
