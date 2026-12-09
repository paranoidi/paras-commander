package jobs

// WakePayload is posted through tcell when job channel updates should drain and repaint.
type WakePayload struct{}

// OpsWakePayload is posted when a background Operations fetch or scan has new rows, or the
// selected job's Output grew; the app repaints the jobs view, whose render refreshes the
// Operations window (RefreshOpsWindow) and the Output pane (RefreshOutput).
type OpsWakePayload struct{}
