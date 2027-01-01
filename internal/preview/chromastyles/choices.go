package chromastyles

import (
	"maps"
	"slices"
	"strings"

	"github.com/alecthomas/chroma/v3/styles"
)

// Choice is one selectable Chroma highlighting style.
type Choice struct {
	Name  string
	Label string
}

// Choices returns built-in and custom Chroma styles sorted by name.
func Choices() []Choice {
	names := slices.AppendSeq(styles.Names(), maps.Keys(custom))
	slices.Sort(names)
	names = slices.Compact(names) // a custom style may override a built-in

	out := make([]Choice, len(names))
	for i, name := range names {
		label := name
		if style, ok := custom[name]; ok && strings.TrimSpace(style.Name) != "" {
			label = style.Name
		}
		out[i] = Choice{Name: name, Label: label}
	}
	return out
}

// IndexOf returns the choice index for name, or 0 when not found.
func IndexOf(choices []Choice, name string) int {
	want := strings.ToLower(strings.TrimSpace(name))
	for i, c := range choices {
		if c.Name == want {
			return i
		}
	}
	return 0
}
