package ops

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/paranoidi/paras-commander/internal/fschange"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/search"
)

// MassRenameMode selects literal vs regexp basename transform.
type MassRenameMode int

const (
	// MassRenameModeSimple replaces all occurrences of Find in each basename with Replace.
	MassRenameModeSimple MassRenameMode = iota
	// MassRenameModeRegex applies regexp.ReplaceAllString(Find as pattern, Replace as template).
	MassRenameModeRegex
)

// MassRenameRow is one source file and its computed new basename after transform.
type MassRenameRow struct {
	SourcePath string
	OldBase    string
	NewBase    string
	IsDir      bool
	// NoExt marks a directory or a symlink to one: Ignore extension leaves its name whole.
	NoExt bool
}

// NewPath is the row's destination: NewBase in SourcePath's directory.
func (r MassRenameRow) NewPath() string {
	return filepath.Join(filepath.Dir(r.SourcePath), r.NewBase)
}

// massRenameSplitExt splits base into stem and extension (filepath.Ext). Directories (noExt) and
// names whose stem would be empty (dotfiles) have no extension.
func massRenameSplitExt(base string, noExt bool) (stem, ext string) {
	if noExt {
		return base, ""
	}
	ext = filepath.Ext(base)
	if ext == base {
		return base, ""
	}
	return base[:len(base)-len(ext)], ext
}

// MassRenameMatchBase returns the part of the row's old basename that find/replace operates on:
// the stem when ignoreExt is set, otherwise the whole basename.
func MassRenameMatchBase(r MassRenameRow, ignoreExt bool) string {
	if !ignoreExt {
		return r.OldBase
	}
	stem, _ := massRenameSplitExt(r.OldBase, r.NoExt)
	return stem
}

// MassRenameIgnoredExtRange returns the rune range of the extension (including the dot) in
// r.OldBase that find/replace cannot see when ignoreExt is set. Empty when ignoreExt is off or
// the name has no extension (directories, dotfiles).
func MassRenameIgnoredExtRange(r MassRenameRow, ignoreExt bool) search.Range {
	if !ignoreExt {
		return search.Range{}
	}
	stem, ext := massRenameSplitExt(r.OldBase, r.NoExt)
	if ext == "" {
		return search.Range{}
	}
	n := utf8.RuneCountInString(stem)
	return search.Range{Start: n, End: n + utf8.RuneCountInString(ext)}
}

func resolveEntryPath(entry localfs.Entry, panelPath string) string {
	p := entry.Path
	if !filepath.IsAbs(p) {
		p = filepath.Join(panelPath, p)
	}
	return filepath.Clean(p)
}

// massRenameBuildRows resolves entry paths and applies transform to each basename, optionally
// stripping leading/trailing Unicode spaces from the result. Shared by MassRenameCompute and
// MassRenameComputeCapitalize. panelPath is used to resolve non-absolute entry paths (same as
// PlanRename). Rows with NewBase == OldBase are no-ops (still listed for preview).
func massRenameBuildRows(entries []localfs.Entry, panelPath string, stripSpaces, ignoreExt bool, transform func(oldBase string) (string, error)) ([]MassRenameRow, error) {
	if len(entries) == 0 {
		return nil, &Error{Op: "mass-rename", Text: "no files to rename"}
	}
	out := make([]MassRenameRow, 0, len(entries))
	for _, e := range entries {
		src := resolveEntryPath(e, panelPath)
		oldBase := filepath.Base(src)
		isDir := e.Type == localfs.EntryDirectory
		// A symlink to a directory is stat-ed here, like the per-row Lstat in validation.
		noExt := localfs.Entry{Type: e.Type, Path: src}.ResolvesToDir()
		row := MassRenameRow{SourcePath: src, OldBase: oldBase, IsDir: isDir, NoExt: noExt}
		nb, err := transform(MassRenameMatchBase(row, ignoreExt))
		if err != nil {
			return nil, err
		}
		if ignoreExt {
			_, ext := massRenameSplitExt(oldBase, noExt)
			nb += ext
		}
		if stripSpaces {
			nb = strings.TrimSpace(nb)
		}
		row.NewBase = nb
		out = append(out, row)
	}
	return out, nil
}

