# Status commands

Show the load average, memory use, battery or your own command output at the top left of the menu bar. Choose them in **Display → Status commands**, or click them.

```
 0.52 0.48 0.40 · 5.2G/31G File  Command  Display  Options
```

## Built-in commands

| Name | Shows | Updated every |
|---|---|---|
| `loadavg` | 1, 5 and 15 minute load average | 3 s |
| `memory` | used / total RAM | 5 s |
| `battery` | charge of the first battery; hidden without one | 30 s |

## Add your own

Add a `[[command]]` to `status.toml` in the config directory (`pc --config-stub` writes an example):

```toml
show = ["loadavg", "clock"]

[[command]]
name = "clock"
label = "Clock"
command = "date +%H:%M"
interval_ms = 10000
max_width = 5
color = "bright_yellow"
```

- `show` lists what is visible, in order. The dialog updates this line.
- `command` runs with `sh -c`, without macros. Only the first line of output is shown, cut to `max_width`.
- `color` is a theme role (`warning`), a color name (`bright_cyan`), `"#RRGGBB"` or `"default"`.
- To change a built-in command, define one with the same name and all fields.
- A command is hidden until its next run if it prints nothing, fails or takes more than 10 seconds.

All fields: [`status.toml`](config.md#statustoml). The theme sets the default color (`menu.status`) and the separator; see [Themes](themes.md).
