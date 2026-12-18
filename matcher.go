package comb

import (
	"cmp"
	"slices"
	"unicode/utf8"
)

// Match is a hit on a word in a text.
type Match struct {
	// Start and End are the byte offsets of the hit in the original text:
	// text[Start:End] is what was found, from the first matched character
	// to the last, including separators between them. Both fall on rune
	// boundaries.
	Start, End int
	// Word is the word as it appears in the list, before normalization.
	Word string
	// Category is the word's category.
	Category string
}

// Matcher finds the words of a list in texts. Create one with [New]. A
// Matcher is immutable and safe for concurrent use; a nil *Matcher finds
// nothing.
type Matcher struct {
	opts  Options
	norm  *normalizer
	cells []state
	out   []int32 // first pattern of a state, plus one
	link  []int32 // next emitting state down the suffix chain
	pats  []pattern
	ascii [utf8.RuneSelf]int32
	pages [256]*[256]int32
	// astral holds the codes of normalized runes above the BMP.
	astral   map[rune]int32
	ring     int // power of two at least the longest pattern
	maxAllow int // longest allowed word in normalized runes; 0 for none
	words    int
}

// Len returns the number of distinct words, not counting allowed words.
func (m *Matcher) Len() int {
	if m == nil {
		return 0
	}
	return m.words
}

// Options returns the options the matcher was built with.
func (m *Matcher) Options() Options {
	if m == nil {
		return Options{}
	}
	return m.opts
}

// Normalize returns s normalized as the matcher normalizes texts.
func (m *Matcher) Normalize(s string) string {
	if m == nil {
		return Options{}.Normalize(s)
	}
	return m.norm.string(s)
}

// code returns the code of a normalized rune, or 0 when no word holds it.
func (m *Matcher) code(r rune) int32 {
	if r < 0x10000 {
		if page := m.pages[r>>8]; page != nil {
			return page[r&0xFF]
		}
		return 0
	}
	return m.astral[r]
}

// Contains reports whether text holds a word. It stops at the first hit
// that no allowed word suppresses and does not allocate for words of up to
// 64 normalized characters.
func (m *Matcher) Contains(text string) bool {
	_, ok := m.First(text)
	return ok
}

// First returns the hit that ends first in text, or false when there is
// none. Like [Matcher.Contains], it stops scanning as soon as the hit is
// certain: with allowed words, once no allowed word can contain it.
func (m *Matcher) First(text string) (Match, bool) {
	if m == nil || len(m.pats) == 0 {
		return Match{}, false
	}
	var buf [8]Match // pending hits while allowed words may still cancel them
	_, hit, found := m.scan(text, buf[:0], true)
	return hit, found
}

// FindAll returns every hit in text, including hits that overlap, ordered
// by Start and then by End from the longest. Hits on words with the same
// normalized text but different categories are all reported.
func (m *Matcher) FindAll(text string) []Match {
	return m.AppendAll(nil, text)
}

// AppendAll appends the hits [Matcher.FindAll] returns to dst and returns
// the extended slice. Reuse dst to scan without allocating.
func (m *Matcher) AppendAll(dst []Match, text string) []Match {
	if m == nil || len(m.pats) == 0 {
		return dst
	}
	from := len(dst)
	dst, _, _ = m.scan(text, dst, false)
	sortMatches(dst[from:])
	return dst
}

// Find returns the hits in text chosen leftmost-longest: of the hits that
// overlap, the one that starts first wins, and of those that start
// together, the longest. The hits do not overlap and are ordered by Start;
// they are the ones [Matcher.Mask] and [Matcher.Replace] replace.
func (m *Matcher) Find(text string) []Match {
	return m.AppendFind(nil, text)
}

// AppendFind appends the hits [Matcher.Find] returns to dst and returns the
// extended slice.
func (m *Matcher) AppendFind(dst []Match, text string) []Match {
	from := len(dst)
	dst = m.AppendAll(dst, text)
	return append(dst[:from], leftmostLongest(dst[from:])...)
}

func sortMatches(ms []Match) {
	slices.SortStableFunc(ms, func(a, b Match) int {
		return cmp.Or(cmp.Compare(a.Start, b.Start), cmp.Compare(b.End, a.End))
	})
}

