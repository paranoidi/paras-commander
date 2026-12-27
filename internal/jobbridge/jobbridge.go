// Package jobbridge connects the jobs worker to ops planning and execution.
package jobbridge

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/paranoidi/paras-commander/internal/archive"
	"github.com/paranoidi/paras-commander/internal/compare"
	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/fschange"
	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/ops"
	"github.com/paranoidi/paras-commander/internal/pathloc"
)

// CoalesceEventBatch keeps the last EventProgress per job ID so a drained channel
// does not apply hundreds of ETA/strip updates in one PollEvent iteration.
func CoalesceEventBatch(batch []jobs.Event) []jobs.Event {
	if len(batch) <= 1 {
		return batch
	}
	progressSlot := make(map[string]int)
	out := make([]jobs.Event, 0, len(batch))
	for _, ev := range batch {
		if ev.Type != jobs.EventProgress {
			out = append(out, ev)
			continue
		}
		if idx, ok := progressSlot[ev.JobID]; ok {
			out[idx] = ev
			continue
		}
		progressSlot[ev.JobID] = len(out)
		out = append(out, ev)
	}
	return out
}

// EventUpdatesMarks reports whether a job event type should refresh path marks.
func EventUpdatesMarks(t jobs.EventType) bool {
	switch t {
	case jobs.EventEnqueued, jobs.EventScanTotals, jobs.EventStarted, jobs.EventCompleted, jobs.EventFailed, jobs.EventCanceled, jobs.EventJobBlockerRequest, jobs.EventJobResumed, jobs.EventRemovingSources:
		return true
	default:
		return false
	}
}

// ScanFunc returns the jobs plan producer wired to ops.BuildPlanStreamCtx. It runs two
// independent walks over the same sources/destination: a delivery walk (raw → relay → items,
// gating FirstItem) that the transfer executor drains via Job.PlanCh, and a separate counting
// walk (startCountWalk) that only tallies running Totals and is never blocked by a
// slow/stalled transfer consumer — a large file mid-copy stalls the relay's handoff to items,
// but the counting walk keeps enumerating and Totals keeps growing regardless. Both walks start
// immediately; ScanFunc returns without blocking for the source tree to be fully enumerated.
//
// The counting walk additionally runs an adaptive contention probe (see scan_throttle.go) when
// jobsCfg.ScanAdaptiveThrottle is set: it periodically pauses the counting walk and
// measures whether that improves the job's transfer throughput, growing a duty-cycle pause when
// it measurably does and decaying it otherwise. This is pure measured-evidence throttling — no
// disk-type detection — so it self-corrects to zero pause on SSD/NVMe/network storage.
func ScanFunc(jobsCfg config.JobsConfig) jobs.ScanFunc {
	return func(ctx context.Context, sources []pathloc.Path, destination pathloc.Path, hooks jobs.ScanWalkHooks) jobs.PlanProducer {
		opts := scanPlanOptions(hooks)

		// raw is the bounded channel BuildPlanStreamCtx's delivery-walk goroutine sends into; it
		// is the one memory bound for the delivery pipeline (see
		// config.DefaultPlanStreamBufferItems). items is unbuffered: the relay goroutine below
		// forwards one item at a time to whoever eventually reads Job.PlanCh, so backpressure on
		// a slow/absent consumer propagates straight back through raw to the delivery walk
		// itself. This backpressure is exactly why totals must come from the separate counting
		// walk below rather than from this relay.
		raw := make(chan ops.PlanItem, config.DefaultPlanStreamBufferItems)
		items := make(chan ops.PlanItem)
		firstItem := make(chan struct{})
		deliveryDone := make(chan struct{})
		walkErrCh := make(chan error, 1)

		var walkErr error

		go func() {
			walkErrCh <- ops.BuildPlanStreamCtx(ctx, sources, destination, true, opts, raw)
		}()

		go func() {
			defer close(items)
			// finish records the walk's terminal error and signals deliveryDone. walkErr is
			// written here exactly once; every reader (job.PlanErr, Err() below) only consults it
			// after observing items/job.PlanCh close or receiving from deliveryDone/Done, each of
			// which happens-after this write per Go's channel memory model, so no mutex is needed
			// to publish it.
			finish := func() {
				walkErr = <-walkErrCh
				close(deliveryDone)
			}
			firstItemSeen := false
			for {
				select {
				case it, ok := <-raw:
					if !ok {
						finish()
						return
					}
					if !firstItemSeen {
						firstItemSeen = true
						close(firstItem)
					}
					select {
					case items <- it:
					case <-ctx.Done():
						finish()
						return
					}
				case <-ctx.Done():
					finish()
					return
				}
			}
		}()

		// The walk's own error is ignored: PlanProducer.Err must reflect only the delivery walk's
		// terminal error, since that is what job.PlanErr feeds to the executor.
		count := startCountWalk(ctx, sources, destination, hooks, jobsCfg.ScanAdaptiveThrottle)

		done := make(chan struct{})
		go func() {
			<-deliveryDone
			<-count.done
			close(done)
		}()

		return jobs.PlanProducer{
			Items:      items,
			FirstItem:  firstItem,
			Totals:     count.totals,
			TotalsDone: count.done,
			Done:       done,
			Err: func() error {
				return walkErr
			},
		}
	}
}

