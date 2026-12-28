---
name: add-keybinding
description: Add a new configurable keyboard shortcut (action) wired through keybindings.toml
---

# Add a configurable keybinding

Every user-requested shortcut must be configurable in `keybindings.toml` — never hardcode chords in dispatch. See `../keybindings.md` for the table layout.

## Steps

1. **Action ID**: add a const in `internal/keymap/actions.go`. Use the existing dotted namespaces (`app.*`, `nav.*`, `panel.*`, `file.*`, `jobs.*`, `commands.*`, `messages.*`, `compare.*`, `dedup.*`, `find.*`, `bookmark.*`, `flatten.*`, `remote.*`, `ui.input.*`).
2. **Default + metadata**: add an `ActionSpec` to `DefaultActionSpecs()` in `internal/keymap/specs.go` (`ID`, `Title`, `Section` for help grouping, `DefaultKeys`, `PreferredKey` for menu/footer labels, `Keywords` for help fuzzy search).
   - **Global action** (`[main]` table): set `DefaultKeys` on the spec. Done.
   - **View/dialog-scoped action**: set `DefaultKeys: nil` on the spec; put the default chord in the overlay map instead (`Default*OverlayKeys` in the matching `internal/keymap/*_overlay.go` — jobs, commands, messages, compare, dedup, file_preview, or a `[dialog.*]` overlay). Add the ID to that overlay's allowed-identifier set (`AllowedIn*Overlay`) or `keymap.LoadFromPaths` validation will reject user configs.
3. **Dispatch**: handle the action in `internal/app` — `input.go` for global/browser dispatch, or the view's key handler for overlay actions. Overlay maps resolve before the global map while their view/dialog is focused.
4. **Hints resolve themselves**: menu `KeyLabel`s, footer labels, help rows, and the `pc --config-stub` keybindings stub all derive from the specs/overlay defaults — no extra plumbing. If the action needs a menu entry, see `add-menu-item.md`.
5. **Verify**: `golangci-lint run ./...` and `go test ./...`; update the matching `docs/agents/` file and the feature's user doc. There, write only the chord (`M-n`), never an "(Esc then `N`)" suffix (`CLAUDE.md`, Feature documentation).

## Choosing a chord (terminals lie)

Many combinations don't reach the app. Known traps:

- **C-h** arrives as Backspace in many terminals (bound to `nav.parent`).
- **C-<digit>** (the panel tab slots) is not a control character: it arrives only from terminals with extended keys (xterm modifyOtherKeys, CSI-u, WezTerm, tmux with `extended-keys on`). Legacy terminals send other keys for it (`C-2` as `C-Space`, `C-3` as `Esc`, `C-8` as Backspace); ADR 0018 rules out Ctrl+Alt fallbacks, so the limitation is documented in `docs/tabs.md`, not worked around. **C-w** is free in `[main]` but a terminal that maps Ctrl+Backspace to it closes a panel tab.
- **C-Enter** and **S-Enter** need a terminal that reports modifyOtherKeys (pc requests it, `tcellshim.KeyboardProtocol`) or CSI-u; on legacy terminals they arrive as plain Enter.
- **M-S-,** may arrive as **M-;** — provide both when relevant (see `panel.meta-edit`).
- **C-c / C-Space / C-o** may be intercepted by terminal or shell settings.
- **C-M-Space** arrives as legacy `ESC NUL` without CSI-u (always under tmux 3.4); tcell decodes that as C-M-'`', which `CanonicalChord` folds back to C-Space with Alt.
- Probe tests in `internal/keymap/*_probe_test.go` document tcell chord behavior — check them before inventing a chord.

If the requested chord is already taken in that context, pick a reasonable alternative and **tell the user** (repo CLAUDE.md rule).
