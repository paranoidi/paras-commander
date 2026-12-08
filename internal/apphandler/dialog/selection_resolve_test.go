package dialog

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/ops"
	"github.com/paranoidi/paras-commander/internal/tcelltest"
	"github.com/paranoidi/paras-commander/internal/ui"
	uidialog "github.com/paranoidi/paras-commander/internal/ui/dialog"
)

// resolveHarness is a panel showing srcDir whose selection also holds paths of another directory
// (kept after navigating away), with ops.StatSelectedPath replaced by a gated counter.
type resolveHarness struct {
	h       *Handler
	host    *extractMessageHost
	screen  tcell.Screen
	started chan string   // a stat began (on whichever goroutine ran it)
	release chan struct{} // closed to let stats finish
}

func newResolveHarness(t *testing.T, offListing ...string) *resolveHarness {
	t.Helper()
	srcDir := t.TempDir()
	h, host, _, screen := newExtractProbeHarness(t, srcDir, t.TempDir())
	for _, p := range offListing {
		h.model.Primary.AddSelection(p)
	}
	rh := &resolveHarness{h: h, host: host, screen: screen, started: make(chan string, 16), release: make(chan struct{})}
	orig := ops.StatSelectedPath
	ops.StatSelectedPath = func(path string) (localfs.Entry, error) {
		rh.started <- path
		<-rh.release
		return orig(path)
	}
	t.Cleanup(func() { ops.StatSelectedPath = orig })
	return rh
}

// dispatch runs the action and fails when it does not return promptly: a stat on the calling
// goroutine would be blocked on release.
func (rh *resolveHarness) dispatch(t *testing.T, action string) {
	t.Helper()
	done := make(chan struct{})
	go func() { rh.h.TryDispatchFileOps(action); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		close(rh.release)
		t.Fatal("dispatch blocked: the selection was stat-ed on the calling goroutine")
	}
}

func (rh *resolveHarness) payload(t *testing.T) SelectionResolvePayload {
	t.Helper()
	close(rh.release)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if tcelltest.Pending(rh.screen) {
			if ie, ok := tcelltest.Poll(rh.screen).(*tcell.EventInterrupt); ok {
				if p, ok := ie.Data().(SelectionResolvePayload); ok {
					return p
				}
			}
			continue
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal("timeout waiting for SelectionResolvePayload")
	return SelectionResolvePayload{}
}

func writeOffListing(t *testing.T, name string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// A selection kept after navigating away is stat-ed on a worker: the action waits for it, then
// runs on the event loop from the stored entries without another stat.
func TestFileOpOnOffListingSelectionResolvesOnWorker(t *testing.T) {
	kept := writeOffListing(t, "willow.txt")
	rh := newResolveHarness(t, kept)
	if len(rh.h.model.Primary.UnresolvedSelectedPaths()) != 1 {
		t.Fatal("test setup: the selected path should be unresolved")
	}

	rh.dispatch(t, keymap.ActionFileDelete)
	if rh.h.model.FileDialog.Open {
		t.Fatal("delete dialog opened before the selection was resolved")
	}
	if got := <-rh.started; got != kept {
		t.Fatalf("stat of %q, want %q", got, kept)
	}

	p := rh.payload(t)
	rh.h.ApplySelectionResolve(p)
	if !rh.h.model.FileDialog.Open || rh.h.model.FileDialog.DialogType != uidialog.FileDialogDelete {
		t.Fatalf("delete dialog not opened after the resolve: %+v", rh.h.model.FileDialog)
	}
	if n := len(rh.h.model.FileDialog.DeleteEntries); n != 1 || rh.h.model.FileDialog.DeleteEntries[0].Path != kept {
		t.Fatalf("delete entries = %+v, want the kept file", rh.h.model.FileDialog.DeleteEntries)
	}
	if got := rh.h.model.Primary.UnresolvedSelectedPaths(); len(got) != 0 {
		t.Fatalf("still unresolved after the merge: %v", got)
	}
	if len(rh.started) != 0 {
		t.Fatal("the re-dispatched action stat-ed the selection again")
	}
}

func TestFileOpSelectionResolveDropsVanishedPaths(t *testing.T) {
	kept := writeOffListing(t, "willow.txt")
	gone := writeOffListing(t, "birch.txt")
	rh := newResolveHarness(t, kept, gone)
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}

	rh.dispatch(t, keymap.ActionFileDelete)
	rh.h.ApplySelectionResolve(rh.payload(t))

	if want := ui.VanishedSelectionMessage(1); len(rh.host.messages) == 0 || rh.host.messages[len(rh.host.messages)-1] != want {
		t.Fatalf("messages = %q, want %q", rh.host.messages, want)
	}
	if rh.h.model.Primary.SelectedPaths[gone] || !rh.h.model.Primary.SelectedPaths[kept] {
		t.Fatalf("selection = %v, want only the kept file", rh.h.model.Primary.SelectedPaths)
	}
	if !rh.h.model.FileDialog.Open {
		t.Fatal("the action should run on the remaining selection")
	}
}

func TestFileOpSelectionResolveDroppedWhenSelectionChanged(t *testing.T) {
	kept := writeOffListing(t, "willow.txt")
	rh := newResolveHarness(t, kept)

	rh.dispatch(t, keymap.ActionFileDelete)
	p := rh.payload(t)
	rh.h.model.Primary.RemoveSelections([]string{kept})
	rh.h.ApplySelectionResolve(p)

	if rh.h.model.FileDialog.Open || len(rh.host.messages) != 0 || len(rh.host.errors) != 0 {
		t.Fatalf("a stale result acted: dialog=%v messages=%q errors=%q", rh.h.model.FileDialog.Open, rh.host.messages, rh.host.errors)
	}
}
