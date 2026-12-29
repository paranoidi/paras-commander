# Shortcuts

Press `F1` for every key in the current view. These are the ones to learn first; `C-` is Ctrl, `M-` is Alt and `S-` is Shift.

## File browser

| Key | Does | Key | Does |
|---|---|---|---|
| `Tab` | Switch panel | `F3` | [Preview](quick-view-preview.md) |
| typing | Jump to a name | `F4` | Edit |
| `Insert`, `Space` | [Select](selections.md) | `F5` | [Copy](fileoperations.md) |
| `/` | [Go to a path](navigation.md) | `F6` | Move |
| `M-c` | Jump to a directory | `S-F6` | Rename |
| `C-f` | [Find](find-files.md) | `F7` | New directory |
| `M-f` | [Filter](panel-filter.md) | `F8` | Delete |
| `M-←` / `M-→` | Back / forward | `F2` | [User menu](commands.md) |
| `M-b` | Bookmarks | `F9` | [Menu bar](menus.md) |
| `M-s` | [Sort](panels.md#sorting) | `:` | Leader menu |
| `M-.` | Hidden files | `M-j` | [Jobs](jobs.md) |
| `S-F3` | Quick view | `C-o` | [Shell](subshell.md) |

## Panel tabs

| Key | Does |
|---|---|
| `C-1` to `C-9` | Show that tab, or open it as a copy of the current one |
| `C-M-1` to `C-M-9` | Move the tab to that slot of the other panel |
| `C-w` | Close the tab |

The number keys need a terminal with extended keys. See [Panel tabs](tabs.md#terminal-support).

## Dialogs

| Key | Does |
|---|---|
| `M-o`, `M-Enter`, `C-Enter` | OK |
| `Esc`, `M-c` | Cancel |
| `Alt+letter` | The button or option with that letter underlined. The letter alone also works outside a text field, except in conflict, delete and remove-empty-directories dialogs. |
| `F4` | Edit the configuration file, in the Configuration, Columns and user menu dialogs |

If `M-Enter` or `C-Enter` does nothing, your window manager or terminal takes it; use `M-o`.

## Text input

| Key | Does |
|---|---|
| `C-a` / `C-e` | Start / end of line |
| `M-b` / `M-f` | Word left / right |
| `C-w` | Delete back to the previous space or `/` |
| `M-Backspace` / `M-d` | Delete the previous / next word |
| `C-u` / `C-k` | Delete to the start / end of the line |
| `C-l` | Delete the whole line |
| `C-y` | Paste what you last deleted. Deletions in a row come back together. |
| `M-u` / `M-l` / `M-t` | Uppercase / lowercase / capitalize the word |
| `C-r`, `C-d` | Restore the default value |
| `*`, <code>&#124;</code> | In path fields: pick from bookmarks, tabs, history and pins |

## How the keys are chosen

- **F-keys** follow Midnight Commander. Shift gives a variant of the same job.
- **Plain letters** search, so they are never commands in a panel.
- **Alt** changes what you see. **Ctrl** makes changes.
- **Views and dialogs** can give a key their own meaning while they have the focus.

You can change every key. See [Keybindings](keybindings.md).
