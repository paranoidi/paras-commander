package dialog

import "testing"

func TestExtractLongestCommonName_UserExample(t *testing.T) {
	names := []string{
		"[aaa] some common name - 01 - asdf asdf",
		"[aaa] some common name - 02 - asdf asdf",
		"[aaa] some common name - 03 - asdf asdf",
	}
	got := ExtractLongestCommonName(names)
	if got != "[aaa] some common name" {
		t.Fatalf("ExtractLongestCommonName() = %q, want %q", got, "[aaa] some common name")
	}
}

func TestExtractLongestCommonName_PrefixOnly(t *testing.T) {
	names := []string{
		"alpha-one",
		"alpha-two",
		"alpha-three",
	}
	got := ExtractLongestCommonName(names)
	if got != "alpha" {
		t.Fatalf("ExtractLongestCommonName() = %q, want %q", got, "alpha")
	}
}

func TestExtractLongestCommonName_NoMatch(t *testing.T) {
	names := []string{
		"apple",
		"banana",
		"cherry",
	}
	got := ExtractLongestCommonName(names)
	if got != "" {
		t.Fatalf("ExtractLongestCommonName() = %q, want empty", got)
	}
}

func TestExtractLongestCommonName_TooFewNames(t *testing.T) {
	if got := ExtractLongestCommonName(nil); got != "" {
		t.Fatalf("nil names = %q, want empty", got)
	}
	if got := ExtractLongestCommonName([]string{"only"}); got != "" {
		t.Fatalf("single name = %q, want empty", got)
	}
}

func TestExtractLongestCommonName_PreservesLeadingDigit(t *testing.T) {
	names := []string{
		"3D scene 01",
		"3D scene 02",
	}
	got := ExtractLongestCommonName(names)
	if got != "3D scene" {
		t.Fatalf("ExtractLongestCommonName() = %q, want %q", got, "3D scene")
	}
}

func TestExtractLongestCommonName_PreservesLeadingDot(t *testing.T) {
	names := []string{
		".hidden-one",
		".hidden-two",
	}
	got := ExtractLongestCommonName(names)
	if got != ".hidden" {
		t.Fatalf("ExtractLongestCommonName() = %q, want %q", got, ".hidden")
	}
}

func TestExtractLongestCommonName_PrefixFromNameStart(t *testing.T) {
	names := []string{
		"aproject 01",
		"aproject 02",
	}
	got := ExtractLongestCommonName(names)
	if got != "aproject" {
		t.Fatalf("ExtractLongestCommonName() = %q, want %q", got, "aproject")
	}
}

func TestExtractLongestCommonName_Tokens(t *testing.T) {
	cases := []struct {
		names []string
		want  string
	}{
		{[]string{"alpha-beta-2024-one", "alpha-beta-2024-two"}, "alpha-beta-2024"},
		{[]string{"alpha-beta-v2-final", "alpha-beta-v2-draft"}, "alpha-beta-v2"},
		{[]string{"alpha-beta-gamma", "alpha-beta-gamut"}, "alpha-beta"},
		{[]string{"Alpha-Beta-Gamma-x", "alpha-beta-gamma-y"}, "Alpha-Beta-Gamma"},
		{[]string{"alpha.beta.gamma.s01e01", "alpha-beta-gamma-s01e02"}, "alpha.beta.gamma"},
		{[]string{"alpha – beta part1", "alpha - beta part2"}, "alpha – beta"},
		{[]string{"river-stone-1x01", "river-stone-1x02"}, "river-stone"},
		{[]string{"orange-tree-c1", "orange-tree-c2", "orange-tree-d1"}, "orange-tree"},
		{[]string{"01.Wandering.Otter.Meadow", "02.Wandering.Otter.Meadow"}, ""},
		{[]string{"prefix-shared-suffix", "other-shared-tail"}, ""},
		{[]string{"alpha-shared-one-shared-tail", "alpha-other-one-shared-tail"}, "alpha"},
		{[]string{"x-alpha", "x-beta"}, ""},
		{[]string{"foo.bar.S01E01.asdf", "foo.bar.S01E02.asdf"}, "foo.bar"},
		{[]string{"[river] stone", "[river] meadow"}, "[river]"},
		{[]string{"alpha beta (2024) one", "alpha beta (2024) two"}, "alpha beta (2024)"},
		{[]string{"alpha-beta", "alpha-beta-gamma"}, "alpha-beta"},
	}
	for _, c := range cases {
		if got := ExtractLongestCommonName(c.names); got != c.want {
			t.Errorf("ExtractLongestCommonName(%q) = %q, want %q", c.names, got, c.want)
		}
	}
}
