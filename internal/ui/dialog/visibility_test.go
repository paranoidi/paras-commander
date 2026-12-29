package dialog

import (
	"errors"
	"testing"
)

func TestVisibilityBehindViewer(t *testing.T) {
	v := VisOpen
	if err := v.ViewBehind(func() error { return errors.New("terminal too small") }); err == nil || v != VisOpen {
		t.Fatalf("failed viewer: vis = %v err = %v, want open again", v, err)
	}
	if err := v.ViewBehind(func() error { return nil }); err != nil || v.Open() || !v.Hidden() || !v.Live() {
		t.Fatalf("behind the viewer: vis = %v err = %v", v, err)
	}
	if !v.ViewerClosed() || v != VisOpen {
		t.Fatalf("viewer closed: vis = %v, want open", v)
	}
	for _, other := range []Visibility{VisClosed, VisOpen, VisParked} {
		v := other
		if v.ViewerClosed() || v != other {
			t.Errorf("ViewerClosed moved %v to %v", other, v)
		}
	}
}
