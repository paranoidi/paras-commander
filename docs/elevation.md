# Running as root (elevation)

When something needs root, `pc` asks and runs only that step with `sudo`. `pc` itself never runs as root.

## Edit a protected file

Press `F4` on a local file you cannot write to. It opens in your editor through `sudo -e`: you edit a temporary copy, and `sudo` saves it back when you quit. This also works for a new file in a protected directory.

The editor is `$VISUAL`, then `$EDITOR`, then `vi`. To turn this off, set `elevate = false` in [`[editor]`](config.md#editor).

## Retry a denied file operation

When a copy, move, delete, rename, mkdir, chmod, chown or link is denied, a **Permission denied** dialog opens:

| Choice | Key | Effect |
|---|---|---|
| **Elevate** | `M-e`, `Enter` | Run the step as root, with the password you type |
| **Skip** | `M-s` | Leave this item and continue |
| **Cancel** | `M-c` | Stop the job |
| **Postpone** | `M-p`, `Esc` | Decide later. The job waits in the [jobs view](jobs.md) under **Answer…**, and other jobs go on. |

There is no password field if `sudo` does not need one. The password is remembered for the rest of the job, in memory only.

**Files created this way are owned by root.** Change the owner afterwards if needed.

To turn the question off, set `elevate = false` in [`[operations]`](config.md#operations).

## Limits

- Never elevated: mass rename, listing or reading what you cannot read, read-only filesystems, and SFTP.
- The system needs GNU-compatible core tools (`dd`, `mv`, `rm` and others).
- FAT and exFAT cannot store permissions. The file is still copied, and the job notes it under Messages.
- A root copy that fails or is canceled removes its partial file.
