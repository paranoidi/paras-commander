// Command tcellv3codemod rewrites tcell.NewEventKey(k, r, m) calls for tcell v3, where the second
// argument is a string instead of a rune:
//
//	'x'        -> "x"        (escapes keep their meaning)
//	0, rune(0) -> ""
//	E          -> string(E)
//
// Usage: tcellv3codemod [-dry] path...   (files or directories; -dry prints a diff, writes nothing)
//
// It splices bytes on the argument span, so formatting and comments are untouched. Calls whose
// second argument is already a string literal or a string(...) conversion are skipped, so the
// tool is idempotent.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

func main() {
	dry := flag.Bool("dry", false, "print a diff instead of writing files")
	flag.Parse()
	if flag.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "usage: tcellv3codemod [-dry] path...")
		os.Exit(2)
	}
	failed := false
	for _, arg := range flag.Args() {
		err := filepath.WalkDir(arg, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if n := d.Name(); p != arg && (n == ".git" || n == "vendor" || n == "node_modules") {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(p, ".go") {
				return nil
			}
			return processFile(p, *dry, os.Stdout)
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			failed = true
		}
	}
	if failed {
		os.Exit(1)
	}
}

func processFile(path string, dry bool, out io.Writer) error {
	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	res, err := rewrite(src)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if bytes.Equal(src, res) {
		return nil
	}
	if dry {
		writeDiff(out, path, src, res)
		return nil
	}
	return os.WriteFile(path, res, 0o644)
}

type edit struct {
	start, end int
	text       string
}

// rewrite applies the codemod until no call is left to convert. Outer calls whose arguments
// contain another NewEventKey call wait for the next pass, so edit spans never overlap.
func rewrite(src []byte) ([]byte, error) {
	for {
		edits, err := collect(src)
		if err != nil {
			return nil, err
		}
		if len(edits) == 0 {
			return src, nil
		}
		edits = innermost(edits)
		sort.Slice(edits, func(i, j int) bool { return edits[i].start > edits[j].start })
		next := append([]byte(nil), src...)
		for _, e := range edits {
			next = append(next[:e.start], append([]byte(e.text), next[e.end:]...)...)
		}
		src = next
	}
}

// innermost drops every edit that contains another edit.
func innermost(edits []edit) []edit {
	var keep []edit
	for i, e := range edits {
		contains := false
		for j, o := range edits {
			if i != j && e.start <= o.start && o.end <= e.end {
				contains = true
				break
			}
		}
		if !contains {
			keep = append(keep, e)
		}
	}
	return keep
}

func collect(src []byte) ([]edit, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	names := tcellNames(f)
	if len(names) == 0 {
		return nil, nil
	}
	var edits []edit
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 3 {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "NewEventKey" {
			return true
		}
		if id, ok := sel.X.(*ast.Ident); !ok || !names[id.Name] {
			return true
		}
		arg := call.Args[1]
		text, ok := convert(arg, src, fset)
		if !ok {
			return true
		}
		edits = append(edits, edit{fset.Position(arg.Pos()).Offset, fset.Position(arg.End()).Offset, text})
		return true
	})
	return edits, nil
}

// tcellNames returns the local names under which tcell v2 or v3 is imported.
func tcellNames(f *ast.File) map[string]bool {
	names := map[string]bool{}
	for _, imp := range f.Imports {
		p, err := strconv.Unquote(imp.Path.Value)
		if err != nil || (p != "github.com/gdamore/tcell/v2" && p != "github.com/gdamore/tcell/v3") {
			continue
		}
		switch {
		case imp.Name == nil:
			names["tcell"] = true
		case imp.Name.Name != "_" && imp.Name.Name != ".":
			names[imp.Name.Name] = true
		}
	}
	return names
}

func isZeroInt(e ast.Expr) bool {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.INT {
		return false
	}
	n, err := strconv.ParseInt(lit.Value, 0, 64)
	return err == nil && n == 0
}

// convert returns the replacement text for a rune argument, or false when it is already a string.
func convert(arg ast.Expr, src []byte, fset *token.FileSet) (string, bool) {
	e := arg
	for {
		p, ok := e.(*ast.ParenExpr)
		if !ok {
			break
		}
		e = p.X
	}
	switch v := e.(type) {
	case *ast.BasicLit:
		switch v.Kind {
		case token.STRING:
			return "", false
		case token.CHAR:
			r, _, _, err := strconv.UnquoteChar(v.Value[1:len(v.Value)-1], '\'')
			if err == nil {
				if r == 0 {
					return `""`, true
				}
				return strconv.Quote(string(r)), true
			}
		case token.INT:
			if isZeroInt(v) {
				return `""`, true
			}
		}
	case *ast.CallExpr:
		if id, ok := v.Fun.(*ast.Ident); ok && len(v.Args) == 1 {
			if id.Name == "string" {
				return "", false
			}
			if id.Name == "rune" && isZeroInt(v.Args[0]) {
				return `""`, true
			}
		}
	}
	text := string(src[fset.Position(arg.Pos()).Offset:fset.Position(arg.End()).Offset])
	return "string(" + text + ")", true
}

// writeDiff prints changed lines; the codemod never adds or removes newlines, so lines pair up.
func writeDiff(out io.Writer, path string, a, b []byte) {
	la, lb := strings.Split(string(a), "\n"), strings.Split(string(b), "\n")
	fmt.Fprintf(out, "--- %s\n+++ %s\n", path, path)
	for i := range la {
		if la[i] != lb[i] {
			fmt.Fprintf(out, "@@ line %d @@\n-%s\n+%s\n", i+1, la[i], lb[i])
		}
	}
}
