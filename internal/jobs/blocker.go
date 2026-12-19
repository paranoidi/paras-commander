package jobs

// BlockerKind identifies why a running job is waiting for user input.
type BlockerKind string

const (
	BlockerKindConflict  BlockerKind = "conflict"
	BlockerKindDiskSpace BlockerKind = "disk-space"
	// BlockerKindPermission asks whether a permission-denied step may be retried as root.
	BlockerKindPermission BlockerKind = "permission"
)

// BlockerRequest is issued by transfer code when it needs a user decision before continuing.
type BlockerRequest struct {
	Kind      BlockerKind
	Conflict  *ConflictRequest
	DiskSpace *DiskSpaceBlockerRequest
	// Permission is the denied step. The password never travels in a request: it comes back
	// in BlockerAnswer.Password.
	Permission *PermissionBlocker
}

// PermissionBlocker describes one permission-denied step; it is both the request payload and the
// details shown in the dialog and the jobs panel.
type PermissionBlocker struct {
	Op   string // "copy", "delete", ...
	Path string // host path the step failed on
	Err  string // the permission error
	// NoPassword is true when sudo needs no password: the prompt omits the password field.
	NoPassword bool
	// BadPassword is true when the previous password was rejected.
	BadPassword bool
}

// DiskSpaceBlockerRequest describes an insufficient-free-space condition on the destination volume.
type DiskSpaceBlockerRequest struct {
	Destination    string
	RequiredBytes  int64
	AvailableBytes uint64
	AvailableKnown bool
	NextSource     string
}

// BlockerDetails is a UI/event snapshot for an open blocker (mirrors BlockerRequest payloads).
type BlockerDetails struct {
	Kind       BlockerKind
	Conflict   *ConflictEvent
	DiskSpace  *DiskSpaceBlockerDetails
	Permission *PermissionBlocker
}

// DiskSpaceBlockerDetails is the disk-space blocker shown in the jobs panel.
type DiskSpaceBlockerDetails struct {
	Destination    string
	RequiredBytes  int64
	AvailableBytes uint64
	AvailableKnown bool
	NextSource     string
}

// BlockerDetailsFromRequest builds display/event details from an in-flight request.
func BlockerDetailsFromRequest(req BlockerRequest) *BlockerDetails {
	switch req.Kind {
	case BlockerKindConflict:
		if req.Conflict == nil {
			return &BlockerDetails{Kind: BlockerKindConflict}
		}
		c := req.Conflict
		return &BlockerDetails{
			Kind: BlockerKindConflict,
			Conflict: &ConflictEvent{
				Source:          c.Source,
				Destination:     c.Destination,
				ExistingDetails: c.ExistingDetails,
				SourceSize:      c.SourceSize,
				SourceTime:      c.SourceTime,
				DestSize:        c.DestSize,
				DestTime:        c.DestTime,
				Reprompt:        c.Reprompt,
				NoCompare:       c.NoCompare,
				Move:            c.Move,
				Mismatch:        c.Mismatch,
				DestIsDir:       c.DestIsDir,
			},
		}
	case BlockerKindDiskSpace:
		if req.DiskSpace == nil {
			return &BlockerDetails{Kind: BlockerKindDiskSpace}
		}
		d := req.DiskSpace
		return &BlockerDetails{
			Kind: BlockerKindDiskSpace,
			DiskSpace: &DiskSpaceBlockerDetails{
				Destination:    d.Destination,
				RequiredBytes:  d.RequiredBytes,
				AvailableBytes: d.AvailableBytes,
				AvailableKnown: d.AvailableKnown,
				NextSource:     d.NextSource,
			},
		}
	case BlockerKindPermission:
		d := &BlockerDetails{Kind: BlockerKindPermission}
		if req.Permission != nil {
			p := *req.Permission
			d.Permission = &p
		}
		return d
	default:
		return &BlockerDetails{Kind: req.Kind}
	}
}
