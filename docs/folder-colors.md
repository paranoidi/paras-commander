# Folder colors

Press `M-C` (or Left/Right menu, Folder color...) to color the selected directories, or the one under the cursor. **Default** clears the color.

The colors are shared with Linux Mint's Nemo and its *folder-color-switcher* extension. A color set in Nemo shows in `pc` within 30 seconds.

## Requirements

- The palette from folder-color-switcher, in `/usr/share/folder-color-switcher/colors.d/`. Without it no folder is colored.
- `gio` (GLib), to set colors.

The menu offers the colors of your current icon theme. If something is missing, a message says so.

## Which folders are colored

Local folders, including those on mounted drives. SFTP panels, phones, Google Drive, network shares and `admin:` are not colored. The cursor and selected rows keep their own colors.

## Dolphin (KDE)

To also show colors set in Dolphin, set `dolphin_folder_colors = true` in [`[panels]`](config.md#panels) and restart. It is off by default because `pc` must read one extra file per directory.

- `pc` shows Dolphin colors but does not set them.
- Nemo's color wins when a folder has both.
- After you change a color in Dolphin, refresh the panel.
- Without the folder-color-switcher palette, the KDE Breeze colors are used.
