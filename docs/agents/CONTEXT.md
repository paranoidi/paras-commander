# Paras Commander

A Midnight Commander–inspired twin-panel file manager for the terminal. This glossary fixes the words used for its concepts in code, docs, issues and tests.

## Language

### Panels

**Primary panel / Secondary panel**:
The two file-browser panels, named by identity rather than position; swapping or stacking the layout never changes which is which.
_Avoid_: left panel, right panel (those name the visual slot only). Status messages shown to the user name the visual slot instead (left/right, top/bottom when stacked; `App.panelPlace`), since the identity is invisible on screen.

**Active panel / Inactive panel**:
The panel holding keyboard focus, and the other one.
_Avoid_: current panel, other panel

**Tab**:
One of up to nine (`config.TabSlots`) listings a file panel holds; the panel's whole `panel.State` is per tab, the panel (ID 0 or 1) is not. Slots are numbered 1 to 9 and never renumbered; the shown tab's state is the panel's live state and the others are stored beside it. Session only. See `panels.md` (Panel tabs).
_Avoid_: window, workspace

**Selection**:
The set of entries a panel has marked, kept by full path so it survives leaving the directory.
_Avoid_: marks, tags

**Selected strip**:
The sub-pane listing selected entries that lie outside the panel's current directory.
_Avoid_: selection panel, basket

**Stash**:
A single per-panel slot where a selection can be parked and later restored. It belongs to the panel, not to one of its tabs.
_Avoid_: clipboard, saved selection

**File column**:
A built-in column a panel can show beside each name (size, modified, owner, ...), as opposed to a meta column.

**Column profile**:
A named set of file and meta columns a panel can apply; built-in or saved in `column-profiles.toml`.

**Saved pattern**:
A named Filter / Select group configuration (pattern, mode, file types, options) kept in `filters.toml` and shared by both dialogs; unnamed entries of each dialog's session-only pattern history have the same shape. Distinct from the mass rename patterns in `patterns.toml`.
_Avoid_: filter preset, filter profile

**Meta column**:
An extra listing column whose values come from a user-configured per-entry command.
_Avoid_: custom column

**Meta alert**:
A meta cell colored because its value matches its column's `warn` or `critical` rules.
_Avoid_: highlight (that is fuzzy match or cursor styling)

**Folder colour**:
The Nemo or Dolphin tint of a local directory's name and icon: Nemo's from the GVfs metadata database into an in-memory snapshot (`internal/foldercolor`), Dolphin's (opt-in) from the directory's own `.directory` file `Icon=` read during the listing.

**Tree layout**:
A panel mode where directories expand and collapse inline within one listing.

**Carousel**:
A panel mode showing parent, current and child columns side by side.
_Avoid_: miller columns, three-pane view

**Zoom**:
Giving the active panel a larger share of the split.
_Avoid_: maximize

**Entry filter**:
A persistent rule (git status or name pattern) that narrows which entries a panel shows; at most one is in effect at a time. It follows the panel, or belongs to one directory (**This directory only**) and is suspended elsewhere.
_Avoid_: quick filter

**Quick filter**:
Transient type-to-jump filter of the file list while typing; it highlights and jumps, and also narrows the listing to matches when `hide_unmatched` is on.
_Avoid_: search, entry filter

**Disk usage scan**:
A background measurement of directory sizes, shown as size bars and used for size sorting.

**Filesystem change report**:
What an operation tells the disk-usage cache it did to a local path: renamed, removed, created, or dirty (changed by an unknown amount, so rescanned). Reported where the change happens, in `internal/ops`, never by the dialogs or jobs that call it.
_Avoid_: fs event, notification (those suggest a filesystem watcher, which this is not)

### Navigation

**History**:
Each panel tab's own record of visited directories; a new tab starts with a copy of its source's.

**Bookmark**:
A saved, named directory shared with fzf-marks and GTK bookmarks.
_Avoid_: favorite

