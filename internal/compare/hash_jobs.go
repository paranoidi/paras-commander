package compare

import (
	"cmp"
	"slices"
)

// hashJobsNeeded returns the content work classification needs, ordered smallest-first so
// quick wins land early in the UI. A same-path pair of equal size is one pair job compared
// with SameContent (stops at the first differing block); unequal size is ContentDiff
// without reading. Unpaired files are hashed in full only when their size appears among any
// files on the other side (potential Relocated matches or copies of a paired file); a paired
// file is hashed as well when its size appears among unpaired files on the other side, so an
// extra copy on that side can match it.
func hashJobsNeeded(primary, secondary []FileRecord) []hashJob {
	pByRel := indexFiles(primary)
	sByRel := indexFiles(secondary)

	var jobs []hashJob
	pUnpaired := make([]FileRecord, 0)
	sUnpaired := make([]FileRecord, 0)

	for _, f := range secondary {
		if _, ok := pByRel[f.Rel]; !ok {
			sUnpaired = append(sUnpaired, f)
		}
	}
	for _, f := range primary {
		s, ok := sByRel[f.Rel]
		if !ok {
			pUnpaired = append(pUnpaired, f)
			continue
		}
		if f.Size == s.size {
			jobs = append(jobs, hashJob{pair: true, rel: f.Rel, loc: f.Abs, other: s.abs, size: f.Size})
		}
	}

	pAll, sAll := sizeSet(pByRel), sizeSet(sByRel)
	pUnpairedSizes := unpairedSizeSet(pByRel, sByRel)
	sUnpairedSizes := unpairedSizeSet(sByRel, pByRel)
	for _, f := range pUnpaired {
		if sAll[f.Size] {
			jobs = append(jobs, hashJob{side: 0, rel: f.Rel, loc: f.Abs, size: f.Size})
		}
	}
	for _, f := range sUnpaired {
		if pAll[f.Size] {
			jobs = append(jobs, hashJob{side: 1, rel: f.Rel, loc: f.Abs, size: f.Size})
		}
	}
	for _, f := range primary {
		if _, paired := sByRel[f.Rel]; paired && sUnpairedSizes[f.Size] {
			jobs = append(jobs, hashJob{side: 0, rel: f.Rel, loc: f.Abs, size: f.Size})
		}
	}
	for _, f := range secondary {
		if _, paired := pByRel[f.Rel]; paired && pUnpairedSizes[f.Size] {
			jobs = append(jobs, hashJob{side: 1, rel: f.Rel, loc: f.Abs, size: f.Size})
		}
	}
	slices.SortFunc(jobs, func(a, b hashJob) int {
		if c := cmp.Compare(a.size, b.size); c != 0 {
			return c
		}
		if c := cmp.Compare(a.rel, b.rel); c != 0 {
			return c
		}
		return cmp.Compare(a.side, b.side)
	})
	return jobs
}

// unpairedSizeSet returns sizes of files in byRel that have no same-rel counterpart in
// otherByRel.
func unpairedSizeSet(byRel, otherByRel map[string]fileMeta) map[int64]bool {
	out := make(map[int64]bool)
	for rel, f := range byRel {
		if _, onOther := otherByRel[rel]; !onOther {
			out[f.size] = true
		}
	}
	return out
}

// sizeSet returns the sizes of every file in byRel.
func sizeSet(byRel map[string]fileMeta) map[int64]bool {
	out := make(map[int64]bool, len(byRel))
	for _, f := range byRel {
		out[f.size] = true
	}
	return out
}
