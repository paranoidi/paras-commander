# Mass rename

Select files in the current directory and press `S-F6` or `C-r`. A live preview shows each old and new name, and nothing changes until you confirm. With nothing selected, the same keys [rename one entry](fileoperations.md#rename).

OK is blocked while a new name is illegal, duplicate or already taken; those rows are marked. Swapping names (a to b, b to a) is safe.

In [Compare](compare-directories.md#renaming), `S-F6` renames files of the chosen column.

## Modes

| Mode | What it does |
|---|---|
| **Simple (replace text)** | Replaces every Find with Replace |
| **Regular expression** | Find is a Go regular expression. Replace can use `$1`, `${1}`, `\1`, `${name}`, and `${0}` for the whole match. |
| **External $EDITOR** | Opens the names in your editor, one per line. Keep the number of lines. Save to enable OK. |
| **Capitalize** | Capitalizes the first letter. Options: **Capitalize each word**, and **Treat punctuation as separators**. |

## Options

- **Ignore extension** (`M-x`, on): leaves the part after the last dot alone. Not used by External $EDITOR.
- **Case insensitive**: for Simple and Regular expression.
- **Trim whitespace**: removes spaces at the start and end of new names.
- **Show only modified**: hides unchanged rows in the preview.

In the preview, red text is removed, yellow is replaced and green is new.

## Pad numbers with zeros

In Regular expression mode, `${N:W}` pads group `N` with zeros to `W` characters:

| Find | Replace | Before | After |
|---|---|---|---|
| `\d+` | `${0:3}` | `midsummer 1.jpg` | `midsummer 001.jpg` |
| `F(\d+)` | `F${1:2}` | `fjord F5.mp4` | `fjord F05.mp4` |
| `(\d+)(\D*)$` | `${1:3}${2}` | `game night 7 round 5.jpg` | `game night 7 round 005.jpg` |

`\d+` pads every number in the name; the last row pads only the last one. The built-in patterns *Pad last number to 2 digits* and *3 digits* (`F2`) do the same.

## Several passes and saved patterns

| Key | Does |
|---|---|
| `M-a` | Apply: rename now, keep the dialog open and the files selected for the next rule |
| `F5` | Save the pattern with its options |
| `F2` | Load a saved pattern |
| `F3` | Patterns used this session |
| `F8` (in a list) | Delete the saved pattern |

Patterns are stored in `patterns.toml` in the config directory. See [`[mass_rename]`](config.md#mass_rename).