// MassRenameCompute applies find/replace to each entry basename and returns one row per entry.
// In simple mode, an empty find string leaves each basename unchanged (before optional strip).
// In regex mode, a nil regexp leaves each basename unchanged (caller omits compile for an empty pattern).
// When stripSpaces is true, leading/trailing Unicode spaces are trimmed from NewBase.
// When ignoreExt is true, only the stem (basename without extension) is transformed.
// Rows with NewBase == OldBase are no-ops (still listed for preview).
// panelPath is used to resolve non-absolute entry paths (same as PlanRename).
func MassRenameCompute(entries []localfs.Entry, panelPath string, mode MassRenameMode, find, replace string, caseFold, stripSpaces, ignoreExt bool, rx *regexp.Regexp) ([]MassRenameRow, error) {
	return massRenameBuildRows(entries, panelPath, stripSpaces, ignoreExt, func(oldBase string) (string, error) {
		return massRenameTransformBase(mode, oldBase, find, replace, caseFold, rx)
	})
}

// MassRenameComputeCapitalize applies the Capitalize transform (massRenameCapitalize) to each
// entry basename and returns one row per entry. When stripSpaces is true, leading/trailing
// Unicode spaces are trimmed from NewBase. panelPath is used to resolve non-absolute entry paths.
func MassRenameComputeCapitalize(entries []localfs.Entry, panelPath string, eachWord, punctSep, stripSpaces, ignoreExt bool) ([]MassRenameRow, error) {
	return massRenameBuildRows(entries, panelPath, stripSpaces, ignoreExt, func(oldBase string) (string, error) {
		return massRenameCapitalize(oldBase, eachWord, punctSep), nil
	})
}

// massRenameIsWordSep reports whether r is a word-boundary character for the Capitalize
// transform. Unicode whitespace and '-' always separate words; ',', '.', and '_' also do
// when punctSep is true.
func massRenameIsWordSep(r rune, punctSep bool) bool {
	if unicode.IsSpace(r) || r == '-' {
		return true
	}
	if punctSep && (r == ',' || r == '.' || r == '_') {
		return true
	}
	return false
}

// massRenameCapitalize uppercases the first letter of each word (eachWord) or just the first
// character of the whole basename when it is a letter (default). Separator runes (massRenameIsWordSep) are never
// touched, and no rune is ever lowercased.
func massRenameCapitalize(oldBase string, eachWord, punctSep bool) string {
	runes := []rune(oldBase)
	if len(runes) == 0 {
		return oldBase
	}
	if eachWord {
		prevSep := true
		for i, r := range runes {
			isSep := massRenameIsWordSep(r, punctSep)
			if !isSep && (i == 0 || prevSep) {
				runes[i] = unicode.ToUpper(r)
			}
			prevSep = isSep
		}
		return string(runes)
	}
	if unicode.IsLetter(runes[0]) {
		runes[0] = unicode.ToUpper(runes[0])
	}
	return string(runes)
}

func massRenameTransformBase(mode MassRenameMode, oldBase, find, replace string, caseFold bool, rx *regexp.Regexp) (string, error) {
	switch mode {
	case MassRenameModeSimple:
		if find == "" {
			return oldBase, nil
		}
		if caseFold {
			return replaceAllFold(oldBase, find, replace), nil
		}
		return strings.ReplaceAll(oldBase, find, replace), nil
	case MassRenameModeRegex:
		if rx == nil {
			return oldBase, nil
		}
		return massRenameRegexReplace(rx, oldBase, replace), nil
	default:
		return "", &Error{Op: "mass-rename", Text: "unknown mass rename mode"}
	}
}

func foldEqualRunes(a, b []rune) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if unicode.ToLower(a[i]) != unicode.ToLower(b[i]) {
			return false
		}
	}
	return true
}

func indexFold(haystack, needle []rune) int {
	if len(needle) == 0 {
		return 0
	}
	last := len(haystack) - len(needle)
	if last < 0 {
		return -1
	}
	for i := 0; i <= last; i++ {
		if foldEqualRunes(haystack[i:i+len(needle)], needle) {
			return i
		}
	}
	return -1
}

