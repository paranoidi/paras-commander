package panelcarousel

import (
	"github.com/gdamore/tcell/v2"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/panellist"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

// DiskUsageSource surfaces size cache and scan state for carousel row painting.
type DiskUsageSource interface {
	ByteSize(absPath string) (n int64, ok bool)
	PendingForPanel(absPath string, panelID int) bool
	// SizePendingDue is PendingForPanel after the pending marker delay (size column only).
	SizePendingDue(absPath string, panelID int) bool
	// IsKnownExcluded is the paint-path exclusion check (cache only; no Stat).
	IsKnownExcluded(absPath string) bool
}

// DiskUsage configures proportional disk-usage bars in carousel columns.
type DiskUsage struct {
	Active                 bool
	PanelID                int
	ListingDevice          uint64
	ListingDeviceValid     bool
	DescendIntoMountPoints bool
	GoduIgnore             func(string) bool
	Source                 DiskUsageSource
}

func diskUsageDenom(src DiskUsageSource, entries []localfs.Entry) int64 {
	if src == nil || len(entries) == 0 {
		return 0
	}
	var max int64
	for _, e := range entries {
		sz := panellist.EntryUsageBytes(e, src)
		if sz > max {
			max = sz
		}
	}
	return max
}

// diskUsageFillColumns returns the tinted cell count; sliver is true when usage is non-zero but
// its share is under one cell (no cell is tinted then).
func diskUsageFillColumns(usageBytes, maxBytes int64, rowWidth int) (cols int, sliver bool) {
	if rowWidth <= 0 || maxBytes <= 0 || usageBytes <= 0 {
		return 0, false
	}
	if usageBytes >= maxBytes {
		return rowWidth, false
	}
	fill := int(uint64(usageBytes) * uint64(rowWidth) / uint64(maxBytes))
	return min(fill, rowWidth), fill < 1
}

func mergeDiskUsageBackground(rowStyle tcell.Style, usageAccent tcell.Style) tcell.Style {
	_, accentBG, _ := tcellshim.StyleParts(usageAccent)
	return rowStyle.Background(accentBG)
}
