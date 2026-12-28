package app

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"

	fi "github.com/paranoidi/paras-commander/internal/fileindex"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
)

func openManageTags(t *testing.T, a *App, screen tcell.Screen) *dialog.IndexTagManageDialogState {
	t.Helper()
	a.dispatch(keymap.ActionFileIndexManageTags)
	drainInterruptEventsUntil(t, a, screen, 3*time.Second, func() bool { return a.model.IndexTagManageDialog.Open })
	return &a.model.IndexTagManageDialog
}

func tagCounts(t *testing.T, a *App) []fi.TagCount {
	t.Helper()
	tags, err := a.fileIndex.TagCounts()
	if err != nil {
		t.Fatal(err)
	}
	return tags
}

func wantOnScreen(t *testing.T, a *App, texts ...string) {
	t.Helper()
	a.render()
	got := screenText(a)
	for _, s := range texts {
		if !strings.Contains(got, s) {
			t.Errorf("screen lacks %q:\n%s", s, got)
		}
	}
}

func TestManageTagsRenameMovesPanelsAndTabs(t *testing.T) {
	a, screen := tagViewApp(t)
	tvTag(t, a, []string{"harvest"}, "/orchard/notes.txt")
	id := a.focusedPanelID()
	tvGoTo(t, a, screen, tvList)
	tvSelect(t, a, tvOrchN)
	a.selectTab(id, 2)
	tvGoTo(t, a, screen, "fileindex(beach&harvest):///orchard")

	st := openManageTags(t, a, screen)
	checkDialogInvariants(t, a)
	wantOnScreen(t, a, "Manage tags", "Files", "Dirs", "beach", "harvest")
	if st.Rows[0] != (dialog.IndexTagRow{Name: "beach", Files: 2, Dirs: 2}) {
		t.Fatalf("row = %+v", st.Rows[0])
	}

	typeTags(a, "hv") // type-to-jump
	if st.Current().Name != "harvest" {
		t.Fatalf("jump landed on %q", st.Current().Name)
	}
	tvKey(a, tcell.KeyEsc)
	if !st.Open || st.JumpQuery != "" {
		t.Fatal("Esc should clear the jump text first")
	}
	tvKey(a, tcell.KeyHome)
	tvKey(a, tcell.KeyEnter)
	checkDialogInvariants(t, a)
	wantOnScreen(t, a, "Tag: beach", "On 2 files and 2 directories.", "Rename", "Delete", "Back")
	tvKey(a, tcell.KeyEsc)
	if !st.Open || st.Mode != dialog.IndexTagManageList || st.Current().Name != "beach" {
		t.Fatal("Esc in the actions should go back to the list, on the same tag")
	}
	tvKey(a, tcell.KeyEnter)
	tvKey(a, tcell.KeyEnter)
	checkDialogInvariants(t, a)
	if st.Mode != dialog.IndexTagManageRename || st.Input != "beach" {
		t.Fatalf("Enter: mode %v input %q, want the rename prompt with the name", st.Mode, st.Input)
	}
	before := tagCounts(t, a)
	for _, bad := range []string{"harvest", "", "two words", "a,b"} {
		st.Input, st.InputCursor = bad, 0
		tvKey(a, tcell.KeyEnter)
		if !st.Open || st.Mode != dialog.IndexTagManageRename || a.model.Message == "" {
			t.Fatalf("name %q should be refused with a warning", bad)
		}
	}
	if after := tagCounts(t, a); !slices.Equal(before, after) {
		t.Fatalf("refused names changed the tags: %v", after)
	}
	st.Input, st.InputCursor = "seaside", 0
	tvKey(a, tcell.KeyEnter)
	tvWaitMessage(t, a, screen, "Renamed tag beach to seaside")
	tvWait(t, a, screen, "fileindex(harvest&seaside):///orchard")
	want := []fi.TagCount{{Name: "harvest", Files: 1}, {Name: "seaside", Files: 2, Dirs: 2}}
	if got := tagCounts(t, a); !slices.Equal(got, want) {
		t.Fatalf("tags = %v, want %v", got, want)
	}
	if !st.Open || st.Current().Name != "seaside" {
		t.Fatalf("open %v on %q, want the list on the renamed tag", st.Open, st.Current().Name)
	}
	tvKey(a, tcell.KeyEsc)
	if st.Open {
		t.Fatal("Esc should close the list")
	}

	a.selectTab(id, 1)
	tvWait(t, a, screen, "fileindex@(seaside):///")
	if got := tvCursor(t, a); got != "fileindex@(seaside):///orchard/notes.txt" {
		t.Fatalf("cursor = %s, want it kept", got)
	}
}

