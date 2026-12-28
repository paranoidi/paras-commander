# Panel filter

M-f (leader `F`, rebindable in `keybindings.toml`) opens the Filter dialog, which narrows the active panel to matching entries. To mark entries instead of hiding the rest, use [Select group](selections.md#select-and-unselect-group).

The buttons are OK and Cancel, plus **Clear filter** (M-f) while a filter is active. Clear filter removes the filter and closes the dialog; in a panel it removes the filter you currently see, including a git status filter. OK with an empty pattern and no type checked also clears it.

While a filter set with this dialog is active, reopening the dialog shows that filter's settings (pattern, mode, types and options), ready to adjust. Otherwise the pattern opens prefilled with the extension of the file under the cursor (e.g. `*.stl`), shown dimmed: Enter uses it, typing replaces it, editing keys keep it. Directories and files without an extension open empty. In Compare and Find duplicates the cursor row is used the same way. Each panel, Compare and Find duplicates remember their own filter.

## Pattern

Pick how the pattern is read: Simple / auto shell (the default), Shell patterns (`*.log`), or Regular expression. Simple / auto shell matches the text anywhere in the name (`notes` finds `old-notes.txt`); as soon as the pattern contains `*` or `?` it is read as a shell pattern instead, which must match the whole name (`*.log`). `[` alone does not switch, so `[1080p]` still finds names containing it. "Case sensitive" applies to every mode (regex included). With meta columns present, "Include meta" also matches column values and "Only meta" matches them exclusively.

## File types

Videos, Pictures, Archives, Audio and Documents are checkboxes beside the mode radios. Checking several shows files of any checked type. What counts as each type is configurable, see `[filter.types]` in [config.md](config.md).

## Combining

A file matches when it matches the checked types **and** the pattern; an empty pattern means types only. Types are file extensions, so they narrow files only: a directory matches on the pattern alone, and with types checked and no pattern no directory matches.

The Both, Files and Dirs options (the row under the pattern) pick which entries the pattern filters:

- **Both** (the default): files and directories are filtered alike. In tree view a matching entry keeps its parent folders visible.
- **Files**: only files are filtered. Every directory stays visible, so you can keep browsing with a filter such as `*.go` and see just the Go files in each directory. In tree view, expanded directories stay listed even when nothing inside them matches.
- **Dirs**: only directories are filtered and every file is hidden. Use it to find a folder by name. The type checkboxes are shown disabled: they cannot be focused or toggled and the checked types are ignored. They keep their state and apply again when you switch away from Dirs.

The `..` entry is never hidden.

## Exclude matches

"Exclude matches" shows the entries that do not match, among the entries Files / Dirs / Both select: with Files, excluding `*.go` lists every directory and the files that are not Go files.

## This directory only

A panel filter normally follows the panel into every directory. Check "This directory only" to bind it to the directory you are in: every other directory, deeper ones included, is shown unfiltered, and the filter is active again whenever you return, until you clear it there. The border names such a filter `Filter (here): *.go`.

- Several directories can each have their own filter. They are kept per panel tab until pc exits; a new tab starts with a copy.
- A directory's own filter wins over one that follows the panel. Clearing it brings the other one back, if there is one.
- Applying a filter replaces the one you currently see, so checking the box on an active filter stops it from following the panel, and unchecking it lets it follow the panel again.

In tree view such a filter narrows only the directory's own entries: a folder that stays visible shows all its contents when expanded, and the contents of a hidden folder are hidden with it. Check "Applies to tree leaves" to filter the contents of expanded folders too; a match then keeps its parent folders visible. This checkbox is available only with "This directory only"; a filter that follows the panel always covers the whole tree.

Both are off by default, and are stored with saved patterns and in the history. A loaded pattern with "This directory only" applies to the directory you are in when you press OK, not the one it was saved in.

## Keys

Alt+letter toggles the underlined option: Simple / auto shell L, Shell patterns S, Regular expression R, Videos V, Pictures P, Archives A, Audio U, Documents T, Files I, Dirs D, Both H, Exclude matches X, This directory only Y, Case sensitive E, Include meta M, Only meta N; Alt+F presses Clear filter when it is shown (otherwise it moves a word forward in the pattern). Tab jumps between the mode radios, type checkboxes, pattern, options and buttons.

The panel border shows the active filter, for example `Filter: not report Videos, Audio`. A scope other than Both is named first: `Filter: files *.go` for Files, `Filter: dirs 2024*` for Dirs. Each of the Both / Files / Dirs radios shows a live count of what choosing it would match, as the number of files and of folders (`Files 12 <file icon>`, `Both 12 <file icon> 5 <folder icon>`, or `Both 12f 5d` when Nerd Font icons are off); a zero count is left out, so a radio whose scope matches nothing shows no count. Checked types narrow files only, so directories are counted by the pattern in both Both and Dirs. When the scope radios are hidden (Compare and Find duplicates rows) the count sits beside the Pattern label instead.

## Saved patterns and history

A pattern together with its mode, file types and options can be saved and reused, in the Filter dialog and in the Select and Unselect group dialogs:

- `F5` saves it: enter a name and an optional description. Saving under an existing name replaces that pattern. `F5` again in the name prompt lists the saved patterns to overwrite; the overwritten pattern keeps its description unless you typed a new one.
- `F2` lists the saved patterns; type to narrow the list. `Enter` fills the dialog from the selected pattern, then OK applies it.
- `F3` lists the patterns applied this session in that dialog, most recent first. Filter and Select group keep separate lists, which last until pc exits.
- `F8` in either list deletes the selected entry.

Both dialogs share one list of saved patterns, so a pattern saved in Filter can be loaded in Select group and the other way round. The lists open on the pattern you last loaded or saved. A loaded pattern keeps only the options the dialog shows:

- Exclude matches applies in Filter only, Match whole path in Select group only (where that checkbox is shown).
- This directory only and Applies to tree leaves apply only when filtering a panel; Select group ignores them.
- In the Compare and Find duplicates views, Filter ignores Both / Files / Dirs and the meta options.
- Without meta columns, the meta options are ignored.

Saved patterns live in `filters.toml` in the config directory ([`[filter] file`](config.md#filter)). The keys can be rebound under `[dialog.pattern]` in `keybindings.toml`.

## Compare view

In the Compare panels view M-f (leader letter `f`) opens the same dialog and filters the result rows by file name (the basename of the row's path). It stacks with the category filter (F3) and the empty-file toggle, and merge (F5) only sees the rows that remain. Rows are always files, so the meta, Files / Dirs / Both and This directory only options are not shown. The border shows the pattern after the category, for example `All · Filter: *.jpg`. Clear filter, OK with an empty pattern, or S-F3 (reset filter) removes it; the category filter stays.

## Find duplicates view

In the Find duplicates results view M-f (leader letter `f`) opens the same dialog and filters whole duplicate groups: a group is shown when any of its copies has a file name that matches (types and pattern), and Exclude matches shows the groups where no copy matches. A shown group keeps all its copies, in both the groups tree and the directory tree. Rows are always files, so the meta, Files / Dirs / Both and This directory only options are not shown. The border shows the pattern, for example `View: Dirs · Filter: *.jpg`. Clear filter or OK with an empty pattern removes it, and a rescan resets it.

Marks on files in groups the filter hides are kept and still counted: deleting acts on every marked file, shown or not.

## Select group

The Select group (see [Selections](selections.md#select-and-unselect-group)) (`+`) and Unselect group (`-`) dialogs, in the panel, in Find results and in Find duplicates results, have the same mode radios and the same Videos, Pictures, Archives, Audio and Documents checkboxes (same `[filter.types]` config), and every option shared with Filter uses the same Alt letter. Checked types are OR-ed and AND-ed with the pattern; an empty pattern with types checked selects every file of those types, and an empty pattern with no types selects nothing. Types always match the file name, even with "Match whole path". They have the same Files / Dirs / Both row: Files (the default) selects only files, Dirs only directories, Both either; as in Filter, Dirs disables the type checkboxes and ignores the types. There is no Exclude matches or This directory only. Match whole path (Find results, Find duplicates results and the command output dialog) is M-w. In a finished user-menu output dialog the same dialogs act on the paths detected in the output (see the user menu section of [config.md](config.md)).
