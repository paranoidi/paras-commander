package jobs

import (
	"path/filepath"
	"slices"

	"github.com/paranoidi/paras-commander/internal/diskusage"
	"github.com/paranoidi/paras-commander/internal/ops"
	"github.com/paranoidi/paras-commander/internal/pathloc"
)

// ComputeVolumeDevs stats one directory per distinct source parent plus the destination
// and stores the deduplicated device IDs in j.VolumeDevs. Jobs with a remote destination
// store none (they never count as local volume contention, matching the prior per-check
// rule). Called from AddJob so every enqueue path caches the IDs before the job can run.
//
// Sources are grouped by parent directory rather than stat'd individually: AddJob runs on
// the UI thread, and one stat per source would freeze the app for len(Sources) x round-trip
// latency when a large selection is queued from a network mount. A source's own device
// differs from its parent's only when the source is itself a mount point, which this
// contention heuristic can afford to miss. RenameExpected is set from the same stats.
func (j *Job) ComputeVolumeDevs() {
	j.VolumeDevs = nil
	j.RenameExpected = false
	renames := len(j.Sources) > 0 && (j.Type == TypeMove || j.Type == TypeFlatten || j.Type == TypeUnflatten)
	if !j.Destination.IsLocal() {
		j.RenameExpected = renames && !slices.ContainsFunc(j.Sources, func(src pathloc.Path) bool {
			return !ops.SameRenameRoot(src, j.Destination)
		})
		return
	}
	type device struct {
		id    uint64
		known bool
	}
	devs := make(map[string]device)
	devOf := func(dir string) device { // one stat per directory
		d, ok := devs[dir]
		if !ok {
			d.id, d.known = diskusage.PathDevice(dir)
			devs[dir] = d
		}
		return d
	}
	record := func(d device) {
		if d.known && !slices.Contains(j.VolumeDevs, d.id) {
			j.VolumeDevs = append(j.VolumeDevs, d.id)
		}
	}
	var srcDev device
	for i, src := range j.Sources {
		var d device
		if host, err := src.FilePath(); err == nil {
			d = devOf(filepath.Dir(host))
			record(d)
		}
		if i == 0 {
			srcDev = d
		}
		renames = renames && d.known && d == srcDev
	}
	dest, err := j.Destination.FilePath()
	if err != nil {
		return
	}
	d := devOf(filepath.Clean(dest))
	record(d)
	if !d.known { // a move to a new name: it lands in the parent
		d = devOf(filepath.Dir(filepath.Clean(dest)))
	}
	j.RenameExpected = renames && d == srcDev
}

// HasVolumeDev reports whether dev is one of the job's cached volume device IDs.
func (j *Job) HasVolumeDev(dev uint64) bool {
	return slices.Contains(j.VolumeDevs, dev)
}
