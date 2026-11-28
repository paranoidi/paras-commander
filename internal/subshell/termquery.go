package subshell

// termQuery is a terminal query a shell blocks on until it is answered (fish >= 4.0 waits for
// the Primary Device Attributes reply after every batch of queries it sends).
type termQuery int

const (
	queryDA1 termQuery = iota + 1 // CSI c / CSI 0 c
	queryCPR                      // CSI 6 n
)

// da1Reply identifies the emulator as a VT220. Shells only use it as the "all queries
// answered" barrier: queries left unanswered before it count as unsupported features.
const da1Reply = "\x1b[?62c"

// maxQueryLen bounds the CSI bytes carried between reads; longer CSIs are no query we answer.
const maxQueryLen = 16

// queryScanner finds termQuery sequences in a PTY output stream, across read boundaries.
// The zero value is ready; one goroutine at a time.
type queryScanner struct {
	csi []byte // the CSI in progress, starting with ESC; empty outside one
}

// scan calls found for each query in p, with end the offset in p just past the query.
func (q *queryScanner) scan(p []byte, found func(end int, query termQuery)) {
	for i, b := range p {
		switch {
		case b == 0x1b:
			q.csi = append(q.csi[:0], b)
		case len(q.csi) == 0:
		case len(q.csi) == 1 && b != '[', len(q.csi) >= maxQueryLen:
			q.csi = q.csi[:0]
		default:
			q.csi = append(q.csi, b)
			if len(q.csi) > 2 && b >= 0x40 && b <= 0x7e { // final byte
				if query := parseQuery(string(q.csi[2:])); query != 0 {
					found(i+1, query)
				}
				q.csi = q.csi[:0]
			}
		}
	}
}

// parseQuery maps the CSI body (parameters plus final byte) to the query it is, else 0.
func parseQuery(body string) termQuery {
	switch body {
	case "c", "0c":
		return queryDA1
	case "6n":
		return queryCPR
	}
	return 0
}
