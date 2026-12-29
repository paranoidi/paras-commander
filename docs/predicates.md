# `when` predicates

A `when` field decides which entries a rule applies to. For example, this rule applies to PNG and JPEG files:

```toml
when = ["*.png", "*.jpg"]
```

You can use `when` in four places:

| Where | What it decides | Patterns by default |
|---|---|---|
| `meta.toml` `[[entry]]` | which rows a [meta column](meta-columns.md) runs for | glob |
| `menu.toml` entries | which [user menu](commands.md) entries show | glob |
| `config.toml` `[[panels.execute_rules]]` | which executables run in the background | glob |
| `config.toml` `[[preview.commands]]` | which entries a preview command handles | regex |

An empty or missing `when` matches everything.

## Syntax

| Predicate | Matches |
|---|---|
| `f <pattern>` | the name, without its directory |
| `d <pattern>` | the full path of the directory the entry is in, without a trailing slash |
| `t <letters>` | the type; any letter may match |

Type letters: `r` regular file, `d` directory, `l` symlink, `n` not a directory, `x` executable, `c` char device, `b` block device, `f` FIFO, `s` socket.

Combine predicates with `!` (not), `&` (and), `|` (or) and parentheses, in that order of priority:

```toml
when = "t d & ! d /tmp"          # directories, except in /tmp
when = "(f *.jpg | f *.png) & ! t l"
```

- A pattern alone means `f`: `"*.py"` is `"f *.py"`. Inside a longer expression you must write the `f`.
- In a list, any item may match: `["*.mkv", "t d"]`.
- `[[preview.commands]]` and `[[panels.execute_rules]]` accept only a list. The others accept a string or a list.

## Glob or regex

`shell_patterns` chooses how patterns are read. Set it in an `[[entry]]`, at the top of `meta.toml` or `menu.toml`, or under `[preview]` or `[panels]`.

| | `true`: glob | `false`: Go regex |
|---|---|---|
| Must match | the whole value | any part, unless you add `^` and `$` |
| Ignore case | `*.[mM][kK][vV]` | `(?i)` |
| Limits | `*` does not cross `/`; no `{a,b}` or `**` | <code>&#124;</code> must be inside parentheses |

Write a regex in single quotes so that backslashes survive: `'f \.tar\.(gz|xz)$'`.

`&` and `|` outside parentheses end the pattern:

```toml
when = 'd ^/media/(aerial|drone)$'          # works
when = 'd ^/media/aerial$|^/media/drone$'   # error: unknown predicate '^'
```

## Examples

### Several directories

These three are equivalent:

```toml
when = ["t d & d /media/aerial", "t d & d /mnt/archive/aerial"]
when = "t d & (d /media/aerial | d /mnt/archive/aerial)"
when = 't d & d ^(/media|/mnt/archive)/aerial$'   # shell_patterns = false
```

### Folders whose name starts with "aerial"

```toml
when = "t d & f aerial*"      # the folders themselves
```

```toml
shell_patterns = false
when = 'd /aerial[^/]*$'      # what is inside them, at any depth
```

A glob cannot match at any depth, because `*` does not cross `/`.

### Meta columns

```toml
# Photo count for the folders directly inside each trip
[[entry]]
name = "photos"
when = "t d & d /media/trips/*"
dirs = "find %f -maxdepth 1 -name '*.jpg' | wc -l"

# Duration of videos, except under Downloads
[[entry]]
name = "duration"
shell_patterns = false
when = 'f (?i)\.(mkv|mp4|webm)$ & ! d ^/home/[^/]+/Downloads'
file = "ffprobe -v error -show_entries format=duration -of csv=p=0 %f"

# One column for files and directories: a file pattern alone excludes directories
[[entry]]
name = "disk-size"
when = ["*.iso", "*.img", "t d"]
file = "du -h %f | cut -f1"
dirs = "du -sh %f | cut -f1"
```

### Preview commands

If every matching command fails, the normal preview or directory listing is shown.

```toml
[preview]
shell_patterns = false

[[preview.commands]]
when = ['t d & d ^/home/[^/]+/projects$']
command = "eza --tree --level=2 --git-ignore %f"

[[preview.commands]]
when = ['f (?i)\.(epub|mobi)$']
command = "ebook-meta %f"
```

### Programs that run in the background

```toml
[[panels.execute_rules]]
when = ["t x & (d /opt/apps | d /home/*/Applications)", "*.AppImage"]
background = true
```

## User menu only

In `menu.toml`, predicates test the entry under the cursor. These extra ones are available:

| Predicate | Matches |
|---|---|
| `F <pattern>` | the name under the cursor in the other panel |
| `D <pattern>` | the directory of the other panel's cursor entry |
| `T <letters>` | the type of the other panel's cursor entry |
| `t t` | files are selected in the active panel's directory, or in a folder expanded under it. Selected [ghost rows](fileindex.md#browsing-with-fileindex) count, but the command then refuses to run. |

```toml
[archive_tagged]
title = "Archive tagged files"
when = "t t"
command = "tar czf tagged.tar.gz %t"
```

In an expanded tree, `d` is the subfolder the cursor entry is in.
