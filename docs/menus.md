# Menus

You can reach every command without knowing its shortcut:

| Menu | Key | Best for |
|---|---|---|
| [Leader menu](#leader-function-menu) | `:` | All commands by letter |
| [Menu bar](#menu-bar) | `F9` | Browsing commands by topic |
| [User menu](#user-menu) | `F2` or `;` | Your own commands |

![Leader menu](assets/leader-menu.png)

## Leader (function) menu

Press `:` and then the letter beside a command. `Esc` closes the menu, and `F3` shows or hides the direct shortcuts. With the [mouse](mouse.md), right click a file list or the footer.

The bottom row opens these menus, which also have their own keys:

| Menu | Key | Does |
|---|---|---|
| Copy to clipboard | `"` | Copies the file name, a file or directory URL, a git-relative path, or the contents of a text file |
| Git | `M-g` | [Filters by status, stages, commits, pushes and pulls](panels.md#git) |
| Fileindex | `<` | [Fileindex](fileindex.md) commands |

[Folder color](folder-colors.md) has its own menu on `M-C`.

Letters are set in `[leader_key]`, `[copy_menu]`, `[preview_menu]` and `[fileindex_menu]` in [`keybindings.toml`](keybindings.md). They must be unique within a menu, and upper and lower case differ. Set a letter to `""` to remove the row.

## Menu bar

Press `F9`, then a menu's letter. `Alt+letter` opens a menu directly, except Display, because `M-d` is disk usage. `Esc` steps back.

| Menu | Holds |
|---|---|
| Left, Right | Sort, columns, hidden files, history, find, jump, carousel, tree and SFTP for that panel |
| File | Copy, move, rename, delete, new directory, links, permissions, extract, rsync, flatten, selection |
| Command | User menu, run for each, split and swap, close tab, compare, find duplicates, bookmarks |
| Display | Commands, Messages, Duplicates, Jobs, shell, [status commands](status-commands.md) |
| Options | Configuration, preview settings, calibrate debounce, [test keyboard](keybindings.md#testing-your-terminal), theme, [reload configuration](config.md#reloading-while-running) |

To hide the bar, set `show_menu_bar = false` in [`[ui]`](config.md#ui).

## Menus in views

Jobs, Commands, Messages, Compare and Duplicates have their own `:` menu and menu bar with that view's commands. The fullscreen preview has only the `:` menu.

## Vi-motion mode

Press `` ` `` (or `§`) to move with `h` `j` `k` `l` and run leader letters directly, without `:`. A yellow border shows that the mode is on, and the footer lists the letters. Press the key again to leave.

The mode also works in the views and the fullscreen preview. In Commands, `k` moves the cursor, so use `S-F8` to kill a command. To disable the mode, set `vi_motion = false` in [`[ui]`](config.md#ui).

## User menu

`F2` or `;` opens your own commands from `menu.toml`. `F4` there edits the file and reloads it; if the file has an error, the menu shows it. See [Commands](commands.md) and [`[user_menu]`](config.md#user_menu).
