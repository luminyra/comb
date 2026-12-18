package comb

import (
	"errors"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

func mustNew(t testing.TB, l List, opts Options) *Matcher {
	t.Helper()
	m, err := New(l, opts)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func words(cat string, ws ...string) []Word {
	out := make([]Word, len(ws))
	for i, w := range ws {
		out[i] = Word{Text: w, Category: cat}
	}
	return out
}

func TestFindAll(t *testing.T) {
	m := mustNew(t, List{Words: words("x", "he", "she", "his", "hers")}, Options{})
	got := m.FindAll("ushers")
	want := []Match{{1, 4, "she", "x"}, {2, 6, "hers", "x"}, {2, 4, "he", "x"}}
	if !slices.Equal(got, want) {
		t.Fatalf("FindAll = %v, want %v", got, want)
	}
	if got := m.Find("ushers"); !slices.Equal(got, want[:1]) {
		t.Fatalf("Find = %v, want %v", got, want[:1])
	}
	if m.Len() != 4 {
		t.Fatalf("Len = %d", m.Len())
	}
}

func TestOffsetsInOriginal(t *testing.T) {
	m := mustNew(t, List{Words: words("demo", "蓝莓", "Kiwi")}, Options{})
	text := "我喜欢 蓝 · 莓 和 ＫＩＷＩ!"
	var got []string
	for _, x := range m.Find(text) {
		got = append(got, text[x.Start:x.End])
	}
	if want := []string{"蓝 · 莓", "ＫＩＷＩ"}; !slices.Equal(got, want) {
		t.Fatalf("hits = %q, want %q", got, want)
	}
}

func TestComposedOffsets(t *testing.T) {
	m := mustNew(t, List{Words: words("x", "ガス", "café", "ﾊﾟﾝ")}, Options{})
	tests := []struct {
		text string
		want []string
	}{
		{"ｶﾞｽ漏れ", []string{"ｶﾞｽ"}},
		{"カ\u3099ス", []string{"カ\u3099ス"}},
		{"カス ｶｽ ｶ゛ｽ", nil},
		{"une cafe\u0301! un café.", []string{"cafe", "café"}}, // a trailing mark is a separator
		{"CAFÉ", []string{"CAFÉ"}},
		{"パン ﾊﾟﾝ は\u309aん", []string{"パン", "ﾊﾟﾝ"}},
	}
	for _, tt := range tests {
		var got []string
		for _, x := range m.Find(tt.text) {
			got = append(got, tt.text[x.Start:x.End])
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("Find(%q) = %q, want %q", tt.text, got, tt.want)
		}
	}
}

func TestCategories(t *testing.T) {
	l := List{Words: []Word{{"melon", "ads"}, {"MELON", "ads"}, {"m e l o n", "fraud"}, {"grape", "ads"}}}
	m := mustNew(t, l, Options{})
	got := m.FindAll("a melon")
	want := []Match{{2, 7, "melon", "ads"}, {2, 7, "m e l o n", "fraud"}}
	if !slices.Equal(got, want) {
		t.Fatalf("FindAll = %v, want %v", got, want)
	}
	if got := m.Find("a melon"); !slices.Equal(got, want[:1]) {
		t.Fatalf("Find = %v", got)
	}
	if m.Len() != 3 {
		t.Fatalf("Len = %d, want 3", m.Len())
	}
}

func TestAllow(t *testing.T) {
	l := List{Words: words("x", "cunt", "rapes", "ass"), Allow: []string{"Scunthorpe", "grape", "class", "ass"}}
	m := mustNew(t, l, Options{})
	tests := []struct {
		text string
		want []string
	}{
		{"Scunthorpe", nil},
		{"S c u n t h o r p e", nil},
		{"Scunthorp cunt", []string{"cunt", "cunt"}},
		{"grapes", []string{"rapes"}},
		{"grape", nil},
		{"rapes", []string{"rapes"}},
		{"class", nil},
		{"ass", nil},
		{"cunt Scunthorpe cunt", []string{"cunt", "cunt"}},
	}
	for _, tt := range tests {
		var got []string
		for _, x := range m.Find(tt.text) {
			got = append(got, x.Word)
		}
		if tt.text == "Scunthorp cunt" {
			// "Scunthorp" lacks the allowed word's last letter.
			if len(got) != 2 {
				t.Errorf("Find(%q) = %v", tt.text, got)
			}
			continue
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("Find(%q) = %v, want %v", tt.text, got, tt.want)
		}
		if m.Contains(tt.text) != (len(tt.want) > 0) {
			t.Errorf("Contains(%q) = %v", tt.text, !(len(tt.want) > 0))
		}
	}
}

func TestAllowContains(t *testing.T) {
	m := mustNew(t, List{Words: words("x", "abc", "bc", "c"), Allow: []string{"xab", "bcd"}}, Options{})
	got := m.FindAll("xabcd")
	want := []Match{{1, 4, "abc", "x"}}
	if !slices.Equal(got, want) {
		t.Fatalf("FindAll = %v, want %v", got, want)
	}
	if x, ok := m.First("xabcd"); !ok || x != want[0] {
		t.Fatalf("First = %v, %v", x, ok)
	}
	if m.Contains("bcd") {
		t.Fatal("hits inside an allowed word reported")
	}
}

func TestAllowOnly(t *testing.T) {
	m := mustNew(t, List{Allow: []string{"fine"}}, Options{})
	if m.Contains("fine") || len(m.FindAll("fine")) != 0 || m.Len() != 0 {
		t.Fatal("an allowed word was reported")
	}
}

func TestWholeWords(t *testing.T) {
	l := List{Words: append(words("x", "sex", "anal", "中文"), Word{"ab中", "x"})}
	m := mustNew(t, l, Options{WholeWords: true})
	hit := map[string]bool{
		"sex": true, "s.e.x": true, "sex!": true, "a sex b": true, "我们sex": true, "sex吧": true,
		"Essex": false, "is excellent": false, "sexy": false, "analysis": false, "canal": false,
		"汉中文字": true, "x中文x": true, "abab中": false, "ab中文": true, "ab中x": true,
	}
	for text, want := range hit {
		if got := m.Contains(text); got != want {
			t.Errorf("Contains(%q) = %v, want %v", text, got, want)
		}
	}
	plain := mustNew(t, l, Options{})
	if !plain.Contains("Essex") {
		t.Error("without WholeWords Essex should match")
	}
}

func TestEmptyWord(t *testing.T) {
	for _, l := range []List{
		{Words: words("x", "...")},
		{Words: words("x", "")},
		{Words: words("x", "ok"), Allow: []string{" - "}},
	} {
		if _, err := New(l, Options{}); !errors.Is(err, ErrEmptyWord) {
			t.Errorf("New(%v) error = %v, want ErrEmptyWord", l, err)
		}
	}
	if _, err := New(List{Words: words("x", "...")}, Options{Norm: Exact}); err != nil {
		t.Errorf("Exact keeps punctuation: %v", err)
	}
}

func TestNilAndEmptyMatcher(t *testing.T) {
	var m *Matcher
	empty := mustNew(t, List{}, Options{})
	for _, m := range []*Matcher{m, empty} {
		if m.Contains("anything") || m.FindAll("x") != nil || m.Find("x") != nil || m.Mask("x", '*') != "x" {
			t.Fatal("empty matcher found something")
		}
		if _, ok := m.First("x"); ok {
			t.Fatal("First found something")
		}
	}
	if m.Len() != 0 || m.Options().Norm != 0 || m.Normalize("A b") != "ab" {
		t.Fatal("nil matcher accessors")
	}
	opts := Options{Norm: Exact}
	if got := mustNew(t, List{}, opts); got.Options().Norm != Exact || got.Normalize("A b") != "A b" {
		t.Fatal("Options or Normalize lost the options")
	}
}

func TestLongWordsAndAstral(t *testing.T) {
	long := strings.Repeat("长", 70) + "词"
	l := List{Words: words("x", long, "𠀀𠀁", "a"), Allow: []string{long + "尾"}}
	m := mustNew(t, l, Options{})
	text := "前" + strings.Repeat("长", 70) + "词后 𠀀 𠀁"
	got := m.FindAll(text)
	if len(got) != 2 || got[0].Word != long || got[1].Word != "𠀀𠀁" {
		t.Fatalf("FindAll = %v", got)
	}
	if m.Contains(long + "尾") {
		t.Fatal("hit inside the long allowed word")
	}
	if !m.Contains("a") {
		t.Fatal("short word missed")
	}
}

func TestFirst(t *testing.T) {
	m := mustNew(t, List{Words: words("x", "bcd", "c"), Allow: []string{"abcde"}}, Options{})
	if x, ok := m.First("abcdx bcd"); !ok || x.Word != "c" || x.Start != 2 {
		t.Fatalf("First = %v, %v", x, ok)
	}
	if _, ok := m.First("abcde"); ok {
		t.Fatal("hit inside allowed word")
	}
	if x, ok := m.First("abcd"); !ok || x.Word != "c" {
		t.Fatalf("First at the end of text = %v, %v", x, ok)
	}
}

func TestAppendReusesDst(t *testing.T) {
	m := mustNew(t, List{Words: words("x", "ab", "b")}, Options{})
	dst := []Match{{Word: "keep"}}
	dst = m.AppendAll(dst, "ab")
	if len(dst) != 3 || dst[0].Word != "keep" {
		t.Fatalf("AppendAll = %v", dst)
	}
	dst = m.AppendFind(dst[:1], "ab ab")
	if len(dst) != 3 || dst[0].Word != "keep" || dst[1].Word != "ab" || dst[2].Start != 3 {
		t.Fatalf("AppendFind = %v", dst)
	}
	if n := testing.AllocsPerRun(100, func() { dst = m.AppendAll(dst[:0], "xx ab yy b") }); n != 0 {
		t.Fatalf("AppendAll allocates %v times", n)
	}
	if n := testing.AllocsPerRun(100, func() { m.Contains("一二三 xx ab") }); n != 0 {
		t.Fatalf("Contains allocates %v times", n)
	}
	allowed := mustNew(t, List{Words: words("x", "ab", "b"), Allow: []string{"abc"}}, Options{})
	if n := testing.AllocsPerRun(100, func() { allowed.Contains("abc ab") }); n != 0 {
		t.Fatalf("Contains with allowed words allocates %v times", n)
	}
}

func TestConcurrentUse(t *testing.T) {
	m := mustNew(t, List{Words: words("x", "蓝莓", "kiwi")}, Options{})
	done := make(chan bool)
	for range 8 {
		go func() {
			ok := true
			for range 1000 {
				ok = ok && m.Contains("吃蓝莓") && m.Mask("KIWI!", '*') == "****!"
			}
			done <- ok
		}()
	}
	for range 8 {
		if !<-done {
			t.Fatal("concurrent scans disagree")
		}
	}
}

// TestReferenceLarge exercises the double array with a big alphabet and
// many shared prefixes.
func TestReferenceLarge(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	var l List
	for range 3000 {
		var b strings.Builder
		for range 1 + rng.IntN(4) {
			b.WriteRune(rune(0x4E00 + rng.IntN(60)))
		}
		if rng.IntN(3) == 0 {
			b.WriteString(latinWord(rng)[:2])
		}
		l.Words = append(l.Words, Word{Text: b.String(), Category: "c"})
	}
	for range 30 {
		l.Allow = append(l.Allow, l.Words[rng.IntN(len(l.Words))].Text+"尾")
	}
	m := mustNew(t, l, Options{})
	for range 20 {
		var b strings.Builder
		for range 400 {
			if rng.IntN(10) == 0 {
				b.WriteString(" ")
			}
			b.WriteRune(rune(0x4E00 + rng.IntN(64)))
		}
		text := b.String()
		if got, want := m.FindAll(text), reference(l, Options{}, text); !slices.Equal(got, want) {
			t.Fatalf("FindAll differs from the reference: %d vs %d hits", len(got), len(want))
		}
	}
}