// leftmostLongest keeps the non-overlapping hits of sorted ms in place and
// returns them.
func leftmostLongest(ms []Match) []Match {
	keep := ms[:0]
	end := 0
	for _, x := range ms {
		if len(keep) == 0 || x.Start >= end {
			keep = append(keep, x)
			end = x.End
		}
	}
	return keep
}

// scan runs the automaton over text. In first mode it stops at the first
// confirmed hit and returns it; otherwise it appends every confirmed hit to
// dst and returns the extended slice. While it runs, dst[:done] are the
// confirmed hits and the rest are pending, in End order.
//
// A hit on an allowed word cancels the hits whose span it contains. It can
// end at the same position as the hit or later, so with allowed words a
// hit stays pending until no allowed word ending later could start at or
// before the hit's start.
func (m *Matcher) scan(text string, dst []Match, first bool) ([]Match, Match, bool) {
	var buf [64]int
	ring := buf[:]
	if m.ring > len(buf) {
		ring = make([]int, m.ring)
	}
	mask := m.ring - 1
	cells, pats, out, link := m.cells, m.pats, m.out, m.link
	allows := m.maxAllow > 0
	done := len(dst)

	var st int32
	pos := 0 // normalized runes so far
	for i := 0; i < len(text); {
		var c int32
		n := 1
		if b := text[i]; b < utf8.RuneSelf {
			c = m.ascii[b]
		} else {
			var r rune
			r, n = utf8.DecodeRuneInString(text[i:])
			if isKana(r) {
				r, n = m.norm.join(r, text[i:], n)
			}
			nr, ok := m.norm.rune(r)
			if !ok {
				i += n
				continue
			}
			c = m.code(nr)
		}
		if c < 0 {
			i += n
			continue
		}
		pos++
		ring[pos&mask] = i
		end := i + n
		i = end
		if c == 0 {
			st = 0
		} else {
			for {
				t := cells[st].base + c
				if uint(t) < uint(len(cells)) && cells[t].check == st {
					st = t
					break
				}
				if st == 0 {
					break
				}
				st = cells[st].fail
			}
		}

		// allowAt is the earliest start of the allowed hits ending here.
		allowAt := len(text)
		for e := cells[st].emit; e != 0; e = link[e] {
			for id := out[e]; id != 0; {
				p := &pats[id-1]
				id = p.next
				start := ring[(pos-int(p.depth)+1)&mask]
				if p.allow {
					allowAt = min(allowAt, start)
					dst = cancel(dst, done, start)
					continue
				}
				if allowAt <= start || (p.edgeHead || p.edgeTail) && !m.bounded(text, start, end, p) {
					continue
				}
				hit := Match{Start: start, End: end, Word: p.word, Category: p.category}
				if first && !allows {
					return dst, hit, true
				}
				dst = append(dst, hit)
			}
		}

		if !allows {
			done = len(dst)
			continue
		}
		// An allowed word ending later starts at normalized position
		// pos+2-maxAllow or after; it cannot contain a hit that starts
		// before that.
		horizon := len(text) + 1
		if back := pos + 2 - m.maxAllow; back <= pos {
			if back < 1 {
				continue
			}
			horizon = ring[back&mask]
		}
		for done < len(dst) && dst[done].Start < horizon {
			if first {
				return dst, dst[done], true
			}
			done++
		}
	}
	if first && done < len(dst) {
		return dst, dst[done], true
	}
	return dst, Match{}, false
}

// cancel drops the pending hits, dst[done:], that an allowed word starting
// at start contains. Pending hits end at or before the allowed word does.
func cancel(dst []Match, done, start int) []Match {
	keep := done
	for _, x := range dst[done:] {
		if x.Start < start {
			dst[keep] = x
			keep++
		}
	}
	return dst[:keep]
}

// bounded reports whether a hit on p at text[start:end] satisfies
// Options.WholeWords.
func (m *Matcher) bounded(text string, start, end int, p *pattern) bool {
	if p.edgeHead && start > 0 {
		if r, _ := utf8.DecodeLastRuneInString(text[:start]); wordRune(r) {
			return false
		}
	}
	if p.edgeTail && end < len(text) {
		if r, _ := utf8.DecodeRuneInString(text[end:]); wordRune(r) {
			return false
		}
	}
	return true
}
