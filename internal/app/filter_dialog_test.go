package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
)

// typeRunes feeds each rune of s through handleKey as a plain (unmodified) rune key.
func typeRunes(t *testing.T, app *App, s string) {
	t.Helper()
	for _, r := range s {
		if quit, _ := app.handleKey(tcell.NewEventKey(tcell.KeyRune, string(r), tcell.ModNone)); quit {
			t.Fatalf("handleKey(%q) quit", r)
		}
	}
}

func TestFilterDialogMAltFOpensAndNarrows(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "walnut.txt"))
	writeFile(t, filepath.Join(dir, "sesame.txt"))
	if err := os.Mkdir(filepath.Join(dir, "walnutdir"), 0o755); err != nil {
		t.Fatal(err)
	}

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)

	if got := app.focusedPanel().VisibleEntryCount(); got != 3 {
		t.Fatalf("initial VisibleEntryCount = %d, want 3", got)
	}

	if quit, _ := app.handleKey(tcell.NewEventKey(tcell.KeyRune, "f", tcell.ModAlt)); quit {
		t.Fatal("M-f handleKey quit = true")
	}
	if !app.model.FilterDialog.Open {
		t.Fatal("expected Filter dialog open after M-f")
	}
	if app.model.FilterDialog.Focus != dialog.PatternInput {
		t.Fatalf("Focus = %q, want the pattern input", app.model.FilterDialog.Focus)
	}

	typeRunes(t, app, "walnut*")
	if quit, _ := app.handleKey(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone)); quit {
		t.Fatal("Enter handleKey quit = true")
	}
	if app.model.FilterDialog.Open {
		t.Fatal("expected Filter dialog closed after confirm")
	}

	p := app.focusedPanel()
	if got := p.VisibleEntryCount(); got != 2 {
		t.Fatalf("VisibleEntryCount after filter = %d, want 2", got)
	}
	if p.ActiveEntryFilter == nil || p.ActiveEntryFilter.Label != "Filter: walnut*" {
		t.Fatalf("ActiveEntryFilter = %+v, want label %q", p.ActiveEntryFilter, "Filter: walnut*")
	}

	// Reopening shows the active filter's settings; the Clear button removes it.
	if quit, _ := app.handleKey(tcell.NewEventKey(tcell.KeyRune, "f", tcell.ModAlt)); quit {
		t.Fatal("M-f handleKey quit = true")
	}
	if !app.model.FilterDialog.Open || app.model.FilterDialog.Text != "walnut*" || app.model.FilterDialog.PrefillPending {
		t.Fatalf("reopened dialog = %+v, want the active filter's pattern", app.model.FilterDialog)
	}
	app.model.FilterDialog.Focus = dialog.PatternClearButton
	if quit, _ := app.handleKey(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone)); quit {
		t.Fatal("Enter handleKey quit = true")
	}
	if app.model.FilterDialog.Open {
		t.Fatal("expected Filter dialog closed after Clear")
	}
	if app.focusedPanel().ActiveEntryFilter != nil {
		t.Fatalf("expected filter cleared, got %+v", app.focusedPanel().ActiveEntryFilter)
	}
	if got := app.focusedPanel().VisibleEntryCount(); got != 3 {
		t.Fatalf("VisibleEntryCount after clear = %d, want 3", got)
	}
}

