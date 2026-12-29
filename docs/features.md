# Features

Paras Commander (`pc`) is a keyboard-driven, twin-panel file manager for the Linux terminal. It keeps the Midnight Commander way of working and adds fzf-style search, background jobs, previews and git status.

![Twin-panel view](assets/overview.png)

Want to try it? [Install it](getting-started.md#install) with one command. A Nerd Font is highly recommended for the icons, but [not required](themes.md#without-a-nerd-font).

## Find your way quickly

- **Search by typing.** Fuzzy matching works in file lists, dialogs and help. See [Panels](panels.md#quick-filter).
- **Find files** in trees of millions of files, with results while the scan runs. See [Find files](find-files.md).
- **Go back to places** with history, pins, zoxide, and bookmarks shared with fzf-marks and GTK. See [Navigation](navigation.md).
- **Keep directories open** in up to nine tabs per panel. See [Tabs](tabs.md).
- **Learn the keys as you go.** `F1` lists every key for the current view, and `:` lists commands by letter. See [Menus](menus.md).

## See what is in your files

- **Preview** code, Markdown, images, videos and archives, beside the list or full screen. See [Quick view and preview](quick-view-preview.md).
- **Browse in three columns:** parent directory, current directory and preview. See [Carousel view](layout.md#carousel-view).
- **Git status** for each file, with diffs, staging, commit, push and pull. See [Panels](panels.md#git).
- **Choose your columns**, or add your own from any shell command. See [Columns](columns.md) and [Meta columns](meta-columns.md).
- **Folder colors** shared with Nemo. See [Folder colors](folder-colors.md).

![Quick view showing a git diff](assets/quick-view.png)

![Carousel view with a Markdown preview](assets/carousel.png)

## Change files safely

- **Keep working during a copy.** Operations run as background jobs with progress, speed limits and retry. See [Jobs](jobs.md).
- **Undo** a copy, move or rename. Files you changed since are left alone. See [Undoing a job](jobs.md#undoing-a-job).
- **Move without risk of loss.** By default the source is deleted only when the copy is on the disk. See [Speed and safety](fileoperations.md#speed-and-safety).
- **Select across directories**, then act once. See [Selections](selections.md).
- **Rename many files** with a live preview. See [Mass rename](mass-rename.md).
- **Sync with rsync**, including mirror and dry run. See [Rsync](rsync.md).
- **Extract archives** and **work on remote hosts** over SFTP. See [Archives](archives.md) and [SFTP](sftp.md).

## Clean up and compare

- **Disk usage** as bars behind the file list. See [Disk usage](disk-usage.md).
- **Compare and merge** two directories. See [Compare directories](compare-directories.md).
- **Find duplicates**, including whole duplicate folders. See [Find duplicates](find-duplicates.md).
- **Index and tag your files** to find copies, or files with no backup, without reading the disk again. See [fileindex](fileindex.md).

![Disk usage sizes sorted by size](assets/disk-usage.png)

## Fit it to your work

- **Run your own commands** on selected files, from a menu, in the background or in parallel. See [Commands](commands.md).
- **Use a shell** without leaving `pc`, full screen or in a strip below the panels. See [Subshell](subshell.md).
- **Pick files for your editor**, such as Helix. See [Chooser mode](chooser-mode.md).
- **Change every key, color and icon.** See [Keybindings](keybindings.md) and [Themes](themes.md).
- **Use the mouse** if you like. See [Mouse](mouse.md).
- **See status at a glance:** jobs in the terminal tab, and system load, memory or battery in the menu bar. See [Program status](program-status.md) and [Status commands](status-commands.md).

## Next step

[Getting started](getting-started.md) covers installation and the first keys to know.
