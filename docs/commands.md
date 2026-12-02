# Commands, user menu and run for each

Paras Commander can run external commands on the files you select. Three entry points share one engine: **Run for each** (type a command, run it once per selected item), the **user menu** (F2, your own commands from `menu.toml`) and **Enter on an executable file**. Output is captured and kept in the **Commands view**, so nothing disappears when the command ends.

For an interactive shell instead, see [Subshell](subshell.md).

## Macros

Command lines may contain these placeholders. Do not put quotes around them: path and name values are quoted for you, so spaces and quotes in file names are safe.

| Macro | Expands to |
|---|---|
| `%f` | Name of the highlighted file on the active panel (in run for each: the absolute path of the item being processed) |
| `%F` | Name of the highlighted file on the other panel |
| `%d` | Directory of the highlighted row on the active panel |
| `%D` | Directory of the highlighted row on the other panel |
| `%t` | Tagged (selected) files of the active panel, one quoted argument each |
| `%T` | Tagged files of the other panel |
| `%{t\|d}` | The first listed macro that has a value (see [Fallback macros](#fallback-macros)) |
| `%%` | A literal `%` |

A line containing shell operators (`|`, `>>`, `&&`) runs through `sh -c`; any other line is split into arguments directly. The `|` inside `%{...}` is not an operator.

### Fallback macros

`%{a|b|...}` tries the listed macro letters in order and expands to the first one that has a value:

```toml
[process]
title = "Process"
command = "some-tool %{t|d}"
```

This passes the tagged files, or the directory when nothing is tagged. `%{t|f}` gives the tagged files or the highlighted file, `%{T|D}` does the same as `%{t|d}` for the other panel, and chains can be longer (`%{t|T|d}`). `%t` and `%T` have no value when nothing is tagged, `%f` and `%F` when there is no highlighted row; `%d` always has one, so it makes a good last choice. If no letter has a value, the command does not run and shows an error.

- Only the letter that is used counts: `%{t|d}` clears the tags when it used them, and the local-panel checks below look only at that letter.
- Write it without spaces, using only the letters `f F d D t T`. Anything else is left as plain text, so `curl -w '%{http_code}'` works as you would expect.
- In Run for each and `run_for_each` entries, `f` must come first (`%{f|d}`) unless `%f` also appears elsewhere in the command.

## Run for each

Runs one command once per selected item (or the highlighted item when nothing is selected).

- **Open**: `C-M-r`, menu **Command -> Run for each...** (`f`), or Esc menu `R`.
- Each item runs in the directory holding its row: in a flat listing that is the panel directory, in a tree layout an item in an expanded subdirectory runs in that subdirectory.
- The command must contain `%f`. The field validates as you type: an invalid command shows a red message, a valid one shows `-> <expanded command>` for the first item.
- Every other macro keeps the value it had when the batch started, so moving around the panels while it runs does not affect the remaining items. `%t` gives each run the full list of tagged files.
- **Run in each selected directory** (`M-r`): runs the command with each selected directory as its working directory instead of the directory holding its row. Only directories may be selected in this mode, and `%f` becomes optional.
- **Allocate pseudo-TTY (interactive)** (`M-t`): runs each item on a live terminal shown in the bottom [terminal panel](subshell.md#terminal-panel), for tools that need a real terminal. Only one foreground batch uses the panel at a time; others wait. The Commands view records the final screen of each run. Linux only; elsewhere it falls back to normal capture.
- **Worker pool**: when `pools.toml` defines pools, radios let the batch share a limited number of parallel slots; see [Worker pools](#worker-pools).
- **History** (`F3`): fuzzy picker over the command lines you ran earlier in this session.

The dialog does not open, and nothing runs, on a panel that is not local (SFTP, the fileindex) or when the highlighted or a tagged row is only in the index (see [Local panels only](#local-panels-only)). The selection is cleared when the batch starts. A failed batch shows a summary toast and opens the Commands view.

## Commands view

Open with `M-a`, **Display -> Commands** or Esc menu `E`. The left list holds one row per run, newest at the top, with its phase and exit marker; opening the view selects the newest run; the command is shown as written, followed by one line per macro it used. Stdout and Stderr appear in two panes, wrapped to the pane width.

| Key | Action |
|---|---|
| `Tab` / `S-Tab` | Cycle list, stdout, stderr |
| `Up` `Down` `PgUp` `PgDn` `Home` `End` | Move through the run list as drawn (`Up` toward newer runs, `Home` the top row), or scroll the focused output pane. Panes follow the tail until you scroll up; reaching the bottom follows again |
| `F8` | Terminate the selected running command |
| `S-F8` | Kill it |
| a printable character | Type-to-jump filter over the command lines |
| `Left` / `Esc` | Close the view (Esc first closes an open filter) |

Quitting with commands still running asks for confirmation, like unfinished jobs.

## User menu

`F2` (also `;`; menu **Command -> User menu**, Esc menu `X`) opens a strip of your own commands. Press the highlighted letter to run an entry; `Left` or `Backspace` leaves a submenu, `Esc` closes the menu. `F4` inside the menu, or `S-F2` anywhere, opens `menu.toml` in `$EDITOR` and reloads it. A missing file is created with a commented reference of every field.

A `menu.toml` in the active directory (name from `local_names`, default `menu.toml`) takes precedence over the global one; see [Config](config.md#user_menu). The same trust rule as [Meta columns](meta-columns.md#open) applies: a group- or world-writable `menu.toml` (other than one writable only by your private group) or one owned by another user is skipped with a warning, and the user menu then shows that warning instead of opening the editor.

### Working directory

A user menu command runs in the directory holding the highlighted row, the same directory `%d` expands to. In a flat listing that is the panel directory; in a tree layout, a highlighted row inside an expanded subdirectory runs the command in that subdirectory, and a highlighted directory row runs it in the directory that contains it. A `run_for_each` entry runs each item in the directory holding that item's row. The `menu.toml` lookup still uses the panel directory.

Set `cwd = "panel"` on an entry to run it in the panel's own directory instead, wherever the cursor is in an expanded tree (`cwd = "cursor"` is the default). It applies to every mode, including `run_for_each`, where every item then runs in the panel directory. Macros do not change: `%d` is still the highlighted row's directory, and `%f` / `%t` stay absolute paths, so they point at the right files under either setting. A project menu whose commands are relative to the project root:

```toml
[build]
title = "Make"
command = "make"
cwd = "panel"
```

### Local panels only

User menu entries and Run for each run on local panels only, and a command never receives a path that is only in the fileindex. A command is refused with a warning, before anything runs and with the selection left as it is, when:

- the active panel is an SFTP or fileindex (`fileindex://`) panel, whatever the command ("User commands run on local panels only");
- it uses `%f` and the highlighted row is only in the index (a [ghost row](fileindex.md#browsing-with-fileindex): "Only in the index: name");
- it uses `%t` and one of the tagged rows `%t` expands to (the tags in the panel directory, and in expanded folders in a tree layout) is a ghost row; the highlighted row is not part of `%t`;
- it uses `%d`, or runs in the highlighted row's directory (the default `cwd`), and that row is a ghost row in a tree layout, whose directory is an index path;
- it is a `run_for_each` entry or Run for each and one of the rows it runs on is a ghost row. The rows are the tagged rows, or the highlighted row when nothing is tagged, so real tags with a ghost row highlighted are not refused;
- it uses `%F`, `%T` or `%D` and the other panel's highlighted row, the tags `%T` expands to or its directory is an index path. This includes a `fileindex://` other panel. An SFTP other panel is not refused;
- its `fileindex_scan` directory is on an SFTP panel ("fileindex_scan needs a local directory").

So a ghost row highlighted in a flat listing does not stop `touch x`, which runs in the panel directory, but it stops `mkdir -p %f`. In a tree layout it stops `touch x` unless the entry sets `cwd = "panel"`. A command without the macro that would read a tagged ghost row runs normally and leaves the tags alone. The `..` row and an empty panel are not refused. Run for each checks the rows when it opens and the other panel's macros once the command is typed, as the red error line of the dialog. A menu that stays open (`keep_open`) shows the warning instead of its "Ran" toast.

### Entry modes

| Field | Behaviour |
|---|---|
| `background = false` | Output is captured, the Commands view opens and gets a row |
| `dialog = true` | Output is shown in a dialog that opens at once and fills while the command runs. **Background** (`Esc`, `M-b`) leaves it running in the Commands view, **Cancel** (`M-c`) kills it |
| `background = true` | The default unless `interactive`, `detach`, `dialog` or `pty` is set. Runs silently; you are notified only on failure or stderr output; the panel refreshes when done |
| `interactive = true` | Suspends the TUI and gives the command the terminal (vim, lazygit, htop) |
| `detach = true` | Starts the process and forgets it (GUI helpers such as `xdg-open`) |
| `run_for_each = ["files", "dirs"]` | Runs once per selected item of the listed kinds; the command must contain `%f` |
| `pty = true` | With `run_for_each`: run each item on a pseudo-TTY |
| `pool = "name"` | Waits for a slot in a [worker pool](#worker-pools) |
| `keep_open = true` | Keeps the menu open after launching (needs `background` (the default), `detach` or `interactive`) |
| `cwd = "panel"` | Runs in the panel directory instead of the highlighted row's directory (`"cursor"`, the default); see [Working directory](#working-directory) |
| `fileindex_scan = "%d"` | Scans that directory into the [fileindex](fileindex.md) once the command has run (`"%d"` or `"%D"`, not with `detach`); see [Updating the fileindex](#updating-the-fileindex) |
| `nice = 19`, `ionice = "idle"` | Runs the command at lower CPU / disk priority (`nice` 1 to 19, `ionice` `"idle"`, `"best-effort"` or `"best-effort:0"` to `"best-effort:7"`); see [Lower priority](#lower-priority-nice-ionice) |

Other fields: `title` (required), `command` (required unless the table is a submenu), `key` (single activation letter, otherwise derived from the title), `default = true`, `toast` (message after success), `shell = true` (force `sh -c`), `when` (visibility), `shell_patterns`, `dialog_width` and `dialog_height` (`"80%"` or a number). `interactive` cannot be combined with `detach`, `background`, `dialog` or `run_for_each`.

`when` takes the same predicate language as [Predicates](predicates.md): a bare pattern such as `"*.png"` matches the highlighted file name, and a list means "any of".

### Updating the fileindex

A command that changes files leaves the [fileindex](fileindex.md) out of date until the next scan. Set `fileindex_scan` to `"%d"` or `"%D"` to queue a scan of that directory once the command has run:

```toml
[convert]
title = "Convert to other panel"
command = "convert-all %d %D"
background = true
fileindex_scan = "%D"
```

- The directory is the one the macro names when the command starts, so moving the panel while it runs changes nothing. On a `fileindex://` panel it is the real directory.
- The scan also runs after a non-zero exit, because a failed command may have changed files. It does not run when the command could not start, or was canceled or killed.
- A `run_for_each` entry scans once, when the whole batch ends, if at least one item ran.
- The scan appears in the job list like any other, without the usual job started and completed messages, so the command's `toast` or failure notification stays on screen. A scan that fails or is canceled still says so.
- It works with every mode except `detach`, because pc never sees a detached process finish. A value other than `"%d"` or `"%D"`, or combining it with `detach`, is a menu load error.

Entries are uniquely named TOML tables in the order you write them. A table that contains child tables instead of `command` is a submenu, nested as deep as you like. Load errors (unknown field, bad `when`, `cwd` other than `cursor` / `panel`, `nice` outside 1 to 19, a bad `ionice`, `run_for_each` without `%f`, unknown `pool`) are shown as a critical message.

```toml
[shell_here]
title = "Open shell script"
command = "bash %f"
when = "*.sh"

[convert]
title = "Convert to PNG"
command = "magick %f %f.png"
run_for_each = ["files"]
when = ["*.jpg", "*.webp"]
pool = "cpu"
background = true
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

[open_gui]
title = "Open with default app"
command = "xdg-open %f"
detach = true
```

### Output dialog paths

When a `dialog = true` command finishes, paths printed in its output that exist (relative ones are taken from the directory the command ran in) are highlighted. `Up`/`Down` jump between lines with paths, `Left`/`Right` step between paths, and `Insert` or `Space` toggles the path's selection in the active panel. The select group, unselect group and invert selection keys of the panels work on all detected paths.

### Selection after a command

A command clears the tags it consumed when it starts: `%t` clears the active panel, `%T` the other panel, and a command using neither leaves selections alone. `interactive` and `detach` entries clear only after a successful start. `run_for_each` entries and the Run for each dialog clear the active panel.

### Lower priority (nice, ionice)

To keep a heavy command from slowing down the rest of the desktop, set `nice` (CPU) and `ionice` (disk) on the entry. The app puts the prefix in front of the whole command, so a pipeline is lowered as a whole, and every process the command starts inherits the lower priority:

```toml
[compress]
title = "Compress"
command = "tar -c %f | zstd > %f.tar.zst"
nice = 19
ionice = "idle"
```

`nice` is a number from 1 to 19 (19 is the lowest priority); leaving it out or using 0 changes nothing. `ionice` is `"idle"` (only uses disk time nobody else wants), `"best-effort"` or `"best-effort:N"` with N from 0 (highest) to 7. Other values, including realtime, are load errors, as is a `nice` outside 1 to 19. Both keys work in every mode, including `run_for_each`, and are not allowed on a submenu.

`ionice` takes effect only with the BFQ I/O scheduler. With `none`, which NVMe drives often use, it does nothing. Check with `cat /sys/block/<device>/queue/scheduler`.

If `nice` or `ionice` is not installed (macOS has no `ionice`, Windows has neither), the menu shows a warning naming the entry and the command runs without that setting.

## Worker pools

Pools limit how many commands run at once. Define them in `pools.toml` (path from `[pools]` in `config.toml`, default `<config dir>/pools.toml`):

```toml
[[pools]]
name = "cpu"
max_parallel = 4

[[pools]]
name = "network"
max_parallel = 1
```

`max_parallel` is clamped to 1-64 and names must be unique. A user-menu entry with `pool = "cpu"` (`background` on or off) waits for a free slot before it runs; the same pool caps how many items of one `run_for_each` batch run at once, while without a pool they run one after another. A pooled run shows as queued until it gets a slot. An unknown pool name is reported when the menu loads. Copy and move jobs do not use pools.

## Enter on an executable and background launches

With `run_executables_on_enter` (default on), `Enter` on a local executable file (ELF or shebang script) runs it in the active panel's directory and records it in the Commands view. `[[panels.execute_rules]]` decide the mode per file: a rule with `background = true` (built in for `*.AppImage`) keeps you in the file view and only notifies on launch failure, a non-zero exit or stderr output; without a matching rule the Commands view opens and follows the run. Remote panels never execute locally. `F4` always edits the file.

## Options

- `[user_menu]`, `[pools]`, `[commands]` (`force_color`) and `[panels]` (`run_executables_on_enter`, `execute_rules`): [Config](config.md#user_menu).
- Keys: [Keybindings](keybindings.md); everything above is rebindable in `keybindings.toml` (`[commands]` for the view keys, `[dialog.user_menu]` for leaving a submenu, `[dialog.run_for_each]` for history, `[dialog.command_output]` for toggling a path's selection).
