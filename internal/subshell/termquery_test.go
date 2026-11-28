package subshell

import (
	"reflect"
	"testing"
)

func TestQueryScannerFindsQueriesAcrossReads(t *testing.T) {
	type hit struct {
		chunk, end int
		query      termQuery
	}
	chunks := []string{
		"prompt\x1b[?u\x1b[>0q\x1b[0c", // fish startup batch: only DA1 is answered
		"lantern\x1b[6",                // CPR split across reads
		"n\x1b[c\x1b[>c\x1b[31mx\x1b",  // DA1 short form; DA2 and SGR ignored
		"[0c",
	}
	var got []hit
	var s queryScanner
	for i, c := range chunks {
		s.scan([]byte(c), func(end int, q termQuery) { got = append(got, hit{i, end, q}) })
	}
	want := []hit{{0, 19, queryDA1}, {2, 1, queryCPR}, {2, 4, queryDA1}, {3, 3, queryDA1}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
