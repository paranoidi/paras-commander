# Mouse

Click to move, double click to open, drag to select, right click for the menu. Mouse support is on by default.

- **To select text in the terminal**, hold Shift while you drag.
- **In tmux**, add `set -g mouse on` to `tmux.conf`.
- **To turn it off**, untick **Mouse support** in Options -> Configuration, or set `mouse = false` in [`[ui]`](config.md#ui).

## File panels

| Action | Result |
|---|---|
| Click a row | Move the cursor there |
| Double click a row | Open it |
| Middle click a directory | Open it in a new [tab](tabs.md) of the other panel |
| Drag over rows | [Select them](#drag-select) |
| Right click a row or empty space | Open the leader menu |
| Wheel | Scroll the panel under the pointer, or its preview |
| Click part of the path in the top border | Open that directory. The last part refreshes the panel. |
| Click a column title | Sort by it. Click again to reverse. |
| Click elsewhere in the header row | Open the Sort dialog |
| Right click the top border or header row | Open the [Columns](columns.md) dialog |
| Click a [tab](tabs.md) | Show it. The quick view tab returns to the panel that drives the preview. |

### Drag select

Drag from one row to another to add the rows between them to the selection. If the first row is already selected, the drag unselects instead and the rows turn red.

Drag past the edge or use the wheel to scroll. Press any key to cancel.

### Carousel view

The center column works like a normal panel. Click a row in the parent or child column to open that directory with the cursor on the entry. The wheel moves the cursor in the center column, and scrolls the others.

## Menus and footer

| Action | Result |
|---|---|
| Click a menu title | Open or close the menu |
| Click a menu item | Run it |
| Click outside a menu | Close it |
| Click the status commands at the top left | Choose which to show |
| Click the count of jobs waiting for an answer | Open the [oldest question](jobs.md#file-conflicts) |
| Click the count of failed or paused jobs | Open the [jobs view](jobs.md#jobs-view) |
| Click a footer entry | Press its key. The gray word presses the Shift variant: `Ren` in `F6 MovRen` renames. |
| Right click the footer | Open or close the leader menu |

## Dialogs and lists

| Action | Result |
|---|---|
| Click a button, radio or checkbox | Press or toggle it |
| Click a text field | Place the cursor |
| Click / double click a list row | Move there / confirm |
| Wheel | Move in the list |

In the jobs, commands, messages, compare and duplicates views, a click selects a row and the wheel moves the selection. Their other panes, the help list, command output and the delete and mass rename previews do not take clicks.

## Fullscreen preview

Drag over text to copy it when you release the button. Double click copies a word. Line numbers added by `pc` and the scrollbar are left out, and wrapped lines copy as one line. The wheel scrolls, also while you drag.
