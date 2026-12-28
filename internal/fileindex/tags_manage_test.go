package fileindex

import "testing"

func TestValidTagName(t *testing.T) {
	for name, want := range map[string]bool{
		"beach": true, "sea-side": true, "a&b": true,
		"": false, " ": false, " beach": false, "two words": false, "a,b": false, "beach,": false,
	} {
		if got := ValidTagName(name); got != want {
			t.Errorf("ValidTagName(%q) = %v, want %v", name, got, want)
		}
	}
}