func replaceAllFold(s, old, repl string) string {
	h := []rune(s)
	n := []rune(old)
	if len(n) == 0 {
		return s
	}
	var b strings.Builder
	pos := 0
	for {
		rel := indexFold(h[pos:], n)
		if rel < 0 {
			b.WriteString(string(h[pos:]))
			break
		}
		abs := pos + rel
		b.WriteString(string(h[pos:abs]))
		b.WriteString(repl)
		pos = abs + len(n)
	}
	return b.String()
}

// MassRenameCompileRegex compiles the pattern for MassRenameModeRegex.
// When caseFold is true, the pattern is compiled with the (?i) flag.
func MassRenameCompileRegex(pattern string, caseFold bool) (*regexp.Regexp, error) {
	if strings.TrimSpace(pattern) == "" {
		return nil, &Error{Op: "mass-rename", Text: "regexp pattern is empty"}
	}
	if caseFold {
		pattern = "(?i)" + pattern
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, &Error{Op: "mass-rename", Text: "invalid regexp", Err: err}
	}
	return re, nil
}

// MassRenameReplacementSyntaxHint is the replacement-template hint shown under the Replacement
// field for the whole time the dialog is in regex mode, so the dialog height never changes.
const MassRenameReplacementSyntaxHint = "$n or ${n} for groups; ${0} is full match; ${n:W} zero-pads to W"

// massRenameNormalizeRegexReplacement converts \1–\9 backrefs to ${1}–${9} for Go regexp
// expansion, and auto-braces bare $N group refs that are immediately followed by a letter
// or underscore — Go's regexp.Expand would otherwise fold that trailing text into the group
// name (e.g. "$1E" looks up a nonexistent group "1E" and silently expands to ""). A $N
// followed by another digit (e.g. "$10") stays untouched: that's genuinely ambiguous between
// group 10 and group 1 followed by literal "0", so the user must write "${1}0" to disambiguate.
// \\1 is left as a literal backslash followed by a digit.
func massRenameNormalizeRegexReplacement(template string) string {
	runes := []rune(template)
	var b strings.Builder
	for i := 0; i < len(runes); i++ {
		if runes[i] == '\\' && i+1 < len(runes) && runes[i+1] >= '1' && runes[i+1] <= '9' {
			escapes := 0
			for j := i - 1; j >= 0 && runes[j] == '\\'; j-- {
				escapes++
			}
			if escapes%2 == 0 {
				b.WriteString("${")
				b.WriteRune(runes[i+1])
				b.WriteByte('}')
				i++
				continue
			}
		}
		if runes[i] == '$' && i+1 < len(runes) && runes[i+1] >= '0' && runes[i+1] <= '9' {
			j := i + 1
			for j < len(runes) && runes[j] >= '0' && runes[j] <= '9' {
				j++
			}
			if j < len(runes) && (unicode.IsLetter(runes[j]) || runes[j] == '_') {
				b.WriteString("${")
				b.WriteString(string(runes[i+1 : j]))
				b.WriteByte('}')
				i = j - 1
				continue
			}
		}
		b.WriteRune(runes[i])
	}
	return b.String()
}

// massRenameTemplateToken matches the replacement tokens that produce one piece of output: $$,
// ${group}, ${group:width} and $group (a name runs as far as regexp.Expand reads it). Other text
// goes through regexp.Expand as is.
var massRenameTemplateToken = regexp.MustCompile(`\$\$|\$\{(\w+)(?::(\d+))?\}|\$([\p{L}\p{Nd}_]+)`)

// massRenamePadMaxWidth caps ${n:W} widths at the NAME_MAX filename limit.
const massRenamePadMaxWidth = 255

// massRenameSegment is one piece of an expanded template: text a capture group copied from the
// byte range src[srcStart:srcEnd], or new text when srcStart is negative.
type massRenameSegment struct {
	text             string
	srcStart, srcEnd int
}

