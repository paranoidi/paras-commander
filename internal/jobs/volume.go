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
	if !j.Destination.IsLocal() {
		j.RenameExpected = len(j.Sources) > 0 && !slices.ContainsFunc(j.Sources, func(src pathloc.Path) bool {
			return !ops.SameRenameRoot(src, j.Destination)
		})
		return
	}
	seenDirs := make(map[string]struct{})
	allKnown := len(j.Sources) > 0
	add := func(host string) {
		host = filepath.Clean(host)
		if _, ok := seenDirs[host]; ok || host == "" || host == "." {
			return
		}
		seenDirs[host] = struct{}{}
		dev, ok := diskusage.PathDevice(host)
		if !ok {
			allKnown = false
			return
		}
		if slices.Contains(j.VolumeDevs, dev) {
			return
		}
		j.VolumeDevs = append(j.VolumeDevs, dev)
	}
	for _, src := range j.Sources {
		if host, err := src.FilePath(); err == nil {
			add(filepath.Dir(filepath.Clean(host)))
		} else {
			allKnown = false
		}
	}
	srcDevs := len(j.VolumeDevs)
	host, err := j.Destination.FilePath()
	if err != nil {
		return
	}
	dest := filepath.Clean(host)
	dev, ok := diskusage.PathDevice(dest)
	if ok {
		if !slices.Contains(j.VolumeDevs, dev) {
			j.VolumeDevs = append(j.VolumeDevs, dev)
		}
	} else { // a move to a new name: it lands in the parent
		dev, ok = diskusage.PathDevice(filepath.Dir(dest))
	}
	j.RenameExpected = allKnown && ok && srcDevs == 1 && j.VolumeDevs[0] == dev
}

// HasVolumeDev reports whether dev is one of the job's cached volume device IDs.
func (j *Job) HasVolumeDev(dev uint64) bool {
	return slices.Contains(j.VolumeDevs, dev)
}
