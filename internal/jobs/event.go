package jobs

import "github.com/paranoidi/paras-commander/internal/ops"

// EventType categorises worker-to-app events.
type EventType string

const (
	EventEnqueued     EventType = "enqueued"
	EventStarted      EventType = "started"
	EventScanProgress EventType = "scan-progress"
	EventScanTotals   EventType = "scan-totals"
	EventPlanTotals   EventType = "plan-totals"
	EventProgress     EventType = "progress"
	// EventVerifyProgress reports conflict content verification of CurrentPath (VerifyDone of
	// VerifyTotal bytes read from both files); the next EventProgress ends it.
	EventVerifyProgress    EventType = "verify-progress"
	EventJobBlockerRequest EventType = "job-blocker-request"
	// EventJobResumed is emitted when a job resumes transfer after a blocker decision or a
	// wait for the transfer lease (takeLeaseForCopy).
	EventJobResumed EventType = "job-resumed"
	EventCompleted  EventType = "completed"
	EventFailed     EventType = "failed"
	EventCanceled   EventType = "canceled"
	// EventItemFailed reports one skipped copy item (Event.FailedItem); the copy carries on.
	EventItemFailed EventType = "item-failed"
	// EventRemovingSources reports a move's copy fallback starting (Event.Removing) or ending the
	// deletion of the sources it copied.
	EventRemovingSources EventType = "removing-sources"
	// EventUndoJournal delivers the job's undo journal (Event.Undo, Event.Irreversible) once, before its terminal event.
	EventUndoJournal EventType = "undo-journal"
	// EventWarning adds Event.Warning to the job's Warnings (a non-fatal issue the job carried on past).
	EventWarning EventType = "warning"
)

// DroppableWhenChannelFull reports whether emit may discard the event when the
// worker-to-app channel is full. Progress samples are coalesced in the UI; lifecycle
// and blocker events must always be delivered.
func (t EventType) DroppableWhenChannelFull() bool {
	switch t {
	case EventProgress, EventScanProgress, EventVerifyProgress:
		return true
	default:
		return false
	}
}

// Event is a structured message emitted by the worker to report job state changes.
type Event struct {
	Type      EventType
	JobID     string
	Status    Status
	DoneFiles int
	DoneBytes int64
	// ProcessedItems is ops.Options.OnItemsProcessed's count, set on a copy's final
	// EventProgress and carried onto its terminal event (Job.ProcessedItems).
	ProcessedItems int
	// TotalFiles, TotalDirs, TotalBytes are set for EventScanTotals and EventPlanTotals.
	TotalFiles int
	TotalDirs  int
	TotalBytes int64
	// TotalsComplete on EventPlanTotals marks the totals final (Job.TotalsComplete).
	TotalsComplete bool
	// Counting on EventPlanTotals reports that a move's count is still running (Job.Counting).
	Counting bool
	// Removing is set for EventRemovingSources: true when the removal starts, false when it ends.
	Removing bool
	// CurrentPath is set for EventProgress (source path being processed).
	CurrentPath string
	// CurrentDestPath is set for EventProgress (destination path for the same item).
	CurrentDestPath string
	// Workers is set for a task's EventProgress (TaskProgress.Workers).
	Workers int
	// Step is set for a task's EventProgress (TaskProgress.Step).
	Step int
	// VerifyDone and VerifyTotal are set for EventVerifyProgress.
	VerifyDone, VerifyTotal int64
	Error                   string
	// Err is set for EventFailed when the worker has the original error (for compact banners).
	Err error
	// Blocker is set when Type == EventJobBlockerRequest (file conflict or disk space).
	Blocker *BlockerDetails
	// FailedItem is set when Type == EventItemFailed.
	FailedItem *FailedItem
	// Undo and Irreversible are set when Type == EventUndoJournal.
	Undo         []ops.UndoStep
	Irreversible bool
	// Warning is set when Type == EventWarning.
	Warning string
}

// ConflictEvent carries information about a file conflict.
type ConflictEvent struct {
	Source          string
	Destination     string
	ExistingDetails string // e.g. "file exists", "symlink exists"
	// Optional display lines (MC-style "New" / "Existing" columns).
	SourceSize string
	SourceTime string
	DestSize   string
	DestTime   string
	// Reprompt is the note shown when the rules left this file undecided.
	Reprompt string
	// NoCompare: content verification is meaningless for this conflict (archive extract); the
	// dialog omits it.
	NoCompare bool
	// Move: the job is a move, so Delete source is offered.
	Move bool
	// Mismatch and DestIsDir mirror ConflictRequest: overwrite is not offered across a directory boundary.
	Mismatch  bool
	DestIsDir bool
}
