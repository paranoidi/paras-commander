# Running as root (elevation)

paras-commander never runs as root itself. When something needs root it asks
`sudo` for that one step.

## Editing with F4 (sudoedit)

When you press **F4** on a local file you cannot write to (or on a new file in
a directory you cannot write to), the file is opened with `sudo -e`
(sudoedit): `sudo` asks for the password on the released terminal and you edit
a temporary copy, which `sudo` copies back when you quit the editor. Your own
editor (`$VISUAL`, then `$EDITOR`, then `vi`) is used via `SUDO_EDITOR`. A line
`pc: <path> is not writable, editing via sudoedit` is printed first. Read-only
filesystems are never elevated.

Switch off with `elevate = false` under `[editor]` in `config.toml`.

## File operations that fail with "permission denied"

If a local **copy, move, delete, rename, mkdir, chmod, chown, symlink or
hardlink** fails with a permission error, **pc** can retry just that step as
root. The question is a job prompt, shown like the *File exists* prompt: the job
waits in the jobs view (status *waiting for decision*) and the **Permission
denied** dialog opens for it:

- **Elevate** (`M-e`, or `Enter` in the password field) runs the step through
  `sudo` with the password you typed (shown as `*`). A wrong password asks
  again ("Wrong password.").
- **Skip** (`M-s`) leaves that item alone and the job carries on with the next
  one. A skipped copy is listed as skipped (permission denied).
- **Cancel** (`M-c`) stops the job.
- **Postpone** (`M-p`, `Esc`) closes the dialog and leaves the job waiting; open
  it again from the jobs view (the blocker panel's **Answer…** button) or with
  the answer-blocker command.

The dialog names the failed operation ("Copy failed", "Delete failed", ...), the
path and the error. If `sudo` needs no password (for example a `NOPASSWD` rule
or a recent `sudo` login), the password field is left out and the dialog just
asks for confirmation. If that `sudo` login expires while the job runs, the next
step that needs root asks again, this time with the password field, and the job
carries on with that step once you answer.

A password you type is checked by `sudo` for every step and never relies on
`sudo`'s remembered login, so a long copy keeps working after `sudo`'s timeout.
A step already running as root is never interrupted by the timeout.

While a job waits for your answer it releases its place in the queue, so other
copies and moves go on. It takes the place again when you answer.

Rename, mkdir, chmod, chown, symlink and hardlink started from their dialogs
run in the foreground first. If one fails with a permission error, it is retried
as a job (named after the operation) that asks the same question; the result
shows when the job ends. Such a rename appears once in the jobs list, as that
job, and can be undone from it like any other rename.

Details:

- Only the failed step is run as root, through a fixed command (`dd`,
  `mv -T`, `rm -rf`/`rm -f`, `mkdir`, `chmod`, `touch`, `chown`, `ln -s -T`,
  `ln -T`), never through a shell, so file names with spaces, quotes or other
  special characters are passed exactly as they are. These are the GNU
  coreutils flags (uutils coreutils works too), so elevation expects a
  GNU-compatible userland.
- A file copied as root is still read and sent by **pc** itself; only the
  writing runs as root. Progress, speed, the rate limit and cancel work as for
  any other copy, and with `sync_after_each_file` (the default) the data is
  flushed to the destination every `sync_write_behind_mib` while copying, so a
  slow USB stick does not fill memory with unwritten data and slow the whole
  system down. The job finishes once the file is on the disk.
- A copy as root that fails or is cancelled midway removes its partial file.
- Within one job the password is remembered after the first successful
  elevation, so later items in the same job do not ask again. It is kept in
  memory only for the lifetime of that job; it is never written to disk, logs,
  or the job list.
- **Files and directories created by an elevated step are owned by root** - this
  includes every file a root retry copies. Change the owner afterwards if you
  need to.
- Copying with an elevated step keeps the options you chose (permissions,
  timestamps). A filesystem that cannot hold a permission mode (FAT, exFAT)
  refuses it even for root; the file is copied anyway, keeps the mode the
  mount gives it, and the job lists it under Messages. If the destination file cannot be written, it is written as root
  instead.
- Cancelling a job while a step runs as root stops that step too.
- Read-only filesystems (`EROFS`) are not a permission problem and are never
  offered for elevation. Remote (SFTP) locations are never elevated.

### Not elevated

- Mass rename and listing directories you cannot read are not elevated.
- Reading a source you cannot read is not elevated; that item fails.

### Configuration

`[operations] elevate` (default `true`) turns the prompt on or off; see
[config.md](config.md#operations). When off, permission errors are reported as
before.

See also [File operations](fileoperations.md#operation-dialogs) for the dialogs that can ask for elevation and [Jobs](jobs.md) for jobs waiting on this prompt.
