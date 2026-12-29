# Messages and help

Press `M-l` to read messages you missed, and `F1` to look up a key.

## Messages view

Messages above the footer disappear after a few seconds. `M-l` (leader `L`, or Display -> Messages) lists them, newest first.

| Key | Does |
|---|---|
| `Up` / `Down` | Move by message |
| `"` (leader `y`) | Copy the message |
| `F8` (leader `c`) | Clear the list |
| `Esc`, `Left`, `M-l` | Close |

Set how long messages stay, and how many are kept, in [`[ui.status]`](config.md#uistatus).

## Help

`F1` or `?` lists every key for the current view, including your own [keybindings](keybindings.md). In a text field, `?` is typed as usual.

| Key | Does |
|---|---|
| typing | Search by key, name or topic. Common synonyms work: "dotfiles" finds the hidden-files toggle. |
| `Enter` | Run the highlighted action |
| `F2` | Show text editing keys |
| `F3` | Show what the icons mean |
| `F4` | Find what a key does: press `F4`, then the key. *Other contexts* lists what it does elsewhere. |
| `F1`, `Esc` | Close, or go back to the full list |
