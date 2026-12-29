package ui

import (
	"reflect"
	"strings"
	"testing"

	"github.com/paranoidi/paras-commander/internal/ui/dialog"
)

// Every dialog state held by Model must be known to OpenDialog, so a new dialog cannot be left out
// of the "is a dialog open" guards.
func TestOpenDialogCoversEveryDialogState(t *testing.T) {
	t.Parallel()
	// Views and inline pickers with an Open field that are not dialogs.
	notDialogs := map[string]bool{
		"Menu": true, "FilePreviewThemePicker": true,
		"FilePreview": true, "FullscreenFilePreview": true, "CarouselFilePreview": true,
		"FilePreviewDraw": true, "FullscreenFilePreviewDraw": true, "CarouselFilePreviewDraw": true,
		"CopiesView": true,
	}
	views := map[string]ViewMode{
		"CompareMergeDialog": ViewCompare, "CompareFilterDialog": ViewCompare, "JobsResultFilterDialog": ViewJobs,
	}
	seen := map[DialogID]string{}
	typ := reflect.TypeOf(Model{})
	for i := range typ.NumField() {
		f := typ.Field(i)
		if f.Type.Kind() != reflect.Struct || notDialogs[f.Name] {
			continue
		}
		var m Model
		state := reflect.ValueOf(&m).Elem().Field(i)
		if open := state.FieldByName("Open"); open.IsValid() && open.Kind() == reflect.Bool {
			open.SetBool(true)
		} else if vis := state.FieldByName("Vis"); vis.IsValid() {
			vis.Set(reflect.ValueOf(dialog.VisOpen))
		} else {
			if strings.HasSuffix(f.Name, "Dialog") {
				t.Errorf("%s has no Open or Vis field", f.Name)
			}
			continue
		}
		m.ViewMode = views[f.Name]
		id := m.OpenDialog()
		if id == DialogNone || !m.ModalDialogOpen() {
			t.Errorf("%s open is not reported by OpenDialog", f.Name)
			continue
		}
		if prev, dup := seen[id]; dup {
			t.Errorf("%s and %s share a DialogID", f.Name, prev)
		}
		seen[id] = f.Name
	}
	if want := int(DialogJobsResultFilter); len(seen) != want {
		t.Errorf("Model fields cover %d dialog IDs, want %d", len(seen), want)
	}
}

func TestPanelsChromeBlockedExceptions(t *testing.T) {
	t.Parallel()
	var m Model
	m.LeaderMenu.Open = true
	if m.PanelsChromeBlocked() || !m.ModalDialogOpen() {
		t.Error("the leader menu alone is a dialog that leaves the panel chrome alone")
	}
	m.FindDialog.Vis = dialog.VisOpen
	if !m.PanelsChromeBlocked() {
		t.Error("a leader menu over a dialog keeps the blocked chrome")
	}
	m = Model{ViewMode: ViewCompare}
	m.CompareFilterDialog.Open = true
	if m.PanelsChromeBlocked() {
		t.Error("the compare category dialog dims its own sides")
	}
}
