# Technical debt

Known duplication and complexity left in place on purpose; each item records why. Check here before proposing the same cleanup again.

## Compare reclassifies on every hash completion

`internal/compare/session.go`'s hash-worker loop calls `Classify(...)` (full reindex and sort of both trees) on every job completion. This is deliberate: a finished small file leaves `Pending` immediately instead of waiting for a batch, at the cost of an O(P+S) reclassify plus a render wake per file, which is measurable on trees with very many small files. If it becomes a problem, throttle the `Classify()`+publish call by time (`internal/sched` debouncer), keeping the cheap `MarkHashing`-only path for progress ticks between flushes. Do not reintroduce a fixed `flushInterval` or completion count: that caused the staleness this design fixed.

## Two hjkl-remap implementations

Vi-motion h/j/k/l mapping exists twice:
- `internal/keymap/chord.go`'s `RemapViMotionKey` rewrites the event key to Left/Down/Up/Right so each auxiliary view's arrow handling works unchanged (Compare, Dedup, Messages, Commands, Jobs).
- `internal/app/input.go`'s `InputModeNormal` (browser) resolves `resolvedAction` directly to `ActionNavParent`/`NavDown`/`NavUp`/`NavOpen` in a hand-written switch and tracks a `viMotionNav` bool to suppress quick-filter start for those runes.

The browser could call `RemapViMotionKey` (plain arrows already resolve to the same nav actions in `internal/keymap/specs.go`), but its switch is entangled with quick-filter suppression and `SubFocusSelectedStrip` handling inside `handleKey` (gocyclo 71). Consolidating needs care with those interactions, not a mechanical swap.

## Vi-motion common-key preamble duplicated across the app/apphandler boundary

`internal/app/leader_menu.go`'s `dispatchAuxiliaryViewCommonKeys` factors the quit / quit-immediate / `app.open-menu` / leader toggle / direct-fire / menu-shortcut block for the views living in `internal/app` (Compare, Dedup, Messages). `internal/apphandler/commands/view.go` and `internal/apphandler/jobs/handler.go` carry their own copy via `h.host.ToggleLeaderMenu()` / `h.host.DispatchLeaderLetter(...)`, because `internal/apphandler/*` cannot import `internal/app`. Jobs also has a `blockerFocused` guard the others lack. Merging them means adding several `Host` methods (quit, quit-immediate, open-menu, menu-by-shortcut) to both handlers and deciding where `blockerFocused` fits. Do it if a sixth call site appears, not for two.

## Dedup wrapper copy shows the content icon, not the full-dir stamp

`dedupIndexFor`'s marker map (`internal/ui/dedup_cache.go`) gives each dir-group member its group's kind, and an exact group wins over a content group. When `maple/` holds only `sub/`, and `sub/` is an exact copy of `walnut/`, then `walnut` and `maple/sub` get the exact stamp (`dedup.full_dir`) but `maple` gets only the content icon. Mixed tiers behave the same way: with exact {A,B} and content {A,B,C}, C shows the content icon. For: the icons are accurate, because the wrapper really is not a layout clone. Against: users read two copies with different markers as an asymmetry bug ("all copies should have the icon"). The options are to stamp every member of a content set when any member is exact, to also mark the wrapper's inner dir, or to keep this and explain both icons in the legend. Relevance: high, because a user reported it. It is blocked on a product decision, not on effort.

## List scroll policy is package-level state

Jobs, Messages, Compare and Dedup read `[ui.scroll]` mode and edge margin from a package global, `atomic.Pointer[listScrollPolicy]` in `internal/ui/jobs_view_state.go`, through `ensureSelectionVisible`. `NewWithOptions` (`internal/app/app.go`) and `syncScrollFromConfig` (`internal/app/panels.go`) write it. Both writes are needed, because `syncScrollFromConfig` runs only when settings change, not at startup. For: it is tiny, about 74 `EnsureSelectionVisible` call sites needed no change, one reader keeps the semantics identical across the four views, and it is race-safe. Against:
- It is hidden coupling, and with nothing set it silently falls back to "edge, margin 0".
- Tests must reset it with `t.Cleanup` and cannot run `t.Parallel`.
- Panels carry the same pair per `panel.State`, so one config value is plumbed two ways.
- Generic list scrolling lives in a jobs file.

