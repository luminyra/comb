package comb

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// reference finds hits by brute force: it normalizes the text, compares
// every word at every position and filters the hits as the Matcher
// documents.
func reference(list List, opts Options, text string) []Match {
	n := newNormalizer(opts)
	type char struct {
		r          rune
		start, end int
	}
	var chars []char
	for i := 0; i < len(text); {
		r, w := utf8.DecodeRuneInString(text[i:])
		if nr, ok := n.rune(r); ok {
			chars = append(chars, char{nr, i, i + w})
		}
		i += w
	}
	norm := func(s string) []rune {
		var rs []rune
		for _, r := range s {
			if r, ok := n.rune(r); ok {
				rs = append(rs, r)
			}
		}
		return rs
	}
	find := func(word []rune, add func(start, end int)) {
		for i := 0; i+len(word) <= len(chars); i++ {
			ok := true
			for j, r := range word {
				if chars[i+j].r != r {
					ok = false
					break
				}
			}
			if ok {
				add(chars[i].start, chars[i+len(word)-1].end)
			}
		}
	}
	var allowed [][2]int
	for _, a := range list.Allow {
		find(norm(a), func(s, e int) { allowed = append(allowed, [2]int{s, e}) })
	}
	type key struct{ norm, cat string }
	seen := map[key]bool{}
	var hits []Match
	for _, w := range list.Words {
		rs := norm(w.Text)
		k := key{string(rs), w.Category}
		if seen[k] {
			continue
		}
		seen[k] = true
		find(rs, func(s, e int) {
			for _, a := range allowed {
				if a[0] <= s && a[1] >= e {
					return
				}
			}
			if opts.WholeWords {
				if wordRune(rs[0]) && s > 0 {
					if r, _ := utf8.DecodeLastRuneInString(text[:s]); wordRune(r) {
						return
					}
				}
				if wordRune(rs[len(rs)-1]) && e < len(text) {
					if r, _ := utf8.DecodeRuneInString(text[e:]); wordRune(r) {
						return
					}
				}
			}
			hits = append(hits, Match{Start: s, End: e, Word: w.Text, Category: w.Category})
		})
	}
	sortMatches(hits)
	return hits
}

var pieces = []string{"a", "b", "A", "ａ", "一", "二", ".", " ", "\u200b", "\xff", "é", "0", "o", "x"}

func randomString(rng *rand.Rand, maxLen int) string {
	var b strings.Builder
	for range rng.IntN(maxLen) + 1 {
		b.WriteString(pieces[rng.IntN(len(pieces))])
	}
	return b.String()
}

func randomList(rng *rand.Rand, opts Options) List {
	var l List
	for range rng.IntN(12) + 1 {
		w := randomString(rng, 4)
		if opts.Normalize(w) == "" {
			continue
		}
		l.Words = append(l.Words, Word{Text: w, Category: []string{"x", "y"}[rng.IntN(2)]})
	}
	for range rng.IntN(3) {
		w := randomString(rng, 5)
		if opts.Normalize(w) != "" {
			l.Allow = append(l.Allow, w)
		}
	}
	return l
}

func TestReference(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	optss := []Options{
		{},
		{Norm: Exact},
		{Norm: DefaultNorm | LookAlike, WholeWords: true},
		{Norm: Case | Separators, WholeWords: true},
	}
	for round := range 3000 {
		opts := optss[round%len(optss)]
		list := randomList(rng, opts)
		if len(list.Words) == 0 {
			continue
		}
		m, err := New(list, opts)
		if err != nil {
			t.Fatal(err)
		}
		for range 5 {
			text := randomString(rng, 30)
			want := reference(list, opts, text)
			got := m.FindAll(text)
			if !slices.Equal(got, want) {
				t.Fatalf("FindAll(%q) with %+v, %+v:\n got %v\nwant %v", text, list, opts, got, want)
			}
			first, ok := m.First(text)
			if ok != (len(want) > 0) || m.Contains(text) != ok {
				t.Fatalf("First(%q) with %+v: %v, want a hit: %v", text, list, ok, want)
			}
			if ok {
				least := slices.MinFunc(want, func(a, b Match) int { return a.End - b.End }).End
				if first.End != least || !slices.Contains(want, first) {
					t.Fatalf("First(%q) with %+v = %v, want one of %v ending at %d", text, list, first, want, least)
				}
			}
			checkFind(t, m.Find(text), want)
		}
	}
}

// checkFind checks the leftmost-longest selection against all hits.
func checkFind(t *testing.T, got, all []Match) {
	t.Helper()
	var want []Match
	end := 0
	for _, x := range all {
		if len(want) == 0 || x.Start >= end {
			want = append(want, x)
			end = x.End
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("Find = %v, want %v", got, want)
	}
}