func TestFilterDialogOnlyMetaColumnsMatchesMetaValue(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "walnut.txt"))
	writeFile(t, filepath.Join(dir, "sesame.txt"))
	writeFile(t, filepath.Join(dir, "gravel.txt"))

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)

	// A meta column is active on the panel, with a value only gravel.txt carries — its basename
	// doesn't contain the pattern used below, so a match proves the meta value was consulted.
	app.model.MetaResults[app.model.ActivePanel] = []ui.MetaColumnState{{
		EntryName:   "tag",
		ColumnTitle: "Tag",
		Results:     map[string]string{filepath.Join(dir, "gravel.txt"): "harbor light"},
	}}

	if quit, _ := app.handleKey(tcell.NewEventKey(tcell.KeyRune, "f", tcell.ModAlt)); quit {
		t.Fatal("M-f handleKey quit = true")
	}
	if !app.model.FilterDialog.Open {
		t.Fatal("expected Filter dialog open after M-f")
	}
	if app.model.FilterDialog.MetaColumnCount != 1 {
		t.Fatalf("MetaColumnCount = %d, want 1", app.model.FilterDialog.MetaColumnCount)
	}
	if !app.model.FilterDialog.IncludeMetaColumns {
		t.Fatal("expected IncludeMetaColumns checked by default when meta columns are active")
	}

	// Alt+N (Only meta columns) mid-typing keeps focus on the Pattern field.
	typeRunes(t, app, "*harbor")
	if quit, _ := app.handleKey(tcell.NewEventKey(tcell.KeyRune, "n", tcell.ModAlt)); quit {
		t.Fatal("M-N handleKey quit = true")
	}
	if app.model.FilterDialog.Focus != dialog.PatternInput {
		t.Fatalf("Focus after M-N = %q, want the pattern input", app.model.FilterDialog.Focus)
	}
	typeRunes(t, app, "*")
	if !app.model.FilterDialog.OnlyMetaColumns || !app.model.FilterDialog.IncludeMetaColumns {
		t.Fatalf("expected Only+Include meta columns set, got %+v", app.model.FilterDialog)
	}

	if quit, _ := app.handleKey(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone)); quit {
		t.Fatal("Enter handleKey quit = true")
	}
	if app.model.FilterDialog.Open {
		t.Fatal("expected Filter dialog closed after confirm")
	}

	p := app.focusedPanel()
	if got := p.VisibleEntryCount(); got != 1 {
		t.Fatalf("VisibleEntryCount after meta filter = %d, want 1", got)
	}
	entry, _, ok := p.VisibleEntry(0)
	if !ok || entry.Name != "gravel.txt" {
		t.Fatalf("VisibleEntry(0) = %+v, ok=%v, want gravel.txt", entry, ok)
	}
	if p.ActiveEntryFilter == nil || p.ActiveEntryFilter.ID != panel.PatternMetaFilterID {
		t.Fatalf("ActiveEntryFilter.ID = %+v, want %q", p.ActiveEntryFilter, panel.PatternMetaFilterID)
	}
}

func TestFilterDialogScopeLettersAltLSelectsSimple(t *testing.T) {
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, t.TempDir())
	app.handleKey(tcell.NewEventKey(tcell.KeyRune, "f", tcell.ModAlt))
	fd := &app.model.FilterDialog
	if fd.Scope != panel.ScopeBoth {
		t.Fatalf("scope at open = %v, want Both", fd.Scope)
	}
	for _, step := range []struct {
		key  rune
		want panel.PatternScope
	}{{'d', panel.ScopeDirs}, {'h', panel.ScopeBoth}, {'i', panel.ScopeFiles}} {
		app.handleKey(tcell.NewEventKey(tcell.KeyRune, string(step.key), tcell.ModAlt))
		if fd.Scope != step.want {
			t.Fatalf("Alt+%c scope = %v, want %v", step.key, fd.Scope, step.want)
		}
	}
	// Alt+Y is not a pattern dialog letter: the scope stays.
	app.handleKey(tcell.NewEventKey(tcell.KeyRune, "y", tcell.ModAlt))
	if fd.Scope != panel.ScopeFiles {
		t.Fatalf("Alt+Y scope = %v, want Files unchanged", fd.Scope)
	}
	app.handleKey(tcell.NewEventKey(tcell.KeyRune, "l", tcell.ModAlt))
	if fd.PatternMode != panel.GroupPatternSimple {
		t.Fatalf("Alt+L mode = %v, want simple", fd.PatternMode)
	}
}