The fix is a policy value on `ui.Model` or on each view state, passed into `EnsureSelectionVisible`, with the helper in its own file. Relevance: medium. It is a mechanical refactor to do before the next scroll change.

## Minimal-scroll logic duplicated

The minimal (`default:`) branch of `ensureSelectionVisible` reimplements `panel.State.EnsureCursorVisible` (`internal/panel/state.go`). `internal/ui/geom/scroll.go` has `ScrollOffset` and `ScrollOffsetEdge` but no minimal variant. `SetListScroll` also re-applies `panel.EffectiveScrollMode`, which `scrollModeFromConfig` has already applied. For: about five readable lines, and the double normalisation is idempotent. Against: two copies of the scroll semantics can drift when a mode or edge case changes. A third copy is `ensurePathVisible` (`internal/apphandler/commands/output_dialog.go`), which scrolls the output dialog's path cursor with the minimal rule only, so it ignores `[ui.scroll]` center/edge. It cannot call `ensureSelectionVisible`, because that helper is unexported in `internal/ui`. The fix is `geom.ScrollOffsetMinimal`, shared by all three, with the output dialog honouring the scroll policy too. Relevance: low. Fold it into the scroll-policy refactor.

## Dedup unfocused pane only clamps; `visibleRows = 0` means "clamp only"

`Handler.ensureSelectionVisible` (`internal/apphandler/dedup/handler.go`) scrolls only the focused pane with its own height (Copies uses `DedupSecondaryRects`). The other pane gets `0`, which only clamps. Many other handler calls pass `0` with the same meaning. For: each pane is measured correctly, and an unfocused pane rarely needs scrolling. Against: after a resize or a `syncCopies` rebuild, the unfocused pane can sit outside the edge margin until it is focused, and the bare `0` hides intent. The fix is to compute both pane heights in the app caller, or to add an explicit `Clamp(total)`. Relevance: low–medium.

## Auxiliary list panes do not know their own height

`panel.State` asks its height through the `FileListViewportRows` callback that `App.wireFileListViewportRows` (`internal/app/panels.go`) installs. The auxiliary list panes do not: `ui.DedupPane` (main tree, Copies) and the Unique files, Other copies and Compare lists hold only cursor and scroll. Every caller measures the rect itself (`App.dedupVisibleRows`, `uniqueVisibleRows`, `copiesVisibleRows`, `compareVisibleRows`) and threads the count into `EnsureSelectionVisible(visibleRows)`. A count measured before a mutation that resizes the pane is stale: marking a directory grows the dedup Selected strip, and the tree is shorter than the count the key handler took first. `reconcileAfterEvent` re-runs the dedup check with a fresh height, so every mark path is covered today. For: it works, and the reconciler pass is still needed for mutations that never call `EnsureSelectionVisible` (dialogs, group select). Against: about 30 call sites carry a `visibleRows` argument, the pane can be scrolled against a stale height between the mutation and the reconcile, and one concept (a list that places its cursor) is modelled two ways. The fix is a `Rows func() int` on each pane, wired by the app like `FileListViewportRows`, with `EnsureSelectionVisible` taking no count. The height still comes from the app, because the strip split depends on marks, strip focus and terminal size. It would also settle "Dedup unfocused pane only clamps" above. Relevance: low. Do it with the scroll-policy refactor, or when a second view gains a strip.

## File-op dialogs other than delete assume the active panel

