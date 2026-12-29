# Paras Commander

A Linux terminal twin-panel file manager inspired by Midnight Commander and fzf, written in Go.

**Use at your own risk.**

📖 **Documentation: <https://paranoidi.github.io/paras-commander/>** (sources in `docs/`; `task docs:serve` browses it locally, needs `uv`).

## Install

You need Linux and Go 1.26 or newer. A [Nerd Font](https://www.nerdfonts.com/) in your terminal is highly recommended, but not required. Without one, [turn the icons off](https://paranoidi.github.io/paras-commander/themes.html#without-a-nerd-font).

```bash
go install github.com/paranoidi/paras-commander/cmd/pc@latest
```

This installs the `pc` binary into `$GOBIN`, or `$(go env GOPATH)/bin` (often `~/go/bin`) when that is unset. Put that directory on your `PATH`. To pin a version, replace `@latest` with a tag or commit such as `@v0.1.0`.

## Run

```bash
pc [left-dir] [right-dir]
```

Press `F1` for the keys and `F9` for the menu. Next: [Getting started](https://paranoidi.github.io/paras-commander/getting-started.html), [Configuration](https://paranoidi.github.io/paras-commander/config.html) and [Chooser mode](https://paranoidi.github.io/paras-commander/chooser-mode.html) for editors such as Helix.

## Features

The highlights are below. The [feature tour](https://paranoidi.github.io/paras-commander/features.html) shows more, with screenshots.

- **Search everywhere:** fzf-style matching in file lists, dialogs and help. Find handles at least 2 million files.
- **Background jobs:** copy, move and delete run in a queue with progress, transfer graphs, retry and undo.
- **Git:** gitignore support and file status in eza notation.
- **Selections** across directories, with a stash to set one aside.
- **Tools:** disk usage, directory compare, find duplicates, mass rename.
- **Columns:** file details, output of your own commands, and saved profiles.
- **Commands:** a user menu with background commands and worker pools, a command per selected file, and a subshell.
- **Navigation:** history, pins, and bookmarks shared with fzf-marks and GTK.
- **Remote files** over SFTP, using `~/.ssh/config`.

## Build

```bash
go build -o pc ./cmd/pc
```

The binary must be named `pc`, not `paras-commander`.

## Test and lint

CI is **golangci-lint v2.12.1** plus **`go test -race ./...`**. Locally the race suite is opt-in (`task race`); the local gate runs plain `go test ./...`. A local `pc` artifact is **`go build -o pc ./cmd/pc`**. `govulncheck` is optional and is not a merge gate.

Fast inner loop (no race detector):

```bash
go test ./...
# or: task test
```

Pre-push (CI adds the race detector, plus the local `pc` binary):

```bash
golangci-lint run ./...
go test ./...
go build -o pc ./cmd/pc
# or: task verify
```

Requires [go-task](https://taskfile.dev) for the Taskfile targets. Install tools into `./bin`, then lint:

```bash
task setup   # install golangci-lint v2.12.1, errcheck, ineffassign, gocyclo into ./bin
task lint    # golangci-lint (includes errcheck, ineffassign, gocyclo)
task race    # go test -race ./...
task verify  # lint + test + go build -o pc ./cmd/pc
```

`task errcheck`, `task ineffassign`, and `task gocyclo` are optional debug helpers; `task lint` already covers them. `task govulncheck` is optional.

Or, if [golangci-lint](https://golangci-lint.run/welcome/install/) **v2.12.1** is already on your PATH:

```bash
golangci-lint run ./...
```