// CountFunc returns the plan producer for a queued move's size count (jobs.State.SetCountFunc):
// ScanFunc's counting walk alone, so Items and FirstItem are nil and Err is the count's own error.
func CountFunc(jobsCfg config.JobsConfig) jobs.ScanFunc {
	return func(ctx context.Context, sources []pathloc.Path, destination pathloc.Path, hooks jobs.ScanWalkHooks) jobs.PlanProducer {
		count := startCountWalk(ctx, sources, destination, hooks, jobsCfg.ScanAdaptiveThrottle)
		return jobs.PlanProducer{
			Totals:     count.totals,
			TotalsDone: count.done,
			Done:       count.done,
			Err:        func() error { return count.err },
		}
	}
}

func scanPlanOptions(hooks jobs.ScanWalkHooks) ops.PlanBuildOptions {
	return ops.PlanBuildOptions{
		YieldEveryN:         config.DefaultScanYieldCheckEveryN,
		Yield:               newDutyCycleYield(hooks.Yield, hooks.YieldWork, time.Now),
		FlatDestNames:       hooks.FlatDestNames,
		ExactDest:           hooks.ExactDest,
		OnPath:              hooks.OnPath,
		DereferenceSymlinks: hooks.DereferenceSymlinks,
		OnWarning:           hooks.OnWarning,
		OnItemError:         hooks.OnItemError,
	}
}

// countWalk is a counting walk: it tallies every item a plan walk finds and discards it, so
// nothing downstream ever blocks it. The tallies are updated once per item (potentially millions
// of times) and read by a ticker; atomics keep that off any lock.
type countWalk struct {
	files, dirs, bytes atomic.Int64
	done               chan struct{} // closed once the totals are final
	err                error         // the walk's terminal error; read only after done closes
}

// add tallies one item. It is the one rule for what counts, shared with a running move's count
// (startMoveCount), so a queued move's size and its running total agree.
func (c *countWalk) add(it ops.PlanItem) {
	c.files.Add(1)
	if it.IsDir {
		c.dirs.Add(1)
	}
	if !it.IsDir && !it.IsSymlink {
		c.bytes.Add(it.FileSize)
	}
}

func (c *countWalk) totals() (files, dirs int, bytes int64) {
	return int(c.files.Load()), int(c.dirs.Load()), c.bytes.Load()
}

// startCountWalk starts a counting walk with the options of hooks and its own time-sliced Yield
// (the duty-cycle state is per walk), whose sleep is wrapped by the adaptive throttle when a
// throughput signal is available and adaptive is set, so the probe and its pause run once per
// sleep. OnWarning and OnPath are cleared and OnItemError becomes a silent skip: beside a delivery
// walk they would double-report every item, and OnPath's rate-limit state is not safe for two
// concurrent walks.
func startCountWalk(ctx context.Context, sources []pathloc.Path, destination pathloc.Path, hooks jobs.ScanWalkHooks, adaptive bool) *countWalk {
	opts := scanPlanOptions(hooks)
	opts.OnWarning = nil
	opts.OnPath = nil
	if opts.OnItemError != nil {
		opts.OnItemError = func(ops.PlanItem, error) {}
	}
	sleep := hooks.Yield
	if hooks.ThroughputBPS != nil && adaptive {
		sleep = newAdaptiveThrottleYield(hooks.Yield, hooks.ThroughputBPS)
	}
	opts.Yield = newDutyCycleYield(sleep, hooks.YieldWork, time.Now)

	c := &countWalk{done: make(chan struct{})}
	items := make(chan ops.PlanItem, config.DefaultPlanStreamBufferItems)
	walkErr := make(chan error, 1)
	go func() {
		walkErr <- ops.BuildPlanStreamCtx(ctx, sources, destination, true, opts, items)
	}()
	go func() {
		defer close(c.done)
		for it := range items {
			c.add(it)
		}
		c.err = <-walkErr
	}()
	return c
}

