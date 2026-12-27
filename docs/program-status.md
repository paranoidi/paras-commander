# Program status

`pc` tells the terminal what its job queue is doing, using the
[program status protocol](https://www.superlogical.com/rex/docs/build/program-status)
(OSC 7501). A terminal that supports it can show per tab whether `pc` is busy,
waiting for you, finished or failed, so you can work elsewhere while
[jobs](jobs.md) run. Terminals without support ignore the reports. There is
nothing to configure.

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

Enable passthrough in `tmux.conf`:

```
set -g allow-passthrough on
```

Each `pc` reports under its own id, so several panes do not overwrite each
other.

## Limits

- With tmux `allow-passthrough on`, reports from a window that is not visible
  are dropped. `allow-passthrough all` forwards those too.
- Under tmux, killing `pc` with `SIGKILL` leaves its last report in the outer
  terminal.
- Nothing is reported while the full-screen shell or an external editor owns
  the terminal; the current state is sent when you return.
- Status reports from programs run in the embedded terminal panel are not
  forwarded.