// massRenameExpandSegments expands template for one match (loc from FindStringSubmatchIndex). It
// is the single expansion point: Go's $n/${n} syntax plus ${n:W}, which left-pads group n with '0'
// to W runes (n is a group number or name; an unmatched group counts as empty).
func massRenameExpandSegments(rx *regexp.Regexp, template, src string, loc []int) []massRenameSegment {
	template = massRenameNormalizeRegexReplacement(template)
	var segs []massRenameSegment
	literal := func(text string) {
		if text != "" {
			segs = append(segs, massRenameSegment{text: text, srcStart: -1, srcEnd: -1})
		}
	}
	last := 0
	for _, m := range massRenameTemplateToken.FindAllStringSubmatchIndex(template, -1) {
		literal(string(rx.ExpandString(nil, template[last:m[0]], src, loc)))
		last = m[1]
		if template[m[0]:m[1]] == "$$" {
			literal("$")
			continue
		}
		name := ""
		if m[2] >= 0 {
			name = template[m[2]:m[3]]
		} else {
			name = template[m[6]:m[7]]
		}
		idx, err := strconv.Atoi(name)
		if err != nil {
			idx = rx.SubexpIndex(name)
		}
		seg := massRenameSegment{srcStart: -1, srcEnd: -1}
		if idx >= 0 && 2*idx+1 < len(loc) && loc[2*idx] >= 0 {
			seg = massRenameSegment{text: src[loc[2*idx]:loc[2*idx+1]], srcStart: loc[2*idx], srcEnd: loc[2*idx+1]}
		}
		if m[4] >= 0 {
			// ponytail: width clamped to NAME_MAX; huge widths are never a valid filename anyway
			w := min(massRenamePadMaxWidth, atoiClamped(template[m[4]:m[5]]))
			if n := utf8.RuneCountInString(seg.text); n < w {
				literal(strings.Repeat("0", w-n))
			}
		}
		if seg.text != "" {
			segs = append(segs, seg)
		}
	}
	literal(string(rx.ExpandString(nil, template[last:], src, loc)))
	return segs
}

// atoiClamped parses a digit string, saturating instead of failing on overflow.
func atoiClamped(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return massRenamePadMaxWidth
	}
	return n
}

func massRenameRegexReplace(rx *regexp.Regexp, oldBase, template string) string {
	var b strings.Builder
	last := 0
	for _, loc := range rx.FindAllStringSubmatchIndex(oldBase, -1) {
		b.WriteString(oldBase[last:loc[0]])
		for _, seg := range massRenameExpandSegments(rx, template, oldBase, loc) {
			b.WriteString(seg.text)
		}
		last = loc[1]
	}
	b.WriteString(oldBase[last:])
	return b.String()
}

const regexpParseErrPrefix = "error parsing regexp: "

// MassRenameRegexCompileUserMessage returns a concise regexp compile reason for UI
// (strips the standard "error parsing regexp: " prefix when present).
func MassRenameRegexCompileUserMessage(err error) string {
	if err == nil {
		return ""
	}
	var opErr *Error
	if errors.As(err, &opErr) {
		if opErr.Err != nil {
			return trimRegexpParseDetail(opErr.Err)
		}
		if s := strings.TrimSpace(opErr.Text); s != "" {
			return s
		}
	}
	return strings.TrimSpace(err.Error())
}

func trimRegexpParseDetail(err error) string {
	s := strings.TrimSpace(err.Error())
	if strings.HasPrefix(s, regexpParseErrPrefix) {
		return strings.TrimSpace(s[len(regexpParseErrPrefix):])
	}
	return s
}

