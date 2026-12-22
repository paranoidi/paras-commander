package dialog

import "testing"

func TestExtractLongestCommonName_UserExample(t *testing.T) {
	names := []string{
		"[aaa] some common name - 01 - asdf asdf",
		"[bbb] some common name - 02 - asdf asdf",
		"[acc] some common name - 03 - asdf asdf",
	}
	got := ExtractLongestCommonName(names)
	if got != "some common name" {
		t.Fatalf("ExtractLongestCommonName() = %q, want %q", got, "some common name")
	}
}

func TestExtractLongestCommonName_PrefixOnly(t *testing.T) {
	names := []string{
		"alpha-one.txt",
		"alpha-two.txt",
		"alpha-three.txt",
	}
	got := ExtractLongestCommonName(names)
	if got != "alpha" {
		t.Fatalf("ExtractLongestCommonName() = %q, want %q", got, "alpha")
	}
}

func TestExtractLongestCommonName_NoMatch(t *testing.T) {
	names := []string{
		"apple.txt",
		"banana.txt",
		"cherry.txt",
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
	if got := ExtractLongestCommonName([]string{"only.txt"}); got != "" {
		t.Fatalf("single name = %q, want empty", got)
	}
}

func TestExtractLongestCommonName_TwoNamesMiddle(t *testing.T) {
	names := []string{
		"prefix-shared-suffix",
		"other-shared-tail",
	}
	got := ExtractLongestCommonName(names)
	if got != "shared" {
		t.Fatalf("ExtractLongestCommonName() = %q, want %q", got, "shared")
	}
}

func TestExtractLongestCommonName_RejectsSingleRune(t *testing.T) {
	names := []string{
		"x-alpha",
		"y-alpha",
	}
	got := ExtractLongestCommonName(names)
	if got != "alpha" {
		t.Fatalf("ExtractLongestCommonName() = %q, want %q", got, "alpha")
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

func TestExtractLongestCommonName_SuffixWithDots(t *testing.T) {
	names := []string{
		"01.Wandering.Otter.Meadow.avi",
		"02.Wandering.Otter.Meadow.avi",
	}
	got := ExtractLongestCommonName(names)
	if got == "" {
		t.Fatalf("ExtractLongestCommonName() = %q, want non-empty", got)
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
		{[]string{"alpha-beta-2024-one.mkv", "alpha-beta-2024-two.mkv"}, "alpha-beta-2024"},
		{[]string{"alpha-beta-v2-final.txt", "alpha-beta-v2-draft.txt"}, "alpha-beta-v2"},
		{[]string{"alpha-beta-gamma.mkv", "alpha-beta-gamut.mkv"}, "alpha-beta"},
		{[]string{"Alpha-Beta-Gamma-x.mkv", "alpha-beta-gamma-y.mkv"}, "Alpha-Beta-Gamma"},
		{[]string{"alpha.beta.gamma.s01e01.mkv", "alpha-beta-gamma-s01e02.mkv"}, "alpha.beta.gamma"},
		{[]string{"alpha – beta part1.mkv", "alpha - beta part2.mkv"}, "alpha – beta"},
		{[]string{"river-stone-1x01.mkv", "river-stone-1x02.mkv"}, "river-stone"},
		{[]string{"orange-tree-c1.mkv", "orange-tree-c2.mkv", "orange-tree-d1.mkv"}, "orange-tree"},
		{[]string{"01.Wandering.Otter.Meadow.avi", "02.Wandering.Otter.Meadow.avi"}, "Wandering.Otter.Meadow"},
	}
	for _, c := range cases {
		if got := ExtractLongestCommonName(c.names); got != c.want {
			t.Errorf("ExtractLongestCommonName(%q) = %q, want %q", c.names, got, c.want)
		}
	}
}
