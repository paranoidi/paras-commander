package dialog

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/paranoidi/paras-commander/internal/archive"
	"github.com/paranoidi/paras-commander/internal/fsbackend"
	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/ops"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/tcellshim"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
)

// RemoteFileOpKind identifies which foreground remote op a RemoteFileOpPayload completes.
type RemoteFileOpKind int

const (
	RemoteFileOpMkdir RemoteFileOpKind = iota + 1
	RemoteFileOpRename
	RemoteFileOpTransferProbe
	RemoteFileOpDuplicateProbe
	RemoteFileOpExtractProbe
	RemoteFileOpAttr
)

// RemoteFileOpPayload carries a background mkdir/rename or transfer/duplicate/extract
// destination-probe result back to the event loop (probes run for local destinations too, so the
// UI goroutine never stats one). Gen identifies the start that produced it;
// ApplyRemoteFileOp drops stale results so a superseded op cannot mutate UI state.
type RemoteFileOpPayload struct {
	Gen  uint64
	Kind RemoteFileOpKind
	Err  error
	// fromJob marks the result of an elevated job (elevatedTask). A job is not superseded by a
	// newer dialog operation, so it carries no Gen and always applies.
	fromJob bool

	mkdir    mkdirApply
	rename   renameApply
	transfer transferProbeApply
	dup      duplicateProbeApply
	extract  extractProbeApply
	attr     attrOpApply
}

type mkdirApply struct {
	plan           ops.MkdirPlan
	action         dialog.MkdirAction
	sources        []string
	openInInactive bool
	priorEntryPath string
	dir            string // directory the new folder is created in (cursor row's parent)
	panelID        int
}

type renameApply struct {
	plan        ops.RenamePlan
	entry       localfs.Entry
	focusAfter  bool
	openInOther bool
	panelID     int
	// asJob: the rename ran as an elevated task job, which is its jobs-view entry.
	asJob bool
}

type transferProbeApply struct {
	sources     []string
	dest        string
	destLoc     pathloc.Path
	flat        bool
	startPaused bool
	jobType     jobs.Type
	preserve    jobs.TransferPreserve
	// selfRename marks the self-copy rename phase: dest is the final name the user typed, so
	// the self-target count does not apply.
	selfRename bool
	nSelf      int
	destIsDir  bool
}

type duplicateProbeApply struct {
	plan       ops.DuplicatePlan
	focusAfter bool
	listDir    string
	panelID    int
	destIsDir  bool
}

type extractProbeApply struct {
	sources []string
	dest    string
	plan    ops.ExtractPlan
	skipped []string
}

func locationIsRemote(raw string) bool {
	loc, err := pathloc.Parse(strings.TrimSpace(raw))
	return err == nil && !loc.IsLocal()
}

func (h *Handler) useRemoteFileOp(paths ...string) bool {
	if h.testRemote != nil {
		return true
	}
	for _, p := range paths {
		if locationIsRemote(p) {
			return true
		}
	}
	return false
}

func (h *Handler) nextRemoteFileOpGen() uint64 {
	h.remoteFileOpGen++
	return h.remoteFileOpGen
}

// nextProbeGen is nextRemoteFileOpGen for a destination probe (transfer, duplicate, extract),
// which ApplyRemoteFileOp then settles.
func (h *Handler) nextProbeGen() uint64 {
	gen := h.nextRemoteFileOpGen()
	h.probeGen = gen
	return gen
}

func (h *Handler) invalidateRemoteFileOp() {
	h.remoteFileOpGen++
}

// FileOpPending reports whether a file operation still waits for its worker: a destination
// probe's result (ApplyRemoteFileOp: a transfer, duplicate or extract confirm) or a selection
// resolve (ApplySelectionResolve) is yet to be applied. Tests use it to know when to drain the
// event queue.
func (h *Handler) FileOpPending() bool {
	return (h.probeGen != 0 && h.probeGen == h.remoteFileOpGen) ||
		(h.selectionPendingGen != 0 && h.selectionPendingGen == h.selectionResolveGen)
}

// ApplyRemoteFileOp applies a background mkdir/rename/dest-probe unless a newer
// op was started (or the transfer dialog was cancelled) in the meantime.
func (h *Handler) ApplyRemoteFileOp(p RemoteFileOpPayload) {
	if !p.fromJob {
		if p.Gen != h.remoteFileOpGen {
			return
		}
		h.probeGen = 0
	}
	switch p.Kind {
	case RemoteFileOpMkdir:
		h.applyRemoteMkdir(p)
	case RemoteFileOpRename:
		h.applyRemoteRename(p)
	case RemoteFileOpTransferProbe:
		h.applyTransferProbe(p)
	case RemoteFileOpDuplicateProbe:
		h.applyDuplicateProbe(p)
	case RemoteFileOpExtractProbe:
		h.applyRemoteExtractProbe(p)
	case RemoteFileOpAttr:
		h.applyAttrOp(p)
	}
}

