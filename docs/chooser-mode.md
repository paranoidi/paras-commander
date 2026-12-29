# Chooser mode

Use `pc` as the file picker of an editor. Press Enter on a file, and `pc` writes its path to a file and exits.

```sh
pc --chooser-file=/path/to/output-file [--select=PATH] [--no-carousel]
```

| Flag | Effect |
|---|---|
| `--chooser-file` | Where to write the absolute path, followed by a newline |
| `--select` | Start at this file or directory, such as the file open in the editor |
| `--no-carousel` | Start with a plain list instead of the [carousel](layout.md#carousel-view) |

Enter on a directory opens it as usual. The other panel previews the highlighted file.

**Delete the output file before each run.** If you quit without choosing, `pc` does not touch it, so an old result would remain.

Do not combine chooser mode with path arguments or `--carousel`.

## Helix example

This needs a Helix build with command extensions:

```toml
[keys.normal]
C-p = [
  ':sh rm -f /tmp/pc-chooser',
  ':insert-output pc -select "%{buffer_name}" -chooser-file=/tmp/pc-chooser',
  ':sh printf "\x1b[?1049h\x1b[?2004h" > /dev/tty',
  ':open %sh{cat /tmp/pc-chooser}',
  ':redraw',
]
```

The `printf` restores the terminal modes Helix expects. The idea comes from the yazi file manager.
