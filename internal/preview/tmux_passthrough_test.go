package preview

import (
	"slices"
	"strings"
	"testing"
)

func TestTmuxPassthroughRaise(t *testing.T) {
	const (
		raise = "set-option -p -t %7 allow-passthrough all"
		unset = "set-option -pu -t %7 allow-passthrough"
		setOn = "set-option -p -t %7 allow-passthrough on"
	)
	for _, tc := range []struct {
		name, effective, local string
		want                   []string
	}{
		{"inherited on", "on", "", []string{raise, unset}},
		{"pane on", "on", "on", []string{raise, setOn}},
		{"off stays off", "off", "", nil},
		{"all needs nothing", "all", "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var sets []string
			orig := runTmux
			t.Cleanup(func() { runTmux = orig })
			runTmux = func(args ...string) (string, error) {
				switch {
				case args[0] == "set-option":
					sets = append(sets, strings.Join(args, " "))
					return "", nil
				case args[1] == "-Apv":
					return tc.effective, nil
				default:
					return tc.local, nil
				}
			}
			env := func(k string) string {
				return map[string]string{"TMUX": "/nonexistent,1,0", "TMUX_PANE": "%7"}[k]
			}
			var r tmuxPassthroughRaise
			r.ensure(env) // not armed yet: does nothing
			r.arm()
			r.ensure(env)
			r.ensure(env)
			r.restore()
			r.ensure(env)
			if !slices.Equal(sets, tc.want) {
				t.Fatalf("tmux set calls = %q, want %q", sets, tc.want)
			}
		})
	}
}
