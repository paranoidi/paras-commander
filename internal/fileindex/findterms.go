package fileindex

import (
	"strings"
	"unicode"

	"github.com/paranoidi/fileindex/db"
)

// termGroups is a Find query's name tests: every group must hold (AND), a group holds when any
// of its terms does (OR). fileindex compiles them to SQL.
type termGroups = [][]db.NameTerm

// seg is one character of a query token; lit marks one that is quoted or escaped, so it is never
// an operator or a wildcard.
type seg struct {
	r   rune
	lit bool
}

// parseTerms reads the Terms grammar: whitespace-separated terms, "a | b" ORs the terms on either
// side (binding tighter than the space), a leading "!" negates, "^" and "$" anchor the start and
// end of the name, a term with "*" or "?" must match the whole name, double quotes (an unclosed
// one runs to the end) and "\ " make text literal, and a leading "'" is dropped. Nothing is a
// syntax error: stray operators are ignored.
func parseTerms(text string) termGroups {
	var groups termGroups
	orNext := false
	for _, tok := range tokenizeTerms(text) {
		if len(tok) == 1 && !tok[0].lit && tok[0].r == '|' {
			orNext = true
			continue
		}
		t, ok := termOf(tok)
		if !ok {
			continue
		}
		if orNext && len(groups) > 0 {
			groups[len(groups)-1] = append(groups[len(groups)-1], t)
		} else {
			groups = append(groups, []db.NameTerm{t})
		}
		orNext = false
	}
	return groups
}

// patternTerms is Pattern mode's single term: spaces and operators are plain text, a text with no
// "*" or "?" matches as a substring.
func patternTerms(text string) termGroups {
	segs := make([]seg, 0, len(text))
	for _, r := range text {
		segs = append(segs, seg{r: r})
	}
	t, ok := compileTerm(segs, false, false, false)
	if !ok {
		return nil
	}
	return termGroups{{t}}
}

func tokenizeTerms(s string) [][]seg {
	var toks [][]seg
	var cur []seg
	flush := func() {
		if len(cur) > 0 {
			toks = append(toks, cur)
			cur = nil
		}
	}
	quoted := false
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		switch r := rs[i]; {
		case quoted && r == '"':
			quoted = false
		case quoted:
			cur = append(cur, seg{r, true})
		case r == '"':
			quoted = true
		case r == '\\' && i+1 < len(rs) && rs[i+1] == ' ':
			cur = append(cur, seg{' ', true})
			i++
		case unicode.IsSpace(r):
			flush()
		default:
			cur = append(cur, seg{r: r})
		}
	}
	flush()
	return toks
}

// termOf strips a token's operators and compiles what is left.
func termOf(tok []seg) (db.NameTerm, bool) {
	is := func(i int, r rune) bool { return i >= 0 && i < len(tok) && !tok[i].lit && tok[i].r == r }
	not := is(0, '!')
	if not {
		tok = tok[1:]
	}
	if is(0, '\'') {
		tok = tok[1:]
	}
	start := is(0, '^')
	if start {
		tok = tok[1:]
	}
	end := is(len(tok)-1, '$')
	if end {
		tok = tok[:len(tok)-1]
	}
	return compileTerm(tok, start, end, not)
}

// compileTerm turns a token's characters into pieces: "*" and "?" become wildcards unless quoted
// or escaped, all else is literal text. fileindex lowers it like the stored names and matches
// without wildcards as a substring (or a prefix or suffix with the anchors), with wildcards as the
// whole name.
func compileTerm(segs []seg, start, end, not bool) (db.NameTerm, bool) {
	if len(segs) == 0 {
		return db.NameTerm{}, false
	}
	t := db.NameTerm{AnchorStart: start, AnchorEnd: end, Not: not}
	var lit strings.Builder
	flush := func() {
		if lit.Len() > 0 {
			t.Pieces = append(t.Pieces, db.Piece{Kind: db.Literal, Text: lit.String()})
			lit.Reset()
		}
	}
	for _, s := range segs {
		switch {
		case !s.lit && s.r == '*':
			flush()
			t.Pieces = append(t.Pieces, db.Piece{Kind: db.AnyRun})
		case !s.lit && s.r == '?':
			flush()
			t.Pieces = append(t.Pieces, db.Piece{Kind: db.AnyOne})
		default:
			lit.WriteRune(s.r)
		}
	}
	flush()
	return t, true
}
