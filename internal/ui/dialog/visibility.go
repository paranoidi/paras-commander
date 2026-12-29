package dialog

// Visibility is where a dialog that can hide with its state kept stands (Find, Find in index and
// the file-list picker). The zero value is closed. Hiding never stops the dialog's background work.
type Visibility int

const (
	VisClosed Visibility = iota
	// VisOpen is on screen.
	VisOpen
	// VisParked is hidden by its opener key, which shows it again.
	VisParked
	// VisBehindViewer is hidden behind the fullscreen viewer it opened; closing the viewer shows it.
	VisBehindViewer
)

// Open reports that the dialog is on screen and takes the keys.
func (v Visibility) Open() bool { return v == VisOpen }

// Hidden reports that the dialog exists off screen: its updates need no repaint.
func (v Visibility) Hidden() bool { return v == VisParked || v == VisBehindViewer }

// Live reports that the dialog exists, on screen or hidden: background results still apply to it.
func (v Visibility) Live() bool { return v != VisClosed }

// ViewBehind hides the dialog while open runs the fullscreen viewer over it, and shows it again at
// once when the viewer fails to open.
func (v *Visibility) ViewBehind(open func() error) error {
	*v = VisBehindViewer
	err := open()
	if err != nil {
		*v = VisOpen
	}
	return err
}

// ViewerClosed shows a dialog that was hidden behind the viewer again and reports whether it was.
func (v *Visibility) ViewerClosed() bool {
	if *v != VisBehindViewer {
		return false
	}
	*v = VisOpen
	return true
}