// ActivityDetailLabel formats the activity line for a progress event.
func ActivityDetailLabel(active *jobs.Job, ev jobs.Event) string {
	if active != nil && active.ID == ev.JobID &&
		ev.CurrentDestPath != "" && !active.Destination.IsZero() {
		rootLoc, err1 := pathloc.Parse(active.Destination.String())
		dstLoc, err2 := pathloc.Parse(ev.CurrentDestPath)
		if err1 != nil || err2 != nil {
			goto baseLabel
		}
		if !rootLoc.IsLocal() || !dstLoc.IsLocal() {
			if dstLoc.HasPrefix(rootLoc) && !dstLoc.Equal(rootLoc) {
				rootS := rootLoc.String()
				dstS := dstLoc.String()
				if strings.HasPrefix(dstS, rootS) {
					rel := strings.TrimPrefix(dstS, rootS)
					rel = strings.TrimPrefix(rel, "/")
					if rel != "" && rel != "." {
						return rel
					}
				}
			}
			goto baseLabel
		}
		root, err := rootLoc.FilePath()
		if err != nil {
			goto baseLabel
		}
		dst, err := dstLoc.FilePath()
		if err != nil {
			goto baseLabel
		}
		rel, err := pathloc.Rel(root, dst)
		if err == nil && rel != "." &&
			rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return rel
		}
	}
baseLabel:
	label := filepath.Base(ev.CurrentPath)
	if label == "." || label == "/" {
		return ev.CurrentPath
	}
	return label
}

