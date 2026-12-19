package ops

import (
	"context"
	"fmt"
	"io/fs"
	"os"

	"github.com/paranoidi/paras-commander/internal/pathloc"
)

func mkdirModeForItem(item PlanItem, opts Options) fs.FileMode {
	if opts.PreservePermissions && item.Mode != 0 {
		return item.Mode
	}
	return 0o755
}

func applyItemMetadata(ctx context.Context, item PlanItem, opts Options) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !opts.PreservePermissions && !opts.PreserveTimestamps {
		return nil
	}
	if item.Dst.Scheme() != pathloc.SchemeFile {
		return nil
	}
	host, err := item.Dst.FilePath()
	if err != nil {
		return err
	}
	if opts.PreservePermissions && item.Mode != 0 {
		if err := withElevation(ctx, "copy", host, []string{"chmod", chmodArg(item.Mode), "--", host}, func() error {
			return os.Chmod(host, item.Mode)
		}); err != nil {
			return fmt.Errorf("preserve permissions on %q: %w", host, err)
		}
	}
	if opts.PreserveTimestamps && !item.ModTime.IsZero() {
		atime := item.AccessTime
		if atime.IsZero() {
			atime = item.ModTime
		}
		// The root retry sets atime to the mtime too: touch takes one -d.
		touch := []string{"touch", "-d", fmt.Sprintf("@%d.%09d", item.ModTime.Unix(), item.ModTime.Nanosecond()), "--", host}
		if err := withElevation(ctx, "copy", host, touch, func() error {
			return os.Chtimes(host, atime, item.ModTime)
		}); err != nil {
			return fmt.Errorf("preserve timestamps on %q: %w", host, err)
		}
	}
	return nil
}
