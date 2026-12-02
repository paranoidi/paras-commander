package diskusage

import (
	"slices"
	"testing"
)

func subtreeKeys(x *keyIndex, root string) []string {
	var got []string
	x.subtree(root, func(k string) { got = append(got, k) })
	slices.Sort(got)
	return got
}

func TestKeyIndexSubtreeVisitsHeldKeysAtAndUnderRoot(t *testing.T) {
	t.Parallel()
	x := newKeyIndex()
	m := newPathMap[int64](x)
	for _, k := range []string{"/srv/lantern", "/srv/lantern/orchard/pear", "/srv/lantern/fig", "/srv/lanterns", "/srv/meadow"} {
		m.Set(k, 1)
	}
	got := subtreeKeys(x, "/srv/lantern")
	want := []string{"/srv/lantern", "/srv/lantern/fig", "/srv/lantern/orchard/pear"}
	if !slices.Equal(got, want) {
		t.Fatalf("subtree = %v, want %v", got, want)
	}
	// /srv/lantern/orchard is a virtual node: linked, never reported.
	if got := subtreeKeys(x, "/srv/lantern/orchard"); !slices.Equal(got, []string{"/srv/lantern/orchard/pear"}) {
		t.Fatalf("virtual root subtree = %v", got)
	}
	if got := subtreeKeys(x, "/nowhere"); len(got) != 0 {
		t.Fatalf("unknown root visited %v", got)
	}
	if got := subtreeKeys(x, "/"); len(got) != 5 {
		t.Fatalf("root subtree = %v, want all 5 keys", got)
	}
}

func TestKeyIndexRefcountsAcrossMaps(t *testing.T) {
	t.Parallel()
	x := newKeyIndex()
	a, b := newPathMap[int64](x), newPathMap[bool](x)
	a.Set("/srv/lantern", 1)
	a.Set("/srv/lantern", 2) // overwriting does not count twice
	b.Set("/srv/lantern", true)
	if n := x.held["/srv/lantern"]; n != 2 {
		t.Fatalf("held = %d, want 2", n)
	}
	a.Delete("/srv/lantern")
	if got := subtreeKeys(x, "/srv"); !slices.Equal(got, []string{"/srv/lantern"}) {
		t.Fatalf("still held by the other map, subtree = %v", got)
	}
	b.Delete("/srv/lantern")
	if len(x.held) != 0 || len(x.children) != 0 {
		t.Fatalf("index not empty after last delete: held=%v children=%v", x.held, x.children)
	}
	a.Delete("/srv/lantern") // a missing key is a no-op
	if len(x.held) != 0 {
		t.Fatal("deleting a missing key changed the index")
	}
}

func TestKeyIndexPrunesVirtualAncestors(t *testing.T) {
	t.Parallel()
	x := newKeyIndex()
	m := newPathMap[int64](x)
	m.Set("/srv/lantern/orchard/pear", 1)
	m.Set("/srv/lantern/fig", 1)
	m.Delete("/srv/lantern/orchard/pear")
	if _, ok := x.held["/srv/lantern/orchard"]; ok {
		t.Fatal("childless virtual node /srv/lantern/orchard kept")
	}
	if _, ok := x.held["/srv/lantern"]; !ok {
		t.Fatal("virtual node /srv/lantern with a child pruned")
	}
	// A held key with children turns virtual, not gone, when deleted.
	m.Set("/srv/lantern", 1)
	m.Delete("/srv/lantern")
	if got := subtreeKeys(x, "/srv"); !slices.Equal(got, []string{"/srv/lantern/fig"}) {
		t.Fatalf("subtree = %v", got)
	}
	m.Delete("/srv/lantern/fig")
	if len(x.held) != 0 || len(x.children) != 0 {
		t.Fatalf("index not empty: held=%v children=%v", x.held, x.children)
	}
}

func TestKeyIndexClear(t *testing.T) {
	t.Parallel()
	x := newKeyIndex()
	a, b := newPathMap[int64](x), newPathMap[bool](x)
	a.Set("/srv/lantern/fig", 1)
	a.Set("/srv/meadow", 1)
	b.Set("/srv/meadow", true)
	a.Clear()
	if a.Len() != 0 || b.Len() != 1 {
		t.Fatalf("len a=%d b=%d", a.Len(), b.Len())
	}
	if got := subtreeKeys(x, "/"); !slices.Equal(got, []string{"/srv/meadow"}) {
		t.Fatalf("subtree after clear = %v", got)
	}
	b.Clear()
	if len(x.held) != 0 || len(x.children) != 0 {
		t.Fatalf("index not empty: held=%v children=%v", x.held, x.children)
	}
}
