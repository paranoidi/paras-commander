# Welcome screen

The welcome screen opens at startup and offers two setup steps. Do each once per terminal, then untick **Show this screen at startup**.

```
┌──────────────────── Welcome to Paras Commander ────────────────────┐
│ A twin-panel file manager for the terminal.                        │
│ Press F1 at any time for help, F9 for the menu.                    │
│                                                                    │
│ Set up your terminal                                               │
│ ? Calibrate debounce   tunes how fast held keys move the cursor    │
│ ? Test keyboard        checks Ctrl/Alt shortcuts reach pc          │
│                                                                    │
│ [x] Prefer function keys in hints                                  │
│ [x] Show this screen at startup                                    │
├────────────────────────────────────────────────────────────────────┤
│                             [ Close ]                              │
└────────────────────────────────────────────────────────────────────┘
```

## Setup steps

Select a step with Up and Down and press Enter, or double click it.

| Step | Key | What to do | Done when |
|---|---|---|---|
| **Calibrate debounce** | `Alt+D` | Press and hold the key you want to measure. This sets how long `pc` waits before it reloads previews while a key is held. Esc stops. | you apply the dialog with OK |
| **Test keyboard** | `Alt+K` | Press Test and follow the prompts. See [Testing your terminal](keybindings.md#testing-your-terminal). | a run reaches its summary, whatever the results |

A finished step gets a green check mark, which is remembered across restarts. Both steps are also in the Options menu.

## Checkboxes

Both are saved as soon as you toggle them.

- **Prefer function keys in hints** (`Alt+P`): show F-keys (`F5 Copy`) in the footer and menus, or the other key of each action (`C-c Copy`). See [Function keys or other keys](keybindings.md#function-keys-or-other-keys).
- **Show this screen at startup**: untick to stop the screen opening. To bring it back, set `show_welcome = true` under [`[ui]`](config.md#ui), or bind the welcome screen to a key; it has no default key or menu entry.

The screen never opens in [chooser mode](chooser-mode.md), and always opens with `pc -dev`.