**Pin list**:
A session-only list of pinned paths, separate from history and bookmarks.
_Avoid_: favorites

**Path picker**:
The fuzzy dialog for choosing a path from history, bookmarks and pins, reachable from any path input.

**Latched sync**:
A mode where the inactive panel follows the directory highlighted in the active panel until toggled off.
_Avoid_: linked panels, mirror

**Driver / Follower**:
In latched sync and quick view, the panel whose cursor leads and the panel that reacts to it.
_Avoid_: master/slave, source/target panel

**Find**:
Recursive name search under a panel's directory, backed by a background index.

**Jump to directory**:
Fuzzy directory-name search under a panel's directory whose Enter changes that panel to the hit; a dialog of its own (disk walk, or the index on an index view), never parked.
_Avoid_: jump mode, find jump

**Match mode**:
How Find reads its query: fuzzy (ranked), glob (shell pattern) or regex. Find in index has its own `findcrit.IndexMode`: Terms (fzf-style terms on basenames, the default), Pattern (one glob) and Boolean (FTS5 words, files only).

**Advanced criteria**:
Find's metadata filters (age, size, kind, owner, file-type groups, exclude patterns) in the dialog's collapsible Advanced section; every set criterion must hold.
_Avoid_: filters (the panel Filter dialog), advanced search

**Index view**:
A panel showing the fileindex database as a filesystem (`fileindex://` + a host path): entries the index recorded, including files gone from disk; renames and deletes there change only the index.
_Avoid_: index panel, database view

**Browse with fileindex**:
A local panel (`State.WithIndex`) whose listing has the index merged in: each row carries an `IndexStatus` shown as an icon in the git strip, and entries only the index knows appear as ghost rows. Contrast with the index view, which replaces the filesystem.
_Avoid_: index overlay mode

**Tag view**:
An index view (`fileindex://` path with a tag query before the `://`) that lists the index entries carrying the query's tags themselves, not the whole index. It always covers the whole index and has a flat or a structure mode. See ADR 0029.
_Avoid_: tag filter, tag search

**Tag query**:
The tags of a tag view plus how they match (`pathloc.TagQuery`: `Tags` sorted and unique, `Any` for at least one tag, else all of them) and the mode (`Flat`, and `Group` for a flat list whose rows are folders). It is part of the path string, so history, tabs and bookmarks keep it.

**Flat / structure mode**:
How a tag view shows its matches: flat is one list with one row per match from every directory (a tagged directory is one row; grouped, a directory holding matching files is one row too, in place of those files, and lists only them); structure keeps the index's directory structure, showing only the matches and the directories that lead to them. Not the panel's flat or tree layout (`ListLayout`), which is a separate setting.
_Avoid_: list mode, tree mode

**Unique file**:
An indexed file with no confirmed copy outside a scope of directories: what deleting that scope would lose, as far as the index knows. Copies inside the scope do not count. A file whose copies cannot be ruled out (not fully hashed, or a potential duplicate outside) is still unique, flagged unverified.
_Avoid_: orphan, singleton

**Ghost row**:
A row of a browse-with-fileindex panel for an entry recorded in the index but gone from disk. Its path is a `fileindex://` path, so delete removes it from the index; copy, move, view and edit refuse it.

**Remote panel**:
A panel browsing an `sftp://` location.

### Preview

**Quick view**:
A per-panel setting: while the panel is active, the inactive panel shows a live preview of whatever its cursor is on. It is paused while the other panel is active or the inactive panel is hidden.
_Avoid_: preview pane

**Fullscreen preview**:
A full-screen view of one file's preview (`file.view`).
_Avoid_: viewer

**Directory overlay**:
A temporary listing of a highlighted directory painted in the inactive panel without moving that panel.

**Preview command**:
A user-configured rule that replaces the built-in preview for matching files.
_Avoid_: preview plugin

**Passthrough**:
Wrapping terminal output so tmux forwards it untouched to the outer terminal.

