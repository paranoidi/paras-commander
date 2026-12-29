package panel

// ListingLoad is the asynchronous listing a State waits for: none, in flight, or in flight for
// longer than LoadingIndicatorDelay (slow). Path/Entries keep the old listing until it applies.
// The zero value waits for nothing.
type ListingLoad struct {
	req  *AsyncLoadRequest
	slow bool
}

// Begin starts waiting for req in place of any load before it. A slow load repeated for the same
// directory stays slow, so its indicator does not blink; one for another directory starts over.
func (l *ListingLoad) Begin(req *AsyncLoadRequest) {
	l.slow = l.slow && l.req.Loc.Equal(req.Loc)
	l.req = req
}

// MarkSlow records that req is still loading after LoadingIndicatorDelay. It reports false, and
// does nothing, when req has landed or was superseded.
func (l *ListingLoad) MarkSlow(req *AsyncLoadRequest) bool {
	if req == nil || l.req != req {
		return false
	}
	l.slow = true
	return true
}

// Finish stops waiting: the load landed, failed or was dropped.
func (l *ListingLoad) Finish() { *l = ListingLoad{} }

// Pending reports a load in flight.
func (l ListingLoad) Pending() bool { return l.req != nil }

// Slow reports a load in flight that the working indicator marks.
func (l ListingLoad) Slow() bool { return l.slow }

// Request is the request in flight, or nil.
func (l ListingLoad) Request() *AsyncLoadRequest { return l.req }

// Path is the directory being loaded, or "". The renderer finds its row in the old listing by it.
func (l ListingLoad) Path() string {
	if l.req == nil {
		return ""
	}
	return l.req.Loc.String()
}
