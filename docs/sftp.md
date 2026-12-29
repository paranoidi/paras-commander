# SFTP

Press `M-r` (or Left/Right -> SFTP ...), pick a host and press Enter to browse a remote host in a panel. You can then copy and move files as usual.

The list comes from `~/.ssh/config`. You can also type an address: `sftp://user@host/path`. `~` is your remote home, and a leading `/` is the server's root.

## What works

| Works | Does not work |
|---|---|
| Browse, sort, filter | Disk usage, free space, git status, gitignore |
| Copy and move: local to remote, remote to local, and within one host | Symlinks inside a remote tree: skipped when copying |
| Create, rename, delete | chmod, chown, links |
| [Extract](archives.md#extract) from or to a host | Running remote files |

## Signing in

`pc` works like OpenSSH. It tries the host's `IdentityFile`, then your ssh-agent, then the default `~/.ssh/id_*` keys, and finally asks for a password. What you type is shown as `*`.

A key file with a passphrase is skipped, so load it into the agent.

On the first connection, check the host key and choose **Accept** (this session), **Save** (to `known_hosts`) or **Reject**.

From the SSH config, `HostName`, `User`, `Port`, `IdentityFile`, `IdentitiesOnly`, `IdentityAgent`, `Include`, `Host` and `Match host` are used.

## Settings

[`[sftp]`](config.md#sftp) sets the file locations and timeouts. Idle connections close after 60 seconds.