**Outer terminal**:
The real terminal emulator running underneath tmux.
_Avoid_: host terminal

### Jobs

**Job**:
A queued background file operation (copy, move, delete, flatten, extract), or a task job (a fileindex scan, an rsync).
_Avoid_: task (for a transfer), transfer (as a general term)

**Task job**:
A job that runs a built-in feature's own function (`jobs.TypeTask`, e.g. a fileindex scan) instead of a file transfer: progress, cancel and failure like any job, but no pre-scan, conflicts, undo, retry or pause; one task per lease name runs at a time.
_Avoid_: background task, worker job

**Rsync job**:
A task job (`jobs.TypeRsync`) that runs the installed `rsync` for the Rsync dialog's options: shown and marked like a transfer (sources read, destination written), run through the task machinery, so it has progress and cancel but no conflicts, undo or pause; it can be retried. A dry run keeps its itemized changes as the job's results.
_Avoid_: sync job

**Job source**:
One top-level path a job was queued with (one per selected entry); a job with several expands into one Queue sub-row per source.
_Avoid_: item (an item is any file the job processes), selection (the panel's set)

**Blocker**:
A decision a running job needs from the user, such as a file conflict, a lack of disk space or a permission-denied step that may be retried as root.
_Avoid_: prompt, conflict dialog

**Conflict rules**:
The per-condition answers (time, size and, with Verify, content Same / Differ) a job applies to file conflicts instead of asking.
_Avoid_: advanced options, match size

**Verify**:
Comparing the contents of a conflicting source and destination before the conflict rules decide; the same pairwise check as panel compare.
_Avoid_: skip identical, checksum

**Delete source**:
A move's conflict answer that keeps the existing destination and removes the file being moved.
_Avoid_: drop source, discard

**Plan**:
The enumeration of a job's sources, which runs alongside the transfer itself.
_Avoid_: index (reserved for Find)

**Dangling directory**:
A directory left empty after a move or delete and offered for removal.

**Flatten**:
Moving the contents of nested directories into a single destination directory.

**Mass rename**:
Renaming a whole selection at once by pattern, regex, external editor or capitalization.

**Self-copy**:
A copy whose destination is its own source, which asks for a new name.

### Commands

**Command**:
A user-launched external process (from the user menu, run-for-each or executing a file) tracked in the Commands view.
_Avoid_: job

**Run-for-each**:
Running one command once per selected entry.
_Avoid_: batch command

**Work pool**:
A named limit on how many commands may run at once.

**User menu**:
The user's own nested menu of commands (`app.user-menu`).
_Avoid_: custom commands

**Subshell**:
The persistent shell behind the panels, toggled with `app.drop-to-shell`, whose working directory stays in sync with the active panel.

**Terminal panel**:
A strip above the footer showing the subshell (or a command's terminal) while the panels stay visible.

### Views and input

**Browser**:
The normal twin-panel view.

**Auxiliary view**:
Any full-screen view other than the browser: Jobs, Commands, Messages, Compare, Dedup.
_Avoid_: screen, overlay view

**Compare**:
A view diffing the contents of the two panels' directory trees.

**Dedup**:
A view finding duplicate files under one directory.
_Avoid_: duplicate finder

**Leader menu**:
The bottom strip of lettered entries opened by `app.leader-menu`; each letter fires an action directly.
_Avoid_: function menu

**Menu bar**:
The top row of pulldown menus (`app.open-menu`).

**Overlay**:
A view- or dialog-specific shortcut table that takes precedence over the global one while that view is focused.
_Avoid_: context map

**Vi-motion mode**:
A mode where h/j/k/l move like arrow keys and leader letters fire directly.

**Toast**:
A short-lived status message shown above the footer; the Messages view keeps their history.
_Avoid_: notification, banner

**Blocked chrome**:
The dimmed look of the panels while a dialog or menu covers them.
