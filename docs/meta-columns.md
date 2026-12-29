# Meta columns

A meta column shows the output of a shell command for each entry, such as video duration, line count or git author. Define columns in `meta.toml`, then turn them on in the [Columns dialog](columns.md) (`M-,`).

## Define a column

1. Press `M-;` (or `F4` in the Columns dialog) to open `meta.toml`.
2. Add an entry:

    ```toml
    [[entry]]
    name = "lines"
    description = "Line count"
    column = "Lines"
    file = "wc -l < %f"
    when = ["*.txt", "*.md"]
    cache = true
    ```

3. Press `M-,`, tick the column and press OK.

| Field | Purpose |
|---|---|
| `name` | Unique name |
| `description` | Tooltip in the Columns dialog |
| `column` | Header text (default: the name) |
| `file`, `dirs` | Command for files and for directories, run with `sh -c`. `%f` is the absolute path; do not quote it. |
| `when` | Which rows to run for. See [Predicates](predicates.md). |
| `order` | Position, lowest first |
| `cache` | Keep results for the session |
| `workers` | How many commands run in parallel |
| `sort_on_activation`, `sort_reverse` | Sort by this column when it is turned on |
| `warn`, `critical` | [Alert colors](#alert-colors) |

The file written by `pc --config-stub` lists every field in its header. [`[meta]`](config.md#meta) sets the file location, per-directory file names and default workers. To save columns as a set, use a [profile](columns.md#profiles).

## Per-directory files and trust

A `meta.toml` in a directory is used there instead of the global one (names from `local_names`).

Its commands run as you, so `pc` loads a `meta.toml` only if you or root own it and nobody else can write to it. If your columns are missing, the Columns dialog or a message says why: not trusted (with a `chmod` hint), an error in the file, or no commands defined.

## Alert colors

`warn` and `critical` color the cells that need attention. Each takes one rule or a list, and `critical` wins.

```toml
[[entry]]
name = "lines"
file = "wc -l < %f"
warn = ">1000.5"
critical = [">5000", "error"]
```

| Rule | Matches |
|---|---|
| `>N`, `>=N`, `<N`, `<=N` | Numbers and byte sizes (`1.5`, `1G`) |
| `=X`, `!=X` | The whole value, as a number when both sides are numbers |
| any other text | Part of the value, ignoring case |

`warn = "2"` also matches `12`; use `=2` for the number. Blank cells, running cells and output split into sub-columns never alert. The theme sets the colors in `[panel.meta]`.

## Sorting and filtering

Up to four active meta columns appear in the Sort dialog (`M-s`). Numbers and byte sizes (`800K`, `5.6G`, `1.2 GiB`) sort by value, largest first; text sorts A to Z. Empty cells and `-` go last. The panel sorts again once all values have arrived and the cursor is idle.

The [panel filter](panel-filter.md) can match meta values with "Include meta" or "Only meta".

## Display

- A panel shows up to 8 meta columns. Those that do not fit are dropped from the right but still sort.
- Values fill in as commands finish. A slow cell shows an icon after `pending_marker_delay_ms` (see [`[panels]`](config.md#panels)).
- Tabs or newlines in the output split it into aligned sub-columns.
- A failing command leaves its cell empty and shows one warning per run.
- In the carousel, meta columns appear only in the center column.
- Files that exist only in the index ([ghost rows](fileindex.md#browsing-with-fileindex)) get no command output.

Press `C-y` to recalculate everything. After you change a file in `pc`, only that row is updated; a parent directory's value updates on `C-y`.

## Built-in columns

Features can add their own columns, such as the [fileindex columns](fileindex.md#columns). They need no `meta.toml`, replace an entry with the same name, and update by themselves. Their alert rules are fixed.