func (h *Handler) startRemoteMkdir(st mkdirApply) {
	gen := h.nextRemoteFileOpGen()
	h.CloseFileDialog()
	panelPath := st.dir
	input := st.plan.Name
	screen := h.screen
	backend := h.testRemote
	ctx := h.fsCtx()
	go func() {
		plan, err := remotePlanAndMkdir(ctx, backend, input, panelPath)
		if err == nil {
			st.plan = plan
		}
		if screen == nil {
			return
		}
		_ = tcellshim.Wake(screen, RemoteFileOpPayload{
			Gen: gen, Kind: RemoteFileOpMkdir, Err: err, mkdir: st,
		})
	}()
}

// startElevatedMkdir reruns a local mkdir that failed with a permission error as a job.
func (h *Handler) startElevatedMkdir(st mkdirApply) {
	h.CloseFileDialog()
	h.startElevatedJob("Create directory", func(ctx context.Context) error {
		plan, err := remotePlanAndMkdir(ctx, nil, st.plan.Name, st.dir)
		if err == nil {
			st.plan = plan
		}
		return err
	}, func(err error) RemoteFileOpPayload {
		return RemoteFileOpPayload{Kind: RemoteFileOpMkdir, Err: err, mkdir: st}
	})
}

func (h *Handler) applyRemoteMkdir(p RemoteFileOpPayload) {
	if ops.IsSkipOrCancel(p.Err) {
		return
	}
	if p.Err != nil {
		h.host.SetErrorMessage("Mkdir", p.Err)
		return
	}
	h.applyMkdirSuccess(p.mkdir)
}

func (h *Handler) startRemoteRename(st renameApply, newName, panelPath string) {
	gen := h.nextRemoteFileOpGen()
	h.CloseFileDialog()
	screen := h.screen
	backend := h.testRemote
	entry := st.entry
	ctx := h.fsCtx()
	go func() {
		plan, err := remotePlanAndRename(ctx, backend, entry, newName, panelPath)
		if err == nil {
			st.plan = plan
		}
		if screen == nil {
			return
		}
		_ = tcellshim.Wake(screen, RemoteFileOpPayload{
			Gen: gen, Kind: RemoteFileOpRename, Err: err, rename: st,
		})
	}()
}

// startElevatedRename reruns a local rename that failed with a permission error as a rename job,
// which leaves its undo step in the task journal. The job is the rename's undoable entry in the
// jobs view (renameApply.asJob): applyRenameSuccess records no second one.
func (h *Handler) startElevatedRename(st renameApply, newName, panelPath string) {
	h.CloseFileDialog()
	st.asJob = true
	task := h.elevatedTask("Rename", func(ctx context.Context, r jobs.TaskReporter) error {
		plan, err := remotePlanAndRename(ctx, nil, st.entry, newName, panelPath)
		if err == nil {
			st.plan = plan
			r.Journal(renameStep(st.entry.Path, plan.NewPath, st.entry.Type == localfs.EntryDirectory))
		}
		return err
	}, func(err error) RemoteFileOpPayload {
		return RemoteFileOpPayload{Kind: RemoteFileOpRename, Err: err, rename: st}
	})
	// ponytail: st.entry.Path is a local path, so Parse does not fail here.
	src, _ := pathloc.Parse(st.entry.Path)
	h.jobs.AddRenameTaskJob(task, src)
}

func (h *Handler) applyRemoteRename(p RemoteFileOpPayload) {
	if ops.IsSkipOrCancel(p.Err) {
		return
	}
	if p.Err != nil {
		if strings.Contains(p.Err.Error(), "source") {
			h.host.SetErrorMessage("Rename source", p.Err)
			return
		}
		if errors.Is(p.Err, errRenameFailed) || strings.HasPrefix(p.Err.Error(), "rename failed") {
			h.host.SetErrorMessage("Rename failed", p.Err)
			return
		}
		h.host.SetErrorMessage("Rename", p.Err)
		return
	}
	h.applyRenameSuccess(p.rename)
}

// startTransferProbe stats the destination off the UI goroutine (any scheme), then finishes the
// enqueue in applyTransferProbe. Starting another probe, or closing the dialog, supersedes it.
func (h *Handler) startTransferProbe(st transferProbeApply) {
	gen := h.nextProbeGen()
	screen := h.screen
	backend := h.testRemote
	srcLocs := make([]pathloc.Path, len(st.sources))
	for i, src := range st.sources {
		srcLocs[i] = pathloc.MustParse(src)
	}
	destLoc := st.destLoc
	flat := st.flat
	go func() {
		if st.selfRename {
			st.destIsDir = destIsDirProbe(backend, destLoc) // applyTransferProbe ignores the self count
		} else {
			st.nSelf, st.destIsDir = selfTargetAndDestDir(backend, srcLocs, destLoc, flat)
		}
		if screen == nil {
			return
		}
		_ = tcellshim.Wake(screen, RemoteFileOpPayload{
			Gen: gen, Kind: RemoteFileOpTransferProbe, transfer: st,
		})
	}()
}