// TransferFunc builds the job worker transfer function from config. archivePassword
// asks the user for an encrypted archive's password during an extract (nil fails such archives). The
// job ctx already carries the permission-retry Elevator (jobs.State installs it). fsSink (nil
// disables it) receives the filesystem changes the job's operations report (ADR 0023);
// indexSink (nil disables it) receives them too (ADR 0028). Pass a nil interface, not a typed nil
// pointer, to disable a sink.
func TransferFunc(opsCfg config.OperationsConfig, jobsCfg config.JobsConfig, compareCfg config.CompareConfig, rateWait ops.RateLimiter, archivePassword ops.ArchivePasswordFunc, fsSink, indexSink fschange.Sink) func(ctx context.Context, job *jobs.Job, emit func(jobs.Event), waitBlocker func(jobs.BlockerRequest) jobs.BlockerAnswer) error {
	return func(ctx context.Context, job *jobs.Job, emit func(jobs.Event), waitBlocker func(jobs.BlockerRequest) jobs.BlockerAnswer) error {
		ctx = fschange.WithSink(ctx, fschange.Multi(fsSink, indexSink))
		opts, throttle := buildTransferOptions(job, opsCfg, jobsCfg, rateWait)
		opts.OnItemDone = job.RecordOperation
		opts.OnSourceStart = job.StartSource
		opts.OnSourceDeferred = job.DeferSource
		if job.Type == jobs.TypeCopy || job.Type == jobs.TypeUndo {
			opts.OnItemError = func(item ops.PlanItem, err error) {
				job.FailItem(emit, jobs.StatusRunning, item, err)
			}
		}
		opts.OnWarning = func(msg string) {
			emit(jobs.Event{Type: jobs.EventWarning, JobID: job.ID, Status: jobs.StatusRunning, Warning: msg})
		}
		opts.OnRemoveSources = func(removing bool) {
			emit(jobs.Event{Type: jobs.EventRemovingSources, JobID: job.ID, Status: jobs.StatusRunning, Removing: removing})
		}
		verifier := contentVerifier{
			bufBytes:    compareCfg.ReadBufferKiB * 1024,
			minInterval: throttle.MinInterval,
			emit:        emit,
			jobID:       job.ID,
		}
		resolver := newConflictResolver(job, waitBlocker, verifier)
		if job.Type == jobs.TypeCopy || job.Type == jobs.TypeMove {
			// One non-droppable journal event before the terminal one; ApplyEvent stores it on the job.
			var journal []ops.UndoStep
			var irreversible bool
			opts.OnJournal = func(s ops.UndoStep) { journal = append(journal, s) }
			resolver = trackIrreversible(resolver, &irreversible)
			defer func() {
				if len(journal) > 0 || irreversible {
					emit(jobs.Event{Type: jobs.EventUndoJournal, JobID: job.ID, Status: jobs.StatusRunning, Undo: journal, Irreversible: irreversible})
				}
			}()
		}
		diskWait := diskWaitFromBlocker(waitBlocker)
		progress := func(sourcePath, destPath string, doneFiles int, doneBytes int64) {
			emit(jobs.Event{
				Type:            jobs.EventProgress,
				JobID:           job.ID,
				Status:          jobs.StatusRunning,
				DoneFiles:       doneFiles,
				DoneBytes:       doneBytes,
				CurrentPath:     sourcePath,
				CurrentDestPath: destPath,
			})
		}

		// runTransfer executes tc and emits the final DoneFiles/DoneBytes tally through emit
		// (like every other progress update in this function) rather than writing job fields
		// directly: job.Status transitions and ApplyEvent-driven field writes are the app
		// event loop's job, not the worker's — direct writes here would race the event loop
		// reading the same job via AllJobs()/Snapshot(). The emit is still EventProgress
		// (droppable when the UI channel is full); the worker copies this tally onto the
		// non-droppable terminal event so a lost sample cannot freeze incomplete totals.
		runTransfer := func(tc transferExecCtx) error {
			var processed int
			tc.opts.OnItemsProcessed = func(n int) { processed = n }
			doneFiles, doneBytes, err := executeJobByType(tc)
			emit(jobs.Event{
				Type:           jobs.EventProgress,
				JobID:          job.ID,
				Status:         jobs.StatusRunning,
				DoneFiles:      doneFiles,
				DoneBytes:      doneBytes,
				ProcessedItems: processed,
			})
			return mapOpsCanceled(err)
		}

		// job.PlanCh is set once by the background pre-scan producer (jobs/scan.go) before the
		// job ever becomes dequeue-eligible, so reading it here is race-free even though that
		// producer may still be actively streaming. job.TotalFiles/TotalDirs/TotalBytes/
		// PlanComplete are NOT: the producer keeps writing those under jobs.State's lock for as
		// long as it runs, which this package has no access to, so this function must not read
		// them directly. That is why the streamed path below skips the upfront whole-payload
		// EnsureDiskSpace gate unconditionally instead of only when PlanComplete is already
		// true — ops.copyRegularItem's per-file check (gated by disk_space_check_min_file_bytes)
		// is the safety net for streamed jobs, same trade-off mc makes (mc has no upfront check
		// at all); see docs/agents/jobs.md.
		if job.PlanCh != nil || job.Type != jobs.TypeCopy {
			return runTransfer(transferExecCtx{
				ctx:             ctx,
				job:             job,
				opts:            opts,
				throttle:        throttle,
				progress:        progress,
				resolver:        resolver,
				diskWait:        diskWait,
				emit:            emit,
				archivePassword: archivePassword,
				countInterval:   time.Duration(jobsCfg.ScanProgressMinIntervalMS) * time.Millisecond,
			})
		}

		// Fallback path: a copy whose scan was bypassed (job.PlanCh nil, e.g. a job injected
		// directly into StatusQueued in tests) rebuilds the plan synchronously; job.Plan is safe
		// to read unlocked because nothing streams into it.
		opsPlan := job.Plan
		var planErr error
		totalBytes := job.TotalBytes
		if len(opsPlan) == 0 {
			var tf int
			// ponytail: no OnWarning here — this synchronous-rebuild fallback only runs when a
			// job bypassed the streamed pre-scan (job.PlanCh nil; tests or a job injected
			// directly into StatusQueued), so there is no jobs.State lock available from this
			// package to guard a job.Warnings append the way jobs/scan.go does for the normal
			// path. DereferenceSymlinks fallbacks still relink correctly; they just go unlogged
			// on this rare path.
			opsPlan, tf, _, totalBytes, planErr = ops.BuildCopyPlanWithTotalsCtx(ctx, job.Sources, job.Destination, ops.PlanBuildOptions{FlatDestNames: job.FlatDestNames(), ExactDest: job.ExactDest, DereferenceSymlinks: job.DereferenceSymlinks})
			if planErr == nil {
				emit(jobs.Event{
					Type:       jobs.EventPlanTotals,
					JobID:      job.ID,
					Status:     jobs.StatusRunning,
					TotalFiles: tf,
					TotalBytes: totalBytes,
				})
			}
		}
		if planErr == nil {
			tb := totalBytes
			if tb <= 0 && len(opsPlan) > 0 {
				_, _, tb = ops.SummarizePlan(opsPlan)
			}
			if tb > 0 {
				if err := ops.EnsureDiskSpace(diskWait, job.Destination, tb, pathloc.Path{}); err != nil {
					return mapOpsCanceled(err)
				}
			}
		}
		return runTransfer(transferExecCtx{
			ctx:             ctx,
			job:             job,
			opsPlan:         opsPlan,
			planErr:         planErr,
			opts:            opts,
			throttle:        throttle,
			progress:        progress,
			resolver:        resolver,
			diskWait:        diskWait,
			emit:            emit,
			archivePassword: archivePassword,
		})
	}
}

