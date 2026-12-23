package dialog

import (
	"strings"
	"unicode"
)

const minExtractedCommonNameRunes = 2

type nameToken struct {
	word       string // lower-cased, for comparison
	start, end int    // byte offsets of the word in the original name
}

// ExtractLongestCommonName returns the longest run of whole words that every
// name starts with, compared case-insensitively and regardless of which
// separators sit between the words. The result is cut from the start of the
// first name, keeping its case and separators. Callers pass names without file
// extensions. Requires at least two names.
func ExtractLongestCommonName(names []string) string {
	if len(names) < 2 {
		return ""
	}
	first := names[0]
	common := tokenizeName(first)
	for _, name := range names[1:] {
		toks := tokenizeName(name)
		n := 0
		for n < len(common) && n < len(toks) && common[n].word == toks[n].word {
			n++
		}
		common = common[:n]
	}
	if len(common) == 0 {
		return ""
	}
	end := common[len(common)-1].end
	// Keep brackets closed right after the last word: "[group] one" gives "[group]".
	rest := first[end:]
	end += len(rest) - len(strings.TrimLeft(rest, ")]}"))
	got := strings.TrimSpace(first[:end])
	if len([]rune(got)) < minExtractedCommonNameRunes {
		return ""
	}
	return got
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
