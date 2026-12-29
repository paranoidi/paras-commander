package theme

import (
	"strings"
	"testing"
)

func isNerdFontRune(r rune) bool {
	return r >= 0xE000 && r <= 0xF8FF || r >= 0xF0000
}

// Every Nerd Font icon of the default theme needs a text for use_nerdfont_icons = false, in
// iconASCII or in the accessor of the few icons that build theirs.
func TestEveryNerdFontIconHasASCIIFallback(t *testing.T) {
	th := Default()
	ownFallback := func(key string) bool {
		switch key {
		case IconKeyDialogButtonStart, IconKeyDialogButtonEnd, // DialogButtonCaps
			IconKeyPanelTabStart, IconKeyPanelTabEnd, IconKeyPanelTabQuickView, // PanelTabCaps, IconPanelTabQuickView
			IconKeyCountFiles, IconKeyCountFolders: // EntryCountText
			return true
		}
		return strings.HasPrefix(key, IconFileIndexStateKey("")) // fileIndexStates
	}
	for key, icon := range th.Icons {
		_, ok := iconASCII[key]
		if nerd := strings.ContainsFunc(icon, isNerdFontRune); nerd && !ok && !ownFallback(key) {
			t.Errorf("icon %q (%q) has no ASCII fallback", key, icon)
		}
	}
	for key, text := range iconASCII {
		if _, ok := th.Icons[key]; !ok {
			t.Errorf("iconASCII key %q is not an icon of the default theme", key)
		}
		if strings.ContainsFunc(text, func(r rune) bool { return r > '~' }) {
			t.Errorf("fallback of %q is not ASCII: %q", key, text)
		}
	}
}

func TestIconASCIIRowMarksDiffer(t *testing.T) {
	th := Default()
	th.UseNerdfontIcons = false
	shared := []rune{th.IconFilelistJob(), th.IconPinRune(), th.IconFilelistRangeAnchor(), th.IconFilelistSelectionSubtree(), th.IconFilelistRenamed()}
	rows := map[string][]rune{
		"file list": append([]rune{
			th.IconFileIndexState("scanning"), th.IconFilelistQueued(), th.IconFilelistMove(), th.IconFilelistDelete(),
			th.IconFilelistMoveRemoving(), th.IconFilelistNew(), th.IconFilelistWorking(), th.IconFilelistOtherMatch(),
			th.IconFilelistDuplicate(), th.IconFilelistNoPermission(),
		}, shared...),
		"duplicates": append([]rune{
			th.IconDedupFullDir(), th.IconDedupHidden(), th.IconDedupPotential(), th.IconDedupLastCopy(),
			th.IconDedupRelated(), th.IconDedupRelatedWithin(), th.IconDedupKeep(),
		}, shared...),
	}
	for name, marks := range rows {
		seen := map[rune]bool{}
		for _, r := range marks {
			if r == 0 || seen[r] {
				t.Errorf("%s: mark %q is empty or used twice", name, r)
			}
			seen[r] = true
		}
	}
}