// diskWaitFromBlocker adapts the jobs blocker callback to ops.DiskWaitFunc.
func diskWaitFromBlocker(waitBlocker func(jobs.BlockerRequest) jobs.BlockerAnswer) ops.DiskWaitFunc {
	if waitBlocker == nil {
		return nil
	}
	return func(req ops.DiskSpaceWaitRequest) ops.DiskSpaceWaitDecision {
		answer := waitBlocker(jobs.BlockerRequest{
			Kind: jobs.BlockerKindDiskSpace,
			DiskSpace: &jobs.DiskSpaceBlockerRequest{
				Destination:    req.Destination,
				RequiredBytes:  req.RequiredBytes,
				AvailableBytes: req.AvailableBytes,
				AvailableKnown: req.AvailableKnown,
				NextSource:     req.NextSource,
			},
		})
		if answer.Decision == jobs.DecisionCancel {
			return ops.DiskSpaceWaitCancel
		}
		return ops.DiskSpaceWaitRetry
	}
}

func mapOpsCanceled(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ops.ErrUserCanceled) {
		return jobs.ErrUserCanceled
	}
	return err
}

// buildTransferOptions builds the ops.Options and progress-emit throttle for a transfer job.
// CoW cloning / copy_file_range / sparse-file copy / preallocation are local-filesystem-only
// optimizations, so they're stripped when either the destination or any source is remote.
func buildTransferOptions(job *jobs.Job, opsCfg config.OperationsConfig, jobsCfg config.JobsConfig, rateWait ops.RateLimiter) (ops.Options, ops.ProgressEmitThrottle) {
	opts := ops.Options{
		PreservePermissions:        job.PreservePermissions,
		PreserveTimestamps:         job.PreserveTimestamps,
		CopyBufferKiB:              opsCfg.CopyBufferKiB,
		SyncAfterEachFile:          opsCfg.SyncAfterEachFile,
		DiskSpaceCheckMinFileBytes: opsCfg.DiskSpaceCheckMinFileBytes,
		CowFileCloning:             opsCfg.CowFileCloning,
		CopyFileRange:              opsCfg.CopyFileRange,
		SparseFileCopy:             opsCfg.SparseFileCopy,
		PreallocateDestination:     opsCfg.PreallocateDestination,
		PreallocateMinFileBytes:    opsCfg.PreallocateMinFileBytes,
		SyncAtJobEnd:               opsCfg.SyncAtJobEnd,
		SyncMinFileKiB:             opsCfg.SyncMinFileKiB,
		SyncWriteBehindMiB:         opsCfg.SyncWriteBehindMiB,
		FlatDestNames:              job.FlatDestNames(),
		ExactDest:                  job.ExactDest,
		DereferenceSymlinks:        job.DereferenceSymlinks,
		RateLimit:                  rateWait,
		SourceSizeHints:            job.SourceSizeHints,
	}
	if !job.Destination.IsLocal() {
		opts.CowFileCloning = false
		opts.CopyFileRange = false
		opts.SparseFileCopy = false
		opts.PreallocateDestination = false
		opts.DereferenceSymlinks = false
	}
	for _, src := range job.Sources {
		if !src.IsLocal() {
			opts.CowFileCloning = false
			opts.CopyFileRange = false
			opts.SparseFileCopy = false
			opts.PreallocateDestination = false
			opts.DereferenceSymlinks = false
			break
		}
	}
	throttle := ops.ProgressEmitThrottle{
		MinInterval: time.Duration(jobsCfg.WorkerProgressMinIntervalMS) * time.Millisecond,
	}
	return opts, throttle
}

