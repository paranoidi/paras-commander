# Program status

Your terminal tab can show whether `pc` is busy, waiting for you, finished or failed. This works without setup in terminals that support the [program status protocol](https://www.superlogical.com/rex/docs/build/program-status) (OSC 7501); others ignore it. Only [tmux](#tmux) older than 3.9 needs a setting.

## States

`pc` reports the first state that applies:

| State | When |
|---|---|
| Blocked | A [job](jobs.md) waits for your answer |
| Working | A job is running or queued, or a [command](commands.md) is running |
| Error | A job failed |
| Done | A job completed |
| Idle | Anything else, including only paused or canceled jobs |

Done and Error return to Idle at your next key press or click. Reports include a short description, and progress while a job runs or waits for you.

## tmux

**tmux 3.9 and newer** needs no setup. You can also use the state in your status line: `#{pane_program_state}`, `#{pane_program_name}`, `#{pane_program_message}`.

**Older versions** need this in `tmux.conf`:

```
set -g allow-passthrough on
```

Use `all` instead of `on` to also report from windows that are not visible.

`pc` chooses the method by the tmux version. To choose it yourself, set this in `config.toml`:

```toml
[ui]
program_status_tmux = "passthrough" # or "native", "auto" (default)
```

## Limits

- Through tmux 3.9 and newer, the terminal sees only the active pane, without progress.
- With passthrough, killing `pc` with `SIGKILL` leaves its last state showing.
- Nothing is reported while the full-screen shell or an external editor is open.
- Reports from programs in the terminal panel are not passed on.
