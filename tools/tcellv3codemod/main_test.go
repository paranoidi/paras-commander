package main

import "testing"

const head = "package x\n\nimport \"github.com/gdamore/tcell/v2\"\n\n"

func TestRewrite(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"plain rune", `tcell.NewEventKey(tcell.KeyRune, 'x', 0)`, `tcell.NewEventKey(tcell.KeyRune, "x", 0)`},
		{"tab", `tcell.NewEventKey(tcell.KeyRune, '\t', 0)`, `tcell.NewEventKey(tcell.KeyRune, "\t", 0)`},
		{"quote", `tcell.NewEventKey(tcell.KeyRune, '\'', 0)`, `tcell.NewEventKey(tcell.KeyRune, "'", 0)`},
		{"dquote", `tcell.NewEventKey(tcell.KeyRune, '"', 0)`, `tcell.NewEventKey(tcell.KeyRune, "\"", 0)`},
		{"backslash", `tcell.NewEventKey(tcell.KeyRune, '\\', 0)`, `tcell.NewEventKey(tcell.KeyRune, "\\", 0)`},
		{"hex", `tcell.NewEventKey(tcell.KeyRune, '\x01', 0)`, `tcell.NewEventKey(tcell.KeyRune, "\x01", 0)`},
		{"unicode", `tcell.NewEventKey(tcell.KeyRune, 'ä', 0)`, `tcell.NewEventKey(tcell.KeyRune, "ä", 0)`},
		{"unicode escape", `tcell.NewEventKey(tcell.KeyRune, 'ä', 0)`, `tcell.NewEventKey(tcell.KeyRune, "ä", 0)`},
		{"zero", `tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModAlt)`, `tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModAlt)`},
		{"rune zero", `tcell.NewEventKey(tcell.KeyEnter, rune(0), 0)`, `tcell.NewEventKey(tcell.KeyEnter, "", 0)`},
		{"nul rune literal", `tcell.NewEventKey(tcell.KeyEnter, '\x00', 0)`, `tcell.NewEventKey(tcell.KeyEnter, "", 0)`},
		{"expr", `tcell.NewEventKey(tcell.KeyRune, r, 0)`, `tcell.NewEventKey(tcell.KeyRune, string(r), 0)`},
		{"call expr", `tcell.NewEventKey(tcell.KeyRune, unicode.ToLower(ev.Rune()), ev.Modifiers())`, `tcell.NewEventKey(tcell.KeyRune, string(unicode.ToLower(ev.Rune())), ev.Modifiers())`},
		{"already string", `tcell.NewEventKey(tcell.KeyRune, "x", 0)`, `tcell.NewEventKey(tcell.KeyRune, "x", 0)`},
		{"already converted", `tcell.NewEventKey(tcell.KeyRune, string(r), 0)`, `tcell.NewEventKey(tcell.KeyRune, string(r), 0)`},
		{"nested in arg", `tcell.NewEventKey(tcell.KeyRune, tcell.NewEventKey(tcell.KeyRune, 'a', 0).Rune(), 0)`, `tcell.NewEventKey(tcell.KeyRune, string(tcell.NewEventKey(tcell.KeyRune, "a", 0).Rune()), 0)`},
		{"nested in key arg", `tcell.NewEventKey(tcell.NewEventKey(tcell.KeyRune, 'a', 0).Key(), 'b', 0)`, `tcell.NewEventKey(tcell.NewEventKey(tcell.KeyRune, "a", 0).Key(), "b", 0)`},
		{"other receiver", `other.NewEventKey(tcell.KeyRune, 'x', 0)`, `other.NewEventKey(tcell.KeyRune, 'x', 0)`},
		{"comments and layout kept", "tcell.NewEventKey(\n\t\ttcell.KeyRune, // key\n\t\t'x',   /* rune */\n\t\t0)", "tcell.NewEventKey(\n\t\ttcell.KeyRune, // key\n\t\t\"x\",   /* rune */\n\t\t0)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := head + "var _ = " + c.in + "\n"
			want := head + "var _ = " + c.want + "\n"
			got, err := rewrite([]byte(src))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != want {
				t.Fatalf("got:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

func TestRewriteAliasAndV3(t *testing.T) {
	for _, imp := range []string{`tc "github.com/gdamore/tcell/v2"`, `tc "github.com/gdamore/tcell/v3"`} {
		src := "package x\n\nimport " + imp + "\n\nvar _ = tc.NewEventKey(tc.KeyRune, 'q', 0)\nvar _ = tcell.NewEventKey(tc.KeyRune, 'q', 0)\n"
		want := "package x\n\nimport " + imp + "\n\nvar _ = tc.NewEventKey(tc.KeyRune, \"q\", 0)\nvar _ = tcell.NewEventKey(tc.KeyRune, 'q', 0)\n"
		got, err := rewrite([]byte(src))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Fatalf("got:\n%s\nwant:\n%s", got, want)
		}
	}
}

func TestRewriteNoTcellImport(t *testing.T) {
	src := "package x\n\nvar _ = tcell.NewEventKey(1, 'x', 0)\n"
	got, err := rewrite([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != src {
		t.Fatalf("file without a tcell import changed:\n%s", got)
	}
}
