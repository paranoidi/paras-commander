# Commands, user menu and run for each

Run your own commands on files from inside `pc`:

| To | Use | Key |
|---|---|---|
| Run a command once per selected file | [Run for each](#run-for-each) | `C-M-r` |
| Keep commands you use often | [User menu](#user-menu) | `F2` or `;` |
| Run a program or script | [Enter on it](#run-an-executable) | `Enter` |
| See the output | [Commands view](#commands-view) | `M-a` |
| Work in a shell | [Subshell](subshell.md) | `C-o` |

## Macros

Use these in a command. Do not add quotes; names with spaces are safe.

| Macro | Becomes |
|---|---|
| `%f` / `%F` | The highlighted file in the active / other panel. In Run for each, `%f` is the full path of the current item. |
| `%t` / `%T` | The selected files in the active / other panel |
| `%d` / `%D` | The directory of the highlighted row in the active / other panel |
| <code>%{t&#124;d}</code> | The first of these that has a value |
| `%%` | A plain `%` |

Shell operators such as `|`, `>>` and `&&` work.

### Fallback macros

`some-tool %{t|d}` passes the selected files, or the directory when nothing is selected. End with `d`, which always has a value. If none has a value, the command does not run.

Write it without spaces. In Run for each, put `f` first (`%{f|d}`) unless `%f` is also in the command.

## Run for each

1. Select files, or highlight one.
2. Press `C-M-r` (leader `R`, or the Command menu).
3. Type a command with `%f`, such as `gzip %f`. The line below shows the first result.
4. Press Enter.

| Option | Key | Effect |
|---|---|---|
| **Run in each selected directory** | `M-r` | Run inside each selected directory. `%f` is then optional. |
| **Allocate pseudo-TTY (interactive)** | `M-t` | For tools that need a real terminal; uses the [terminal panel](subshell.md#terminal-panel). Linux only. |
| Worker pool | | Run several at once; see [Worker pools](#worker-pools) |
| History | `F3` | Commands from this session |

Each item runs in its own directory. The selection is cleared when the batch starts. If something fails, the Commands view opens.

## Commands view

`M-a` (leader `E`, or Display -> Commands) lists the runs, newest first, with their output and errors.

| Key | Does |
|---|---|
| `Tab` / `S-Tab` | Move between the list, output and errors |
| `F8` / `S-F8` | Terminate / kill the command |
| typing | Find a command |
| `Left`, `Esc` | Close |

Output follows new lines until you scroll up. `pc` asks before quitting while commands run.

## User menu

`F2` or `;` (leader `X`) opens the menu. Press an entry's letter to run it.

To edit it, press `F4` in the menu or `S-F2` anywhere. This opens `menu.toml` in your editor and reloads it; a new file comes with a commented list of every field.

```toml
[convert]
title = "Convert to PNG"
command = "magick %f %f.png"
run_for_each = ["files"]
when = ["*.jpg", "*.webp"]
toast = "Converted"

[tools]
title = "Tools"

[tools.disk_use]
title = "Disk usage"
command = "du -sh %t"
dialog = true

[tools.editor]
title = "Edit in vim"
command = "vim %f"
interactive = true
```

Each table is an entry, in the order written. A table with tables inside it is a submenu.

A `menu.toml` in the active directory is used instead of the global one. It must be yours (or root's) and not writable by others; see [trust](meta-columns.md#per-directory-files-and-trust).

### Choose how it runs

| Field | Effect |
|---|---|
| `background = true` | Default. Runs quietly and reports only failure or error output. |
| `background = false` | Opens the Commands view |
| `dialog = true` | Shows the output in a dialog. `Esc` leaves it running; `M-c` kills it. |
| `interactive = true` | Gives the command the terminal (vim, htop) |
| `detach = true` | Starts it and forgets it (`xdg-open`) |
| `run_for_each = ["files", "dirs"]` | Runs once per selected item of these kinds. Needs `%f`. |
| `pty = true` | With `run_for_each`: gives each item a terminal |

`interactive` cannot be combined with `detach`, `background`, `dialog` or `run_for_each`.

### Other fields

| Field | Effect |
|---|---|
| `title`, `command` | Required (a submenu has no `command`) |
| `key` | The letter; otherwise taken from the title |
| `when`, `shell_patterns` | When to show the entry; see [Predicates](predicates.md) |
| `toast` | Message after success |
| `cwd = "panel"` | [Working directory](#working-directory) |
| `pool = "cpu"` | [Worker pool](#worker-pools) |
| `nice`, `ionice` | [Lower priority](#lower-priority-nice-ionice) |
| `fileindex_scan` | [Update the fileindex](#updating-the-fileindex) afterwards |
| `keep_open = true` | Keep the menu open (with `background`, `detach` or `interactive`) |
| `shell = true` | Always use `sh -c` |
| `default = true` | Highlight this entry when the menu opens |
| `dialog_width`, `dialog_height` | `"80%"` or a number |

### Working directory

A command runs in the directory of the highlighted row. In an expanded tree that can be a subdirectory. Set `cwd = "panel"` to always use the panel's directory, for example for `make`. The macros do not change.

### Paths in the output

When a `dialog` command finishes, existing paths in its output are highlighted. Move between them with the arrow keys and select them with `Insert` or `Space`. The select group, unselect group and invert keys work on all of them.

### Selection after a command

A command clears the selection it used: `%t` clears the active panel and `%T` the other. Run for each clears the active panel. Other commands leave selections alone.

### Lower priority (nice, ionice)

```toml
[compress]
title = "Compress"
command = "tar -c %f | zstd > %f.tar.zst"
nice = 19
ionice = "idle"
```

- `nice` (CPU): 1 to 19, where 19 is the lowest priority.
- `ionice` (disk): `"idle"`, `"best-effort"`, or `"best-effort:0"` (highest) to `"best-effort:7"`. It works only with the BFQ scheduler; check with `cat /sys/block/<device>/queue/scheduler`.

If a tool is missing, a warning shows and the command runs without it.

### Updating the fileindex

Set `fileindex_scan = "%d"` or `"%D"` to scan that directory into the [fileindex](fileindex.md) after the command:

```toml
[convert_all]
title = "Convert to other panel"
command = "convert-all %d %D"
fileindex_scan = "%D"
```

The scan also runs after a failed command, because files may have changed, but not after a canceled one. `run_for_each` scans once at the end. It cannot be combined with `detach`.

## Local panels only

Commands run only when the active panel is local. They do not run from SFTP or `fileindex://` panels.

They also refuse files that exist only in the index ([ghost rows](fileindex.md#browsing-with-fileindex)), with a message such as "Only in the index: name". Nothing runs and your selection stays. Only the files and directories the command uses count, so a command without macros still runs in a flat listing. In an expanded tree, set `cwd = "panel"` if the highlighted row is a ghost.

## Worker pools

A pool limits how many commands run at once. Define pools in `pools.toml` in the config directory:

```toml
[[pools]]
name = "cpu"
max_parallel = 4
```

`max_parallel` is 1 to 64. Use the pool with `pool = "cpu"` in a menu entry, or choose it in Run for each. Without a pool, items run one after another. Copy and move jobs do not use pools.

## Run an executable

`Enter` on a local program or script runs it in the panel's directory and opens the Commands view. Files that match a rule with `background = true` in `[[panels.execute_rules]]` stay in the background; `*.AppImage` does by default.

To turn this off, set `run_executables_on_enter = false` in [`[panels]`](config.md#panels). `F4` always edits.

## Settings

See [`[user_menu]`](config.md#user_menu), [`[pools]`](config.md#pools), [`[commands]`](config.md#commands) and [Keybindings](keybindings.md).
