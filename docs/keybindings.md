# Keybindings

Every shortcut is configurable. Defaults are built in; `keybindings.toml` overrides only what you list. This page covers how to customise it; default keys are in the in-app help (`F1`).

## File

`keybindings.toml` lives next to `config.toml`: `$XDG_CONFIG_HOME/pc/` or `~/.config/pc/`. It is optional. Generate a file containing every default binding with:

```sh
pc --config-stub
```

Existing files are left untouched. The generated header lists the actions each table accepts.

## Syntax

Each action maps to a list of chords. A chord is an optional modifier prefix plus a key:

| Prefix | Meaning |
|---|---|
| `C-` | Ctrl |
| `M-` | Alt |
| `S-` | Shift |

Examples: `C-f`, `M-v`, `S-F3`, `C-M-p`, `F5`, `left`, `space`. Prefixes combine in any order. Multi-key sequences are not supported.

Letter case matters only with Alt: `M-i` is Alt+I, `M-I` (or `M-S-i`) is Alt+Shift+I. Ctrl letters ignore Shift, so `C-f` and `C-F` are the same chord.

Help, menus and footers show keys in this same notation: `C-`, `M-`, `S-` in that order, Ctrl letters in lowercase, Alt letters in the case you press them, arrows as `←` `→` `↑` `↓`, and named keys capitalised (`Enter`, `Space`, `S-Tab`).

```toml
[main]
"<action>" = ["F5", "C-c"]     # replaces the default list for this action
```

Take action names from the file `pc --config-stub` writes. An action you list replaces its default chords entirely; list every chord you want. Actions you leave out keep their defaults.

## Tables

Bindings are grouped by context. While a view or dialog has focus, its table is consulted before `[main]`.

| Table | Applies to |
|---|---|
| `[main]` | Global and file browser actions |
| `[jobs]`, `[commands]`, `[messages]`, `[compare]`, `[dedup]`, `[unique]`, `[copies]` | The matching view |
| `[selected]` | The Selected strip (file panel and find duplicates), while it has focus |
| `[preview]` | Fullscreen preview (F3) |
| `[preview_search]` | Fullscreen preview, consulted only while typing a search query (match-jump chords) |
| `[terminal]` | Embedded terminal panel |
| `[dialog.input]` | Text inputs and the OK/Cancel chords of every dialog |
| `[dialog.rename]`, `[dialog.mass_rename]`, `[dialog.mkdir]`, `[dialog.bookmark]`, `[dialog.find]`, `[dialog.jump]`, `[dialog.history]`, `[dialog.columns]`, `[dialog.config]`, `[dialog.compare_select]`, `[dialog.pattern]`, `[dialog.theme]`, `[dialog.pin]`, `[dialog.flatten]`, `[dialog.transfer]`, `[dialog.run_for_each]`, `[dialog.command_output]`, `[dialog.help]`, `[dialog.user_menu]` | The matching dialog |
| `[leader_key]`, `[copy_menu]`, `[preview_menu]`, `[fileindex_menu]` | Single-letter keys inside the `:`, `"`, preview and `<` (fileindex) menus ([Menus](menus.md)) |

`[jobs]` and `[dialog.input]` here are unrelated to the same-named tables in `config.toml`. Shortcut tables in `config.toml` are rejected.

## Function keys or other keys

The footer and the menus show an action's function key by default (`F5` for Copy). Many terminals and laptops make function keys awkward to press; untick **Prefer function keys in hints** in the Configuration dialog or on the welcome screen (or set `prefer_function_keys = false` under [`[ui]`](config.md#ui) in `config.toml`) and every hint shows the action's other key instead (`C-c` for Copy, `?` for Help). A footer entry such as Move with a Shift word (`MovRen`) splits into two entries (`C-m Mov`, `C-r Rename`) when the Shift word's key is not the Shift variant of the first key. The Shift words of the user menu (Edit), Mkdir (Open) and Quit (Now) are dropped instead to keep the footer short; those actions stay in the menus and Help. An action with no other key keeps its function key, and Help always lists every key. Dialogs keep their own function keys where the dialog has no other key for the action.

The browser, Jobs, Commands, Messages, Compare, the Find dialogs and the fullscreen preview all have a non-function key for each footer action, so nothing in them needs a function key. The new ones are Quit `C-M-q`, Quit without confirmation `C-M-x`, Menu `M-m`, Edit user menu `C-M-u` and Create directory + open `C-M-n` everywhere; Jobs, Commands and Messages clear or terminate with `C-d` (Commands kill is `C-k`); Jobs filter is `C-v`, its reset `C-M-v` and its results `M-e`; Compare category `C-v`, reset `C-M-v`, merge `C-c`, rename `C-t` and mass rename `C-r`; Find and Find in index view with `C-v`, edit with `M-e`, take parent directories with `C-p`, select / unselect all with `C-s` / `C-M-s` and by group with `C-g` / `C-M-g`; the preview reloads with `R`, toggles raw with `r` and opens the style picker with `t`. Every one of them can be rebound like any other chord.

