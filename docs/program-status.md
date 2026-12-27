# Program status

`pc` tells the terminal what its job queue is doing, using the
[program status protocol](https://www.superlogical.com/rex/docs/build/program-status)
(OSC 7501). A terminal that supports it can show per tab whether `pc` is busy,
waiting for you, finished or failed, so you can work elsewhere while
[jobs](jobs.md) run. Terminals without support ignore the reports. Only
[tmux](#tmux) older than 3.9 needs any setup.

## States

The whole queue is reported as one state; the first matching row wins.

| State | When |
|---|---|
| Blocked | A job waits for your answer: a file conflict or low disk space (approval), or a denied permission (authentication, or approval when `sudo` needs no password) |
| Working | A job is scanning, running, canceling or queued, or a [command](commands.md) is running |
| Error | A job failed |
| Done | A job completed |
| Idle | Anything else, including only paused or canceled jobs |

A report carries a short description (for example what is being copied and
where) and, for blocked and working jobs, the progress shown in the menu bar.
Done and Error return to Idle at your next key press or mouse click in `pc`.

## tmux

tmux 3.9 and newer handles the reports itself, with no setup. It keeps the
state of every pane, for use in your status line (`#{pane_program_state}`,
`#{pane_program_name}`, `#{pane_program_message}`), and forwards the active
pane's state to a terminal that supports the protocol.

Older versions do not know the protocol, so `pc` sends its reports past tmux
straight to the terminal. That needs passthrough in `tmux.conf`:

```
set -g allow-passthrough on
```

Each `pc` then reports under its own id, so several panes do not overwrite each
other.

`pc` picks the way by the tmux version. To choose it yourself, for example with
a tmux 3.9 development build from before the support was added, set this in
`config.toml`:

```toml
[ui]
program_status_tmux = "passthrough" # or "native", "auto" (default)
```

## Limits

- When tmux handles the reports, the terminal sees only the active pane, and
  not the progress or whether a blocked job needs approval or authentication.
- With passthrough, `allow-passthrough on` drops reports from a window that is
  not visible. `allow-passthrough all` forwards those too.
- With passthrough, killing `pc` with `SIGKILL` leaves its last report in the
  outer terminal.
- Nothing is reported while the full-screen shell or an external editor owns
  the terminal; the current state is sent when you return.
- Status reports from programs run in the embedded terminal panel are not
  forwarded.