// MassRenameRowErrors returns per-row validation errors aligned with rows. A nil entry means the
// row is valid. rows must come from MassRenameCompute with the same panelPath resolution.
func MassRenameRowErrors(rows []MassRenameRow) []error {
	out := make([]error, len(rows))
	if len(rows) == 0 {
		return out
	}
	sourceSet := make(map[string]struct{}, len(rows))
	for _, r := range rows {
		sourceSet[r.SourcePath] = struct{}{}
	}
	type dirBase struct {
		dir  string
		base string
	}
	newToIndices := make(map[dirBase][]int, len(rows))
	for i, r := range rows {
		if r.NewBase == r.OldBase {
			continue
		}
		if r.NewBase == "" {
			out[i] = &Error{Op: "mass-rename", Text: fmt.Sprintf("resulting name is empty for %q", r.OldBase)}
			continue
		}
		if filepath.Base(r.NewBase) != r.NewBase || strings.ContainsRune(r.NewBase, filepath.Separator) {
			out[i] = &Error{Op: "mass-rename", Text: fmt.Sprintf("resulting name must be a single path segment: %q", r.NewBase)}
			continue
		}
		if !utf8.ValidString(r.NewBase) {
			out[i] = &Error{Op: "mass-rename", Text: fmt.Sprintf("resulting name is not valid UTF-8: %q", r.NewBase)}
			continue
		}
		key := dirBase{dir: filepath.Dir(r.SourcePath), base: r.NewBase}
		newToIndices[key] = append(newToIndices[key], i)
	}
	for key, indices := range newToIndices {
		if len(indices) < 2 {
			continue
		}
		prev := rows[indices[0]].OldBase
		dup := &Error{Op: "mass-rename", Text: fmt.Sprintf("duplicate target name %q (from %q and %q)", key.base, prev, rows[indices[1]].OldBase)}
		for _, i := range indices {
			massRenameSetRowError(out, i, dup)
		}
	}
	for i, r := range rows {
		if r.NewBase == r.OldBase || out[i] != nil {
			continue
		}
		dst := r.NewPath()
		if fi, err := os.Lstat(dst); err == nil {
			if fi.IsDir() {
				massRenameSetRowError(out, i, &Error{Op: "mass-rename", Text: fmt.Sprintf("target %q already exists", r.NewBase)})
				continue
			}
			if _, ok := sourceSet[dst]; !ok {
				massRenameSetRowError(out, i, &Error{Op: "mass-rename", Text: fmt.Sprintf("target %q already exists", r.NewBase)})
			}
		} else if !os.IsNotExist(err) {
			massRenameSetRowError(out, i, &Error{Op: "mass-rename", Text: fmt.Sprintf("cannot stat %q", r.NewBase), Err: err})
		}
	}
	return out
}

func massRenameSetRowError(out []error, i int, err error) {
	if out[i] == nil {
		out[i] = err
	}
}

