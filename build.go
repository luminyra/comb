package comb

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
)

// ErrEmptyWord reports a word or an allowed word that normalization leaves
// empty, such as "" or "..." with the Separators step, which could never
// be found. The error [New] returns wraps it with the word.
var ErrEmptyWord = errors.New("comb: word is empty after normalization")

// pattern is a normalized word at a node of the automaton.
type pattern struct {
	word     string
	category string
	depth    int32 // normalized runes
	next     int32 // next pattern at the same state, plus one; 0 ends
	allow    bool
	edgeHead bool // WholeWords checks the text before the hit
	edgeTail bool // WholeWords checks the text after the hit
}

// state is a cell of the double array.
type state struct {
	base  int32 // child for code c is at base+c
	check int32 // parent state, or -1 when the cell is free
	fail  int32 // longest proper suffix state
	emit  int32 // nearest state on the suffix chain, itself included, that has patterns; 0 for none
}

// tnode is a node of the pointer trie that [New] builds first.
type tnode struct {
	codes    []int32 // sorted child codes
	children []int32 // child nodes, parallel to codes
	pats     int32   // first pattern, plus one
	last     int32   // last pattern, plus one
}

// New compiles a [Matcher] from a word list. Words are normalized with
// opts; words that normalize to the same text are kept apart when their
// categories differ and merged when they are equal. An allowed word may
// also appear as a word. New reports an error wrapping [ErrEmptyWord] for a
// word that normalization leaves empty.
func New(list List, opts Options) (*Matcher, error) {
	m := &Matcher{opts: opts, norm: newNormalizer(opts)}
	norm := func(s string) ([]rune, error) {
		var rs []rune
		for i := 0; i < len(s); {
			r, ok, size := m.norm.next(s[i:])
			if ok {
				rs = append(rs, r)
			}
			i += size
		}
		if len(rs) == 0 {
			return nil, fmt.Errorf("%w: %q", ErrEmptyWord, s)
		}
		return rs, nil
	}

	type entry struct {
		runes []rune
		pat   pattern
	}
	entries := make([]entry, 0, len(list.Words)+len(list.Allow))
	categories := make(map[string]string)
	for _, w := range list.Words {
		rs, err := norm(w.Text)
		if err != nil {
			return nil, err
		}
		cat, ok := categories[w.Category]
		if !ok {
			cat = w.Category
			categories[cat] = cat
		}
		entries = append(entries, entry{rs, pattern{word: w.Text, category: cat}})
	}
	for _, a := range list.Allow {
		rs, err := norm(a)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry{rs, pattern{word: a, allow: true}})
	}

	// Number the alphabet by frequency so the busiest codes are small and
	// the double array packs densely.
	freq := make(map[rune]int)
	for _, e := range entries {
		for _, r := range e.runes {
			freq[r]++
		}
	}
	alphabet := make([]rune, 0, len(freq))
	for r := range freq {
		alphabet = append(alphabet, r)
	}
	slices.SortFunc(alphabet, func(a, b rune) int {
		return cmp.Or(cmp.Compare(freq[b], freq[a]), cmp.Compare(a, b))
	})
	for i, r := range alphabet {
		m.setCode(r, int32(i+1))
	}

	// Build the pointer trie.
	nodes := []tnode{{}}
	for _, e := range entries {
		n := int32(0)
		for _, r := range e.runes {
			c := m.code(r)
			i, found := slices.BinarySearch(nodes[n].codes, c)
			if found {
				n = nodes[n].children[i]
				continue
			}
			child := int32(len(nodes))
			nodes = append(nodes, tnode{})
			nodes[n].codes = slices.Insert(nodes[n].codes, i, c)
			nodes[n].children = slices.Insert(nodes[n].children, i, child)
			n = child
		}
		p := e.pat
		p.depth = int32(len(e.runes))
		if opts.WholeWords && !p.allow {
			p.edgeHead = wordRune(e.runes[0])
			p.edgeTail = wordRune(e.runes[len(e.runes)-1])
		}
		if m.duplicate(nodes[n].pats, p) {
			continue
		}
		m.pats = append(m.pats, p)
		id := int32(len(m.pats))
		if nodes[n].last == 0 {
			nodes[n].pats = id
		} else {
			m.pats[nodes[n].last-1].next = id
		}
		nodes[n].last = id
		m.ring = max(m.ring, int(p.depth))
		if p.allow {
			m.maxAllow = max(m.maxAllow, int(p.depth))
		} else {
			m.words++
		}
	}
	m.ring = ringSize(m.ring)
	m.place(nodes)
	m.asciiTable()
	return m, nil
}

// duplicate reports whether the patterns from first already hold p.
func (m *Matcher) duplicate(first int32, p pattern) bool {
	for id := first; id != 0; id = m.pats[id-1].next {
		q := m.pats[id-1]
		if q.allow == p.allow && q.category == p.category {
			return true
		}
	}
	return false
}

// ringSize returns the smallest power of two at least n.
func ringSize(n int) int {
	size := 1
	for size < n {
		size <<= 1
	}
	return size
}

