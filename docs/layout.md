# Layout

Change how the screen is divided with these keys:

| Action | Default key |
|---|---|
| Panels side by side or stacked | `C-Space` |
| Swap the panels | `C-M-Space` |
| Zoom the active panel | `M-z` |
| Hide the inactive panel | `S-Tab` |
| Carousel view | `M-v` |

Each lasts for the session. Split orientation and swap are also in the Command menu. For several directories in one panel, see [Tabs](tabs.md).

## Orientation

The saved default is `orientation` in [`[ui.zoom]`](config.md#uizoom). The key also works in the Find duplicates and Find unique files views; [Other copies](fileindex.md#other-copies) has its own setting. Stacked panels need enough terminal rows.

After a swap, the Left and Right menus follow the screen position.

## Zoom

Zoom gives the active panel 70% of the space by default. `pc` keeps an even split when zooming would not help:

- every name in the active panel already fits, or
- the name column is already at least 60 cells wide (`max_name_width`), or
- the panels are stacked on a tall terminal (`max_height`, 45 rows).

See [`[ui.zoom]`](config.md#uizoom).

## Narrow panels

When side-by-side panels get narrow, `pc` keeps the file names readable. It drops meta columns first, then [file columns](columns.md), each from the right. If the inactive panel is too narrow even for names, it is hidden until there is room. Panel sync, quick view and file preview always keep both panels on screen.

## Carousel view

The carousel shows three columns in one panel: the parent directory, the current directory, and the highlighted item (a directory listing or a [file preview](quick-view-preview.md)).

![Carousel view with a Markdown preview](assets/carousel.png)

Turn it on with `M-v`, or start with `pc --carousel`. The inactive panel hides automatically (`autohide_inactive_panel`). Set column widths and sizes in [`[carousel]`](config.md#carousel).

## Scrolling

Set these in [`[ui.scroll]`](config.md#uiscroll). They apply to file lists and to the Jobs, Messages, Compare and Duplicates lists.

| Key | Values |
|---|---|
| `mode` | `"edge"` (default): scroll within `edge_margin` rows of the border. `"center"`: keep the cursor centered. `"minimal"`. |
| `scrollbar` | `"thumb"` (default), `"bar"`, `"none"`. Hidden when everything fits. |
| `scrollbar_inactive` | Also draw it on the inactive panel. |

## Menu bar

The top row holds the [menus](menus.md), optional [status commands](status-commands.md) on the left, and [job](jobs.md) progress on the right. Hide it with `show_menu_bar = false` in [`[ui]`](config.md#ui).

## Footer

The bottom row lists the function keys for the current view. On a narrow terminal the less important hints are dropped first. In [vi-motion mode](menus.md#vi-motion-mode) it shows the leader letters instead.
