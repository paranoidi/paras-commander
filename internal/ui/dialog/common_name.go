package dialog

import (
	"path/filepath"
	"strings"
	"unicode"
)

const (
	minExtractedCommonNameRunes = 2
	// maxStrippedExtBytes bounds what counts as a file extension (dot included),
	// so "name.mkv" loses ".mkv" but "alpha.beta-gamma" keeps its last word.
	maxStrippedExtBytes = 5
)

type nameToken struct {
	word       string // lower-cased, for comparison
	start, end int    // byte offsets of the word in the original name
}

// ExtractLongestCommonName returns the longest run of whole words shared by all
// names, compared case-insensitively and regardless of which separators sit
// between the words. The result is cut from the first name, keeping its case
// and separators. File extensions are ignored. Requires at least two names.
func ExtractLongestCommonName(names []string) string {
	if len(names) < 2 {
		return ""
	}
	toks := make([][]nameToken, len(names))
	for i, name := range names {
		toks[i] = tokenizeName(stripNameExt(name))
	}
	first := names[0]
	best := ""
	bestAtStart := false
	for i := range toks[0] {
		for j := i + 1; j <= len(toks[0]); j++ {
			run := toks[0][i:j]
			atStart, ok := runInAll(toks[1:], run)
			if !ok {
				break // a longer run from i cannot match either
			}
			start := run[0].start
			if i == 0 && atStart && strings.Trim(first[:start], ".") == "" {
				start = 0 // keep the leading dot of a hidden name
			}
			got := first[start:run[len(run)-1].end]
			atStart = atStart && i == 0
			n, bestN := len([]rune(got)), len([]rune(best))
			if n > bestN || (n == bestN && atStart && !bestAtStart) {
				best, bestAtStart = got, atStart
			}
		}
	}
	if len([]rune(best)) < minExtractedCommonNameRunes {
		return ""
	}
	return best
}

// runInAll reports whether every token list contains run, and whether it sits
// at the start of each of them.
func runInAll(lists [][]nameToken, run []nameToken) (atStart, ok bool) {
	atStart = true
	for _, list := range lists {
		at := indexRun(list, run)
		if at < 0 {
			return false, false
		}
		atStart = atStart && at == 0
	}
	return atStart, true
}

func indexRun(list, run []nameToken) int {
outer:
	for k := 0; k+len(run) <= len(list); k++ {
		for m := range run {
			if list[k+m].word != run[m].word {
				continue outer
			}
		}
		return k
	}
	return -1
}

func stripNameExt(name string) string {
	ext := filepath.Ext(name)
	if ext == name || len(ext) < 2 || len(ext) > maxStrippedExtBytes || !strings.ContainsFunc(ext, unicode.IsLetter) {
		return name
	}
	return strings.TrimSuffix(name, ext)
}

func tokenizeName(name string) []nameToken {
	var toks []nameToken
	start := -1
	for i, r := range name {
		if isCommonNameSeparator(r) {
			if start >= 0 {
				toks = append(toks, nameToken{word: strings.ToLower(name[start:i]), start: start, end: i})
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		toks = append(toks, nameToken{word: strings.ToLower(name[start:]), start: start, end: len(name)})
	}
	return toks
}

func isCommonNameSeparator(r rune) bool {
	switch r {
	case '-', '_', '.', ',', '[', ']', '(', ')', '{', '}':
		return true
	default:
		return unicode.IsSpace(r) || unicode.Is(unicode.Pd, r)
	}
}
