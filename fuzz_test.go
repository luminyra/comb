package comb

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// FuzzMatch builds a matcher from fuzzed words and checks that every hit
// lies inside the text on rune boundaries, that the results agree with
// the brute-force reference, and that Mask keeps the rune count and the
// text outside hits.
func FuzzMatch(f *testing.F) {
	f.Add("敏感词\nsex\n[allow]\nEssex", "这是敏 感 词 and s.e.x in Essex", uint8(0))
	f.Add("ab\nb", "\xffａｂ\u200bb", uint8(1))
	f.Add("kiwi\tfruit", "KIWI kiwi ｋｉｗｉ", uint8(2))
	f.Add("0k", "ok OK 0K", uint8(3))
	f.Fuzz(func(t *testing.T, list, text string, mode uint8) {
		l, err := Parse(strings.NewReader(list), "c")
		if err != nil {
			return
		}
		opts := []Options{
			{},
			{Norm: Exact},
			{Norm: DefaultNorm | LookAlike, WholeWords: true},
			{Norm: Width | Case},
		}[mode%4]
		m, err := New(l, opts)
		if err != nil {
			return
		}
		bounds := map[int]bool{len(text): true}
		for i := range text {
			bounds[i] = true
		}
		all := m.FindAll(text)
		for _, x := range all {
			if x.Start < 0 || x.End > len(text) || x.Start >= x.End || !bounds[x.Start] || !bounds[x.End] {
				t.Fatalf("hit %v out of range or off a rune boundary in %q", x, text)
			}
		}
		if len(text) < 200 && len(l.Words)+len(l.Allow) < 50 {
			if want := reference(l, opts, text); !slices.Equal(all, want) {
				t.Fatalf("FindAll(%q) = %v, want %v", text, all, want)
			}
		}
		found := m.Find(text)
		if m.Contains(text) != (len(found) > 0) {
			t.Fatalf("Contains(%q) disagrees with Find %v", text, found)
		}
		masked := m.Mask(text, '*')
		if utf8.RuneCountInString(masked) != utf8.RuneCountInString(text) {
			t.Fatalf("Mask(%q) = %q changed the rune count", text, masked)
		}
		last := 0
		var rebuilt strings.Builder
		for _, x := range found {
			if x.Start < last {
				t.Fatalf("Find returned overlapping hits %v", found)
			}
			rebuilt.WriteString(text[last:x.Start])
			rebuilt.WriteString(strings.Repeat("*", utf8.RuneCountInString(text[x.Start:x.End])))
			last = x.End
		}
		rebuilt.WriteString(text[last:])
		if want := strings.ToValidUTF8(rebuilt.String(), "�"); strings.ToValidUTF8(masked, "�") != want {
			t.Fatalf("Mask(%q) = %q, want %q", text, masked, want)
		}
	})
}

// FuzzNormalize checks that normalization never panics and that a
// normalized string normalizes to itself under the default options for
// texts without look-alikes.
func FuzzNormalize(f *testing.F) {
	f.Add("Ｈｅｌｌｏ\u3000敏 感 词 ⓢ𝐞𝐱 ｶﾀｶﾅ")
	f.Fuzz(func(t *testing.T, s string) {
		for _, opts := range []Options{{}, {Norm: DefaultNorm | LookAlike}, {Norm: Exact}} {
			n := opts.Normalize(s)
			if !utf8.ValidString(n) {
				t.Fatalf("Normalize(%q) = %q is not valid UTF-8", s, n)
			}
			if opts.Norm == 0 && opts.Normalize(n) != n {
				t.Fatalf("Normalize is not idempotent on %q: %q then %q", s, n, opts.Normalize(n))
			}
		}
	})
}
