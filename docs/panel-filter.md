# Panel filter

Press `M-f` (leader `F`) to show only matching entries. To clear the filter, press `M-f` twice.

To mark entries instead of hiding the others, use [Select group](selections.md#select-and-unselect-group).

## Set a filter

Type a pattern, tick file types, or both. An entry must match both.

| You type | Matches |
|---|---|
| `notes` | names containing "notes" |
| `*.log` | the whole name against a shell pattern (used once the text has `*` or `?`) |

| Option | Key | Effect |
|---|---|---|
| Simple / auto shell (default), Shell patterns, Regular expression | `M-l`, `M-s`, `M-r` | How the pattern is read |
| Both (default), Files, Dirs | `M-h`, `M-i`, `M-d` | [What to filter](#files-directories-or-both) |
| Videos, Pictures, Archives, Audio, Documents | `M-v`, `M-p`, `M-a`, `M-u`, `M-t` | Show files of any ticked type |
| Exclude matches | `M-x` | Show what does not match |
| This directory only | `M-y` | [Keep the filter here](#this-directory-only) |
| Case sensitive | `M-e` | Applies to every mode |
| Include meta, Only meta | `M-m`, `M-n` | Match [meta column](meta-columns.md) values too, or only those |

`Tab` moves between groups. File types are set in `[filter.types]`; see [`[filter]`](config.md#filter).

The pattern starts as a dimmed suggestion from the cursor file, such as `*.stl`: Enter accepts it, typing replaces it. If a filter is active, the dialog opens with its settings.

The panel border shows the active filter, for example `Filter: files *.go`. **Clear filter** also removes a git filter.

### Files, directories or both

Each choice shows how many entries it would match.

- **Both** filters files and directories.
- **Files** filters files and keeps every directory visible, so you can keep browsing.
- **Dirs** filters directories and hides all files. File types are ignored.

File types never match a directory: with Both, a ticked type and no pattern, all directories are hidden. `..` is always visible. In tree view, a match keeps its parent folders visible.

### This directory only

A filter normally follows the panel to every directory. Tick **This directory only** to keep it on the current one. It returns whenever you come back, until you clear it or quit. The border shows `Filter (here): *.go`.

- Several directories can each have their own filter, kept per [tab](tabs.md).
- It wins over a filter that follows the panel.
- In tree view it covers only the directory's own entries. Tick **Applies to tree leaves** to filter inside expanded folders too.

## Saved patterns and history

These keys work in the Filter, Select group and Unselect group dialogs:

| Key | Does |
|---|---|
| `F5` | Save the pattern with its options. An existing name is replaced; `F5` again lists the saved ones. |
| `F2` | Load a saved pattern; then press OK to apply it |
| `F3` | Recall a pattern used this session |
| `F8` (in a list) | Delete the entry |

All the dialogs share the saved patterns, and each ignores options it does not have. Patterns are stored in `filters.toml` in the config directory. A pattern saved with "This directory only" applies to the directory you load it in.

## Compare view

`M-f` filters the rows by file name, on top of the category filter. [Merge](compare-directories.md#merge) then acts only on the rows shown. `S-F3` resets all filters.

## Find duplicates view

`M-f` shows a duplicate group when any of its copies matches, and always shows the whole group. **Exclude matches** shows groups where no copy matches. A rescan clears the filter.

Files you marked stay marked while the filter hides them, and **deleting includes them**.