// newConflictResolver builds the per-file conflict resolver passed to ops.Execute*: it turns a
// file conflict into a jobs.BlockerRequest, blocks on waitBlocker for the user's decision, and
// evaluates that answer (including the conflict-rules matrix) into an ops.ConflictResolution.
// Verify compares contents with verifier (compare.SameContent, the same check as panel compare);
// a file the rules leave on Ask is asked about again with Reprompt set.
func newConflictResolver(job *jobs.Job, waitBlocker func(jobs.BlockerRequest) jobs.BlockerAnswer, verifier contentVerifier) ops.ConflictResolver {
	return func(ctx context.Context, src, dst string, facts ops.FileConflictFacts) (ops.ConflictResolution, error) {
		kind := facts.Kind
		if kind == "" {
			kind = "file"
		}
		req := jobs.ConflictRequest{
			JobID:           job.ID,
			Source:          src,
			Destination:     dst,
			ExistingDetails: kind + " exists",
			SourceSize:      ops.FormatConflictSize(facts.SourceSize),
			SourceTime:      ops.FormatConflictTime(facts.SourceMod),
			DestSize:        ops.FormatConflictSize(facts.DestSize),
			DestTime:        ops.FormatConflictTime(facts.DestMod),
			NoCompare:       job.Type == jobs.TypeExtract,
			Move:            job.Type == jobs.TypeMove,
			Mismatch:        facts.OverwriteUnsafe(),
			DestIsDir:       facts.DestIsDir(),
		}
		content := jobs.ContentUnknown // verified once, kept across reprompts
		for {
			answer := waitBlocker(jobs.BlockerRequest{
				Kind:     jobs.BlockerKindConflict,
				Conflict: &req,
			})
			base := answer.Decision.Base()
			if req.Mismatch && (base == jobs.DecisionOverwrite || base == jobs.DecisionRules || base == jobs.DecisionDeleteSource) {
				// A remembered Overwrite all or rule set must not decide a directory mismatch:
				// ask, bypassing the job's apply-to-all policy.
				req.Reprompt = "Overwrite not possible."
				continue
			}
			switch base {
			case jobs.DecisionRename:
				return ops.ConflictResolution{Action: ops.ActionRename}, nil
			case jobs.DecisionOverwrite:
				return ops.ConflictResolution{Action: ops.ActionOverwrite}, nil
			case jobs.DecisionDeleteSource:
				if req.Move {
					return ops.ConflictResolution{Action: ops.ActionDeleteSource}, nil
				}
				return ops.ConflictResolution{Action: ops.ActionSkip}, nil
			case jobs.DecisionRules:
				var rules jobs.ConflictRules // nil rules: everything is Ask
				if answer.Rules != nil {
					rules = *answer.Rules
				}
				rules.Normalize(req.Move)
				if rules.Verify && !req.NoCompare && content == jobs.ContentUnknown {
					v, err := verifier.verdict(ctx, src, dst, facts)
					if err != nil {
						return ops.ConflictResolution{}, err
					}
					content = v
				}
				if res, ok := ruleResolution(rules.Evaluate(facts.SourceMod, facts.DestMod, facts.SourceSize, facts.DestSize, content), content); ok {
					return res, nil
				}
				req.Reprompt = rulesRepromptNote(content)
			case jobs.DecisionCancel:
				return ops.ConflictResolution{}, jobs.ErrUserCanceled
			case jobs.DecisionRetry:
				return ops.ConflictResolution{}, fmt.Errorf("unexpected retry decision for file conflict")
			default:
				return ops.ConflictResolution{Action: ops.ActionSkip}, nil
			}
		}
	}
}

// ruleResolution maps a rule action to its resolution; ok is false for Ask (prompt again). A
// skipped file whose contents were verified identical reports as identical.
func ruleResolution(a jobs.RuleAction, content jobs.ContentVerdict) (res ops.ConflictResolution, ok bool) {
	switch a {
	case jobs.RuleOverwrite:
		return ops.ConflictResolution{Action: ops.ActionOverwrite}, true
	case jobs.RuleSkip:
		if content == jobs.ContentSame {
			return ops.ConflictResolution{Action: ops.ActionIdentical}, true
		}
		return ops.ConflictResolution{Action: ops.ActionSkip}, true
	case jobs.RuleKeepBoth:
		return ops.ConflictResolution{Action: ops.ActionRename}, true
	case jobs.RuleDeleteSource:
		return ops.ConflictResolution{Action: ops.ActionDeleteSource}, true
	}
	return ops.ConflictResolution{}, false
}

// rulesRepromptNote is the File exists note when the rules left a file on Ask.
func rulesRepromptNote(content jobs.ContentVerdict) string {
	switch content {
	case jobs.ContentSame:
		return "Contents identical. No rule matched."
	case jobs.ContentDiffer:
		return "Contents differ. No rule matched."
	}
	return "No rule matched."
}

// trackIrreversible wraps resolver and sets *irreversible when an answer replaces or discards
// existing data, which undo could not restore: an overwrite, or a deleted source whose
// destination was kept. Called on the job goroutine only.
func trackIrreversible(resolver ops.ConflictResolver, irreversible *bool) ops.ConflictResolver {
	return func(ctx context.Context, src, dst string, facts ops.FileConflictFacts) (ops.ConflictResolution, error) {
		res, err := resolver(ctx, src, dst, facts)
		if err == nil && (res.Action == ops.ActionOverwrite || res.Action == ops.ActionDeleteSource) && !facts.OverwriteUnsafe() {
			*irreversible = true
		}
		return res, err
	}
}

// contentVerifier runs the conflict rules' Verify comparison and reports its progress as
// throttled EventVerifyProgress samples. Used on the job goroutine only; buf is allocated on
// the first verification and reused for the rest of the job.
type contentVerifier struct {
	bufBytes    int
	buf         []byte
	minInterval time.Duration
	emit        func(jobs.Event)
	jobID       string
}

