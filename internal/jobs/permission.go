package jobs

import (
	"context"

	"github.com/paranoidi/paras-commander/internal/ops"
)

// permissionWait adapts a job's waitBlocker to the ops.PermissionWaitFunc of its Elevator: a
// permission-denied step parks the job on a BlockerKindPermission blocker and the answer maps back
// to an ops decision. A canceled ctx, a Cancel answer or a worker stop is PermissionAbort.
func permissionWait(waitBlocker func(BlockerRequest) BlockerAnswer) ops.PermissionWaitFunc {
	return func(ctx context.Context, req ops.PermissionRequest) ops.PermissionAnswer {
		abort := ops.PermissionAnswer{Decision: ops.PermissionAbort}
		if ctx.Err() != nil {
			return abort
		}
		p := &PermissionBlocker{Op: req.Op, Path: req.Path, NoPassword: req.NoPassword, BadPassword: req.BadPassword}
		if req.Err != nil {
			p.Err = req.Err.Error()
		}
		ans := waitBlocker(BlockerRequest{Kind: BlockerKindPermission, Permission: p})
		if ctx.Err() != nil {
			return abort
		}
		switch ans.Decision {
		case DecisionElevate:
			return ops.PermissionAnswer{Decision: ops.PermissionElevate, Password: ans.Password}
		case DecisionSkip:
			return ops.PermissionAnswer{Decision: ops.PermissionSkip}
		default:
			return abort
		}
	}
}
