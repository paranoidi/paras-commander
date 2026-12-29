package previewpanel

import "strings"

// Holdable reports whether st has displayable body content worth keeping while loading.
func (st State) Holdable() bool {
	if !st.Open || st.Phase != PhaseDone {
		return false
	}
	return !st.Failed() && st.drawableBody()
}

// Failed reports whether the body is an error about reading st.Path. A notice in a panel
// column, such as "not a text file", has no Path. The next file must not show the error under its own name while it loads.
func (st State) Failed() bool {
	return st.Path != "" && strings.TrimSpace(st.ErrorMsg) != ""
}

func (st State) drawableBody() bool {
	if st.ImagePayload != "" {
		return true
	}
	if st.Source == SourceInternalHighlighted && len(st.HighlightedCells) > 0 {
		return true
	}
	if strings.TrimSpace(st.CombinedText) != "" {
		return true
	}
	if strings.TrimSpace(st.ErrorMsg) != "" {
		return true
	}
	return st.ExitCode != 0 && strings.TrimSpace(st.Path) != ""
}

// DrawWarmCandidate is true when the wrap layout should be precomputed for drawing.
func (st State) DrawWarmCandidate() bool {
	if !st.Open {
		return false
	}
	if st.BodyHeld {
		return st.drawableBody()
	}
	if st.Phase != PhaseDone || strings.TrimSpace(st.ErrorMsg) != "" {
		return false
	}
	if st.Source == SourceInternalHighlighted {
		return len(st.HighlightedCells) > 0
	}
	if strings.TrimSpace(st.CombinedText) == "" && st.ExitCode == 0 {
		return false
	}
	return true
}

// MergeDrawWithHold builds a draw snapshot that keeps the previous body while live is loading.
func MergeDrawWithHold(live, hold State) State {
	if !live.Open {
		return live
	}
	if live.Phase != PhasePending && live.Phase != PhaseRunning {
		return live
	}
	if !hold.Holdable() {
		return live
	}
	out := live
	out.Source = hold.Source
	out.CombinedText = hold.CombinedText
	out.HighlightedCells = hold.HighlightedCells
	out.GutterWidth = hold.GutterWidth
	out.ErrorMsg = hold.ErrorMsg
	out.ExitCode = hold.ExitCode
	out.ImagePayload = hold.ImagePayload
	out.ImagePxW = hold.ImagePxW
	out.ImagePxH = hold.ImagePxH
	out.ImageProtocol = hold.ImageProtocol
	out.ImageUnicodePlaceholder = hold.ImageUnicodePlaceholder
	out.ImageInTmux = hold.ImageInTmux
	out.ImageCapabilityUncertain = hold.ImageCapabilityUncertain
	out.ImageFirst = hold.ImageFirst
	out.WrapCacheSnapshot(hold)
	out.BodyHeld = true
	return out
}