// verdict compares src and dst: different sizes and symlinks differ without reading.
func (v *contentVerifier) verdict(ctx context.Context, src, dst string, facts ops.FileConflictFacts) (jobs.ContentVerdict, error) {
	if facts.Kind == "symlink" || facts.SourceSize != facts.DestSize {
		return jobs.ContentDiffer, nil
	}
	sp, err := pathloc.Parse(src)
	if err != nil {
		return jobs.ContentUnknown, err
	}
	dp, err := pathloc.Parse(dst)
	if err != nil {
		return jobs.ContentUnknown, err
	}
	total := 2 * facts.SourceSize
	var last time.Time
	report := func(read int64) {
		if v.emit == nil {
			return
		}
		if now := time.Now(); read == total || now.Sub(last) >= v.minInterval {
			last = now
			v.emit(jobs.Event{Type: jobs.EventVerifyProgress, JobID: v.jobID, Status: jobs.StatusRunning, CurrentPath: src, VerifyDone: read, VerifyTotal: total})
		}
	}
	report(0)
	if v.buf == nil && v.bufBytes > 0 {
		v.buf = make([]byte, v.bufBytes)
	}
	same, err := compare.SameContent(ctx, sp, dp, v.buf, report)
	if err != nil {
		return jobs.ContentUnknown, err
	}
	if same {
		return jobs.ContentSame, nil
	}
	return jobs.ContentDiffer, nil
}

// transferExecCtx bundles the parameters executeJobByType needs to run the ops.Execute* call
// for job.Type; it exists purely to keep that function's signature manageable.
type transferExecCtx struct {
	ctx      context.Context
	job      *jobs.Job
	opsPlan  []ops.PlanItem
	planErr  error
	opts     ops.Options
	throttle ops.ProgressEmitThrottle
	progress func(sourcePath, destPath string, doneFiles int, doneBytes int64)
	resolver ops.ConflictResolver
	diskWait ops.DiskWaitFunc
	emit     func(jobs.Event)
	// archivePassword asks for an encrypted archive's password during an extract.
	archivePassword ops.ArchivePasswordFunc
	// countInterval paces a move's background count totals (jobs.scan_progress_min_interval_ms).
	countInterval time.Duration
}

// planSource names where a copy's plan comes from, for ops.ExecuteCopyFrom: a streaming
// background producer (job.PlanCh) takes priority when present; otherwise an already-built,
// non-empty tc.opsPlan is used; otherwise the zero PlanSource tells ExecuteCopy to build (and,
// for a prior failed synchronous build, retry building) the plan itself.
func (tc transferExecCtx) planSource() ops.PlanSource {
	if tc.job.PlanCh != nil {
		return ops.PlanSource{Chan: tc.job.PlanCh, ChanErr: tc.job.PlanErr}
	}
	if tc.planErr == nil && len(tc.opsPlan) > 0 {
		return ops.PlanSource{Slice: tc.opsPlan}
	}
	return ops.PlanSource{}
}

