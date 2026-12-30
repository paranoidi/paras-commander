# Keybindings

To change a shortcut:

1. Run `pc --config-stub`. It writes `keybindings.toml` with every action and its default keys. Existing files are kept.
2. Edit the action's list of keys. Your list replaces the default, so include every key you want.
3. Choose Options -> Reload configuration, or restart `pc`.

```toml
[main]
"<action>" = ["F5", "C-c"]
```

The file is in `$XDG_CONFIG_HOME/pc/` or `~/.config/pc/`. You may delete the actions you do not change; they keep their defaults. To see the keys in use, press `F1`.

## Syntax

A shortcut is one key with optional prefixes: `C-` Ctrl, `M-` Alt, `S-` Shift. Examples: `C-f`, `S-F3`, `C-M-p`, `F5`, `left`, `space`. Sequences of keys are not supported.

Case matters only with Alt: `M-I` is Alt+Shift+I. `C-f` and `C-F` are the same.

## Tables

The table of the focused view or dialog is used before `[main]`.

| Table | Applies to |
|---|---|
| `[main]` | File browser, and everywhere else |
| `[jobs]`, `[commands]`, `[messages]`, `[compare]`, `[dedup]`, `[unique]`, `[copies]` | The view with that name |
| `[selected]` | The Selected strip |
| `[preview]` | Fullscreen preview |
| `[preview_search]` | Fullscreen preview, while you type a search |
| `[terminal]` | Terminal panel |
| `[dialog.input]` | Text fields, and OK and Cancel in every dialog |
| `[dialog.<name>]` | One dialog: `rename`, `mass_rename`, `mkdir`, `bookmark`, `find`, `jump`, `history`, `columns`, `config`, `compare_select`, `pattern`, `theme`, `pin`, `flatten`, `transfer`, `run_for_each`, `command_output`, `help`, `user_menu` |
| `[leader_key]`, `[copy_menu]`, `[preview_menu]`, `[fileindex_menu]` | Letters in the [menus](menus.md) |

Shortcuts go in `keybindings.toml`, not in `config.toml`.

## Function keys or other keys

If F-keys are awkward on your keyboard, untick **Prefer function keys in hints** in Options -> Configuration (`prefer_function_keys` in [`[ui]`](config.md#ui)). The footer and menus then show the other key, such as `C-c` for Copy. Both keys always work, and Help lists both.

Less obvious alternatives:

| Where | Keys |
|---|---|
| Everywhere | Quit `C-M-q`, quit without asking `C-M-x`, menu `M-m`, edit user menu `C-M-u`, new directory and open `C-M-n` |
| Jobs | Clear `C-d`, filter `C-v`, reset filter `C-M-v`, results `M-e` |
| Commands | Clear or terminate `C-d`, kill `C-k` |
| Messages | Clear `C-d` |
| Compare | Categories `C-v`, reset `C-M-v`, merge `C-c`, rename `C-t`, mass rename `C-r` |
| Find | View `C-v` or `C-M-v`, edit `M-e`, parent directories `C-p`, mark / unmark all `C-s` / `C-M-s`, by pattern `C-g` / `C-M-g` |
| Fullscreen preview | Reload `R`, raw `r`, style `t` |

## Errors

`pc` does not start with an invalid file, and the message names the problem. A reload with an invalid file shows an error and keeps the current keys. Common causes:

- an unknown action or key name, or an action in the wrong table
- the same key for two actions in one table
- a value that is not a list of strings
- a menu letter that is invalid or used twice

## Testing your terminal

If a shortcut does nothing, choose Options -> Test keyboard and press **Test**. It asks for six keys, and each stands for a group:

| Key | If it fails | Also affected |
|---|---|---|
| `Ctrl+M` | The terminal or tmux does not support extended keys | `C-i`, `C-h`, `C-j`, `S-Enter`, `S-Tab` |
| `Ctrl+1` | The same | `C-2`..`C-9`, `C-M-<digit>`, `C-Space` |
| `Alt+O` | Alt is not sent. On macOS, set Option to act as Meta or Esc+. | every `M-` key |
| `Ctrl+Left` | Arrow keys lose their modifiers. In tmux, check `xterm-keys` and `extended-keys`. | `M-Left`, `S-Up`, `M-S-PgDn` |
| `Shift+F3` | Shift with F-keys is not reported | `S-F2`..`S-F10` |
| `Alt+Shift+N` | Alt+Shift+letter is not reported | `M-O`, `M-D` and similar |

You get two tries per key. Press `Esc` to skip a key that does nothing.

**Explain** shows what your terminal sends for any key, in `keybindings.toml` spelling. Press `Esc` or `q` twice to leave.

### tmux

Most failures in tmux are fixed by adding this to `tmux.conf` and restarting tmux:

```
set -s extended-keys on
set -as terminal-features 'xterm*:extkeys'
```

Outside tmux, `pc` turns extended keys on itself in terminals that support it.

## Terminal limits

- `C-h` arrives as Backspace.
- `C-Enter` and `S-Enter` arrive as Enter without extended keys.
- The terminal or shell can take `C-c`, `C-Space` and `C-o`.
- Some window managers take `M-Enter`. Use `M-o` for OK.
- Ctrl+Alt combinations are unreliable.