func firstMassRenameRowError(errs []error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

// MassRenameValidateRows checks duplicate targets, illegal names, and conflicts with paths
// outside the batch. rows must come from MassRenameCompute with the same panelPath resolution.
func MassRenameValidateRows(rows []MassRenameRow) error {
	return firstMassRenameRowError(MassRenameRowErrors(rows))
}

// MassRenameFindMatchesAny reports whether find (simple) or rx (regex) matches at least one row basename.
// An empty simple find or nil regexp matches all rows (identity preview; no error state).
func MassRenameFindMatchesAny(rows []MassRenameRow, mode MassRenameMode, find string, caseFold, ignoreExt bool, rx *regexp.Regexp) bool {
	switch mode {
	case MassRenameModeSimple:
		if find == "" {
			return true
		}
		for _, r := range rows {
			if massRenameSimpleFindMatches(MassRenameMatchBase(r, ignoreExt), find, caseFold) {
				return true
			}
		}
		return false
	case MassRenameModeRegex:
		if rx == nil {
			return true
		}
		for _, r := range rows {
			if rx.MatchString(MassRenameMatchBase(r, ignoreExt)) {
				return true
			}
		}
		return false
	default:
		return true
	}
}

func massRenameSimpleFindMatches(oldBase, find string, caseFold bool) bool {
	if caseFold {
		return indexFold([]rune(oldBase), []rune(find)) >= 0
	}
	return strings.Contains(oldBase, find)
}

// MassRenamePreviewRanges returns the preview highlights for one basename as rune-index half-open
// ranges: in oldBase, the text dropped with nothing in its place (removed) and the text swapped for
// other text (replaced); in the new basename, the new text (added). Simple mode highlights every
// match and its replacement whole. Regex mode leaves out what capture groups carry over. LCS diffs
// are not used here: deleted regions that share characters with kept text (digits, spaces) can make
// LCS mark kept runes as removed.
func MassRenamePreviewRanges(oldBase string, mode MassRenameMode, find, replace string, caseFold bool, rx *regexp.Regexp) (removed, replaced, added []search.Range) {
	switch mode {
	case MassRenameModeSimple:
		removed, replaced = massRenameBeforePreviewRanges(massRenameSimpleFindRanges(oldBase, find, caseFold), replace)
		return removed, replaced, massRenameSimpleReplacementRanges(oldBase, find, replace, caseFold)
	case MassRenameModeRegex:
		if rx == nil {
			return nil, nil, nil
		}
		return massRenameRegexPreviewRanges(oldBase, rx, replace)
	default:
		return nil, nil, nil
	}
}

// massRenameBeforePreviewRanges splits before-column highlights from Simple match ranges: with an
// empty replace the matches are removed, otherwise replaced.
func massRenameBeforePreviewRanges(matchRanges []search.Range, replace string) (removed, replaced []search.Range) {
	if replace == "" {
		return matchRanges, nil
	}
	return nil, matchRanges
}

// MassRenameMatchRanges returns rune-index half-open ranges in oldBase matched by find (simple) or rx (regex).
func MassRenameMatchRanges(oldBase string, mode MassRenameMode, find string, caseFold bool, rx *regexp.Regexp) []search.Range {
	switch mode {
	case MassRenameModeSimple:
		if find == "" {
			return nil
		}
		return massRenameSimpleFindRanges(oldBase, find, caseFold)
	case MassRenameModeRegex:
		if rx == nil {
			return nil
		}
		return massRenameRegexFindRanges(oldBase, rx)
	default:
		return nil
	}
}

func massRenameSimpleFindRanges(oldBase, find string, caseFold bool) []search.Range {
	h := []rune(oldBase)
	n := []rune(find)
	if len(n) == 0 {
		return nil
	}
	var ranges []search.Range
	pos := 0
	for {
		var rel int
		if caseFold {
			rel = indexFold(h[pos:], n)
		} else {
			rel = indexRunes(h[pos:], n)
		}
		if rel < 0 {
			break
		}
		abs := pos + rel
		ranges = massRenameAppendRange(ranges, abs, abs+len(n))
		pos = abs + len(n)
	}
	return ranges
}

func indexRunes(haystack, needle []rune) int {
	if len(needle) == 0 {
		return 0
	}
	last := len(haystack) - len(needle)
	if last < 0 {
		return -1
	}
	for i := 0; i <= last; i++ {
		match := true
		for j := range needle {
			if haystack[i+j] != needle[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

func massRenameRegexFindRanges(oldBase string, rx *regexp.Regexp) []search.Range {
	idxs := rx.FindAllStringIndex(oldBase, -1)
	if len(idxs) == 0 {
		return nil
	}
	ranges := make([]search.Range, 0, len(idxs))
	for _, pair := range idxs {
		start := utf8.RuneCountInString(oldBase[:pair[0]])
		end := utf8.RuneCountInString(oldBase[:pair[1]])
		ranges = massRenameAppendRange(ranges, start, end)
	}
	return ranges
}

func massRenameAppendRange(ranges []search.Range, start, end int) []search.Range {
	if start >= end {
		return ranges
	}
	if n := len(ranges); n > 0 && ranges[n-1].End == start {
		ranges[n-1].End = end
		return ranges
	}
	return append(ranges, search.Range{Start: start, End: end})
}

func massRenameSimpleReplacementRanges(oldBase, find, replace string, caseFold bool) []search.Range {
	h := []rune(oldBase)
	n := []rune(find)
	repl := []rune(replace)
	if len(n) == 0 {
		return nil
	}
	var ranges []search.Range
	pos, outPos := 0, 0
	for {
		var rel int
		if caseFold {
			rel = indexFold(h[pos:], n)
		} else {
			rel = indexRunes(h[pos:], n)
		}
		if rel < 0 {
			break
		}
		abs := pos + rel
		outPos += abs - pos
		ranges = massRenameAppendRange(ranges, outPos, outPos+len(repl))
		outPos += len(repl)
		pos = abs + len(n)
	}
	return ranges
}

// massRenameRegexPreviewRanges aligns each match with its expansion on the capture groups copied
// in their original order, and treats the gaps between them like MassRenameDiff: an old gap
// opposite a new gap is replaced, an old gap alone is removed, and every new gap is added. A group
// repeated or moved before an earlier one is new text.
func massRenameRegexPreviewRanges(oldBase string, rx *regexp.Regexp, replace string) (removed, replaced, added []search.Range) {
	outPos, lastByte := 0, 0
	for _, loc := range rx.FindAllStringSubmatchIndex(oldBase, -1) {
		outPos += utf8.RuneCountInString(oldBase[lastByte:loc[0]])
		oldByte, newStart := loc[0], outPos
		gap := func(oldEnd int) {
			start := utf8.RuneCountInString(oldBase[:oldByte])
			end := start + utf8.RuneCountInString(oldBase[oldByte:oldEnd])
			if outPos > newStart {
				replaced = massRenameAppendRange(replaced, start, end)
			} else {
				removed = massRenameAppendRange(removed, start, end)
			}
			added = massRenameAppendRange(added, newStart, outPos)
		}
		for _, seg := range massRenameExpandSegments(rx, replace, oldBase, loc) {
			kept := seg.srcStart >= oldByte
			if kept {
				gap(seg.srcStart)
			}
			outPos += utf8.RuneCountInString(seg.text)
			if kept {
				oldByte, newStart = seg.srcEnd, outPos
			}
		}
		gap(loc[1])
		lastByte = loc[1]
	}
	return removed, replaced, added
}

// MassRenameHasWork returns true if at least one row would change its basename.
func MassRenameHasWork(rows []MassRenameRow) bool {
	for _, r := range rows {
		if r.NewBase != r.OldBase {
			return true
		}
	}
	return false
}

// massRenamePair is one row of a mass rename that changes its name.
type massRenamePair struct {
	src     string
	dir     string
	newBase string
}

// ExecuteMassRename applies validated rows using a two-phase temp rename so swaps and chains work.
// Caller must pass rows that passed MassRenameValidateRows.
func ExecuteMassRename(ctx context.Context, rows []MassRenameRow) error {
	var work []massRenamePair
	for _, r := range rows {
		if r.NewBase != r.OldBase {
			work = append(work, massRenamePair{src: r.SourcePath, dir: filepath.Dir(r.SourcePath), newBase: r.NewBase})
		}
	}
	if len(work) == 0 {
		return nil
	}
	used := make(map[string]struct{}, len(rows)*3)
	for _, r := range rows {
		used[r.SourcePath] = struct{}{}
	}
	temps := make([]string, len(work))
	for i := range work {
		t, err := pickMassRenameTemp(work[i].dir, used)
		if err != nil {
			return err
		}
		temps[i] = t
		used[t] = struct{}{}
	}
	for i := range work {
		if err := localfs.Rename(work[i].src, temps[i]); err != nil {
			for j := i - 1; j >= 0; j-- {
				_ = localfs.Rename(temps[j], work[j].src)
			}
			return fmt.Errorf("mass rename stage1 %q: %w", work[i].src, err)
		}
	}
	for i := range work {
		dst := filepath.Join(work[i].dir, work[i].newBase)
		if err := localfs.Rename(temps[i], dst); err != nil {
			_ = localfs.Rename(temps[i], work[i].src)
			for j := i - 1; j >= 0; j-- {
				prevDst := filepath.Join(work[j].dir, work[j].newBase)
				_ = localfs.Rename(prevDst, work[j].src)
			}
			return fmt.Errorf("mass rename stage2 %q -> %q: %w", temps[i], dst, err)
		}
	}
	reportMassRenamed(ctx, work)
	return nil
}

// reportMassRenamed reports the net src -> dst renames of a finished mass rename as one batch:
// the renames happened together (swaps, chains) and the temporary hops are not reported.
func reportMassRenamed(ctx context.Context, work []massRenamePair) {
	if !fschange.Enabled(ctx) {
		return
	}
	batch := make([]fschange.Change, 0, len(work))
	for _, w := range work {
		if c, ok := statChange(fschange.Renamed, filepath.Join(w.dir, w.newBase)); ok {
			c.From = w.src
			batch = append(batch, c)
		}
	}
	fschange.Report(ctx, batch...)
}

func pickMassRenameTemp(dir string, avoid map[string]struct{}) (string, error) {
	for i := 0; i < 1_000_000; i++ {
		p := filepath.Join(dir, fmt.Sprintf(".paras-massrename-%d", i))
		if _, ok := avoid[p]; ok {
			continue
		}
		_, err := os.Lstat(p)
		if os.IsNotExist(err) {
			return p, nil
		}
		if err != nil {
			return "", &Error{Op: "mass-rename", Text: fmt.Sprintf("stat temp %q", p), Err: err}
		}
	}
	return "", &Error{Op: "mass-rename", Text: "could not allocate a temporary rename name"}
}
