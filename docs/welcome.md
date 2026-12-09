# Welcome screen

When `pc` starts it opens a short welcome screen with two setup steps worth doing once per terminal:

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

The keys named in the second line are the ones your keybindings bind to help and the menu, so they follow any rebinding.

## Setup steps

Move the cursor over a step with Up and Down and press Enter (or double click it) to open its dialog in place of the welcome screen; Calibrate debounce starts measuring right away, Test keyboard opens on its buttons. `Alt+D` opens Calibrate debounce and `Alt+K` opens Test keyboard from anywhere in the welcome screen. Down on the last step moves on to the checkboxes. When the step's dialog closes you are back on the welcome screen with the step updated.

- **Calibrate debounce** is the Options → Calibrate Debounce dialog: it measures your key repeat and sets how long `pc` waits before reloading previews while a key is held. Press the key you want to measure and hold it; Esc stops the measurement and returns to the welcome screen. The step counts as done once you apply the dialog with OK.
- **Test keyboard** is the Options → Test keyboard check ([Testing your terminal](keybindings.md#testing-your-terminal)). Press Test to run it. The step counts as done once a run reaches its summary, whatever the results; skipped keys count as well, and Explain does not count.

A done step gets a green check mark and reads `done`. Doing a step again keeps it done. Both marks are remembered across restarts (`debounce_calibrated` and `keyboard_tested` under `[ui]` in `config.toml`, see [Config](config.md#ui)).

## Function keys in hints

**Prefer function keys in hints** (`Alt+P`) chooses whether the footer and the menus show F-keys (`F5 Copy`) or the other key of each action (`C-c Copy`), for terminals and keyboards where F-keys are awkward. It is saved and applied as soon as you toggle it (`prefer_function_keys` under `[ui]`, see [Function keys or other keys](keybindings.md)), and the "Press F1 …" line follows it. The same checkbox is in the Configuration dialog.

## Showing it at startup

The **Show this screen at startup** checkbox is saved as soon as you toggle it (`show_welcome` under `[ui]`). With it off the screen no longer opens at startup. To bring it back, set `show_welcome = true` again, or bind the welcome screen to a key in `keybindings.toml` (it has no default key and no menu entry). Esc or Close dismisses it. It does not open in [chooser mode](chooser-mode.md). Started with `-dev`, `pc` opens it every time regardless of the checkbox.
