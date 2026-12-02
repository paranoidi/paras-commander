package diskusage

import "github.com/paranoidi/paras-commander/internal/pathloc"

// keyIndex is a trie over the cleaned path keys held by the pathMaps that share it: children maps
// a directory to the nodes directly below it, and held counts how many of the maps hold each node
// (0 for a virtual node that only links held descendants to the root). It lets a directory
// rename or removal find the keys of its subtree in O(subtree) instead of scanning every key.
// Not safe for concurrent use: the engine guards it with the same lock as its maps.
type keyIndex struct {
	held     map[string]int
	children map[string]map[string]struct{}
}

func newKeyIndex() *keyIndex {
	return &keyIndex{held: map[string]int{}, children: map[string]map[string]struct{}{}}
}

// add records that one more map holds k, linking k and any missing ancestors into the trie.
func (x *keyIndex) add(k string) {
	if n, ok := x.held[k]; ok {
		x.held[k] = n + 1
		return
	}
	x.held[k] = 1
	for p := k; ; {
		parent := pathloc.Dir(p)
		if parent == p {
			return // p is the root
		}
		set := x.children[parent]
		if set == nil {
			set = map[string]struct{}{}
			x.children[parent] = set
		}
		set[p] = struct{}{}
		if _, ok := x.held[parent]; ok {
			return
		}
		x.held[parent] = 0
		p = parent
	}
}

// remove records that one map no longer holds k. A node nobody holds and nothing hangs below is
// unlinked, and so is each virtual ancestor that leaves childless.
func (x *keyIndex) remove(k string) {
	n, ok := x.held[k]
	if !ok {
		return
	}
	if n > 1 {
		x.held[k] = n - 1
		return
	}
	x.held[k] = 0
	for p := k; len(x.children[p]) == 0 && x.held[p] == 0; {
		delete(x.held, p)
		delete(x.children, p)
		parent := pathloc.Dir(p)
		if parent == p {
			return
		}
		if set := x.children[parent]; set != nil {
			delete(set, p)
		}
		p = parent
	}
}

// subtree calls fn for every held key at or under root, each once. fn must not change the index.
func (x *keyIndex) subtree(root string, fn func(k string)) {
	if _, ok := x.held[root]; !ok {
		return
	}
	stack := []string{root}
	for len(stack) > 0 {
		k := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if x.held[k] > 0 {
			fn(k)
		}
		for c := range x.children[k] {
			stack = append(stack, c)
		}
	}
}

// pathMap is a path-keyed map whose keys are registered in a shared keyIndex.
type pathMap[V any] struct {
	m   map[string]V
	idx *keyIndex
}

func newPathMap[V any](idx *keyIndex) pathMap[V] {
	return pathMap[V]{m: map[string]V{}, idx: idx}
}

// Get returns the value of k and whether it is held.
func (p *pathMap[V]) Get(k string) (V, bool) {
	v, ok := p.m[k]
	return v, ok
}

// Val returns the value of k, or the zero value when it is not held.
func (p *pathMap[V]) Val(k string) V { return p.m[k] }

// Has reports whether k is held.
func (p *pathMap[V]) Has(k string) bool {
	_, ok := p.m[k]
	return ok
}

// Set holds v under k.
func (p *pathMap[V]) Set(k string, v V) {
	if _, ok := p.m[k]; !ok {
		p.idx.add(k)
	}
	p.m[k] = v
}

// Delete drops k.
func (p *pathMap[V]) Delete(k string) {
	if _, ok := p.m[k]; ok {
		delete(p.m, k)
		p.idx.remove(k)
	}
}

// Len is the number of keys held.
func (p *pathMap[V]) Len() int { return len(p.m) }

// Clear drops every key.
func (p *pathMap[V]) Clear() {
	for k := range p.m {
		p.idx.remove(k)
	}
	clear(p.m)
}

// Nearest returns k or the closest of its ancestors that is held.
func (p *pathMap[V]) Nearest(k string) (string, bool) { return nearestAncestor(k, p.m) }