func TestManageTagsDeleteAsksWithTheCounts(t *testing.T) {
	a, screen := tagViewApp(t)
	st := openManageTags(t, a, screen)
	tvKey(a, tcell.KeyEnter)
	typeTags(a, "d")
	checkDialogInvariants(t, a)
	wantOnScreen(t, a, "Delete tag beach?", "On 2 files and 2 directories.")
	if st.Focus != dialog.IndexTagManageNo {
		t.Fatalf("focus = %q, want No", st.Focus)
	}
	typeTags(a, "y") // a stray letter does not answer
	tvKey(a, tcell.KeyEnter)
	if !st.Open || st.Mode != dialog.IndexTagManageActions || len(tagCounts(t, a)) != 1 {
		t.Fatal("No should go back to the actions and keep the tag")
	}
	typeTags(a, "d")
	a.handleKey(altKey('y'))
	tvWaitMessage(t, a, screen, "Deleted tag beach from 4 entries")
	if st.Open || len(tagCounts(t, a)) != 0 {
		t.Fatal("deleting the last tag should close the dialog")
	}
	a.dispatch(keymap.ActionFileIndexManageTags)
	tvWaitMessage(t, a, screen, "No tags yet")
}

// A result landing while a prompt is open for a tag that is gone must not leave the prompt
// answering for another tag.
func TestManageTagsPromptClosesWhenItsTagIsGone(t *testing.T) {
	a, screen := tagViewApp(t)
	tvTag(t, a, []string{"harvest"}, "/orchard/notes.txt")
	st := openManageTags(t, a, screen)
	st.StartDelete()
	if _, err := a.fileIndex.DeleteTag("beach"); err != nil {
		t.Fatal(err)
	}
	if err := a.fileIndex.RenameTag("harvest", "beach"); err != nil {
		t.Fatal(err)
	}
	if err := a.fileIndex.RenameTag("beach", "clover"); err != nil {
		t.Fatal(err)
	}
	a.fileindexCtrl.ManageTagsOK() // beach is gone by now
	drainInterruptEventsUntil(t, a, screen, 3*time.Second, func() bool { return st.Current().Name == "clover" })
	if st.Mode != dialog.IndexTagManageList || a.model.MessageUrgency == ui.MessageUrgencySuccess {
		t.Fatal("deleting a tag that is gone should report an error over the list")
	}
}

func TestManageTagsLongListScrolls(t *testing.T) {
	a, screen := tagViewApp(t)
	var names []string
	for _, x := range "abcdefghijklmnopqrstuvwxyz" {
		names = append(names, "orchard-"+string(x)+strings.Repeat("-lantern", 20))
	}
	tvTag(t, a, names, "/orchard/notes.txt")
	st := openManageTags(t, a, screen)
	tvKey(a, tcell.KeyEnd)
	checkDialogInvariants(t, a)
	if st.Cursor != len(names) || st.Offset == 0 {
		t.Fatalf("End: cursor %d offset %d, want the last row scrolled into view", st.Cursor, st.Offset)
	}
	wantOnScreen(t, a, "Files", "Dirs", "orchard-z")
	if _, ok := dlg.Place(80, 24, a.fileindexCtrl.ManageTagsSpec()); !ok {
		t.Fatal("does not fit 80x24")
	}
}