func (h *Handler) applyTransferProbe(p RemoteFileOpPayload) {
	st := p.transfer
	if !h.model.TransferDialog.Open {
		return
	}
	if st.selfRename {
		h.enqueueTransfer(st)
		return
	}
	h.finishTransferEnqueue(st)
}

// startDuplicateProbe stats the duplicate's new path off the UI goroutine, then queues the copy
// in applyDuplicateProbe.
func (h *Handler) startDuplicateProbe(st duplicateProbeApply) {
	gen := h.nextProbeGen()
	screen := h.screen
	backend := h.testRemote
	dest := pathloc.MustParse(st.plan.DestPath)
	go func() {
		st.destIsDir = destIsDirProbe(backend, dest)
		if screen == nil {
			return
		}
		_ = tcellshim.Wake(screen, RemoteFileOpPayload{
			Gen: gen, Kind: RemoteFileOpDuplicateProbe, dup: st,
		})
	}()
}

func (h *Handler) applyDuplicateProbe(p RemoteFileOpPayload) {
	h.finishDuplicate(p.dup)
}

// startExtractProbe plans the extract off the UI goroutine (it stats the destination and reads
// the archives), then queues it in applyRemoteExtractProbe.
func (h *Handler) startExtractProbe(sources []string, dest string, asDir, del bool) {
	gen := h.nextProbeGen()
	h.CloseFileDialog()
	screen := h.screen
	backend := h.testRemote
	go func() {
		if backend != nil {
			if loc, err := pathloc.Parse(dest); err == nil {
				_, _ = backend.Stat(context.Background(), loc)
			}
		}
		tc := archive.ProbeToolchain()
		plan, skipped, err := ops.PlanExtract(sources, dest, tc)
		plan.AsDirectory, plan.DeleteArchives = asDir, del
		if screen == nil {
			return
		}
		_ = tcellshim.Wake(screen, RemoteFileOpPayload{
			Gen: gen, Kind: RemoteFileOpExtractProbe, Err: err,
			extract: extractProbeApply{
				sources: sources, dest: dest, plan: plan, skipped: skipped,
			},
		})
	}()
}

func (h *Handler) applyRemoteExtractProbe(p RemoteFileOpPayload) {
	st := p.extract
	h.enqueueExtractFromPlan(st.sources, st.dest, st.plan, st.skipped, p.Err)
}

func remotePlanAndMkdir(ctx context.Context, backend fsbackend.Backend, input, panelPath string) (ops.MkdirPlan, error) {
	if backend != nil {
		parent, err := pathloc.Parse(panelPath)
		if err != nil {
			return ops.MkdirPlan{}, &ops.Error{Op: "mkdir", Text: "invalid panel path", Err: err}
		}
		name := strings.TrimSpace(input)
		if name == "" {
			return ops.MkdirPlan{}, &ops.Error{Op: "mkdir", Text: "directory name is empty"}
		}
		dest, err := parent.Join(name)
		if err != nil {
			return ops.MkdirPlan{}, &ops.Error{Op: "mkdir", Text: err.Error(), Err: err}
		}
		if _, err := backend.Stat(context.Background(), dest); err == nil {
			return ops.MkdirPlan{}, &ops.Error{Op: "mkdir", Text: "target already exists"}
		} else if !remoteIsNotExist(err) {
			return ops.MkdirPlan{}, &ops.Error{Op: "mkdir", Text: "cannot stat target", Err: err}
		}
		if err := backend.Mkdir(context.Background(), dest, 0o755); err != nil {
			return ops.MkdirPlan{}, err
		}
		return ops.MkdirPlan{Path: dest.String(), Name: name}, nil
	}
	plan, err := ops.PlanMkdir(input, panelPath)
	if err != nil {
		return plan, err
	}
	if err := ops.ExecuteMkdir(ctx, plan); err != nil {
		return plan, err
	}
	return plan, nil
}

var errRenameFailed = errors.New("rename failed")

