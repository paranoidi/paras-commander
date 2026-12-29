# Subshell and terminal panel

Press `C-o` for a full-screen shell in the active panel's directory, and `C-o` again to return. It is the same shell each time, so history, variables and running programs stay.

| Key | Does |
|---|---|
| `C-o` | Shell on or off (leader `O`, or Display -> Open shell) |
| `M-Enter`, `S-Enter` | Type the selected file names into the shell, then switch to it |
| `C-M-p` | Show or hide the [terminal panel](#terminal-panel) |
| `M-p` | Focus the terminal panel, or leave it |

## Directories stay in step

- **To the shell:** `pc` changes the shell to the panel's directory and keeps anything you had typed. It does not do this while a program runs, or from an SFTP panel.
- **Back to the panel:** the panel goes to the shell's directory. Turn this off with `sync_cwd_on_return = false`.

`exit` ends the shell; the next `C-o` starts a new one.

## Sending file names

`M-Enter` types the selected files' full paths, quoted, or the highlighted file's. It does not press Enter, so you can finish the command first. It needs a local panel and a shell that is not busy.

## Terminal panel

The same shell can show as a strip above the footer while you browse. `C-M-p` shows it, `M-p` focuses it.

While it has focus:

- `C-k` / `C-j` make it taller / shorter.
- `C-o` opens the full-screen shell.
- All other keys go to the shell, including `F1` and `F10`.

Hiding the panel does not stop the shell. The panel has no scrollback or truecolor. [Run for each](commands.md#run-for-each) with a pseudo-TTY uses the panel until it is done.

## Settings

[`[shell]`](config.md#shell) sets the shell command, the panel height and whether the shell persists. Panel keys are under `[terminal]` in [`keybindings.toml`](keybindings.md).

Without a persistent shell (turned off, not on Linux, or with a custom `command`), `C-o` runs a new shell and returns when it exits. This needs a local panel.

## Shell notes

- **zsh:** `setopt HIST_IGNORE_SPACE` keeps the `cd` lines from `pc` out of your history.
- **bash 5.1 and newer:** if `PROMPT_COMMAND` is an array, `pc` adds its hook to the string form.
- **fish:** 3.0 to 4.2 are supported.