// setCode records the code of a normalized rune.
func (m *Matcher) setCode(r rune, c int32) {
	if r < 0x10000 {
		page := m.pages[r>>8]
		if page == nil {
			page = new([256]int32)
			m.pages[r>>8] = page
		}
		page[r&0xFF] = c
		return
	}
	if m.astral == nil {
		m.astral = make(map[rune]int32)
	}
	m.astral[r] = c
}

// asciiTable precomputes the code of every normalized ASCII byte, or -1 for
// a separator.
func (m *Matcher) asciiTable() {
	for b := range m.ascii {
		r, ok := m.norm.rune(rune(b))
		if !ok {
			m.ascii[b] = -1
			continue
		}
		m.ascii[b] = m.code(r)
	}
}

// place lays the trie out as a double array and computes the failure and
// output links, breadth first.
func (m *Matcher) place(nodes []tnode) {
	d := newDoubleArray(len(nodes))
	at := make([]int32, len(nodes)) // trie node to cell
	out := []int32{nodes[0].pats}
	queue := []int32{0}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		node := &nodes[n]
		s := at[n]
		if len(node.codes) == 0 {
			continue
		}
		b := d.find(node.codes)
		d.cells[s].base = b
		for i, c := range node.codes {
			t := b + c
			d.take(t, s)
			child := node.children[i]
			at[child] = t
			for int(t) >= len(out) {
				out = append(out, 0)
			}
			out[t] = nodes[child].pats
			queue = append(queue, child)
		}
	}
	cells := d.cells
	out = append(out, make([]int32, len(cells)-len(out))...)
	link := make([]int32, len(cells))

	// Failure links, breadth first over the trie again.
	queue = append(queue[:0], 0)
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		s := at[n]
		for i, c := range nodes[n].codes {
			t := at[nodes[n].children[i]]
			f := int32(0)
			if s != 0 {
				for f = cells[s].fail; ; f = cells[f].fail {
					if g := goTo(cells, f, c); g >= 0 {
						f = g
						break
					}
					if f == 0 {
						break
					}
				}
			}
			cells[t].fail = f
			link[t] = cells[f].emit
			cells[t].emit = link[t]
			if out[t] != 0 {
				cells[t].emit = t
			}
			queue = append(queue, nodes[n].children[i])
		}
	}
	m.cells = cells
	m.out = out
	m.link = link
}

// goTo returns the child of s for code c, or -1.
func goTo(cells []state, s, c int32) int32 {
	t := cells[s].base + c
	if uint(t) < uint(len(cells)) && cells[t].check == s && cells[s].base > 0 {
		return t
	}
	return -1
}

// doubleArray allocates cells. Free cells form a doubly linked list in index
// order that find scans for a base; a cell that fails many probes leaves the
// list, so crowded regions are not rescanned, but stays free.
type doubleArray struct {
	cells      []state
	next, prev []int32 // free list; -1 ends
	listed     []bool
	tries      []uint8
	head, tail int32
}

func newDoubleArray(hint int) *doubleArray {
	d := &doubleArray{head: -1, tail: -1}
	d.grow(max(hint+hint/4, 256))
	d.cells[0].check = -2 // the root is nobody's child
	d.unlink(0)
	return d
}

// grow extends the array to at least n cells and appends the new ones to
// the free list.
func (d *doubleArray) grow(n int) {
	old := len(d.cells)
	if n <= old {
		return
	}
	n = max(n, old+old/2)
	for i := old; i < n; i++ {
		c := int32(i)
		d.cells = append(d.cells, state{check: -1})
		d.next = append(d.next, -1)
		d.prev = append(d.prev, d.tail)
		d.listed = append(d.listed, true)
		d.tries = append(d.tries, 0)
		if d.tail < 0 {
			d.head = c
		} else {
			d.next[d.tail] = c
		}
		d.tail = c
	}
}

// unlink removes cell c from the free list.
func (d *doubleArray) unlink(c int32) {
	if !d.listed[c] {
		return
	}
	d.listed[c] = false
	n, p := d.next[c], d.prev[c]
	if p < 0 {
		d.head = n
	} else {
		d.next[p] = n
	}
	if n < 0 {
		d.tail = p
	} else {
		d.prev[n] = p
	}
}

// take marks cell t as the child of s.
func (d *doubleArray) take(t, s int32) {
	d.grow(int(t) + 1)
	d.cells[t].check = s
	d.unlink(t)
}

// free reports whether cell t is free, growing the array to hold it.
func (d *doubleArray) free(t int32) bool {
	d.grow(int(t) + 1)
	return d.cells[t].check == -1
}

// find returns a base at which every code lands on a free cell.
func (d *doubleArray) find(codes []int32) int32 {
	first := codes[0]
	for p := d.head; p >= 0; {
		next := d.next[p]
		if b := p - first; b >= 1 && d.fits(b, codes) {
			return b
		}
		if d.tries[p]++; d.tries[p] >= 32 {
			d.unlink(p)
		}
		p = next
	}
	// No listed cell fits: place past the end, where every cell is free.
	return max(int32(len(d.cells))-first, 1)
}

func (d *doubleArray) fits(b int32, codes []int32) bool {
	for _, c := range codes {
		if !d.free(b + c) {
			return false
		}
	}
	return true
}