## Validation

Problems abort startup with a message naming the problem:

- unknown action name, or an action placed in a table that does not allow it (a view's actions belong in that view's table, text-input actions in `[dialog.input]`, dialog actions in their own `[dialog.*]` table)
- one chord bound to two actions within a table, or listed twice for one action
- an unknown key name, an empty key, or a multi-stroke value
- values that are not lists of strings
- `[leader_key]`, `[copy_menu]`, `[preview_menu]` and `[fileindex_menu]` values that are not valid letters, or are duplicated within one menu

Fix the file or move it aside and run `pc` again. While `pc` is running, Options → Reload configuration applies an edited file; a file with any of these problems shows an error toast and the current shortcuts stay in effect.

## Testing your terminal

Options -> Test keyboard checks whether your terminal (and tmux, if you use it) delivers the key combinations `pc` binds by default. The dialog opens on its list of keys and the buttons Test, Explain and Close; nothing is asked until you press Test. Test asks you to press six keys one after another; each stands for one way terminals fail, so a failure means a whole family of chords is affected:

| Press | Failure means | Chords that fail with it |
|---|---|---|
| `Ctrl+M` | the terminal does not honour the modifyOtherKeys request `pc` makes at startup (or tmux drops it), so it arrives as Enter | `C-i`, `C-h`, `C-j`, `S-Enter`, `S-Tab` |
| `Ctrl+1` | Ctrl+digit has no legacy encoding and needs extended keys | `C-2`..`C-9`, `C-M-<digit>`, `C-Space` |
| `Alt+O` | Alt or Option is not sent as Meta (macOS Terminal and iTerm2: set Option to act as Meta / Esc+) | every Alt chord, such as `M-Enter` and `M-A` |
| `Ctrl+Left` | modified cursor keys are lost (tmux: `xterm-keys` / `extended-keys`) | `M-Left`, `S-Up`, `M-S-PgDn` |
| `Shift+F3` | shifted function keys are not reported (terminfo, F13-F24) | `S-F2`..`S-F10` |
| `Alt+Shift+N` | Alt+Shift+letter does not arrive as the uppercase letter with Alt | `M-O`, `M-D` and the other Alt+Shift letter chords |

While Test asks, every key you press is taken as the answer, including Enter, Esc and `F10`; the prompt at the bottom of the dialog names the key to press, and the list shows a success, failed or skipped mark for each key. A wrong key gets one more try: the row shows what arrived and asks again, and a second wrong key counts as failed. A failed key shows what actually arrived and a short fix. Press `Esc` to skip a key that does nothing at all in your terminal. After the last key the bottom line shows how many keys arrived correctly; Test runs the checks again and Close (or `Esc`) leaves. Close is focused when every key passed, Test otherwise.

Explain is for keys outside the six checks. While it is active every key you press, including Enter, Esc and `F10`, is only shown, never acted on. Each key becomes a row at the bottom of the list with the chord in `keybindings.toml` spelling, followed by what the terminal sent: the key name, the character if there is one and the modifiers (Ctrl, Alt, Meta, Shift). The list keeps the last 50 keys. Press `Esc` or `q` twice in a row within two seconds to leave; the first press is shown like any key and the bottom line asks for the second. If two seconds pass, or you press another key, the next `Esc` or `q` counts as a first press again. Leaving returns to the buttons with any earlier test results kept.

`pc` asks the terminal for xterm's modifyOtherKeys mode when it starts (and again when it returns from the shell or an external program) and switches it off when it hands the terminal over or exits, so a terminal that implements it needs no setup. Terminals that ignore the request send the legacy bytes, and the chords that have no legacy form fail the checks above.

Inside tmux, `pc`'s request only reaches the terminal when tmux allows it: `extended-keys on` lets the program in the pane request the mode (`always` forces it for every pane and is not needed), and tmux must know that the outer terminal can send extended keys, which the second line declares for terminals it does not detect itself. Most failures are fixed by adding these lines to `tmux.conf` and restarting tmux:

```
set -s extended-keys on
set -as terminal-features 'xterm*:extkeys'
```

## Terminal limits

Terminals do not deliver every combination. Known traps: `C-h` arrives as Backspace, `C-Enter` and `S-Enter` need a terminal that reports modifyOtherKeys or CSI-u (pc requests modifyOtherKeys; see Testing your terminal), on other terminals they arrive as plain Enter, `C-c`, `C-Space` and `C-o` can be intercepted by the terminal or shell, and `M-Enter` is taken by some window managers (use `M-o` for dialog OK). Ctrl+Alt combinations are unreliable. If a chord does nothing, run Options -> Test keyboard (see above), try another chord or check what your terminal sends.

## Related

- Press `F1` in any view for the bindings that apply there; `F2` inside help lists text-input editing keys, `F3` inside help opens the icon legend and `F4` inside help finds what a key does by pressing it.
- [Shortcuts](shortcuts.md) for the design of the default scheme and dialog keys.
- [Menus](menus.md) for leader-menu letters.
