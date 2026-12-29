# Path completion

Type in any path field and `pc` suggests matching entries. Press `Tab` to accept.

## Keys

| Key | Does |
|---|---|
| `Tab` | Accept the only suggestion, or move to the next one |
| `Up` / `Down` | Move in the list |
| `Enter` | Accept the highlighted suggestion. Press again to confirm the dialog. |
| `Esc` | Close the list, not the dialog |
| `*` or <code>&#124;</code> | Pick from bookmarks, tabs, history and pins |

After you accept a directory, type to continue, or press `Tab` to list what is in it.

## Suggestions

Names that start with what you typed come first, then fuzzy matches that ignore case.

When only one name fits, the rest of it appears dimmed after the cursor instead of in a list. `Tab` accepts it. `Enter` ignores it and confirms the dialog.

Only directories are suggested for flatten, and for copying or moving a directory or several items.

## Create a missing directory

A path that does not exist turns red. End it with `/` and press `Enter` on **Create directory** to create it and any missing parents. Local paths only.

## Settings

The [path picker](navigation.md#bookmarks-and-the-path-picker) keys are under `[dialog.input]` in [`keybindings.toml`](keybindings.md). Unbind `|` there if you need to type it in a name. Colors are in `[dialog.completion]` and icons in `[icons.dialog.completion]` of the [theme](themes.md).
