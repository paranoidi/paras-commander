package panel

import (
	"testing"

	"github.com/paranoidi/paras-commander/internal/pathloc"
)

func TestListingLoad(t *testing.T) {
	req := func(p string) *AsyncLoadRequest { return &AsyncLoadRequest{Loc: pathloc.MustParse(p)} }
	meadow, again, orchard := req("/meadow"), req("/meadow"), req("/orchard")

	var l ListingLoad
	if l.Pending() || l.Slow() || l.Path() != "" || l.MarkSlow(nil) {
		t.Fatalf("zero value waits for something: %+v", l)
	}
	l.Begin(meadow)
	if !l.Pending() || l.Slow() || l.Path() != "/meadow" {
		t.Fatalf("after Begin: %+v", l)
	}
	if !l.MarkSlow(meadow) || !l.Slow() {
		t.Fatal("the load in flight must become slow")
	}
	l.Begin(again)
	if !l.Slow() {
		t.Error("a repeated load of the same directory must stay slow")
	}
	l.Begin(orchard)
	if l.Slow() {
		t.Error("a load of another directory must not inherit the indicator")
	}
	if l.MarkSlow(again) || l.Slow() {
		t.Error("a superseded load's timer must not mark the newer load")
	}
	l.Finish()
	if l.Pending() || l.MarkSlow(orchard) {
		t.Error("a finished load must not be waited for or marked")
	}
}
