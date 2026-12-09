package keymap

import "testing"

func TestMenuBindingLabelPreferFunctionKeys(t *testing.T) {
	t.Cleanup(func() { SetPreferFunctionKeys(true) })
	m, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		action  string
		on, off string
	}{
		{ActionCopy, "F5", "C-c"},
		{ActionFileRename, "S-F6", "C-r"},
		{ActionAppShowHelp, "F1", "?"},
		{ActionAppQuit, "F10", "C-M-q"},
	} {
		SetPreferFunctionKeys(true)
		if got := m.MenuBindingLabel(tc.action); got != tc.on {
			t.Errorf("%s on: %q, want %q", tc.action, got, tc.on)
		}
		SetPreferFunctionKeys(false)
		if got := m.MenuBindingLabel(tc.action); got != tc.off {
			t.Errorf("%s off: %q, want %q", tc.action, got, tc.off)
		}
	}
}

func TestMenuBindingLabelPreferFunctionKeysKeepsFKeyWithoutAlternative(t *testing.T) {
	SetPreferFunctionKeys(false)
	t.Cleanup(func() { SetPreferFunctionKeys(true) })
	spec := ActionSpec{PreferredKey: "F5"}
	if got := menuBindingLabelPick("x.none", spec, true, []string{"F5", "S-F5"}); got != "F5" {
		t.Errorf("got %q, want F5", got)
	}
}