`OpenDeleteDialog(panelID int)` keeps its source panel, which Compare needs when deleting from a column that is not the active panel. Copy, move and mkdir resolve through `Host.FocusedPanel()` (the active browser column or a view's focused embedded panel), rename and the delete confirm through `actionTargetPanelID`, which the selection-resolve gate shares. For: the focused panel is correct in the browser and in views with an embedded panel. Against: Compare's columns are not a focused panel, so these dialogs carry the same latent bug for any Compare entry point, and it will repeat when one is added. The fix is for every `Open*Dialog` to take an explicit panel ID kept in dialog state. Relevance: medium. It becomes high as soon as any of those dialogs is reachable from Compare.

## Delete-dialog source fields are a data clump

`deleteDialogSelGen`, `deleteDialogPanelPath`, `deleteDialogPanelID` and `deleteDialogPrunedPaths` (`internal/apphandler/dialog/deps.go`) describe one concept and are reset field by field in `ClearDeleteDialogReconcileCache`. For: `deleteDialogPanel()` already centralises the open/no-panel guard, and the fields are plain. Against: a new field must be added in three places, and a missed reset leaks stale state into the next dialog. The fix is one `deleteDialogSource` struct, reset as a value. Relevance: low. Do it on the next delete-dialog change.

## Bare-path delete shows a directory's own size

`OpenDeleteDialogForPath` (`internal/apphandler/dialog/file_ops.go`), used by Compare for a cursor row with no selection, shows the entry's `Size`. For a directory that is the inode size, not the subtree size. It starts no scan and is marked `deleteDialogNoPanel`. For: the dialog is instant and never stuck pending, and it is correct for files. Against: on a destructive confirmation it understates what will be deleted, and it differs from the selection path. The fix is a single-pruned-path source fed through the existing scan, reconcile and refresh pipeline, which also removes `deleteDialogNoPanel`. Relevance: medium–high, because a user can see it on a destructive operation.

## Single rename keeps a typed trailing space

`pathloc.Parse` does not trim, and `executeRename` passes the field unchanged, so renaming to `"bar "` keeps the space. Mkdir, duplicate, self-copy and remote rename trim typed names. For: an existing `"foo "` survives a rename that edits something else, and names round-trip. Against: it is inconsistent with the other name dialogs, and a stray space can create a name that is hard to spot. The options are to trim only when the original had no trailing whitespace, or to show trailing whitespace visibly (e.g. a dimmed `·`) in panel and dialog. Relevance: low–medium. It is a UX choice, not a defect.

## Group select context is a string switch

`GroupSelectState.Context` is `"find"` or `"output"`, and `"output"` is special-cased in the preview, the apply switch, the full-path flag, input-mode priority (`internal/app/input.go`), and draw order (`GroupSelectOverOutput` in `internal/ui/render.go`, which stacks it above the output dialog). For: two hosts, and each branch is short. Against: a third host repeats every switch, a typo in a context string fails silently, and the stacking rule is a one-off rather than a general modal parent. The fix is for the opener to supply the behaviour (`Preview`, `Apply`, `ShowsFullPath`) as a small interface or typed value, plus a generic dialog stack for "opened over another modal". Relevance: medium. It becomes high when a third group-select host appears.

## Find walker reads directories sorted and serially

`runBFS` (`internal/scan/walk.go`) uses `os.ReadDir`, which sorts each directory, one directory at a time, and in `DirsOnly` mode still reads the file entries it discards. For: the sort keeps the order within each depth level stable, and the previous `WalkDir` sorted too. Against: on big or slow trees the walk is bound by serial `getdents` latency. The fix is `f.ReadDir(-1)` with no sort, if a stable order is not needed, and optionally a small worker pool per level. Relevance: low.

## "Removed conflicting selections" warning repeated

`setTransientMessage("Removed conflicting selections", ui.MessageUrgencyWarn)` after a conflicting selection change appears at about a dozen sites across `internal/app` and `internal/apphandler/commands`. For: each site is one line. Against: the wording and urgency can drift. The fix is one helper (`warnSelectionConflicts(bool)`, reachable from both `app` and the handler `Host`). Relevance: low.

## Tag view mode is two bools

`pathloc.TagQuery` encodes its view as `Flat` and `Group`. Only three combinations are valid: structure, flat, and grouped flat (`fileindex#(...)`). `normalized()` clears `Group` outside a flat view, and every query passes through it via `parseTagQuery` or `TagView`. `FiltersRows()` names the one compound test.

For keeping the bools:
- Most callers ask only "is this flat?" (column profile, tab label, `browse_tags.go`, `buildRows`), and an enum would turn each of those into `View != Structure` or an `IsFlat()` helper.
- The Browse by tags dialog has two controls, the View radio and the Group checkbox, so an enum would bring back a mapping in `BrowseTagsOK`, `HandleBrowseTagsLoaded` and `ToggleTagViewMode`.

Against: the invariant is a rule, not a type. A View enum (`Structure | Flat | Grouped`) touches about 20 production and 30 test sites.

Do it when a fourth mode appears (for example grouping by tag), or when the dialog's View becomes a single three-way radio.

## Config-mirrored model fields are written in several places

Some `ui.Model` fields mirror config values and are written by more than one path:
- `render()` (`internal/app/render.go`) copies `NarrowPanelsNameOnly`, `OtherPanelMatchMarks`, `PanelEntryCounts`, the zoom percents and the scrollbar style from `a.config` on every frame.
- `applyConfigToModel` (`internal/app/config_reload.go`) copies `NarrowPanelsNameOnly`, `OtherPanelMatchMarks` and `PanelEntryCounts` again at startup and on reload.
- The Configuration dialog apply (`internal/app/dialog_settings.go`) sets `PanelEntryCounts` and `PanelScrollbar` directly after updating `a.config`.

Because `render()` runs before every paint, the other writes for those fields do nothing. Nothing is wrong today, since all writers read the same config value. The risk is that a new mirrored field gets added to only one path: if it is only in `applyConfigToModel` and the dialog forgets it, the dialog change shows only after a reload.

The fix is to make `applyConfigToModel` the only writer and call it from the dialog apply. Then remove the per-frame copies from `render()`, and check that every path that changes `a.config` (dialog, reload, keybinding toggles) calls it.

Why it is skipped: it touches every mirrored field at once and needs every `a.config` writer audited. Fixing one field (such as `PanelEntryCounts`) on its own would make it different from its neighbours. The duplicate writes cost a few assignments per frame. Do it when a mirrored field goes stale after a settings change, or when the next config-mirrored field is added.

## tty wrapper rewrites legacy Alt+Shift+N / Alt+Shift+O / Alt+Shift+P

`internal/app/altshift_tty.go` wraps tcell's tty on unix (`newTerminalScreen` in `newscreen_unix.go`) and rewrites input bytes before tcell parses them. Stock tcell reads `ESC N` and `ESC O` as SS2 and SS3 introducers, so in terminals with legacy Alt encoding (WezTerm outside tmux) `M-N` and `M-O` never arrive, and SS2 also eats the next byte. `ESC P` is the DCS introducer: tcell swallows it and the input after it until a string terminator. `rewriteAltShift` turns every `ESC N`, every `ESC O` not followed by an SS3 final, and every `ESC P` that ends the read or is followed by another `ESC` into the modifyOtherKeys form (`ESC [27;3;78~` / `ESC [27;3;79~` / `ESC [27;3;80~`), which tcell decodes as Alt+`N` / Alt+`O` / Alt+`P`. An `ESC P` with a body (the XTVERSION reply) is left to tcell. Upstream: gdamore/tcell#1242 (v3 main has the same code).

For: stock tcell, so upgrades need no fork work. Against: it is a byte-level filter outside the parser. A real `ESC O A` split across two reads would become Alt+Shift+O then `A`, and pasted text holding a literal `ESC N` / `ESC O` is rewritten too. Rejected alternatives: a patched tcell through a `go.mod` replace (fixes it in the parser with the ESC timeout, but every tcell upgrade needs a rebase), and the kitty keyboard protocol in WezTerm (`enable_kitty_keyboard`), which breaks keys in other programs. `keymap.EventChord` still folds Shift plus a lowercase letter into the uppercase rune, so kitty-protocol terminals reporting Alt+Shift+n as `n` plus Shift work too.

Relevance: medium; it is the `M-N` / `M-O` / `M-P` fileindex chords. Removal: the tripwire tests `TestTcellStillDropsBareEscN` / `TestTcellStillDropsBareEscO` (`internal/app/altshift_tty_test.go`) fail once a tcell upgrade decodes the bytes itself (the bare `ESC P` case has `TestAltShiftPReachesBinding` end to end). Then drop that part of `rewriteAltShift`, and when both halves are gone delete the wrapper and `newscreen_*.go` and call `tcell.NewScreen()` in `internal/app/app.go`.

## Tests depend on tcell's non-public `vt` package and on `tcell.Screen`'s method set

`internal/app/frame_screen_test.go`, `altshift_tty_test.go` and `keyboard_protocol_test.go`, and `internal/keymap/chord_bytes_test.go`, build a real tcell screen over `github.com/gdamore/tcell/v3/vt`, tcell's mock terminal. It is not a public, stable API, so a tcell upgrade can break those tests at compile time or change what they capture. The in-memory fake screen behind `tcelltest.NewScreen` (`internal/tcelltest/fakescreen.go`) implements `tcell.Screen` itself, so the build breaks when tcell adds a method to the interface; the fix is a stub for the new method.

Relevance: low; both failures are loud and local to tests. Removal: replace the `vt` use with an in-repo pty-less tty fake if `vt` moves or goes private.
