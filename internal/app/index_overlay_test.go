package app

import (
	"testing"

	"github.com/paranoidi/paras-commander/internal/localfs"
)

func TestAutoScanWanted(t *testing.T) {
	rows := func(statuses ...string) []localfs.Entry {
		es := make([]localfs.Entry, len(statuses))
		for i, s := range statuses {
			es[i] = localfs.Entry{IndexStatus: s}
		}
		return es
	}
	const (
		ix, nw, df = localfs.IndexStatusIndexed, localfs.IndexStatusNew, localfs.IndexStatusDiffers
		un, ex, ms = localfs.IndexStatusUnhashed, localfs.IndexStatusExcluded, localfs.IndexStatusMissing
		sm         = localfs.IndexStatusSampled
	)
	for name, tc := range map[string]struct {
		entries []localfs.Entry
		want    bool
	}{
		"indexed and new":       {rows(ix, nw), true},
		"all new":               {rows(nw, nw), false},
		"indexed and differs":   {rows(ix, df), true},
		"indexed and unhashed":  {rows(ix, un), false},
		"sampled and unhashed":  {rows(sm, un), false},
		"sampled and new":       {rows(sm, nw), true},
		"excluded and new":      {rows(ex, nw), false},
		"indexed and missing":   {rows(ix, ms), true},
		"no index state at all": {rows("", ""), false},
	} {
		if got := autoScanWanted(tc.entries); got != tc.want {
			t.Errorf("%s: autoScanWanted = %v, want %v", name, got, tc.want)
		}
	}
}
