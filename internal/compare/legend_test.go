package compare

import (
	"strings"
	"testing"
)

func TestRowLegendPendingAndHashing(t *testing.T) {
	icon := "*"
	cases := []struct {
		name string
		row  Row
		want string
	}{
		{
			name: "same-path queued",
			row:  Row{Kind: KindEqual, PrimaryRel: "a.txt", SecondaryRel: "a.txt"},
			want: "* Pending",
		},
		{
			name: "same-path hashing",
			row:  Row{Kind: KindEqual, PrimaryRel: "a.txt", SecondaryRel: "a.txt", Hashing: true},
			want: "* Hashing",
		},
		{
			name: "primary-only queued",
			row:  Row{Kind: KindPrimaryOnly, PrimaryRel: "solo.txt"},
			want: "* Pending",
		},
		{
			name: "secondary-only hashing",
			row:  Row{Kind: KindSecondaryOnly, SecondaryRel: "solo.txt", Hashing: true},
			want: "* Hashing",
		},
		{
			name: "equal done",
			row:  Row{Kind: KindEqual, PrimaryRel: "a.txt", SecondaryRel: "a.txt", HashDone: true},
			want: "* Identical",
		},
		{
			name: "primary-only done",
			row:  Row{Kind: KindPrimaryOnly, PrimaryRel: "solo.txt", HashDone: true},
			want: "* Only on left",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := RowLegend(tc.row, icon); got != tc.want {
				t.Fatalf("RowLegend = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSelectDialogRadiosThisOtherSide(t *testing.T) {
	for _, tc := range []struct {
		secondary   bool
		this, other Filter
	}{
		{false, FilterPrimaryOnly, FilterSecondaryOnly},
		{true, FilterSecondaryOnly, FilterPrimaryOnly},
	} {
		r := SelectDialogRadios(tc.secondary)
		if n := len(r); n != 6 || r[4].Filter != tc.this || r[5].Filter != tc.other {
			t.Fatalf("secondary=%v: radios %+v", tc.secondary, r)
		}
	}
}

func TestSelectKindNamesRoundTripFollowsFocus(t *testing.T) {
	f := FilterEqual | FilterPrimaryOnly // left column focused: Equal + Only this side
	names := SelectKindNames(f, false)
	if got := strings.Join(names, ","); got != "equal,this_side" {
		t.Fatalf("names = %q", got)
	}
	if got := SelectFilterFromNames(names, false); got != f {
		t.Fatalf("same focus = %v, want %v", got, f)
	}
	if got := SelectFilterFromNames(append(names, "bogus"), true); got != FilterEqual|FilterSecondaryOnly {
		t.Fatalf("right focus = %v", got)
	}
}