func remotePlanAndRename(ctx context.Context, backend fsbackend.Backend, entry localfs.Entry, newName, panelPath string) (ops.RenamePlan, error) {
	if backend != nil {
		srcLoc, err := pathloc.Parse(entry.Path)
		if err != nil {
			return ops.RenamePlan{}, &ops.Error{Op: "rename", Text: "invalid source path", Err: err}
		}
		dest, err := srcLoc.Parent().Join(strings.TrimSpace(newName))
		if err != nil {
			return ops.RenamePlan{}, &ops.Error{Op: "rename", Text: err.Error(), Err: err}
		}
		if _, err := backend.Stat(context.Background(), dest); err == nil {
			return ops.RenamePlan{}, &ops.Error{Op: "rename", Text: "target already exists"}
		} else if !remoteIsNotExist(err) {
			return ops.RenamePlan{}, &ops.Error{Op: "rename", Text: "cannot stat target", Err: err}
		}
		if err := backend.Rename(context.Background(), srcLoc, dest); err != nil {
			return ops.RenamePlan{}, fmt.Errorf("%w: %v", errRenameFailed, err)
		}
		return ops.RenamePlan{SourcePath: srcLoc.String(), NewName: newName, NewPath: dest.String()}, nil
	}
	plan, err := ops.PlanRename(entry, newName, panelPath)
	if err != nil {
		return plan, err
	}
	if err := ops.ExecuteRename(ctx, plan); err != nil {
		if ops.IsSkipOrCancel(err) {
			return plan, err
		}
		return plan, fmt.Errorf("%w: %v", errRenameFailed, err)
	}
	return plan, nil
}

// destIsDirProbe reports whether dest is an existing directory. It stats (possibly over the
// network), so call it from a worker goroutine only. A non-nil backend replaces the real
// filesystem (tests).
func destIsDirProbe(backend fsbackend.Backend, dest pathloc.Path) bool {
	if backend != nil {
		ent, err := backend.Stat(context.Background(), dest)
		return err == nil && ent.Type == fsbackend.EntryDirectory
	}
	return ops.DestinationIsDir(context.Background(), dest)
}

// selfTargetAndDestDir is the transfer probe's worker body: how many sources would land on
// themselves in dest, and whether dest is a directory (one stat for both).
func selfTargetAndDestDir(backend fsbackend.Backend, sources []pathloc.Path, dest pathloc.Path, flat bool) (nSelf int, destIsDir bool) {
	destIsDir = destIsDirProbe(backend, dest)
	return ops.SelfTargetCountWithDestDir(sources, dest, flat, destIsDir), destIsDir
}

func remoteIsNotExist(err error) bool {
	if err == nil {
		return false
	}
	if os.IsNotExist(err) || errors.Is(err, fs.ErrNotExist) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "no such file") || strings.Contains(msg, "not found")
}

// finishTransferEnqueue continues a transfer confirm with the probe's facts: a self-targeting
// single source switches the dialog to its rename phase, anything else is queued.
func (h *Handler) finishTransferEnqueue(st transferProbeApply) {
	d := &h.model.TransferDialog
	if st.nSelf > 0 {
		if len(st.sources) > 1 {
			h.host.SetTransientMessage("Cannot transfer multiple items when some would overwrite themselves", ui.MessageUrgencyWarn)
			return
		}
		d.Phase = dialog.TransferPhaseSelfCopyRename
		d.SelfCopyDestDir = st.destLoc.String()
		base := st.sources[0]
		if loc, err := pathloc.Parse(base); err == nil {
			base = loc.Base()
		}
		d.SelfCopyOrigBasename = base
		d.SelfCopyNewName = transferSelfCopyNewNamePrefilled(base)
		d.Focus = dialog.TransferNewName
		h.transferDestValidate.Invalidate()
		d.DestPathInvalid = false
		d.DestPathCheckPending = false
		h.model.DestinationTargetPrimary = false
		h.model.DestinationTargetSecondary = false
		return
	}
	h.enqueueTransfer(st)
}

// enqueueTransfer queues the confirmed transfer, then closes the dialog and reports it.
func (h *Handler) enqueueTransfer(st transferProbeApply) {
	sourcesCopy := append([]string(nil), st.sources...)
	if !h.AddTransferJob(st.jobType, sourcesCopy, st.dest, st.startPaused, st.preserve, st.destIsDir) {
		return // refused (shown); the dialog stays open so the destination can change
	}
	h.transferQueued(st.jobType, sourcesCopy)
	h.CloseTransferDialog()
	h.setTransferQueuedMessage(st.jobType, st.startPaused)
}

func selectedPanelSources(p *panel.State) []string {
	if p == nil || len(p.SelectedPaths) == 0 {
		return nil
	}
	sources := make([]string, 0, len(p.SelectedPaths))
	for i := 0; i < p.VisibleEntryCount(); i++ {
		e, _, ok := p.VisibleEntry(i)
		if !ok || !p.SelectedPaths[e.Path] {
			continue
		}
		sources = append(sources, e.Path)
	}
	return sources
}
