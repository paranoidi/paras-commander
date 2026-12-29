# Change directory on exit

To leave your shell in the directory you browsed to, add this function and start `pc` with `pcd`.

## bash / zsh

Add to `~/.bashrc` or `~/.zshrc`:

```sh
pcd() {
    local tmp dir
    tmp="$(mktemp)"
    pc --cwd-file="$tmp" "$@"
    dir="$(cat "$tmp")"
    rm -f "$tmp"
    [ -n "$dir" ] && [ "$dir" != "$PWD" ] && cd "$dir"
}
```

## fish

Save as `~/.config/fish/functions/pcd.fish`:

```fish
function pcd
    set -l tmp (mktemp)
    pc --cwd-file=$tmp $argv
    set -l dir (cat $tmp)
    rm -f $tmp
    if test -n "$dir"; and test "$dir" != "$PWD"
        cd $dir
    end
end
```

To always do this, name the function `pc` and call `command pc` inside it.

## How it works

`pc --cwd-file=PATH` writes the active panel's directory to `PATH` when you quit. From an SFTP panel it writes nothing. From a `fileindex://` panel it writes the nearest directory that exists on disk.
