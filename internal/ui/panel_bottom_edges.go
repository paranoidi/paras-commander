package ui

// These take secondSlot (the panel is drawn right/bottom), not the panel ID: panel.swap-panes and a
// forced quick-view order move a panel without changing its identity.

func panelSyncIndicatorLabel(secondSlot bool, orientation SplitOrientation) string {
	if secondSlot {
		if orientation == SplitVertical {
			return " ↑ Sync "
		}
		return " ← Sync "
	}
	if orientation == SplitVertical {
		return " Sync ↓ "
	}
	return " Sync → "
}

func panelOtherPanelIndicatorLabel(secondSlot bool, ctx PanelBottomIndicatorContext) string {
	max := ctx.EndEdgePathMaxRunes
	if max <= 0 {
		max = 12
	}
	path := PanelTitlePath(ctx.OtherPanelPath, ctx.UserHomeDir, max)
	if secondSlot {
		if ctx.SplitOrientation == SplitVertical {
			return " ↑ " + path + " "
		}
		return " ← " + path + " "
	}
	if ctx.SplitOrientation == SplitVertical {
		return " ↓ " + path + " "
	}
	return " → " + path + " "
}
