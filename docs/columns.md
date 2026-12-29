# Columns and column profiles

Press `M-,` to choose the columns of the active panel, and `M-t` to cycle through saved sets of columns, called profiles.

## Choose columns

1. Press `M-,` (leader `,`, or the Left/Right menu). You can also right click the panel's top border or column headers.
2. Tick the columns you want.
3. Press OK.

| Column | Shows | SFTP | Index view |
|---|---|---|---|
| Size | file size, or directory size once [scanned](disk-usage.md) | yes | yes |
| Modified | modification time | yes | yes |
| Changed | time of the last content, name, permission or owner change (ctime) | blank | blank |
| Accessed | last access time, often only approximate | yes | blank |
| Created | creation time, where the filesystem records one | blank | blank |
| Permissions | mode, such as `-rw-r--r--` | yes | not the real mode |
| Owner, Group | name, or number when the name is unknown | number | blank |
| Links | number of hard links | blank | blank |

Changed, Accessed and Created need Linux on local panels.

Two more sections appear when they have something to offer:

- **Meta**: your own [meta columns](meta-columns.md). `F4` opens `meta.toml` in your editor and reloads the list.
- **Fileindex**: [fileindex columns](fileindex.md#columns). If it says `Database upgrade required`, tick a column and press OK to [upgrade](fileindex.md#upgrading-the-database).

**Same columns in both panels** applies your choice to both panels and all their tabs until you quit. To make it the default, set `sync_columns` in [`[panels]`](config.md#panels).

Column order is fixed: name, meta columns, then file columns. A narrow panel drops columns to keep [names readable](layout.md#narrow-panels).

## Profiles

A profile saves both file and meta columns. In the Columns dialog:

| Key | Does |
|---|---|
| `F5` | Save the ticked columns as a profile. An existing name is replaced. |
| `F2` | List the profiles. `Enter` loads one; then press OK to apply it. |
| `F6` (in the list) | Make it the startup default |
| `F8` (in the list) | Delete it |

These profiles are built in and cannot be changed or deleted:

| Profile | Columns |
|---|---|
| `modified` | Size, Modified |
| `permissions` | Size, Permissions |
| `ownership` | Size, Owner, Group |
| `permissions-ownership` | Permissions, Owner, Group |
| `brief` | Size |
| `index` | Size, fileindex Tags |
| `tag-list` | Size, fileindex Tags and Directory |

`M-t` goes through the built-in profiles, except `index` and `tag-list`, and then your own. A profile replaces all columns, so one without meta columns turns them off. Meta columns that a directory does not offer come back in directories that do.

In [carousel view](layout.md#carousel-view), meta columns change at once and file columns change when you leave it.

## Settings and files

- `default_column_profile` in [`[panels]`](config.md#panels): the profile both panels start with.
- `default_profile` in [`[fileindex]`](config.md#fileindex): the profile for [index views](fileindex.md#columns).
- `column-profiles.toml` in the config directory ([`[columns] file`](config.md#columns)): your profiles. Edits take effect the next time the dialog opens.

```toml
[[profiles]]
name = "audit"
description = "who owns what"
columns = ["size", "permissions", "owner", "group"]
meta = []
```

`columns` takes the file column names in lower case. `meta` takes `meta.toml` entry names or fileindex column names such as `fileindex.tags`.
