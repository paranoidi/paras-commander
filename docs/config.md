# config.toml reference

To change a setting, use Options -> Configuration, or edit `config.toml` and choose Options → Reload configuration.

The file is `$XDG_CONFIG_HOME/pc/config.toml`, or `~/.config/pc/config.toml`. Every key is optional. A number outside its range is corrected; an unknown key is an error.

To get a file with every key and its default, run:

```sh
pc --config-stub
```

It also writes the [other configuration files](#other-files), and never changes existing ones. If it differs from this page, trust the file.

## Contents

| About | Sections |
|---|---|
| Appearance | [`theme`](#general-root-keys), [`[ui]`](#ui), [`[ui.zoom]`](#uizoom), [`[ui.scroll]`](#uiscroll), [`[ui.status]`](#uistatus), [`[carousel]`](#carousel), [`status.toml`](#statustoml) |
| File panels | [`[panels]`](#panels), [`[columns]`](#columns), [`[meta]`](#meta), [`[filter]`](#filter), [`[disk_usage]`](#disk_usage) |
| Navigation and search | [`[history]`](#history), [`[bookmarks]`](#bookmarks), [`[ui.find]`](#uifind), [`[sftp]`](#sftp) |
| Preview | [`[preview]`](#preview) |
| File operations | [`[operations]`](#operations), [`[jobs]`](#jobs), [`[mass_rename]`](#mass_rename) |
| Comparing files | [`[compare]`](#compare), [`[dedup]`](#dedup), [`[fileindex]`](#fileindex) |
| Commands | [`[user_menu]`](#user_menu), [`[commands]`](#commands), [`[pools]`](#pools), [`[shell]`](#shell), [`[editor]`](#editor) |
| Speed and diagnosis | [`[adaptive_io]`](#adaptive_io), [`[logging]`](#logging) |

## Reloading while running

**Options → Reload configuration** reads `config.toml`, `keybindings.toml` and the themes again. If any of them has an error, a message names it and nothing changes. Session changes, such as zoom, return to the configured values.

These need a restart, and a message says so:

- `[jobs]`, `[operations]`, `[adaptive_io]`, `[fileindex]`, `[pools]`
- `read_buffer_kib` in `[compare]` and `force_color` in `[commands]`
- `watch_directories`, `refresh_interval_ms`, `respect_gitignore` and `dolphin_folder_colors` in `[panels]`

`menu.toml`, `meta.toml` and `status.toml` need no reload.

## Other files

These are in the same directory:

| File | Holds | Location set by |
|---|---|---|
| `keybindings.toml` | [Shortcuts](keybindings.md). Its `[jobs]` table is not the one on this page. | |
| `menu.toml` | [User menu](commands.md#user-menu) | `[user_menu] file` |
| `meta.toml` | [Meta columns](meta-columns.md) | `[meta] file` |
| `pools.toml` | [Worker pools](commands.md#worker-pools) | `[pools] file` |
| `patterns.toml` | [Mass rename patterns](mass-rename.md) | `[mass_rename] file` |
| `column-profiles.toml` | [Column profiles](columns.md#profiles) | `[columns] file` |
| `filters.toml` | [Filter patterns](panel-filter.md#saved-patterns-and-history) | `[filter] file` |
| `status.toml` | [Status commands](#statustoml) | |
| `themes/*.toml` | [Themes](themes.md) | |

## General (root keys)

Put this at the top of the file, before any `[table]`.

| Key | Type | Default | Description |
|---|---|---|---|
| `theme` | string | `"default"` | Name of the [theme](themes.md). |

## `[panels]`

[File panels](panels.md).

| Key | Type | Default | Description |
|---|---|---|---|
| `show_hidden` | bool | `false` | Show hidden files at startup. |
| `respect_gitignore` | bool | `true` | Treat git-ignored files as hidden. |
| `dolphin_folder_colors` | bool | `false` | Show [folder colors](folder-colors.md) set in KDE Dolphin. Reads one extra file per directory. |
| `default_sort` | string | `"name"` | `"name"`, `"extension"`, `"size"` or `"mtime"`. To start with a meta column, use its [`sort_on_activation`](meta-columns.md#define-a-column). |
| `default_column_profile` | string | `"brief"` | [Column profile](columns.md#profiles) at startup. An unknown name shows a warning and uses `"brief"`. |
| `sync_columns` | bool | `false` | Start with "Same columns in both panels" on. |
| `sort_reverse` | bool | `false` | Reverse the sort order. |
| `directories_first` | bool | `true` | List directories before files. |
| `refresh_interval_ms` | int | `2500` | Time between automatic refreshes, 200–60000. `0` turns them off. Slow directories refresh less often. |
| `watch_directories` | bool | `true` | Show changes at once. [Linux and local directories only](panels.md#directory-watching). |
| `open_files_externally` | bool | `true` | Enter opens files in the desktop's default application. See [Opening files](panels.md#opening-files). |
| `run_executables_on_enter` | bool | `true` | Enter runs executable files. |
| `execute_rules` | array of tables | AppImages in the background | Which executables run in the background; see below. |
| `shell_patterns` | bool | `true` | Patterns in `execute_rules` are globs. `false`: regular expressions. |
| `pending_marker_delay_ms` | int | `800` | How long a meta command, directory scan or fileindex check runs before its cell shows the working icon. `0`: at once. `-1`: never. |
| `tree_restore_timeout_ms` | int | `1500` | How long to wait for remembered open folders in [tree view](panels.md#tree-view). |

The first `execute_rules` entry whose [`when`](predicates.md) matches decides. Without a match, the Commands view opens. In the background, you are told only about failures and error output.

```toml
[[panels.execute_rules]]
when = ["f *.AppImage", "f *.appimage"]
background = true
```

## `[disk_usage]`

[Disk usage](disk-usage.md).

| Key | Type | Default | Description |
|---|---|---|---|
| `idle_size_sort` | bool | `true` | While a scan runs, sort by size only when the cursor is idle. |
| `idle_sort_delay_ms` | int | `500` | How long the cursor must be idle. Also used when sorting by a meta column. |
| `descend_into_mount_points` | bool | `false` | Include other mounted filesystems. `M-Space` on a mount point always scans it. |

## `[adaptive_io]`

How many reads run in parallel for **disk-usage** scans, **find**, **compare** and **find duplicates**. `pc` starts low and adds more while that makes it faster.

| Key | Type | Default | Description |
|---|---|---|---|
| `initial_workers` | int | `1` | Reads at the start (at least 1). |
| `max_workers` | int | `32` | Most reads at once (at least `initial_workers`). |
| `adapt_interval_ms` | int | `800` | Time between adjustments (at least 500). |

## `[carousel]`

[Carousel view](layout.md#carousel-view).

| Key | Type | Default | Description |
|---|---|---|---|
| `split` | array of strings | `["<22", "*", "62"]` | Widths of the parent, center and child columns; see below. |
| `show_size` | array of bools | `[false, true, true]` | Show the size in each column. |
| `autohide_inactive_panel` | bool | `true` | Hide the other panel while the carousel is active. The hide inactive panel key overrides this until you leave the carousel. |

| Width | Meaning |
|---|---|
| `"16"` | 16 cells |
| `"20%"` | Part of the remaining width |
| `"*"` | What is left |
| `"<16"`, `"<33%"` | As wide as the longest name, up to this limit. Not for the child column. |
| `"<<16"`, `"<<33%"` | The same, but ignores a few very long names. Not for the child column. |

## `[ui]`

Interface and timing.

| Key | Type | Default | Description |
|---|---|---|---|
| `show_menu_bar` | bool | `true` | Show the menu bar. |
| `use_nerdfont_icons` | bool | `true` | Use Nerd Font icons. `false`: [plain text marks](themes.md#without-a-nerd-font) and no file icons. |
| `mouse` | bool | `true` | [Mouse](mouse.md) support. |
| `vi_motion` | bool | `true` | Allow [vi-motion mode](menus.md#vi-motion-mode). |
| `prefer_function_keys` | bool | `true` | Show F-keys in the footer and menus. `false`: [other keys](keybindings.md#function-keys-or-other-keys). |
| `show_welcome` | bool | `true` | Open the [welcome screen](welcome.md) at startup. |
| `debounce_calibrated` | bool | `false` | Set by `pc`: the calibrate step is done. |
| `keyboard_tested` | bool | `false` | Set by `pc`: the keyboard test is done. |
| `leader_menu_show_direct_keys` | bool | `true` | Show shortcuts in the leader menu. `F3` in the menu toggles it. |
| `narrow_panels_name_only` | bool | `true` | Show only names in a panel that is too narrow for its columns. Always done below 10 cells. |
| `tab_labels` | bool | `true` | Show directory names in [tabs](tabs.md), not only numbers. |
| `tooltips` | bool | `true` | Explain dialog fields, and show the [copies tooltip](fileindex.md#copies-tooltip). |
| `volume_info` | string | `"small"` | Free space in the panel's top border: `"full"` (`313G / 1817G (17%)`), `"medium"` (`313G (17%)`), `"small"` (`313G`) or `"none"`. |
| `program_status_tmux` | string | `"auto"` | How to send [program status](program-status.md#tmux) in tmux: `"auto"`, `"native"` or `"passthrough"`. |
| `other_copies_orientation` | string | `"stacked"` | Layout of [Other copies](fileindex.md#other-copies): `"stacked"`, `"side_by_side"` or `"follow"` (as the file panels). |
| `other_panel_match_marks` | bool | `true` | Mark names that exist in both panels. |
| `panel_entry_counts` | bool | `true` | Show the number of files and folders. |
| `screen_render_hash_cache` | bool | `true` | Do not redraw an unchanged screen. Helps on slow connections. |
| `key_repeat_debounce_ms` | int | `45` | How long to wait before updating listings and text previews while a key is held, up to 10000. `0`: never wait, for media too. Set it with Options → Calibrate Debounce. |
| `media_preview_debounce_ms` | int | `500` | The same for images, video, audio and external preview commands, up to 10000. Images prepared in advance use the shorter delay. |
| `path_picker_validate_delay_ms` | int | `200` | Delay before checking that a typed path exists. |
| `selection_size_scan_debounce_ms` | int | `100` | Delay before calculating the size of a changed selection, up to 30000. |
| `selected_panel_max_rows` | int | `0` (→ 5) | Most rows in the [Selected strip](selections.md#selected-strip) without focus, side by side. |
| `selected_panel_active_percent` | int | `50` | Largest share of the panel for the strip with focus, 10–90. When stacked, its width. |

## `[ui.zoom]`

[Zoom](layout.md#zoom) and panel orientation.

| Key | Type | Default | Description |
|---|---|---|---|
| `active_panel` | bool | `true` | Give the active panel more room. |
| `max_name_width` | int | `60` | Side by side: do not zoom if the name column would have at least this many cells anyway. `0`: no limit. |
| `max_height` | int | `45` | Stacked: do not zoom on terminals this tall. `0`: no limit. |
| `orientation` | string | `"side_by_side"` | `"side_by_side"` or `"stacked"`. |
| `active_percent` | int | `70` | Share of the active panel. |
| `inactive_percent` | int | `30` | Share of the other panel. The two must add up to 100. |

## `[ui.scroll]`

[Scrolling](layout.md#scrolling) in file lists. `mode` and `edge_margin` also apply to Jobs, Messages, Compare and Duplicates.

| Key | Type | Default | Description |
|---|---|---|---|
| `mode` | string | `"edge"` | `"minimal"`, `"center"` or `"edge"`. |
| `edge_margin` | int | `5` | With `"edge"`: rows to keep above and below the cursor, 0–50. |
| `scrollbar` | string | `"thumb"` | `"none"`, `"thumb"` or `"bar"`. |
| `scrollbar_inactive` | bool | `false` | Also show it on the inactive panel. |

## `[ui.find]`

[Find](find-files.md).

| Key | Type | Default | Description |
|---|---|---|---|
| `query_debounce_ms` | int | `150` | Delay after typing before results update. `0`: none. |
| `max_results` | int | `200` | Most results shown. The whole tree is always searched. |
| `list_nav_idle_ms` | int | `400` | How long the cursor must rest before new results reorder the list. |

## `[ui.status]`

[Messages](messages.md).

| Key | Type | Default | Description |
|---|---|---|---|
| `message_ttl_seconds` | float | `4.5` | How long a message shows. `0`: until replaced. |
| `sweep` | bool | `true` | Animate new warnings, errors and successes. |
| `log_max_entries` | int | `500` | Most messages kept in the Messages view. |

## `[filter]`

[Quick filter](panels.md#quick-filter) and [panel filter](panel-filter.md).

| Key | Type | Default | Description |
|---|---|---|---|
| `mode` | string | `"fuzzy"` | Only `"fuzzy"` is supported. |
| `syntax` | string | `"subset-fzf"` | Only `"subset-fzf"` is supported: the fuzzy query syntax of [Find](find-files.md#match-modes). |
| `cycle_matches` | string | `"visual"` | Up and Down move by row (`"visual"`) or by best match (`"ranked"`). |
| `case_insensitive` | bool | `true` | Ignore case in the quick filter and Find. |
| `hide_unmatched` | bool | `false` | The quick filter hides rows that do not match. |
| `file` | string | `""` | File for saved patterns. Empty: `filters.toml`. |

### `[filter.types]`

Regular expressions for the file type checkboxes in the [Filter](panel-filter.md), [Select group](selections.md#select-and-unselect-group) and [Find](find-files.md#advanced-criteria) dialogs. They match the file name. Start with `(?i)` to ignore case, as the defaults do. An empty or invalid value uses the default.

| Key | Type | Default | Description |
|---|---|---|---|
| `videos` | string | `mkv`, `mp4`, `avi`, `mov`, ... | Videos |
| `pictures` | string | `jpg`, `png`, `gif`, `webp`, raw formats, ... | Pictures |
| `archives` | string | `zip`, `rar`, `7z`, `tar`, `gz`, `iso`, ... | Archives |
| `audio` | string | `mp3`, `flac`, `wav`, `ogg`, ... | Audio |
| `documents` | string | `pdf`, `docx`, `txt`, `md`, `xlsx`, ... | Documents |

## `[jobs]`

[Jobs](jobs.md). The defaults suit most systems; the first group is the one you may want to change.

| Key | Type | Default | Description |
|---|---|---|---|
| `show_finished` | bool | `true` | Keep finished jobs in the list. |
| `keep_finished` | int | `20` | How many finished jobs to keep. |
| `autoshow_on_error` | bool | `true` | Open the jobs view when a job fails. |
| `autoshow_on_start` | bool | `false` | Open the jobs view when a job starts. |
| `operations_layout` | string | `"bottom"` | Operations panel: `"bottom"` (full width) or `"side"` (under Details). |
| `operations_order` | string | `"newest_first"` | `"newest_first"` or `"newest_last"`. |
| `throughput_chart_enabled` | bool | `true` | Show the speed graph. |
| `throughput_chart_window_sec` | int | `45` | Seconds the graph covers, 20–120. |
| `throughput_chart_column_ms` | int | `400` | Time per graph column, 80–2000. Lower: the speed reacts faster. Higher: it is steadier. |
| `progress_lightbar` | bool | `true` | Animate the progress bar in the menu bar. |
| `scan_adaptive_throttle` | bool | `true` | Slow the counting of files when it slows the transfer. See [Background scan throttle](background-scan-throttle.md). |

**Fine tuning**

| Key | Type | Default | Description |
|---|---|---|---|
| `operations_memory_rows` | int | `50000` | Rows per job kept in memory, at least 1000. The rest go to `$XDG_CACHE_HOME/pc/jobs/` until the job is cleared. `0`: keep all in memory. |
| `operations_refresh_interval_ms` | int | `250` | Time between updates of the Operations and Output panels, up to 5000. `0`: every frame. |
| `progress_ui_wake_debounce_ms` | int | `150` | Shortest time between screen updates for progress, 50–5000. |
| `worker_progress_min_interval_ms` | int | `200` | Shortest time between progress reports from a copy, 50–5000. |
| `blocker_dialog_next_debounce_ms` | int | `200` | Delay before the next waiting question opens, 0–5000. |
| `free_space_on_progress_wake` | bool | `true` | Update free space as jobs progress, at most once a second. |
| `free_space_poll_interval_secs` | int | `5` | Time between free space checks while a job runs, up to 3600. `0`: off. |
| `scan_yield_work_ms` | int | `200` | How long counting runs before it rests, 50–5000. |
| `scan_yield_interval_ms` | int | `50` | How long it rests, 50–5000. |
| `scan_progress_min_interval_ms` | int | `200` | Shortest time between counting updates, 50–5000. |

## `[operations]`

[File operations](fileoperations.md).

| Key | Type | Default | Description |
|---|---|---|---|
| `confirm_delete` | bool | `true` | Ask before deleting. |
| `elevate` | bool | `true` | Offer to retry [as root](elevation.md) when permission is denied. |
| `preserve_permissions` | bool | `true` | Copy keeps permissions, where the destination supports them. |
| `preserve_timestamps` | bool | `true` | Copy keeps modification times. |
| `dereference_symlinks` | bool | `false` | Copy what links point to. Local copies only. |
| `rename_focus_after` | bool | `false` | "Focus after rename" is ticked. |
| `focus_other_panel_after_transfer` | bool | `true` | Move the other panel's cursor to the first new entry, unless you have moved it. |
| `remove_dangling_directories` | bool | `true` | Offer to remove directories left empty by a move or delete. |
| `flatten_default_location` | string | `"active"` | Flatten destination: `"active"` or `"inactive"` panel. |
| `flatten_recursive` | bool | `false` | "Recursive" is ticked. |
| `flatten_remove_empty_dirs` | bool | `true` | "Remove empty directories" is ticked. |

**Speed and safety** (see [the explanation](fileoperations.md#speed-and-safety))

| Key | Type | Default | Description |
|---|---|---|---|
| `sync_after_each_file` | bool | `true` | Wait until each file is on the disk. Safe, but slow for many small files. |
| `sync_at_job_end` | bool | `false` | With the above off: wait once, at the end of the job. |
| `sync_min_file_kib` | int | `0` | Do not wait for files smaller than this. `0`: wait for all. |
| `sync_write_behind_mib` | int | `64` | With `sync_after_each_file`: also write to disk every this many MiB. `0`: only at the end of each file. |
| `cow_file_cloning` | bool | `true` | Clone files instantly where the filesystem can. Linux. |
| `copy_file_range` | bool | `true` | Let the kernel copy. Linux. |
| `copy_buffer_kib` | int | `256` | Buffer for other copies, in KiB. |
| `sparse_file_copy` | bool | `false` | Keep holes in sparse files. Linux. |
| `preallocate_destination` | bool | `false` | Reserve disk space before copying. |
| `preallocate_min_file_bytes` | int64 | `1048576` (1 MiB) | Smallest file to reserve space for. `0`: all. |
| `disk_space_check_min_file_bytes` | int64 | `52428800` (50 MiB) | Smallest file to check free space for during a copy. `0`: all. |

## `[logging]`

| Key | Type | Default | Description |
|---|---|---|---|
| `enabled` | bool | `false` | Write a log file. |
| `level` | string | `"info"` | `"debug"`, `"info"`, `"warn"` or `"error"`. |
| `path` | string | `""` | Log file. Empty: the built-in location. |

## `[history]`

| Key | Type | Default | Description |
|---|---|---|---|
| `zoxide` | bool | `true` | "Include zoxide" is ticked in the [history dialog](navigation.md#directory-history). Needs `zoxide`. |

## `[bookmarks]`

| Key | Type | Default | Description |
|---|---|---|---|
| `file` | string | `""` | [Bookmarks](navigation.md#bookmarks-and-the-path-picker) file. Empty: `$FZF_MARKS_FILE`, then `~/.fzf-marks`. |

## `[user_menu]`

| Key | Type | Default | Description |
|---|---|---|---|
| `file` | string | `""` | The global [user menu](commands.md#user-menu). Empty: `menu.toml` in the config directory. |
| `local_names` | array of strings | `["menu.toml"]` | File names to look for in the active directory first. |

## `[commands]`

| Key | Type | Default | Description |
|---|---|---|---|
| `force_color` | bool | `true` | Ask [commands](commands.md) for colored output (`FORCE_COLOR=1`, `CLICOLOR_FORCE=1`). Not all tools listen. |

## `[preview]`

[Quick view and file preview](quick-view-preview.md).

**Text and commands**

| Key | Type | Default | Description |
|---|---|---|---|
| `mode` | string | `"internal"` | `"internal"`, or `"external"` to use `command`. |
| `style` | string | `"catppuccin-frappe"` | Syntax colors. |
| `line_numbers` | bool | `true` | Show line numbers. |
| `command` | string | `"bat -n --paging=never --color=always --wrap=auto --terminal-width=%w %f"` | Command for `"external"`. `%f` is the file and `%w` the width. |
| `commands` | array of tables | `[]` | Commands for some files; see below. |
| `shell_patterns` | bool | `false` | Patterns in `commands` are regular expressions. `true`: globs. |

**Images** (see [Terminal graphics](graphics.md))

| Key | Type | Default | Description |
|---|---|---|---|
| `images` | bool | `true` | Show images and video frames. `false`: text details only. |
| `image_protocol` | string | `"auto"` | `"auto"`, `"sixel"`, `"kitty"` or `"ueberzug"`. |
| `terminal_sixel` | string | `"auto"` | Terminal supports Sixel: `"auto"`, `"yes"` or `"no"`. Set it in the `M-F3` dialog. |
| `terminal_kitty` | string | `"auto"` | The same for the Kitty protocol. |
| `terminal_kitty_placeholder` | string | `"auto"` | The same for [Kitty placeholders in tmux](graphics.md#confirming-kitty-unicode-placeholders-under-tmux). |
| `image_metadata` | string | `"essentials"` | [Details below an image](graphics.md#image-metadata): `"off"`, `"basic"`, `"essentials"` or `"full"`. |
| `image_max_edge_px` | int | `0` | Longest side when decoding, at least 64. `0`: no limit. Above 0, it also replaces `video_thumb_max_edge_px`. Not used for Sixel in tmux. |
| `tmux_sixel_max_edge_px` | int | `1024` | Longest side for Sixel in tmux, at least 64. |

**Video** (see [Video thumbnails](video-thumbnails.md))

| Key | Type | Default | Description |
|---|---|---|---|
| `video_metadata` | bool | `true` | Show details below the frames. |
| `video_thumb_cols` | int | `2` | Columns of frames, 1–6. |
| `video_thumb_rows` | int | `2` | Rows of frames, 1–6. |
| `video_thumb_workers` | int | `2` | ffmpeg processes per video, 1–8. |
| `video_thumb_max_edge_px` | int | `2048` | Longest side of the grid, at least 64. Not used for Sixel in tmux. |
| `video_thumb_cache_max_mb` | int | `1024` | Size of the disk cache in MiB. |
| `video_thumb_cache_dir` | string | `""` | Cache directory, absolute or starting with `~/`. Empty: `$XDG_CACHE_HOME/pc/video-thumbs/`, or `~/.cache/pc/video-thumbs/`. A change does not move old files. |

**Preparing in advance**

| Key | Type | Default | Description |
|---|---|---|---|
| `prefetch` | bool | `true` | Prepare nearby images and videos in the background. |
| `prefetch_always` | bool | `false` | Do so also without quick view or the carousel. |
| `prefetch_previewed_directory` | bool | `true` | When quick view or the carousel shows a directory, also prepare the files around the row where the cursor lands when you enter it. |
| `prefetch_workers` | int | `4` | Files prepared at once, 1–32, also in the video thumbnails job. One CPU is always left free. Try a lower value on a mechanical disk. |
| `prefetch_window` | int | `5` | Entries to prepare around the cursor and around the next pages, 1–50. |
| `prefetch_memory_max_mb` | int | `256` | Memory for prepared images, in MiB. |
| `render_cache_max_mb` | int | `256` | Memory for images already drawn, in MiB. |

`[[preview.commands]]` run your own program for files and directories that match [`when`](predicates.md). If a command fails, the next matching one is tried, and then the normal preview. See [External preview commands](quick-view-preview.md#external-preview-commands).

```toml
[[preview.commands]]
when = ["f \\.epub$"]
command = "ebook-meta %f"

[[preview.commands]]
when = ["t d"]
command = "eza --tree --level=2 %f"
```

## `[sftp]`

[SFTP](sftp.md).

| Key | Type | Default | Description |
|---|---|---|---|
| `known_hosts_file` | string | `""` | Empty: `~/.ssh/known_hosts`. |
| `ssh_config_file` | string | `""` | Empty: `$SSH_CONFIG`, then `~/.ssh/config`. |
| `idle_timeout_secs` | int | `60` | Close an unused connection after this time, 15–3600. |
| `dial_timeout_secs` | int | `30` | Longest time to connect, 5–300. |
| `list_timeout_secs` | int | `60` | Longest time to list a directory, also a local one, 5–300. |

## `[editor]`

| Key | Type | Default | Description |
|---|---|---|---|
| `elevate` | bool | `true` | `F4` on a local file you cannot write to opens it with [`sudo -e`](elevation.md#edit-a-protected-file). |

The editor is `$VISUAL`, then `$EDITOR`, then `vi`.

## `[shell]`

[Subshell and terminal panel](subshell.md).

| Key | Type | Default | Description |
|---|---|---|---|
| `command` | string | `""` | Run this instead of your shell (`$SHELL`). It then starts anew each time, even with `persistent`. |
| `sync_cwd_on_return` | bool | `true` | The panel follows the shell's directory. Needs the persistent shell. |
| `persistent` | bool | `true` | Keep one shell running. Linux only. |
| `terminal_panel_height` | int | `10` | Rows in the terminal panel, at least 3. |

## `[meta]`

[Meta columns](meta-columns.md), where the fields of `meta.toml` are also described.

| Key | Type | Default | Description |
|---|---|---|---|
| `file` | string | `""` | The global file. Empty: `meta.toml` in the config directory. |
| `local_names` | array of strings | `["meta.toml"]` | File names to look for in the panel's directory first. |
| `default_entry_workers` | int | `2` | Commands to run at once per column, 1–64. |

## `[pools]`

| Key | Type | Default | Description |
|---|---|---|---|
| `file` | string | `""` | [Worker pools](commands.md#worker-pools) file. Empty: `pools.toml` in the config directory. |

## `[columns]`

| Key | Type | Default | Description |
|---|---|---|---|
| `file` | string | `""` | [Column profiles](columns.md#profiles) file. Empty: `column-profiles.toml` in the config directory. |

## `[mass_rename]`

| Key | Type | Default | Description |
|---|---|---|---|
| `file` | string | `""` | [Mass rename](mass-rename.md) patterns. Empty: `patterns.toml` in the config directory. |

The built-in patterns are written to the file the first time you save or delete a pattern. If you delete them, they stay deleted.

## `[compare]`

[Compare directories](compare-directories.md), [find duplicates](find-duplicates.md) and the "Compare files" [conflict rule](jobs.md#conflict-rules).

| Key | Type | Default | Description |
|---|---|---|---|
| `read_buffer_kib` | int | `256` | Read buffer in KiB. |
| `chunk_bytes` | int64 | `33554432` (32 MiB) | Find duplicates: largest piece to read before comparing. `0`: read whole files. |
| `first_chunk_bytes` | int64 | `65536` (64 KiB) | Find duplicates: first piece. It doubles each round up to `chunk_bytes`. `0`: start at `chunk_bytes`. |
| `stay_on_volume_default` | bool | `true` | Do not enter other mounted filesystems. |
| `select_default` | string list | `[]` | Classes ticked in Compare's select dialog: `equal`, `relocated`, `modified`, `this_side`, `other_side`. `F5` in the dialog saves it. |

## `[dedup]`

[Find duplicates](find-duplicates.md).

| Key | Type | Default | Description |
|---|---|---|---|
| `hash_confirm_bytes` | int64 | `34359738368` (32 GiB) | Ask before reading more than this. `0`: never ask. |
| `file_progress_bytes` | int64 | `268435456` (256 MiB) | Show progress per file from this size. `0`: never. |

## `[fileindex]`

[fileindex](fileindex.md). What a scan skips is set in fileindex's own [`config.ini`](fileindex.md#database-and-configuration).

| Key | Type | Default | Description |
|---|---|---|---|
| `database` | string | `""` | Database file, absolute or starting with `~/`. Empty: the one in `config.ini`. |
| `workers` | int | `0` | Files hashed at once, up to 256. `0`: `parallel_workers` in `config.ini`, or automatic. |
| `hash` | bool | `true` | Hash files when scanning. Without hashes there are no copies or duplicates. |
| `scan_commit_interval_ms` | int | `1000` | How often a scan saves its work, 100–60000. Raise it if many small files are slow; canceling then takes longer. |
| `browser_scan_max_depth` | int | `3` | Levels to check below each directory in [Browse with fileindex](fileindex.md#browsing-with-fileindex). `-1`: all. `0`: none. |
| `auto_scan` | bool | `false` | [Scan changed directories](fileindex.md#automatic-scan) when you open them. |
| `auto_scan_max_size` | string | `"8GiB"` | Largest directory to scan automatically. `"512MiB"` and `"8G"` are binary, `"8GB"` is decimal, a plain number is bytes. |
| `start_browse_with` | bool | `false` | Start both panels in Browse with fileindex. |
| `default_profile` | string | `"index"` | [Column profile](fileindex.md#columns) for index views. `""`: none, also in tag views. |

## `status.toml`

A separate file for [status commands](status-commands.md).

| Key | Type | Default | Description |
|---|---|---|---|
| `show` | [string] | `[]` | Commands to show, in order. The Status commands dialog updates it. |

Each `[[command]]`:

| Key | Type | Default | Description |
|---|---|---|---|
| `name` | string | required | Name for `show`. A built-in name (`loadavg`, `memory`, `battery`) replaces that command. |
| `label` | string | `name` | Text in the dialog. |
| `command` | string | required | Command, run with `sh -c`. The first line of output is shown. |
| `interval_ms` | int | `3000` | How often it runs. Below 500, the default is used. |
| `max_width` | int | `15` | Most cells to show, up to 200. |
| `color` | string | `""` | Theme role, color name, `"#RRGGBB"` or `"default"`. Empty: the theme's `menu.status`. |