// executeJobByType runs the ops.Execute* call matching tc.job.Type (copy dispatches on
// tc.planSource(); move/flatten plan per source inside ops.ExecuteMove; delete/extract build and
// emit their own PlanTotals since they don't take a shared plan).
func executeJobByType(tc transferExecCtx) (doneFiles int, doneBytes int64, err error) {
	job := tc.job
	switch job.Type {
	case jobs.TypeCopy:
		doneFiles, doneBytes, err = ops.ExecuteCopyFrom(tc.ctx, tc.planSource(), job.Sources, job.Destination, tc.opts, tc.throttle, tc.progress, tc.resolver, tc.diskWait)
	case jobs.TypeMove:
		// Move never pre-scans (ops.ExecuteMove renames first); executeMove counts only the
		// sources its copy phase copies, in the background.
		doneFiles, doneBytes, err = executeMove(tc)
	case jobs.TypeUndo:
		tc.emit(jobs.Event{
			Type:       jobs.EventPlanTotals,
			JobID:      job.ID,
			Status:     jobs.StatusRunning,
			TotalFiles: len(job.Undo),
		})
		doneFiles, doneBytes, err = ops.ExecuteUndo(tc.ctx, job.Undo, tc.opts, tc.progress)
	case jobs.TypeFlatten:
		doneFiles, doneBytes, err = ops.ExecuteFlatten(tc.ctx, job.Sources, job.Destination, job.FlattenRecursive, job.FlattenRemoveEmpty, tc.opts, tc.throttle, tc.progress, tc.resolver, tc.diskWait)
	case jobs.TypeUnflatten:
		tc.emit(jobs.Event{
			Type:       jobs.EventPlanTotals,
			JobID:      job.ID,
			Status:     jobs.StatusRunning,
			TotalFiles: len(job.Sources),
		})
		doneFiles, doneBytes, err = ops.ExecuteUnflatten(tc.ctx, job.Sources, tc.opts, tc.throttle, tc.progress, tc.resolver, tc.diskWait)
	case jobs.TypeDelete:
		tc.emit(jobs.Event{
			Type:       jobs.EventPlanTotals,
			JobID:      job.ID,
			Status:     jobs.StatusRunning,
			TotalFiles: len(job.Sources),
			TotalBytes: 0,
		})
		deleteProgress := func(path string, df int, db int64) {
			tc.emit(jobs.Event{
				Type:        jobs.EventProgress,
				JobID:       job.ID,
				Status:      jobs.StatusRunning,
				DoneFiles:   df,
				DoneBytes:   db,
				CurrentPath: path,
			})
		}
		sources := job.Sources
		if job.DeleteOnDisk {
			// A fileindex:// source still on disk is deleted there; one gone keeps its fileindex://
			// path, so only its record goes and cleanup skips its parent.
			sources = ops.OnDiskPaths(sources)
		}
		if job.DeleteEmptyDirsOnly {
			doneFiles, err = ops.ExecuteRemoveEmptyDirs(tc.ctx, pathloc.Strings(sources), deleteProgress, job.RecordOperation, job.StartSource)
			break
		}
		doneFiles, doneBytes, err = ops.ExecuteDeletePaths(tc.ctx, pathloc.Strings(sources), deleteProgress, job.RecordOperation, job.StartSource)
		if err == nil && job.DeleteRemoveEmptyDirs {
			roots, cleanErr := ops.EmptyDirRoots(tc.ctx, uniqueParents(sources), job.DeleteEmptyDirStops, nil)
			if cleanErr == nil {
				cleanErr = ops.RemoveEmptyDirsUnder(tc.ctx, roots)
			}
			if cleanErr != nil {
				err = cleanErr
			}
		}
	case jobs.TypeExtract:
		tc.emit(jobs.Event{
			Type:       jobs.EventPlanTotals,
			JobID:      job.ID,
			Status:     jobs.StatusRunning,
			TotalFiles: len(job.Sources),
			TotalBytes: 0,
		})
		toolchain := archive.ProbeToolchain()
		dest := job.Destination.String()
		// The job plan keeps existing/colliding stream outputs so Conflict (the jobs overwrite
		// blocker) can keep-existing or replace.
		plan, _, extractPlanErr := ops.PlanExtractForJob(tc.ctx, pathloc.Strings(job.Sources), dest, toolchain)
		plan.Throttle = tc.throttle
		plan.AsDirectory = job.ExtractAsDirectory
		plan.DeleteArchives = job.ExtractDeleteArchive
		plan.Password = tc.archivePassword
		plan.Conflict = tc.resolver
		plan.OnItem = job.RecordOperation
		plan.OnSourceStart = job.StartSource
		if job.Output != nil {
			plan.Output = job.Output
		}
		if extractPlanErr != nil {
			err = extractPlanErr
		} else {
			var doneArchives int
			var transferred int64
			emit, jobID := tc.emit, job.ID
			progress := func(path string) {
				emit(jobs.Event{
					Type:        jobs.EventProgress,
					JobID:       jobID,
					Status:      jobs.StatusRunning,
					DoneFiles:   doneArchives,
					DoneBytes:   transferred,
					CurrentPath: path,
				})
			}
			extractProgress := func(path string, df int) {
				doneArchives = df
				progress(path)
			}
			// Bytes of a remote archive's download or a remote destination's upload (shown as
			// throughput; the extract job has no byte total).
			plan.OnTransfer = func(path string, doneBytes int64) {
				transferred = doneBytes
				progress(path)
			}
			doneFiles, err = ops.ExecuteExtract(tc.ctx, plan, extractProgress)
			doneBytes = transferred
		}
	default:
		return 0, 0, fmt.Errorf("unknown job type: %s", job.Type)
	}
	return doneFiles, doneBytes, err
}

// Plural returns singular or plural noun form for n.
func Plural(n int, singular, plural string) string {
	if n == 1 {
		return singular
	}
	return plural
}

// uniqueParents returns the distinct parent directories of paths, in first-seen order.
func uniqueParents(paths []pathloc.Path) []pathloc.Path {
	seen := make(map[string]bool, len(paths))
	out := make([]pathloc.Path, 0, len(paths))
	for _, p := range paths {
		parent := p.Parent()
		key := parent.String()
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, parent)
	}
	return out
}
