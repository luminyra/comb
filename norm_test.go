package comb

import (
	"testing"
	"unicode"
)

func TestNormalize(t *testing.T) {
	tests := []struct {
		opts Options
		in   string
		want string
	}{
		{Options{}, "Ｈｅｌｌｏ\u3000Ｗｏｒｌｄ！", "helloworld"},
		{Options{}, "敏 感·词", "敏感词"},
		{Options{}, "s.e.x", "sex"},
		{Options{}, "s\u200be\u200dx\ufe0f", "sex"},
		{Options{}, "ⓈⒺⓍ ⓢⓔⓧ ⒮", "sexsexs"},
		{Options{}, "𝐒𝐞𝐱 𝟏𝟐𝟑 𝓢𝔢𝔵", "sex123sex"},
		{Options{}, "🅂🄴🅇 🅢🅔🅧 🇸", "sexsexs"},
		{Options{}, "①②⑨⑴⒐❶➀➊⓪⓿⓵", "1291911100" + "1"},
		{Options{}, "¹²³⁰⁴⁹₀₉", "12304909"},
		{Options{}, "ｶﾀｶﾅ｡｢｣､", "カタカナ"},
		{Options{Norm: Width}, "ｶﾀｶﾅ｡｢｣､ ｟｠ ￥￦￨￭ \uffe7", "カタカナ。「」、 ⦅⦆ ¥₩│■ \uffe7"},
		{Options{Norm: Width}, "ⁱ\u2072", "ⁱ\u2072"},
		{Options{}, "KELVIN K ſ ΣΑΣ ǅ", "kelvinksσασǆ"},
		{Options{Norm: Case}, "İ ß", "İ ß"},
		{Options{}, "z\u0301a\u0332l\u20e3g", "zalg"},
		{Options{}, "Café cafe\u0301 ÉTÉ İ ệ ĺ", "cafecafeeteiel"},
		{Options{Norm: DefaultNorm | LookAlike}, "ĺ l\u0301", "ii"},
		{Options{Norm: Width | Case}, "Café", "café"},
		{Options{Norm: Separators, Separator: func(r rune) bool { return r == ' ' }}, "é e\u0301", "ée\u0301"},
		{Options{}, "ｶﾞｽ ﾊﾟﾝ ｳﾞ ﾜﾞ ｦﾞ", "ガスパンヴヷヺ"},
		{Options{}, "か\u3099 は\u309a ゝ\u3099 ヽ\u3099", "がぱゞヾ"},
		{Options{}, "ｱﾞ ﾞｶ カ゛", "アカカ"},
		{Options{Norm: Width}, "ｱﾞﾟ", "ア゛゜"},
		{Options{Norm: Case}, "ｶﾞ", "ｶﾞ"},
		{Options{}, "\u3164a\uffa0", "a"},
		{Options{Norm: Exact}, "Ａ B", "Ａ B"},
		{Options{Norm: Exact | Case}, "Ａ B", "Ａ B"},
		{Options{Norm: DefaultNorm | LookAlike}, "$3x 5ех @ll 0K", "sexsexaiiok"},
		{Options{Norm: DefaultNorm | LookAlike, LookAlikes: map[rune]rune{'9': 'g', '口': '日'}}, "9口0", "g日0"},
		{Options{Norm: Separators, Separator: func(r rune) bool { return r == '-' }}, "a-b c", "ab c"},
		{Options{Fold: func(r rune) rune {
			if r == '詞' {
				return '词'
			}
			return r
		}}, "敏感詞", "敏感词"},
	}
	for _, tt := range tests {
		if got := tt.opts.Normalize(tt.in); got != tt.want {
			t.Errorf("Normalize(%q) with %+v = %q, want %q", tt.in, tt.opts.Norm, got, tt.want)
		}
	}
}

func TestCaselessRanges(t *testing.T) {
	for r := rune(0); r <= 0x10FFFF; r++ {
		if caseless(r) && unicode.SimpleFold(r) != r {
			t.Fatalf("%U is in a caseless range but folds", r)
		}
	}
}

func TestFoldCaseOrbits(t *testing.T) {
	// Every member of an orbit folds to the same rune, which is a member.
	for r := rune(0); r <= 0x1FFFF; r++ {
		f := foldCase(r)
		if foldCase(f) != f {
			t.Fatalf("foldCase(%U) = %U, which folds to %U", r, f, foldCase(f))
		}
		for o := unicode.SimpleFold(r); o != r; o = unicode.SimpleFold(o) {
			if foldCase(o) != f {
				t.Fatalf("foldCase(%U) = %U but foldCase(%U) = %U", r, f, o, foldCase(o))
			}
		}
	}
}

func TestIsSeparator(t *testing.T) {
	for _, r := range "  \t\n.,!?*_-~+$^@#，。！？、·…—“”「」【】《》😀👍🏻\u200b\u200c\u200d\ufeff\ufe0f\u3000\u20e3\U000E0100" {
		if !IsSeparator(r) {
			t.Errorf("IsSeparator(%U) = false", r)
		}
	}
	for _, r := range "aZ09中文かカ한กéßя\u0e31" {
		if IsSeparator(r) {
			t.Errorf("IsSeparator(%U) = true", r)
		}
	}
}

func TestLookAlikesCopy(t *testing.T) {
	m := LookAlikes()
	m['0'] = 'x'
	if LookAlikes()['0'] != 'o' {
		t.Fatal("LookAlikes returned the shared table")
	}
}

func TestWordRune(t *testing.T) {
	for r, want := range map[rune]bool{'a': true, '7': true, 'я': true, 'é': true, '中': false, 'か': false, '한': false, 'ก': false, '.': false, ' ': false, '٣': true} {
		if wordRune(r) != want {
			t.Errorf("wordRune(%q) = %v", r, !want)
		}
	}
}
