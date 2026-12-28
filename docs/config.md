# config.toml reference

Paras Commander reads its general settings from `config.toml`. The file is
optional — any key you omit falls back to a built-in default, and any
out-of-range value you do set is clamped back into a valid range rather than
causing a startup error. An unknown key, however, is rejected at load time
(useful for catching typos).

## Location

`config.toml` lives at `$XDG_CONFIG_HOME/pc/config.toml`, or
`~/.config/pc/config.toml` if `XDG_CONFIG_HOME` is unset.

## Generating a fresh example

Run:

```sh
pc --config-stub
```

This writes a `config.toml` containing every key at its current built-in
default, plus `keybindings.toml`, `menu.toml`, `meta.toml`, `pools.toml`,
`status.toml`, `patterns.toml` (the built-in example mass-rename patterns), and empty
`column-profiles.toml` and `filters.toml`. Existing files are
left unchanged. It's the fastest way to get a copy of every available key, correctly
named and up to date with the installed binary — treat it as more
authoritative than any example in this document if the two ever disagree.

## Reloading while running

**Options → Reload configuration** (F9 opens the menu bar) re-reads
`config.toml`, `keybindings.toml` and the themes directory without restarting.
All three are loaded and checked first. If any of them fails (an unknown key, an
invalid shortcut, a theme that cannot be found), an error toast names the
problem and nothing changes. Otherwise everything is applied at once and a toast
confirms it. Session-only toggles of saved settings, such as the zoom and pane
split overrides, return to their configured values.

These settings drive background machinery that is set up once at startup. A
reload keeps them at their running values and the toast warns that a restart is
needed:

- `[jobs]`, `[operations]`, `[adaptive_io]`, `[fileindex]`, `[pools]`
- `[compare].read_buffer_kib`, `[commands].force_color`
- `[panels].watch_directories`, `[panels].refresh_interval_ms`, `[panels].respect_gitignore`, `[panels].dolphin_folder_colors`

`menu.toml`, `meta.toml` and `status.toml` are read when they are used, so they
need no reload.

## Related but separate files

These live alongside `config.toml` in the same config directory but are
**not** part of it — each is its own TOML file with its own keys:

| File | Purpose | Referenced from config.toml via |
|---|---|---|
| `keybindings.toml` | Keyboard shortcuts. **Warning:** it has its own `[jobs]` and `[dialog.input]` tables that are unrelated to config.toml's `[jobs]` table — same table name, different file, different purpose. | — |
| `menu.toml` | User menu (F2 or `;`) command definitions. | `[user_menu].file` |
| `meta.toml` | Meta column command definitions. | `[meta].file` |
| `pools.toml` | Worker pool definitions. | `[pools].file` |
| `patterns.toml` | Saved mass-rename find/replace patterns. | `[mass_rename].file` |
| `column-profiles.toml` | Saved [column profiles](columns.md). | `[columns].file` |
| `filters.toml` | Saved [Filter and Select group patterns](panel-filter.md#saved-patterns-and-history). | `[filter].file` |
| `status.toml` | Menu-bar [status commands](status-commands.md) and which are shown. See [`status.toml`](#statustoml). | — |
| `themes/*.toml` | Color themes. | top-level `theme` key |

## Contents

- [General (root keys)](#general-root-keys)
- [\[panels\]](#panels)
- [\[disk_usage\]](#disk_usage)
- [\[adaptive_io\]](#adaptive_io)
- [\[carousel\]](#carousel)
- [\[ui\]](#ui)
- [\[ui.zoom\]](#uizoom)
- [\[ui.scroll\]](#uiscroll)
- [\[ui.find\]](#uifind)
- [\[ui.status\]](#uistatus)
- [\[filter\]](#filter)
- [\[jobs\]](#jobs)
- [\[operations\]](#operations)
- [\[logging\]](#logging)
- [\[bookmarks\]](#bookmarks)
- [\[user_menu\]](#user_menu)
- [\[commands\]](#commands)
- [\[preview\]](#preview)
- [\[sftp\]](#sftp)
- [\[editor\]](#editor)
- [\[shell\]](#shell)
- [\[meta\]](#meta)
- [\[pools\]](#pools)
- [\[compare\]](#compare)
- [\[dedup\]](#dedup)
- [\[fileindex\]](#fileindex)
- [status.toml](#statustoml)

## General (root keys)

Keys at the top level of the file, outside any `[table]`.

| Key | Type | Default | Description |
|---|---|---|---|
| `theme` | string | `"default"` | Name of the active color theme (see `themes/`). |

## `[panels]`

File panel browsing, sorting, and listing.

| Key | Type | Default | Description |
|---|---|---|---|
| `show_hidden` | bool | `false` | Show dotfiles and other hidden entries in panel listings on startup. |
| `respect_gitignore` | bool | `true` | Hide files matched by `.gitignore` in panel listings. |
| `dolphin_folder_colors` | bool | `false` | Show folder colours set in KDE Dolphin, read from each directory's `.directory` file. Costs one extra file open per listed directory, so it is off by default. Needs a restart. See [Folder colors](folder-colors.md). |
| `default_sort` | string | `"name"` | Default panel sort order: `"name"`, `"extension"`, `"size"`, or `"mtime"`. Panels can also be sorted by an active meta column (see `[meta]`) from the in-app Sort dialog, showing up to 4 active columns; this is not settable here since meta columns are only known once a panel activates them (a meta.toml entry can request it automatically via `sort_on_activation`, see `[meta]`). A meta-column value is compared numerically when it parses as a number, and sorts last when empty, missing, or still running. A column whose values are all numeric sorts high-first (e.g. a 0–10 score lists 10 first); other columns sort A→Z. The header sort arrow points toward the larger values: `↓` when they grow down the list, `↑` when they shrink. Once every value for the sorted column has arrived, the panel re-sorts after `[disk_usage] idle_sort_delay_ms` of inactivity rather than reshuffling live as results stream in. |
| `default_column_profile` | string | `"brief"` | [Column profile](columns.md) both panels start with: a built-in (`"modified"`, `"permissions"`, `"ownership"`, `"permissions-ownership"`, `"brief"`, `"index"`, `"tag-list"`) or a saved profile. An unknown name shows a warning and uses `"brief"`. Set from the Columns dialog's profile list with `F6`. |
| `sync_columns` | bool | `false` | Whether the Columns dialog's "Same columns in both panels" box is ticked at startup, see [Column profiles](columns.md). The dialog changes it for the session only and never writes it here. |
| `sort_reverse` | bool | `false` | Reverse the default sort order (for meta columns, relative to each column's own default: high-first for numeric, A→Z for text). |
| `directories_first` | bool | `true` | List directories before files regardless of sort order. |
| `refresh_interval_ms` | int | `2500` | How often panels re-read their directory from disk in the background. `0` disables automatic refresh; non-zero values are clamped to 200–60000. A panel's next refresh starts no sooner than 4x the duration of its previous one (start-to-start), so a slow network directory isn't re-read continuously; fast directories are unaffected. |
| `watch_directories` | bool | `true` | Re-list a panel as soon as the OS reports a change in the directory it shows (and in expanded tree directories), instead of waiting for the next `refresh_interval_ms` tick. Linux only (inotify), local paths only; SFTP, `fileindex://` and other platforms use the periodic refresh alone. The periodic refresh keeps running either way, so `refresh_interval_ms` is unaffected. Turn it off on filesystems where inotify misbehaves. |
| `open_files_externally` | bool | `true` | Open non-executable files with the OS-associated external application (`xdg-open`) on Enter. Directories always navigate. With the cursor on a file and a selection, Enter opens the selected files (not directories) in their shared default application (a confirmation appears above 5 files); mixed applications show an error. Right opens only the highlighted file. Without `xdg-open` on PATH the file opens in the full-screen preview instead. |
| `run_executables_on_enter` | bool | `true` | Run executable files directly when pressing Enter on them. |
| `execute_rules` | array of tables | see below | Per-pattern rules choosing background vs. foreground mode for Enter-executed files — see below. |
| `shell_patterns` | bool | `true` | Selects glob matching (`filepath.Match`, `true`, default) vs. regexp matching (`false`) for every `execute_rules` rule's `f`/`d` predicates. |
| `pending_marker_delay_ms` | int | `800` | How long a meta command, a directory-size scan or a fileindex background check must be pending before it shows the pending icon (meta columns, the directory size column, the fileindex `checking` icon), so fast work does not flash it. `0` shows the icon immediately; `-1` never shows it (cells stay blank, and fileindex rows keep their indexed icon, until the value arrives); values below `-1` reset to `800`. The folder icon change while a scan is pending is not delayed. |
| `tree_restore_timeout_ms` | int | `1500` | In tree view, how long navigating into a directory waits (measured from the start of the load, so the directory's own listing time counts) for its remembered expanded folders before showing the listing. Folders fetched in time stay expanded; the rest collapse and a "Slow filesystem, reverted to collapsed state" message appears. Only navigation is capped: refreshing the current directory keeps its tree. Non-positive values reset to `1500`. |

Each `[[panels.execute_rules]]` entry has a `when` array and a `background` flag:

```toml
[[panels.execute_rules]]
when = ["f *.AppImage", "f *.appimage"]
background = true
```

`when` uses the same predicate language as `[[preview.commands]]`/`[[entry]]` in `meta.toml`:
`f <pattern>` matches the file name, `t <letters>` matches by type, combined with `!`/`&`/`|`.
Rules are tried top-to-bottom against the executed file; the first rule whose `when` matches
decides the mode, and later rules are not tried. No match keeps the default: foreground, switching
to the Commands view immediately and waiting for the process to finish. `background = true` runs
the file without switching views — the file list stays visible, the run is tracked as a Commands
view row you can open later (default `M-a`) to inspect its output or
terminate it (F8/S-F8) while it's still running, and a toast only appears if it fails to
launch, exits non-zero, or writes to stderr. The built-in default rule backgrounds AppImage
launchers; add more rules for other GUI programs you run directly from a panel.

## `[disk_usage]`

Disk-usage view and background walk.

| Key | Type | Default | Description |
|---|---|---|---|
| `idle_size_sort` | bool | `true` | While a disk-usage scan is running, re-sort by size once the cursor has been idle for a moment instead of resorting on every update. |
| `idle_sort_delay_ms` | int | `500` | How long the cursor must be idle before the disk-usage idle re-sort (above) triggers. Also used as the idle delay before a panel sorted by a meta column (see `[panels] default_sort`) re-sorts once that column's values finish arriving — the two idle re-sorts share this single delay rather than each having their own. |
| `descend_into_mount_points` | bool | `false` | Let a disk-usage scan cross into other mounted filesystems instead of stopping at mount boundaries. Sizing the directory under the cursor (`M-space`) always counts it, even when it is itself a mount point; this setting still controls whether it crosses mounts nested inside it. |

## `[adaptive_io]`

One set of adaptive-concurrency values shared by **disk-usage** tree walks, **find** indexing (directory reads within a level) **directory compare** and **find duplicates** hashing reads. Each walk or hashing run starts at `initial_workers`, measures throughput over `adapt_interval_ms`, increases concurrency while the rate improves, then freezes at the best limit for that run.

| Key | Type | Default | Description |
|---|---|---|---|
| `initial_workers` | int | `1` | Starting concurrency: directory branches or file reads (minimum 1). |
| `max_workers` | int | `32` | Hard ceiling on concurrency (must be ≥ `initial_workers`). |
| `adapt_interval_ms` | int | `800` | Measure window in milliseconds (minimum 500). |

## `[carousel]`

Carousel (multi-column) panel layout.

| Key | Type | Default | Description |
|---|---|---|---|
| `split` | array of strings | `["<22", "*", "62"]` | Column widths for carousel view (parent \| center \| child), one token per column: a fixed cell count (`"16"`), a percent of remaining width (`"20%"`), the flex remainder (`"*"`), or a fit-to-content cap — `"<16"` / `"<33%"` sizes the column to the longest filename in the listing plus room for three row indicators such as the contains-selections, pin or job marks (capped at 16 characters or 33% of the panel interior); `"<<16"` / `"<<33%"` does the same but ignores extreme outlier names so they truncate instead of widening the column. Fit-to-content tokens (`<N` / `<N%` / `<<N` / `<<N%`) are only valid for the parent (index 0) and center (index 1) columns — the child column can show an embedded file preview instead of a listing, so it has no filename lengths to fit to, and a `<` / `<<` token there is rejected like any other malformed entry. Must be exactly 3 entries. Editable in Options → Configuration. |
| `show_size` | array of bools | `[false, true, true]` | Whether to show the size column in each of the 3 carousel columns. |
| `autohide_inactive_panel` | bool | `true` | Hide the inactive twin panel while the active panel is in carousel mode, giving its columns the full terminal width. The panel reappears when Tab makes it the active panel, and hides again when Tab leaves it. The hide-inactive-panel toggle overrides autohide until carousel is off on both panels. With autohide in effect, quick view from a carousel panel puts the preview in the right (bottom for a vertical split) slot. When quick view is active and occupies that slot, pressing the hide-inactive-panel toggle turns quick view off and shows the twin panel. Has no effect outside carousel mode — the normal twin-panel view is unaffected. |

## `[ui]`

General interface layout, timing, and rendering behavior.

| Key | Type | Default | Description |
|---|---|---|---|
| `show_menu_bar` | bool | `true` | Show the top menu bar. |
| `use_nerdfont_icons` | bool | `true` | Enable Nerd Font icons: shows file-type icons in panel listings and uses Nerd Font markers in dialogs (checkboxes, radios). When off, forces ASCII markers in dialogs and hides file icons. |
| `mouse` | bool | `true` | Enable mouse support (see [mouse.md](mouse.md)): in the file browser, click focuses a panel and moves its cursor, double click opens, right click opens the leader menu, dragging selects a range (or unselects it when the first row is already selected), and the wheel scrolls the panel under the pointer; menu titles, pulldown items and footer entries are clickable. While on, the terminal's own text selection needs Shift+drag (or the terminal's own modifier), and inside tmux it needs `set -g mouse on`. Toggle it in the Configuration dialog (Mouse support) or here; applies immediately when the configuration is reloaded. |
| `vi_motion` | bool | `true` | Enable vi-motion mode (see [menus.md](menus.md#vi-motion-mode)). The toggle key (`` ` `` and `§` by default, rebindable under `[main]`) switches the mode on and off in the file browser and in every view (Jobs, Messages, Commands, Compare, Dedup, Find unique files, Other copies, the F3 viewer). When false the key does nothing and the mode is always off. Applies immediately when the configuration is reloaded. |
| `prefer_function_keys` | bool | `true` | Show F-keys in the footer and in menus. When false the hint is the action's other key instead (`C-c` for Copy, `?` for Help, `C-r` for Rename), and a Shift word such as Rename in `Move`/`Rename` becomes its own footer entry whenever its key is not the Shift variant of the main one. An action with no other key keeps its F-key. Help still lists every key. Toggle it in the Configuration dialog or on the welcome screen (Prefer function keys in hints), or here; applies immediately when the configuration is reloaded. |
| `show_welcome` | bool | `true` | Open the [welcome screen](welcome.md) at startup (not in file-picker mode). `pc -dev` opens it regardless. Toggle it with the checkbox on the welcome screen or here. |
| `debounce_calibrated` | bool | `false` | The welcome screen's Calibrate debounce step is done. Set automatically when Options → Calibrate Debounce is applied with OK. |
| `keyboard_tested` | bool | `false` | The welcome screen's Test keyboard step is done. Set automatically when an Options → Test keyboard run reaches its summary. |
| `leader_menu_show_direct_keys` | bool | `true` | Show the preferred keybind after each action name in the leader menu, in every view (e.g. `Copy F5`), and the `:` fullscreen-preview menu. Toggle with **F3** while either menu is open. Hints are left out when the terminal is too small to fit them all. Does not apply to the F2 user menu or the `"` copy-path menu. |
| `narrow_panels_name_only` | bool | `true` | When a panel becomes too narrow for its listing columns, show only the name column instead of truncating everything. A panel whose name column would be under 10 cells shows only names even when this is off. |
| `tab_labels` | bool | `true` | Show each panel tab's directory name (the tags for a tag view) after its slot number in the tab bar (see [tabs.md](tabs.md)). Off shows the slot numbers only. Colors: the `[panel.tab]` theme section. |
| `tooltips` | bool | `true` | Show a tooltip (after the field has had focus for a short pause) below the focused dialog field that explains what it takes (the Find dialog's advanced fields: age, size, owner and exclude syntax). Also turns on the list of other copies shown beside the cursor file in a panel that browses with fileindex or shows the fileindex Copies column. Colors: the `[tooltip]` theme section. |
| `volume_info` | string | `"small"` | Free-space label at the right end of each file panel's top border: `full` (`313G / 1817G (17%)`: free / total and free percentage), `medium` (`313G (17%)`), `small` (`313G`), or `none` (hidden). Unknown values fall back to `small`. |
| `program_status_tmux` | string | `"auto"` | How [program status](program-status.md#tmux) reports are sent inside tmux: `"native"` (tmux handles them, needs tmux 3.9 or newer), `"passthrough"` (sent past tmux to the outer terminal, needs `allow-passthrough`), or `"auto"` (native on tmux 3.9 or newer, otherwise passthrough). No effect outside tmux. Unknown values fall back to `auto`. |
| `other_copies_orientation` | string | `"stacked"` | How the [Other copies](fileindex.md#other-copies) view opens: `"stacked"`, `"side_by_side"`, or `"follow"` to use the file panels' current orientation. Too few terminal rows for stacked follows the file panels. |
| `other_panel_match_marks` | bool | `true` | When the two panels show different directories, mark rows in each panel whose name also exists in the other panel's directory with a dim suffix icon; the name under the active panel's cursor is marked in cyan (in both panels) and the mark follows the cursor. In tree mode the compared directory is the cursor's expanded folder when the cursor sits on one, otherwise the folder containing the cursor row; only rows directly in that directory are marked. Colors: `[panel.row.mark] other_match` / `other_match.cursor`, icon `[icons.filelist] other_match`. |
| `panel_entry_counts` | bool | `true` | Show the number of files and folders in each file panel's listing (the `..` row excluded) on the bottom border, at the left end of the right-hand group of indicators. Zero counts are omitted and nothing is shown for an empty listing. The count is dropped when the panel is too narrow for it; every other indicator takes priority. Color: `[panel.status] entry_count`, icons `[icons.count] files` / `folders` (written as `12f 5d` when `use_nerdfont_icons` is off). Editable in Options → Configuration (**Show file and folder counts**). |
| `screen_render_hash_cache` | bool | `true` | Skip re-drawing the terminal screen when nothing actually changed since the last frame — reduces flicker and I/O over slow connections. Not used in the fullscreen file viewer, where scrolling changes the whole screen anyway. |
| `key_repeat_debounce_ms` | int | `45` | Coalesces rapid repeated key presses for cheap targets — file-list cursor steps, directory listings (quick-view directory overlay, carousel child listing, panel sync follow, and in the Duplicates view the browse panel, Copies pane and related-row hints), text-file previews (highlighted in-process by Chroma, or by an external `mode = "external"` command), and reads of older rows in the jobs view's Operations panel — so they don't reload on every single step. Calibrate it in **Options → Calibrate Debounce**, which holds a key down for 3 separate rounds and sets this to the average measured repeat interval plus a small margin. `0` disables debouncing everywhere, including media previews; values above 10000 are clamped. |
| `media_preview_debounce_ms` | int | `500` | Replaces `key_repeat_debounce_ms` when the coalesced quick-view/carousel target is a heavy media preview: an image or video/audio file, a file or directory served by a `[[preview.commands]]` rule, or an F3 style-picker re-highlight. Text files always use `key_repeat_debounce_ms` instead, and so does an image or video that prefetch has already prepared (see `prefetch`), since showing it takes no more work than sending it to the terminal. Media previews spawn subprocesses or re-emit sixel/Kitty payloads to the terminal, far more expensive than listing a directory or highlighting text in-process, so they wait longer before a held nav key lets one through. Only selects the delay: `key_repeat_debounce_ms = 0` still disables debouncing for every target. Values above 10000 are clamped. **Options → Calibrate Debounce** sets this alongside `key_repeat_debounce_ms`, from the same 3 hold rounds: it takes the largest measured press-to-first-repeat delay (the worst case, so the debounce outlasts it every time) plus a margin. |
| `path_picker_validate_delay_ms` | int | `200` | Delay after the path-picker filter changes before checking whether the typed path exists on disk. |
| `selection_size_scan_debounce_ms` | int | `100` | Delay after the panel selection, Find dialog marked selection, or an open delete-confirmation dialog's source selection changes before checking which directories still need a background disk-usage scan (stats each one to check mount boundaries). Runs off the main goroutine so a large selection change (e.g. select-all across thousands of directories) doesn't block input handling. `0` runs on the next scheduler tick; values above 30000 are clamped. |
| `selected_panel_max_rows` | int | `0` (→ 5) | Maximum visible rows in the cross-directory selected strip when it is visible but not focused (side-by-side). `0` means use the built-in default of 5. |
| `selected_panel_active_percent` | int | `50` | When the selected strip has keyboard focus in side-by-side layout, cap its height to this percent of the panel column, rounded up (clamped 10–90). In stacked layout, the strip sits to the right of the file list at this percent of panel width and uses the full panel height. |

## `[ui.zoom]`

Active/inactive panel width zoom and twin-panel orientation.

| Key | Type | Default | Description |
|---|---|---|---|
| `active_panel` | bool | `true` | Widen the active panel and shrink the inactive one, sized by `active_percent` / `inactive_percent`. |
| `max_name_width` | int | `60` | When greater than 0 and the active panel's file name column, measured at an even 50/50 split, is at least this many cells wide, panel zoom is suppressed in favor of the even split (zoom is for narrow name columns). Zoom is also suppressed whenever every visible file name already fits that column, however narrow it is (an empty panel does not count as fitting). File columns, the git column, icons and meta columns all count against the name column, so an extra column makes zoom apply up to a wider terminal. The default equals a 142-cell terminal with icons on, the default listing format and no meta columns. Applies to the side-by-side layout. `0` means no limit. |
| `max_height` | int | `45` | Same as above but for terminal height, applied when panels are stacked top/bottom. `0` means no limit. |
| `orientation` | string | `"side_by_side"` | Twin-panel layout: `"side_by_side"` or `"stacked"`. |
| `active_percent` | int | `70` | Width share given to the active panel when `active_panel` is enabled. Must sum to 100 with `inactive_percent`. |
| `inactive_percent` | int | `30` | Width share given to the inactive panel when `active_panel` is enabled. |

## `[ui.scroll]`

File-list scroll policy and scrollbar display. The mode and edge margin also apply to the Jobs, Messages, Compare and Dedup lists.

| Key | Type | Default | Description |
|---|---|---|---|
| `mode` | string | `"edge"` | File-list scroll policy: `"minimal"`, `"center"`, or `"edge"`. |
| `edge_margin` | int | `5` | In `"edge"` scroll mode, how many rows of buffer to keep above/below the cursor before scrolling (clamped to 0–50). |
| `scrollbar` | string | `"thumb"` | Vertical scroll indicator style for panel lists: `"none"`, `"thumb"`, or `"bar"`. |
| `scrollbar_inactive` | bool | `false` | Also show the scroll indicator on the inactive panel. |

## `[ui.find]`

Find dialog ranking and result timing.

| Key | Type | Default | Description |
|---|---|---|---|
| `query_debounce_ms` | int | `150` | Delay after the last keystroke in the find dialog before re-ranking results. `0` re-ranks on every keystroke. |
| `max_results` | int | `200` | Maximum number of ranked results shown in the find dialog (the full index is still searched; only the displayed top-N is capped). |
| `list_nav_idle_ms` | int | `400` | How long the find result list must be idle (no arrow-key movement) before a background rank update is applied to the view. |

## `[ui.status]`

Transient status banners and the Messages view log.

| Key | Type | Default | Description |
|---|---|---|---|
| `message_ttl_seconds` | float | `4.5` | How long transient status banners stay visible before clearing automatically. `0` keeps a message until it's replaced or explicitly cleared. |
| `sweep` | bool | `true` | Animate new warning, error and success status banners in with a 200 ms left-to-right sweep (info banners always appear at once) (leading edge styled by theme key `message.sweep`). `false` shows them at once. |
| `log_max_entries` | int | `500` | Maximum number of status/toast lines retained for the Messages view (oldest entries are dropped first). |

## `[filter]`

Panel quick-filter behavior.

| Key | Type | Default | Description |
|---|---|---|---|
| `mode` | string | `"fuzzy"` | Quick-filter matching mode. Currently only `"fuzzy"` is supported. |
| `syntax` | string | `"subset-fzf"` | Quick-filter query syntax. Currently only `"subset-fzf"` is supported: fzf terms `^start`, `end$`, `'exact`, `!exclude`, space = AND, a standalone `\|` between terms = OR, `\ ` = literal space. |
| `cycle_matches` | string | `"visual"` | How Up/Down move among quick-filter matches: `"visual"` (panel row order) or `"ranked"` (best fuzzy match first). |
| `case_insensitive` | bool | `true` | Match panel quick-filter and find queries case-insensitively. |
| `hide_unmatched` | bool | `false` | When `true` the panel quick filter hides rows that do not match the query. When `false` it only highlights matches and moves the cursor to them. Editable in Options → Configuration (**Quick filter hides non-matching rows**). |
| `file` | string | `""` | Path of the saved [Filter and Select group patterns](panel-filter.md#saved-patterns-and-history) file. Empty uses `filters.toml` in the config directory. |

### `[filter.types]`

Regular expressions behind the file-type checkboxes of the panel Filter dialog (M-f; see [panel-filter.md](panel-filter.md)) and of the Select group / Unselect group dialogs (panel and Find results). Each is matched against the entry's file name only and ignores the dialog's "Case sensitive" box, so the defaults start with `(?i)`. An empty or non-compiling value falls back to the built-in default.

| Key | Type | Default | Description |
|---|---|---|---|
| `videos` | string | common video extensions (`mkv`, `mp4`, `avi`, `mov`, ...) | Videos checkbox. |
| `pictures` | string | common image extensions (`jpg`, `png`, `gif`, `webp`, raw formats, ...) | Pictures checkbox. |
| `archives` | string | common archive/package extensions (`zip`, `rar`, `7z`, `tar`, `gz`, `iso`, ...) | Archives checkbox. |
| `audio` | string | common audio extensions (`mp3`, `flac`, `wav`, `ogg`, ...) | Audio checkbox. |
| `documents` | string | common document extensions (`pdf`, `docx`, `txt`, `md`, `xlsx`, ...) | Documents checkbox. |

## `[jobs]`

Background file-operation jobs: display, timing, and throttling.

| Key | Type | Default | Description |
|---|---|---|---|
| `show_finished` | bool | `true` | Keep finished jobs visible in the jobs view instead of removing them immediately. |
| `keep_finished` | int | `20` | Maximum number of finished jobs to retain in the jobs view. |
| `autoshow_on_error` | bool | `true` | Automatically open the jobs view when a job hits an error. |
| `autoshow_on_start` | bool | `false` | Automatically open the jobs view whenever a new job starts. |
| `progress_ui_wake_debounce_ms` | int | `150` | Minimum spacing between UI refreshes triggered by worker progress events (clamped 50–5000). |
| `blocker_dialog_next_debounce_ms` | int | `200` | Delay before automatically opening the next queued blocker dialog (e.g. overwrite prompt) after answering one. `0` opens immediately (clamped 0–5000). |
| `worker_progress_min_interval_ms` | int | `200` | Minimum milliseconds between worker progress events while copying (clamped 50–5000). |
| `operations_memory_rows` | int | `50000` | Rows of the jobs view Operations pane a job keeps in memory. Past this, the job's log spills to `$XDG_CACHE_HOME/pc/jobs/` (file names are written there; the files are removed when the job is cleared or the app exits) and only the newest rows stay in memory. `0` keeps every row in memory; other values below `1000` become `1000`. |
| `operations_refresh_interval_ms` | int | `250` | Minimum milliseconds between updates of the jobs view Operations pane while a job adds rows, so the list stays readable; it is also how often the Output pane checks a running extraction for new output. Scrolling, typing a filter and switching jobs update it immediately. `0` updates on every frame; the maximum is `5000`. |
| `operations_layout` | string | `"bottom"` | Where the jobs view puts the Operations pane: `"side"` under Details in the right column, or `"bottom"` across the full width under Queue and Details. The jobs view toggles it for the current session only. |
| `operations_order` | string | `"newest_first"` | Row order of the jobs view Operations pane: `"newest_first"` lists the newest item at the top, `"newest_last"` at the bottom (like a log). Either way the pane follows new rows until you scroll away from the newest one. |
| `throughput_chart_window_sec` | int | `45` | Time span shown by the job details throughput chart, in seconds (clamped 20–120). |
| `throughput_chart_column_ms` | int | `400` | Milliseconds represented by each throughput chart column (clamped 80–2000). This is also the sampling interval for the displayed transfer speed, so lowering it makes the Speed column react faster and raising it makes it steadier. With the Jobs view Details panel focused, `+` / `-` adjust it by 50 ms for the current session only (not written to config). |
| `throughput_chart_enabled` | bool | `true` | Show the throughput strip and chart in job details. Disabling it stops recording chart history but not speed sampling. |
| `progress_lightbar` | bool | `true` | Animate a moving highlight over the menu-bar job progress bar (colours from the theme's `menu.progress.done.gfx.*` keys, or `menu.progress.delete.gfx.*` while a move removes its sources or for delete jobs). A copy whose totals are still unknown (initial scan, and no size estimate from the panel) shows this as a bouncing indeterminate bar instead of a filled cutoff. While the animated bar is on screen the menu-bar activity spinner is hidden (the bar replaces it); the spinner still appears for disk-usage scans, running commands and directory loads. |
| `free_space_on_progress_wake` | bool | `true` | Refresh both panels' free-space display when a job progress update wakes the UI, at most once a second. |
| `free_space_poll_interval_secs` | int | `5` | How often to refresh panel free space while any job is running. `0` disables polling (max 3600). |
| `scan_yield_interval_ms` | int | `50` | Cooperative sleep interval during a pre-copy directory scan, so the UI stays responsive (clamped 50–5000). |
| `scan_yield_work_ms` | int | `200` | How long a pre-scan walk runs between `scan_yield_interval_ms` sleeps (clamped 50–5000). Yields are per time slice, so a walk over cached metadata runs at disk speed instead of a fixed entries-per-second rate. |
| `scan_progress_min_interval_ms` | int | `200` | Throttle for scan-progress UI updates during pre-scan (clamped 50–5000). |
| `scan_adaptive_throttle` | bool | `true` | Adaptive contention probe for the pre-scan counting walk. When enabled, the counting walk periodically pauses itself and measures whether that improves the job's transfer throughput, growing a duty-cycle pause when it measurably helps (e.g. on a contended mechanical disk) and decaying it back to zero otherwise (SSD/NVMe/network storage). |

## `[operations]`

Copy/move file-transfer behavior.

| Key | Type | Default | Description |
|---|---|---|---|
| `confirm_delete` | bool | `true` | Ask for confirmation before deleting files or directories. |
| `elevate` | bool | `true` | When a local copy, move, delete, rename, mkdir, chmod, chown, symlink or hardlink fails with a permission error, ask (as a job prompt, like *File exists*) whether to retry that one step as root via `sudo` (password entered in the prompt). Files created by a root retry are owned by root. Read-only filesystems are never elevated. See [elevation](elevation.md). |
| `preserve_permissions` | bool | `true` | Preserve source file permissions on copy, where the destination filesystem can hold them. FAT and exFAT keep the mode their mount options give; that does not fail the copy, and each such file is listed in the job's Messages pane. |
| `preserve_timestamps` | bool | `true` | Preserve source file modification times on copy. |
| `dereference_symlinks` | bool | `false` | Copy dialog only: copy through symlinks (file or directory targets) instead of recreating them at the destination. Local-to-local Copy only; never applied to Move, and has no effect when either endpoint is remote. |
| `copy_buffer_kib` | int | `256` | Read/write buffer size, in KiB, used for userspace file copies. |
| `sync_after_each_file` | bool | `true` | fsync each copied file before closing it. Durable, but slow when copying many small files. |
| `disk_space_check_min_file_bytes` | int64 | `52428800` (50 MiB) | Only run the mid-copy free-space check for files at least this large. `0` checks before every file. |
| `cow_file_cloning` | bool | `true` | Use Linux copy-on-write file cloning (`FICLONE`) when the filesystem supports it, avoiding a full data copy. |
| `copy_file_range` | bool | `true` | Try Linux `copy_file_range(2)` (after CoW cloning) before falling back to a userspace read/write copy loop. |
| `sparse_file_copy` | bool | `false` | Preserve holes in sparse files on Linux via `SEEK_DATA`/`SEEK_HOLE` instead of writing zeroed regions. |
| `preallocate_destination` | bool | `false` | Reserve destination disk space up front (fallocate/truncate) before copying, when the source size is known. |
| `preallocate_min_file_bytes` | int64 | `1048576` (1 MiB) | Only preallocate for files at least this large. `0` preallocates for every file. |
| `sync_at_job_end` | bool | `false` | fsync all copied local files once at the end of the job, instead of per-file (only relevant when `sync_after_each_file` is `false`). |
| `sync_min_file_kib` | int | `0` | Skip fsync for copied files smaller than this size. `0` means no minimum (all files are synced). |
| `sync_write_behind_mib` | int | `64` | With `sync_after_each_file`, also fsync every this many MiB while copying a large file, so job speed/progress follow the disk rather than the kernel's write cache and the end-of-file fsync stays short. `0` = a single fsync at the end of each file. |
| `flatten_default_location` | string | `"active"` | Default destination panel prefilled in the flatten dialog: `"active"` or `"inactive"`. |
| `flatten_recursive` | bool | `false` | Default state of the flatten dialog's "recursive" checkbox. |
| `flatten_remove_empty_dirs` | bool | `true` | Default state of the flatten dialog's "remove empty directories" checkbox. |
| `rename_focus_after` | bool | `false` | Default state of the rename dialog's "focus after rename" checkbox. |
| `focus_other_panel_after_transfer` | bool | `true` | After a copy/move into the other panel's current directory completes, select the first transferred entry (panel listing order) and scroll it into view — only if the user has not moved that panel's cursor since the job was queued. |
| `remove_dangling_directories` | bool | `true` | After a move or delete job finishes, prompt (default answer: Yes) to remove directories that were left empty by the operation, up to the directory the panel showed when the job was queued (never above it). |

## `[logging]`

Application log file.

| Key | Type | Default | Description |
|---|---|---|---|
| `enabled` | bool | `false` | Write application logs to disk. |
| `level` | string | `"info"` | Minimum log level: `"debug"`, `"info"`, `"warn"`, or `"error"`. |
| `path` | string | `""` | Log file path. Empty uses the built-in default location. |

## `[history]`

Directory History dialog (M-h).

| Key | Type | Default | Description |
|---|---|---|---|
| `zoxide` | bool | `true` | Initial state of the History dialog's **Include zoxide** checkbox (M-i), enabled only when `zoxide` is on `PATH`. When checked, zoxide directories (`zoxide query --list`, score order) follow the panel history, prefixed with `[icons.dialog] zoxide` (panel history rows use `[icons.dialog] history`); entries already in the history are not repeated. |

## `[bookmarks]`

Directory bookmarks (fzf-marks compatible).

| Key | Type | Default | Description |
|---|---|---|---|
| `file` | string | `""` | Path to the marks file. Empty uses the `FZF_MARKS_FILE` environment variable, falling back to `~/.fzf-marks`. |

## `[user_menu]`

F2 user menu command definitions.

| Key | Type | Default | Description |
|---|---|---|---|
| `file` | string | `""` | Path to the global `menu.toml`. Empty uses `<config dir>/menu.toml`. |
| `local_names` | array of strings | `["menu.toml"]` | Basenames probed in the active panel directory (for a per-directory menu) before falling back to the global file. |

A `menu.toml` entry with `dialog = true` opens its output dialog immediately with a running indicator
("Running" or "Queued" in the title while the entry's `pool` has no free slot) and shows the output as it arrives,
following the tail until you scroll up (Up/Down/PgUp/PgDn/Home/End; End follows again). The Commands view panes stream and follow the same way. The run is always recorded in the Commands view: while it
runs the dialog offers **Background** (also Esc, M-b), which closes the dialog and leaves the command running
there (its result and any failure banner appear as for `background = true`), and **Cancel** (M-c), which
kills the command.

When the command finishes, paths printed in the output (a whole line, or up to six whitespace-separated words, so names with spaces work, optionally
quoted or followed by `:<line>` as in `grep -n`; relative paths are taken from the directory the command ran in)
are highlighted if they exist. Down/Up (`j`/`k`) jump to the next/previous line with a path, Right/Left (`l`/`h`)
step to the next/previous path, and Insert or Space (under
`[dialog.command_output]` in `keybindings.toml`) toggle the highlighted path's selection in the active panel and
move on. The Select group, Unselect group and Invert selection keys (`+`, `-`, `*` by default, the same actions as in the panel) select, unselect or invert all detected paths in the active panel; the group dialogs match the file name (or the full path with "Match whole path") of each detected path and honour Files / Dirs / Both. PgUp/PgDn/Home/End still scroll; output without paths scrolls with Up/Down. Only the first 5000
candidates per output are checked.

A `menu.toml` command clears the tags it used when it starts: `%t` clears the active panel's tags, `%T` the other panel's, and a command using only `%d`, `%f` and the like leaves them. In a fallback such as `%{t|d}`, only the macro that was actually used counts. `interactive` and `detach` entries clear only if they ran or started without error. `run_for_each` entries clear the active panel's tags.

A `menu.toml` `run_for_each` entry may also set `pty = true` (or `pty = 1`) to run each invocation
attached to a live pseudo-TTY instead of capturing output non-interactively — the same mode as
the Run-for-each dialog's "Allocate pseudo-TTY (interactive)" checkbox. It requires `run_for_each`
to be set and cannot be combined with a submenu table. See `docs/agents/commands.md` for the full
per-entry field list.

Inside a submenu, **Left** or **Backspace** (under `[dialog.user_menu]` in
`keybindings.toml`) returns to the parent menu; at the top level it closes the menu. In vi-motion
mode **h** acts as Left unless a menu entry is bound to `h`. **Esc** closes the whole menu.
The same binding (Left, or **h** in vi-motion mode) returns from the `"` copy menu's git submenu to the copy menu, and closes the copy menu at top level.

## `[commands]`

User commands whose output is captured into the Commands view or output dialog (user menu, run-for-each, executing a file from the panel).

| Key | Type | Default | Description |
|---|---|---|---|
| `force_color` | bool | `true` | Set `FORCE_COLOR=1` and `CLICOLOR_FORCE=1` for captured (pipe, non-TTY) runs so tools that honour them emit ANSI color. Tools that only check `isatty` still won't color. PTY runs (run-for-each with terminal) are real terminals and don't need it. |

## `[preview]`

Preview pane (F3 / quick view / carousel).

| Key | Type | Default | Description |
|---|---|---|---|
| `mode` | string | `"internal"` | Preview engine: `"internal"` (built-in syntax highlighting) or `"external"` (runs `command` as a subprocess). |
| `style` | string | `"catppuccin-frappe"` | Syntax highlighting theme name used in internal mode. |
| `line_numbers` | bool | `true` | Show a line-number gutter in internal mode. |
| `command` | string | `"bat -n --paging=never --color=always --wrap=auto --terminal-width=%w %f"` | External preview command template, used when `mode` is `"external"` and no `commands` rule matches (or every matching rule declines). Use `%f` once for the file path and `%w` for the terminal width; if `%f` is omitted, the path is appended. |
| `commands` | array of tables | `[]` | Per-pattern external preview commands, tried in order before `mode`/`command` or the internal preview — see below. |
| `shell_patterns` | bool | `false` | Selects glob matching (`filepath.Match`, `true`) vs. regexp matching (`false`, default) for every `commands` rule's `f`/`d` predicates. |
| `images` | bool | `true` | Enable in-process image and video-thumbnail previews (F3 / quick view / carousel) via sixel or Kitty graphics. When `false`, image and media paths show metadata text instead. |
| `image_protocol` | string | `"auto"` | Terminal graphics protocol for image and video-thumbnail previews: `"auto"` (Kitty when `TERM_PROGRAM`/`TERM` looks like kitty, ghostty, or WezTerm, otherwise sixel, or [Überzug++](graphics.md#überzug) instead of that sixel guess when `ueberzugpp` is installed and an X11/supported Wayland session is detected), `"sixel"`, `"kitty"`, or `"ueberzug"`. Ignored when `images` is `false`. |
| `terminal_sixel` | string | `"auto"` | Confirms whether the attached terminal supports Sixel graphics: `"auto"` (undecided, falls through to detection), `"yes"`, or `"no"`. Set from the M-F3 Preview settings dialog (also reachable via the top menu: Options → Preview settings) rather than by hand; drives `"auto"` `image_protocol` resolution and the preview panel's bottom-left discoverability hint (shown while any of these three fields is still `"auto"` and detection couldn't confirm it either). |
| `terminal_kitty` | string | `"auto"` | Confirms whether the attached terminal supports the Kitty graphics protocol: `"auto"`, `"yes"`, or `"no"`. Set from the M-F3 dialog. |
| `terminal_kitty_placeholder` | string | `"auto"` | Confirms whether the attached terminal supports Kitty's Unicode-placeholder image display under tmux: `"auto"`, `"yes"`, or `"no"`. Kitty and Ghostty are always treated as supporting it regardless of this setting; this exists for terminals like WezTerm where placeholder support is a build-specific capability that can't be auto-detected — set from the M-F3 dialog only once you've confirmed your attached build actually supports it. |
| `image_metadata` | string | `"essentials"` | Detail level for the EXIF/dimensions caption drawn under a still-image preview (below the image): `"off"` (image only, no caption), `"basic"` (camera + date), `"essentials"` (+ lens, exposure, ISO, focal length, GPS), or `"full"` (+ software, 35mm-equivalent, EV bias, flash, program, white balance). Unknown values fall back to `"essentials"`. Set from the M-F3 Preview settings dialog. |
| `video_metadata` | bool | `true` | Show the ffprobe metadata line under video thumbnail grids. When `false`, only the thumbnail grid (or "Generating thumbnails…") is shown. Set from the M-F3 Preview settings dialog. |
| `video_thumb_cols` | int | `2` | Columns in the video thumbnail grid (clamped 1–6). |
| `video_thumb_rows` | int | `2` | Rows in the video thumbnail grid (clamped 1–6). |
| `video_thumb_workers` | int | `2` | Number of ffmpeg processes run concurrently when generating one video's thumbnail grid (clamped 1–8). |
| `prefetch` | bool | `true` | Background-decode nearby images and generate video thumbnails before the caret lands on them, up to the finished picture for the current preview size. Entries that are ready appear after `key_repeat_debounce_ms` instead of the longer `media_preview_debounce_ms`. Dispatch waits for the quick-view/carousel nav-coalesce debounce (`media_preview_debounce_ms`) to settle, so rapid key-repeat scrolling doesn't start decode work for entries the caret only passes through; the entry the caret lands on is always dequeued first. |
| `prefetch_always` | bool | `false` | When `false` (default), prefetch only runs while quick view is latched or the active panel is in carousel mode. Set `true` to prefetch whenever `prefetch` is on, regardless of view mode. |
| `quick_view_disable_on_inactive_nav` | bool | `true` | When `true` (default), turns off quick view and shows a toast whenever the inactive (non-driver) panel navigates to a new directory — e.g. via M-i/M-o/C-M-o, a bookmark "open in other panel", or find/compare/dedup/history/SFTP results — since quick view would otherwise overlay the freshly opened listing with a stale preview. |
| `prefetch_workers` | int | `4` | Number of files prepared at once: worker-pool size for background prefetch, and how many videos the [video thumbnails job](video-thumbnails.md) handles in parallel, both when searching for videos and when generating (clamped 1–32). Each video runs up to `video_thumb_workers` ffmpeg processes. The effective count used is also capped to leave at least one CPU free for the UI thread (`min(configured, GOMAXPROCS-1)`, floor 1), so heavy decode work can't starve input handling and low-core machines stay safe regardless of this setting. Ignored when `prefetch` is `false`. On a mechanical disk a lower value can be faster. |
| `prefetch_window` | int | `5` | Number of entries fetched ahead of/behind the cursor (clamped 1–50), and also the size of the band fetched around each predicted PgUp/PgDn landing position (cursor ± the current viewport row count). Entries farther away from both the cursor and either landing position are never queued for background decode, so they can't evict already-warm near-cursor cache entries. The queue prioritizes the cursor's exact entry, then its immediate neighbors, then the two exact landing positions, then the rest of the cursor's window (biased toward the direction the cursor last moved), then the vicinity of each landing position's window. Ignored when `prefetch` is `false`. |
| `image_max_edge_px` | int | `0` | Longest edge (px) for decoded stills and composited video-thumb grids, for protocols/contexts that don't need the tmux-Sixel safety clamp below (Kitty in any tmux state, or Sixel outside tmux). `0` (default) means unrestricted for stills: decode at native resolution and let the final cell-budget fit determine the displayed size. Set above `0` to also override the video-thumb-grid default (`video_thumb_max_edge_px`) for those same protocols/contexts. Applied even when `prefetch` is `false`; when set above `0`, clamped to a minimum of 64. |
| `tmux_sixel_max_edge_px` | int | `1024` | Longest edge (px) for decoded stills and video-thumb grids when using Sixel under tmux. Keeps tmux graphics payloads under its ~1MB input-buffer limit — Sixel under tmux is transmitted as one unchunked escape sequence, unlike Kitty's chunked payloads. Applied even when `prefetch` is `false` (minimum 64, no unrestricted option). |
| `video_thumb_max_edge_px` | int | `2048` | Longest edge (px) for composited video-thumb grids in protocols/contexts that don't need the tmux-Sixel safety clamp above. Unlike `image_max_edge_px`, this has no unrestricted option: a video-thumb grid composites native-resolution frames before this clamp applies, so it bounds that intermediate composite's memory footprint. Applied even when `prefetch` is `false` (minimum 64). |
| `prefetch_memory_max_mb` | int | `256` | In-memory LRU budget (MiB) for prefetched image/video rasters. Evicts oldest entries when exceeded. |
| `render_cache_max_mb` | int | `256` | In-memory LRU budget (MiB) for final render-ready image payloads (post cell-fit resize, post protocol-encode), keyed by exact on-screen pixel box/protocol/tmux state. Lets landing back on an already-rendered file at unchanged panel geometry skip decode/resize/encode entirely. A near-fullscreen preview box (e.g. `-qp` or F3) can produce multi-MB payloads per entry, so this is sized well above the small-pane case to avoid evicting still-needed near-cursor entries during normal navigation. Evicts oldest entries when exceeded. |
| `video_thumb_cache_max_mb` | int | `1024` | Size cap (MiB) of the on-disk [video thumbnail](video-thumbnails.md) cache. The least recently used thumbnails are deleted when the cap is exceeded. |
| `video_thumb_cache_dir` | string | `""` | Directory of that cache: an absolute path or one starting with `~/`. Empty (or a relative path) means `$XDG_CACHE_HOME/pc/video-thumbs/` (fallback `~/.cache/pc/video-thumbs/`). It also holds `fingerprints.gob`, which lets a later search skip reading unchanged videos. Only thumbnail files pc wrote itself are ever deleted from it. Changing it does not move or delete the thumbnails in the old directory. |

Each `[[preview.commands]]` entry has a `when` array and a `command`:

```toml
[[preview.commands]]
when = ["f *.epub"]
command = "ebook-viewer %f"

[[preview.commands]]
when = ["t d"]
command = "eza --tree --level=2 %f"
```

`when` uses the same predicate language as `[[entry]]` in `meta.toml` (see `[meta]` below; full reference in [predicates.md](predicates.md)):
`f <pattern>` matches the file name, `d <pattern>` matches a directory name, `t <letters>`
matches by type (`r` regular file, `d` directory, `l` symlink, `n` anything but a directory), and
predicates combine with `!`/`&`/`|`. Rules are tried top-to-bottom; for each rule whose `when`
matches the file or directory being previewed, its `command` runs (`%f`/`%w` macros, same as the
`command` field above). Exit code is the contract: **0 means the command took responsibility —
its stdout is the preview** — and non-zero means it declined, so the next matching rule is tried,
then `mode`/`command`, then the internal preview. A command's stdout that starts with a raw Sixel
or Kitty graphics escape sequence is detected automatically and shown the same way pc's own
built-in image preview is (bypassing normal text rendering) — no separate flag is needed to
signal "this output is a graphics payload" vs. plain/ANSI text. `commands` rules apply to both
files and directories, in quick view, the F3 fullscreen preview and the carousel child column
(a directory under the cursor is previewed by its rule instead of listed; the listing is shown when
every matching rule declines). Carousel's parent column always lists directories.

## `[sftp]`

SSH/SFTP remote panel connections.

| Key | Type | Default | Description |
|---|---|---|---|
| `known_hosts_file` | string | `""` | Path to the OpenSSH `known_hosts` file. Empty uses `~/.ssh/known_hosts`. |
| `ssh_config_file` | string | `""` | Path to the OpenSSH client config file. Empty uses `~/.ssh/config`. |
| `idle_timeout_secs` | int | `60` | How long an unused pooled SFTP connection stays open before closing (clamped 15–3600). |
| `dial_timeout_secs` | int | `30` | Limit on TCP connect + SSH handshake time (clamped 5–300). |
| `list_timeout_secs` | int | `60` | Limit on any panel directory listing request — SFTP or local, since a local path can be a slow network mount too (clamped 5–300). |

## `[editor]`

External editor launched by Edit (**F4**), chosen from `$VISUAL`, then `$EDITOR`, then `vi`.

| Key | Type | Default | Description |
|---|---|---|---|
| `elevate` | bool | `true` | When the local file is not writable by you (or does not exist and its directory is not writable), run `sudo -e` (sudoedit) with `SUDO_EDITOR` set to your editor, so `sudo` asks for the password on the released terminal and the file is edited as a temporary copy. A line `pc: <path> is not writable, editing via sudoedit` is printed first. Read-only filesystems are never elevated. |

## `[shell]`

Open shell (suspend the TUI, run an interactive shell, resume).

| Key | Type | Default | Description |
|---|---|---|---|
| `command` | string | `""` | Optional shell command/argv to run instead of an interactive shell. Empty uses `$SHELL`, falling back to `bash`. Setting this forces the one-shot shell even when `persistent` is `true` (a custom command is incompatible with the persistent session). |
| `sync_cwd_on_return` | bool | `true` | Navigate the active panel to the persistent shell's working directory after returning from that session. Has no effect on the one-shot shell (the child process cwd is not visible to the parent). |
| `persistent` | bool | `true` | Keep one Midnight-Commander-style shell session alive across repeated shell toggles, instead of starting a new shell each time. Linux only; falls back to the one-shot shell elsewhere or if the persistent session can't start. |
| `terminal_panel_height` | int | `10` | Row count of the embedded terminal panel's content area, excluding the separator row (minimum 3). |

## `[meta]`

Meta column command definitions (custom computed panel columns).

`[[entry]]` names in `meta.toml` must be unique; a second block with the same trimmed `name` is a decode error.

| Key | Type | Default | Description |
|---|---|---|---|
| `file` | string | `""` | Path to the global `meta.toml`. Empty uses `<config dir>/meta.toml`. |
| `local_names` | array of strings | `["meta.toml"]` | Basenames probed in the active panel directory (for a per-directory meta file) before falling back to the global file. |
| `default_entry_workers` | int | `2` | Number of concurrent background workers used per meta column entry that doesn't specify its own worker count (clamped 1–64). |

A `meta.toml` `[[entry]]` can set `sort_on_activation` (bool, default `false`) to switch the panel's sort to that column when the entry is newly activated from the meta picker, and `sort_reverse` (bool, default `false`, ignored without `sort_on_activation`) to reverse that sort. Re-OKing the picker with the column already active does not re-apply or override a sort you changed manually afterward. It can also set `warn` and `critical` (string or list of rules) to [color matching cells](meta-columns.md#alert-colors).

An `[[entry]]`'s `when` filters every row it is dispatched against, files and directories alike, using the same predicate language as `[[preview.commands]]` above (`f <pattern>` for the row name, `d <pattern>` for the panel directory, `t <letters>` for type, combined with `!`/`&`/`|`). A bare pattern like `"*.py"` is shorthand for `f *.py`, which also filters out directory rows; an entry that sets both `file` and `dirs` should add `t d` to its `when` (e.g. `["*.mkv", "t d"]`) to keep directories matching. To run only in one directory, combine predicates: `when = "t d & d ^/storage/aerial/?$"` with `shell_patterns = false` (meta patterns default to globs, `[[preview.commands]]` to regex).

## `[pools]`

Worker pool definitions (used by "run for each" operations). A user menu entry with `pool` set runs its run_for_each paths concurrently, up to the pool's `max_parallel`; without a pool they run one at a time.

| Key | Type | Default | Description |
|---|---|---|---|
| `file` | string | `""` | Path to the global `pools.toml`. Empty uses `<config dir>/pools.toml`. |

## `[columns]`

Where the saved [column profiles](columns.md) live.

| Key | Type | Default | Description |
|---|---|---|---|
| `file` | string | `""` | Path of the profiles file. Empty uses `column-profiles.toml` in the config directory. |

## `[mass_rename]`

Saved mass-rename find/replace patterns (F2 Load pattern / F5 Save pattern in the mass rename dialog; F5 again on the Name/Description save prompt opens **Overwrite existing**, a picker over the saved patterns whose selection writes the current find/replace over that entry, keeping its name; F8 deletes the selected saved pattern. F3 opens the in-memory pattern-history picker, which is session-only and not backed by this file). While the file does not exist, the Load picker lists built-in example patterns (*Pad last number to 2 digits* / *3 digits*); the first save or delete writes them into the file along with that change. An existing file is never re-seeded, so deleted examples stay deleted.

| Key | Type | Default | Description |
|---|---|---|---|
| `file` | string | `""` | Path to the global `patterns.toml`. Empty uses `<config dir>/patterns.toml`. |

## `[compare]`

Content comparison: twin-panel directory compare, find duplicates and the conflict rules' Verify.

| Key | Type | Default | Description |
|---|---|---|---|
| `read_buffer_kib` | int | `256` | Per-read buffer size, in KiB, used while hashing or comparing. |
| `chunk_bytes` | int64 | `33554432` (32 MiB) | Largest read per round when find duplicates hashes same-size files chunk by chunk, dropping a file as soon as its prefix differs from all others. `0` disables chunked hashing (whole file in one round). (Compare and conflict Verify read same-size pairs side by side and stop at the first difference regardless.) |
| `first_chunk_bytes` | int64 | `65536` (64 KiB) | First round's read in find duplicates; each later round doubles it up to `chunk_bytes`, so files that differ near the start are dropped after a small read. `0`, or a value above `chunk_bytes`, starts at `chunk_bytes`; ignored when `chunk_bytes` is `0`. |
| `stay_on_volume_default` | bool | `true` | Default state of the "stay on volume" option when opening compare. |
| `select_default` | string list | `[]` | Kinds the compare view's Select dialog opens with ticked: `equal`, `relocated`, `modified`, `this_side`, `other_side` (the side names follow the focused column). Written by the dialog's Save as default (`F5`). |

## `[dedup]`

Find-duplicates scan (within a single directory).

| Key | Type | Default | Description |
|---|---|---|---|
| `hash_confirm_bytes` | int64 | `34359738368` (32 GiB) | Pause and ask for confirmation before hashing if the total size of hash candidates exceeds this. `0` disables the confirmation gate. |
| `file_progress_bytes` | int64 | `268435456` (256 MiB) | Show a per-file progress bar in the scan dialog for files at or above this size. `0` disables the per-file bar. Chunk sizes come from `[compare].first_chunk_bytes` and `[compare].chunk_bytes`. |

## `[fileindex]`

The built-in [fileindex](fileindex.md) feature. Which files a scan includes or skips comes from fileindex's own `~/.config/fileindex/config.ini` (`[scanning]`), so the `fileindex` command and pc index the same files; pc only reads that file.

| Key | Type | Default | Description |
|---|---|---|---|
| `database` | string | `""` | The fileindex database (absolute or `~/…`). Empty uses `[database].path` from fileindex's `config.ini`. When it is missing, pc asks whether to create an empty one; when it is from an older fileindex, whether to upgrade it. |
| `workers` | int | `0` | Hash workers a scan uses (clamped to 256). `0` uses `parallel_workers` from `config.ini` (auto-scaling when that is `auto` or unset). |
| `hash` | bool | `true` | Whether a scan hashes the files it indexes. `false` stops a scan after the walk and prune: files are searchable by name and show as `unhashed` (a fast scan still hashes samples, and those show as `sampled`), but have no hash (so no copies, hash column or duplicate detection) until a scan with `hash = true` runs. |
| `scan_commit_interval_ms` | int | `1000` | How often a scan commits what it hashed to the database, in milliseconds (clamped to 100–60000). Each commit also updates the index's full-text search data, so with many small files short intervals make the database the bottleneck and extra hash workers stop helping; long intervals delay the per-entry scanning marks and the work a cancel waits for. |
| `browser_scan_max_depth` | int | `3` | Browser scan max depth: how many directory levels below an indexed directory the automatic check descends while browsing with fileindex. A difference within the depth shows the directory as `differs`; if none is found but deeper folders exist it shows `unchecked`. `-1` is unlimited (never `unchecked`), `0` turns the automatic check off, values below `-1` are treated as `-1`. Directory-size requests always check without a limit. |
| `auto_scan` | bool | `false` | While [browsing with fileindex](fileindex.md#browsing-with-fileindex), queue a scan of an already indexed directory when it differs from the index (new, changed or missing files, or a changed subdirectory), once per visit, if its indexed size is at most `auto_scan_max_size`. |
| `auto_scan_max_size` | string | `"8GiB"` | Largest indexed size of a directory `auto_scan` scans; larger directories are left alone. Accepts a number with a unit (`"8GiB"`, `"8G"`, `"8 GB"`, `"512MiB"`, `"1.5 TiB"`; `KiB`/`MiB`/`GiB` and the one-letter `K`/`M`/`G` are binary, `KB`/`MB`/`GB` decimal) or a bare byte count (`"1024"`, `1024`); an invalid value is a config load error. |
| `start_browse_with` | bool | `false` | Both panels start in [Browse with fileindex](fileindex.md#browsing-with-fileindex). A panel starting on a non-local path, or with no index database, shows its plain listing and no prompt to create the database. |
| `default_profile` | string | `"index"` | [Column profile](columns.md) applied when a panel with no meta columns enters an index view (`fileindex://` or Browse with fileindex); leaving restores its previous columns unless you changed them. A flat [tag view](fileindex.md#browsing-by-tags) applies the built-in `tag-list` profile instead, and moving between it and another index view switches between the two. `""` applies none, a flat tag view included. |

## `status.toml`

Separate file in the config directory defining the [status commands](status-commands.md) shown at the top-left of the menu bar. Built-in commands `loadavg`, `memory` and `battery` exist without any entry and are drawn in `"bright_black"` (dark grey). Empty output, a non-zero exit, or a run exceeding 10 s hides that segment.

| Key | Type | Default | Description |
|---|---|---|---|
| `show` | [string] | `[]` | Names of the commands to show, in order. Rewritten by the Display → Status commands dialog. Unknown names are ignored. |

Each `[[command]]` table (a built-in's `name` replaces that built-in):

| Key | Type | Default | Description |
|---|---|---|---|
| `name` | string | required | Unique identifier, used in `show`. |
| `label` | string | `name` | Checkbox text in the Status commands dialog. |
| `command` | string | required | Shell command line, run via `sh -c` (no `%f`/`%d`/… macro expansion, unlike `meta.toml` commands). The first output line is shown. |
| `interval_ms` | int | `3000` | How often `command` runs. Values below `500` use the default. |
| `max_width` | int | `15` | Maximum terminal cells for the displayed text; longer output is cut so it fits, `…` included. Values below `1` use the default; clamped to `200`. |
| `color` | string | `""` | Text color, written like a theme color: a `[roles]` name of the active theme (e.g. `"warning"`, `"muted"`), else a `[palette]` name (e.g. `"yellow"`, `"bright_cyan"`), `"#RRGGBB"`, or `"default"`. Empty uses the theme's `menu.status` style. An unknown name shows an error and falls back to `menu.status`. |

## `keybindings.toml`

Built-in defaults are written to `keybindings.toml` via `pc --config-stub`. F-keys and selection symbols (`+`, `-`, `*`) are kept alongside leader-menu letter chords (`C-`, `M-`, `C-M-` tiers matching leader menu keys).

**`[leader_key]`** — letter keys for the leader menu. Keys must be a single character: a letter, `?`, comma, or period. Upper- and lower-case letters are distinct (`m` vs `M`). Empty value omits the row; keys must be unique within each rendered menu (case-sensitive) — the browser menu, each auxiliary view's menu, and the Selected strip's menu are separate scopes, so one letter may mean different actions in different menus. Open the menu with **`:`** in the file browser (press **`:`** again to close); press a shown letter (or a memorized letter for a hidden row) to run the action. The key that opens the menu is rebindable under `[main]`. **C-s** forces the Selected strip open even when every selection is in the current directory (it closes again when focus leaves it), and shows a warning when nothing is selected. With the Selected strip focused (**C-s**), **`:`** opens a Selected menu (view, edit, unselect, parent directories `p`, open common root `g`, clear, copy/move/delete/flatten/run-for-each on the whole selection, help, quit); in vi-motion mode its letters fire directly and the footer shows them. In the find dialog **`:`** opens a Find menu (view, open in panel, pin, select/unselect, quit), so `:` can no longer be typed in the find query.

**`[copy_menu]`** — letter keys for the `"` copy menu. Defaults: file URL `c`, directory URL `d`, file name `f`, file name without extension `n`, file contents `o` (the file's text verbatim; enabled in the F3 fullscreen preview of a text file and on a local text file under the file list cursor, dimmed on directories, images, audio/video, archives and remote files; refuses binary files and files over the preview read cap), the "Relative to git root" submenu `g` (dimmed when the directory is not in a git work tree). The submenu defaults are `c` (each path relative to the git root) and `d` (each path's parent directory relative to the git root, deduplicated). Empty value omits the row. Keys must be letters and unique within each scope (the top-level menu and the git submenu are separate scopes, so `c` and `d` may appear in both). `"` is a single global binding — it also opens from the F3 fullscreen preview, the Compare panels view, and the Find Duplicates view (copying the previewed/highlighted file's info instead of the panel selection), resolved via the same `[main]` entry rather than a separate per-view binding.

**`[preview]`** (keybindings) — keys active only in the F3 fullscreen preview. Besides the menu/search/theme actions, defaults include vim-style navigation: `j` / `k` scroll a line, `C-d` / `C-u` a half page, `C-f` / `C-b` a full page, `g` / `G` go to the start / end, and `q` or `h` close. Arrow keys, PgUp/PgDn, Space, Home and End keep working.

**`[preview_search]`** (keybindings) — match-jump chords consulted only while typing an F3 preview search query that has matches. Defaults: next match `down`, `C-j`; previous match `up`, `C-k`. Only those two actions are allowed. Without matches, and after Enter accepts the search, the chords keep their normal meaning (line editing in the search field, line scroll, page). Next / previous match also stay bound to `n` / `N` in `[preview]`.

**`[preview_menu]`** — letter keys for the `:` fullscreen-preview menu, open only while the F3 fullscreen preview is focused. Defaults: theme picker `t`, toggle raw `r`, reload `R`, search `s`, next / previous diff hunk `n` / `p`, edit `e`, delete `d`, quit `q`. `r`/`R` is a deliberate case pair (toggle raw markdown vs. reload). Empty value omits the row. Keys must be letters and unique within the table.

Notable dual bindings:

| Action | Primary (footer/help) | Letter chord |
|--------|----------------------|--------------|
| Edit file | `F4` | `M-e` (`C-e` stays on bookmarks) |
| Copy | `F5` | `C-c` |
| Delete | `F8` | `C-d` |
| Refresh | `C-n` | — |
| Open bookmarks | `M-b` | `C-g`, `C-e` |
| Add bookmark | `C-b` | — |
| Directory history | `M-h` | — |

Relocated non-leader actions (when a letter chord was needed): carousel `M-v`, disk-usage scan `M-d`, disk-usage clear `M-C-d` (also aborts in-flight scans), directory size under cursor `M-space`, SFTP `M-r`, external browser `M-x`. Quick-view preview page down stays `C-j` (the jobs view uses `M-j`). See [Keybindings](keybindings.md) for chord syntax and how to generate the default keybindings.
