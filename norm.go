package comb

import (
	"maps"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Norm selects the normalization steps a [Matcher] applies to its words and
// to every text it scans. The zero value means [DefaultNorm]; use [Exact] to
// turn every step off.
type Norm uint8

const (
	// Width folds full-width ASCII to ASCII, the ideographic space to a
	// space, half-width katakana and CJK punctuation to their full-width
	// forms, and decorative compatibility letters and digits, such as
	// circled, parenthesized, squared, mathematical, superscript and
	// regional indicator forms, to plain ASCII letters and digits. It also
	// joins a kana and the half-width or combining voiced or semi-voiced
	// sound mark that follows it into one character, so "ｶﾞ" is "ガ".
	Width Norm = 1 << iota
	// Case applies Unicode simple case folding, so "ABC", "abc" and
	// "ａｂｃ" (with Width) are the same.
	Case
	// Separators drops separator and noise characters, as reported by
	// Options.Separator or [IsSeparator], from words and texts, so that
	// "s.e.x" and "敏 感 词" match "sex" and "敏感词". When the separator
	// drops the combining marks of U+0300 to U+036F, as IsSeparator does,
	// Latin letters precomposed with such marks are reduced to their base
	// letters too, so "café" is "cafe" however its accent is encoded.
	Separators
	// LookAlike maps characters that resemble others, such as "0" to "o",
	// "@" to "a" or Cyrillic "а" to Latin "a", using Options.LookAlikes or
	// [LookAlikes]. It is not part of DefaultNorm because it conflates
	// digits with letters.
	LookAlike
	// Exact turns off every step. It overrides the other flags.
	Exact
)

// DefaultNorm is the normalization of the zero [Options]: width, case and
// separators.
const DefaultNorm = Width | Case | Separators

// Options configure [New]. The zero value applies [DefaultNorm].
type Options struct {
	// Norm selects the normalization steps. Zero means DefaultNorm.
	Norm Norm
	// Separator reports the characters that the Separators step drops.
	// Nil means IsSeparator.
	Separator func(r rune) bool
	// LookAlikes maps a character to the one it resembles for the
	// LookAlike step. Nil means the table [LookAlikes] returns. Keys and
	// values are compared after the Width and Case steps.
	LookAlikes map[rune]rune
	// Fold, when set, maps each character after the other folds and
	// before separators are dropped. Use it for foldings comb does not
	// ship, such as Traditional to Simplified Chinese. It must be
	// deterministic and safe for concurrent use.
	Fold func(r rune) rune
	// WholeWords rejects a hit on a word that starts or ends with a letter
	// or digit of a script written with spaces, such as Latin or Cyrillic,
	// when the original text continues with a letter or digit of such a
	// script on that side. "sex" then matches "s.e.x" and "sex!" but not
	// "Essex" or "is excellent". Han, kana, Hangul, Thai, Lao, Khmer and
	// Myanmar letters never need a boundary.
	WholeWords bool
}

// Normalize returns s as the options normalize it before matching. Use it to
// show what a word becomes or to store a normalized nickname for uniqueness
// checks.
func (o Options) Normalize(s string) string {
	return newNormalizer(o).string(s)
}

func (n *normalizer) string(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		r, ok, size := n.next(s[i:])
		if ok {
			b.WriteRune(r)
		}
		i += size
	}
	return b.String()
}

// normalizer is the compiled form of the normalization options.
type normalizer struct {
	norm    Norm
	sep     func(rune) bool
	look    map[rune]rune
	fold    func(rune) rune
	hanFast bool // Han ideographs normalize to themselves
	accents bool // the separator drops every mark of U+0300 to U+036F
}

func newNormalizer(o Options) *normalizer {
	n := &normalizer{norm: o.Norm, fold: o.Fold}
	switch {
	case n.norm == 0:
		n.norm = DefaultNorm
	case n.norm&Exact != 0:
		n.norm = 0
	}
	if n.norm&Separators != 0 {
		n.sep = o.Separator
		if n.sep == nil {
			n.sep = IsSeparator
		}
		n.accents = true
		for r := rune(0x300); r <= 0x36F && n.accents; r++ {
			n.accents = n.sep(r)
		}
	}
	if n.norm&LookAlike != 0 {
		if o.LookAlikes == nil {
			n.look = lookAlikes
		} else {
			n.look = maps.Clone(o.LookAlikes)
		}
	}
	n.hanFast = n.fold == nil && o.Separator == nil
	for k := range n.look {
		if isHan(k) {
			n.hanFast = false
		}
	}
	return n
}

func isHan(r rune) bool { return r >= 0x4E00 && r <= 0x9FFF }

// next normalizes the character at the start of s, which is not empty,
// together with the voiced sound mark after it that the Width step joins to
// it. It returns the rune, false when the Separators step drops it, and the
// number of bytes read.
func (n *normalizer) next(s string) (rune, bool, int) {
	r, size := utf8.DecodeRuneInString(s)
	if isKana(r) {
		r, size = n.join(r, s, size)
	}
	r, ok := n.rune(r)
	return r, ok, size
}

// isKana reports the characters that may take a voiced sound mark.
func isKana(r rune) bool { return r >= 0x3040 && r <= 0x30FF || r >= 0xFF66 && r <= 0xFF9D }

// join returns kana r, the first size bytes of s, joined with the voiced
// sound mark after it when the Width step applies, and the bytes they span.
func (n *normalizer) join(r rune, s string, size int) (rune, int) {
	if n.norm&Width == 0 {
		return r, size
	}
	mark, w := utf8.DecodeRuneInString(s[size:])
	if v := voiced(foldWidth(r), mark); v != 0 {
		return v, size + w
	}
	return r, size
}

// voiced returns kana with the voiced (dakuten) or semi-voiced (handakuten)
// sound mark joined, when mark is one in half-width or combining form and
// the pair has a precomposed character, or else 0.
func voiced(kana, mark rune) rune {
	switch mark {
	case 0xFF9E, 0x3099:
		switch {
		case strings.ContainsRune("かきくけこさしすせそたちつてとはひふへほゝカキクケコサシスセソタチツテトハヒフヘホヽ", kana):
			return kana + 1
		case kana == 'う' || kana == 'ウ':
			return kana + 0x4E
		case kana >= 'ワ' && kana <= 'ヲ':
			return kana + 8
		}
	case 0xFF9F, 0x309A:
		if strings.ContainsRune("はひふへほハヒフヘホ", kana) {
			return kana + 2
		}
	}
	return 0
}

// rune normalizes r. It reports false when the Separators step drops it.
func (n *normalizer) rune(r rune) (rune, bool) {
	if n.hanFast && isHan(r) {
		return r, true
	}
	if n.norm&Width != 0 {
		r = foldWidth(r)
	}
	if n.accents { // part of Separators, early so Case and LookAlike see the base letter
		r = baseLetter(r)
	}
	if n.norm&Case != 0 {
		r = foldCase(r)
	}
	if n.look != nil {
		if v, ok := n.look[r]; ok {
			r = v
		}
	}
	if n.fold != nil {
		r = n.fold(r)
	}
	if n.sep != nil && n.sep(r) {
		return r, false
	}
	return r, true
}

// halfKana lists the full-width forms of U+FF65 to U+FF9F in order.
var halfKana = []rune("・ヲァィゥェォャュョッーアイウエオカキクケコサシスセソタチツテトナニヌネノハヒフヘホマミムメモヤユヨラリルレロワン゛゜")

// halfForms lists the full-width forms of U+FFE0 to U+FFEE in order; zero
// marks unassigned code points.
var halfForms = [...]rune{0xA2, 0xA3, 0xAC, 0xAF, 0xA6, 0xA5, 0x20A9, 0, 0x2502, 0x2190, 0x2191, 0x2192, 0x2193, 0x25A0, 0x25CB}

// superDigits maps the superscript and subscript digits.
var superDigits = map[rune]rune{0xB9: '1', 0xB2: '2', 0xB3: '3'}

// foldWidth implements the Width step.
func foldWidth(r rune) rune {
	switch {
	case r < 0xB2:
		return r
	case r >= 0xFF01 && r <= 0xFF5E:
		return r - 0xFEE0
	case r == 0x3000:
		return ' '
	case r == 0xFF5F:
		return 0x2985
	case r == 0xFF60:
		return 0x2986
	case r >= 0xFF61 && r <= 0xFF64:
		return [...]rune{0x3002, 0x300C, 0x300D, 0x3001}[r-0xFF61]
	case r >= 0xFF65 && r <= 0xFF9F:
		return halfKana[r-0xFF65]
	case r >= 0xFFE0 && r <= 0xFFEE:
		if f := halfForms[r-0xFFE0]; f != 0 {
			return f
		}
		return r
	case r < 0x2070:
		if d, ok := superDigits[r]; ok {
			return d
		}
		return r
	case r <= 0x2079:
		if r >= 0x2074 || r == 0x2070 {
			return '0' + r - 0x2070
		}
		return r
	case r >= 0x2080 && r <= 0x2089:
		return '0' + r - 0x2080
	case r >= 0x2460 && r <= 0x2468: // ①
		return '1' + r - 0x2460
	case r >= 0x2474 && r <= 0x247C: // ⑴
		return '1' + r - 0x2474
	case r >= 0x2488 && r <= 0x2490: // ⒈
		return '1' + r - 0x2488
	case r >= 0x249C && r <= 0x24B5: // ⒜
		return 'a' + r - 0x249C
	case r >= 0x24B6 && r <= 0x24CF: // Ⓐ
		return 'A' + r - 0x24B6
	case r >= 0x24D0 && r <= 0x24E9: // ⓐ
		return 'a' + r - 0x24D0
	case r == 0x24EA || r == 0x24FF: // ⓪ ⓿
		return '0'
	case r >= 0x24F5 && r <= 0x24FD: // ⓵
		return '1' + r - 0x24F5
	case r >= 0x2776 && r <= 0x277E: // ❶
		return '1' + r - 0x2776
	case r >= 0x2780 && r <= 0x2788: // ➀
		return '1' + r - 0x2780
	case r >= 0x278A && r <= 0x2792: // ➊
		return '1' + r - 0x278A
	case r >= 0x1D400 && r <= 0x1D6A3: // mathematical alphanumeric letters
		if i := (r - 0x1D400) % 52; i < 26 {
			return 'A' + i
		} else {
			return 'a' + i - 26
		}
	case r >= 0x1D7CE && r <= 0x1D7FF: // mathematical digits
		return '0' + (r-0x1D7CE)%10
	case r >= 0x1F130 && r <= 0x1F149: // 🄰 squared
		return 'A' + r - 0x1F130
	case r >= 0x1F150 && r <= 0x1F169: // 🅐 negative circled
		return 'A' + r - 0x1F150
	case r >= 0x1F170 && r <= 0x1F189: // 🅰 negative squared
		return 'A' + r - 0x1F170
	case r >= 0x1F1E6 && r <= 0x1F1FF: // 🇦 regional indicators
		return 'A' + r - 0x1F1E6
	}
	return r
}

// Base letters of the Latin letters of U+00C0 to U+024F and U+1E00 to
// U+1EFF whose canonical decomposition is an ASCII letter followed by marks
// of U+0300 to U+036F, by code point; '.' marks the others. Generated with
// golang.org/x/text/unicode/norm.
const (
	latinBases    = "AAAAAA.CEEEEIIII.NOOOOO..UUUUY..aaaaaa.ceeeeiiii.nooooo..uuuuy.yAaAaAaCcCcCcCcDd..EeEeEeEeEeGgGgGgGgHh..IiIiIiIiI...JjKk.LlLlLl....NnNnNn...OoOoOo..RrRrRrSsSsSsSsTtTt..UuUuUuUuUuUuWwYyYZzZzZz.................................Oo.............Uu............................AaIiOoUuUuUuUuUu.AaAa....GgKkOoOo..j...Gg..NnAa....AaAaEeEeIiIiOoOoRrRrUuUuSsTt..Hh......AaEeOoOoOoOoYy............................"
	latinAddBases = "AaBbBbBbCcDdDdDdDdDdEeEeEeEeEeFfGgHhHhHhHhHhIiIiKkKkKkLlLlLlLlMmMmMmNnNnNnNnOoOoOoOoPpPpRrRrRrRrSsSsSsSsSsTtTtTtTtUuUuUuUuUuVvVvWwWwWwWwWwXxXxYyZzZzZzhtwy......AaAaAaAaAaAaAaAaAaAaAaAaEeEeEeEeEeEeEeEeIiIiOoOoOoOoOoOoOoOoOoOoOoOoUuUuUuUuUuUuUuYyYyYyYy......"
)

// baseLetter returns the base letter of a Latin letter with accents, such
// as "e" for "é", or r itself.
func baseLetter(r rune) rune {
	var b byte = '.'
	switch {
	case r < 0xC0:
	case r <= 0x24F:
		b = latinBases[r-0xC0]
	case r >= 0x1E00 && r <= 0x1EFF:
		b = latinAddBases[r-0x1E00]
	}
	if b == '.' {
		return r
	}
	return rune(b)
}

// foldCase implements the Case step: the lower-case member of the rune's
// simple case folding orbit, or the rune itself when it has none.
func foldCase(r rune) rune {
	if r < utf8.RuneSelf {
		if 'A' <= r && r <= 'Z' {
			return r + 'a' - 'A'
		}
		return r
	}
	if caseless(r) || unicode.SimpleFold(r) == r {
		return r
	}
	least := r
	for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
		least = min(least, f)
	}
	lower := unicode.ToLower(least)
	for f := unicode.SimpleFold(least); f != least; f = unicode.SimpleFold(f) {
		if f == lower {
			return lower
		}
	}
	return least
}

// caseless reports ranges that hold no cased letters, so foldCase can skip
// the table search for CJK text.
func caseless(r rune) bool {
	return r >= 0x2E80 && r <= 0xA63F || r >= 0xAC00 && r <= 0xD7FF || r >= 0xF900 && r <= 0xFAFF
}

// IsSeparator is the default for Options.Separator. It reports white space,
// punctuation, symbols (including emoji and skin tone modifiers), control
// and format characters (including zero-width spaces, joiners and the byte
// order mark), variation selectors, combining marks of the Latin-oriented
// combining blocks (used for "Zalgo" text and keycaps) and the invisible
// Hangul fillers. Letters, digits and other marks are kept.
func IsSeparator(r rune) bool {
	if r < utf8.RuneSelf {
		return !('a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || '0' <= r && r <= '9')
	}
	switch {
	case r >= 0xFE00 && r <= 0xFE0F, r >= 0xE0100 && r <= 0xE01EF: // variation selectors
		return true
	case r >= 0x0300 && r <= 0x036F, r >= 0x1AB0 && r <= 0x1AFF, r >= 0x1DC0 && r <= 0x1DFF,
		r >= 0x20D0 && r <= 0x20FF, r >= 0xFE20 && r <= 0xFE2F: // combining marks
		return true
	case r == 0x115F, r == 0x1160, r == 0x3164, r == 0xFFA0: // Hangul fillers
		return true
	case isHan(r):
		return false
	}
	return unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) ||
		unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Cc, r) || unicode.Is(unicode.Zs, r)
}

// lookAlikes is the default LookAlike table. Keys are as the Width and Case
// steps leave them.
var lookAlikes = map[rune]rune{
	'0': 'o', '1': 'i', 'l': 'i', '!': 'i', '|': 'i', '3': 'e', '4': 'a', '@': 'a',
	'5': 's', '$': 's', '7': 't', '+': 't',
	// Cyrillic
	'а': 'a', 'е': 'e', 'ё': 'e', 'к': 'k', 'о': 'o', 'р': 'p', 'с': 'c', 'у': 'y',
	'х': 'x', 'і': 'i', 'ї': 'i', 'ј': 'j', 'ѕ': 's',
	// Greek
	'α': 'a', 'ε': 'e', 'ι': 'i', 'κ': 'k', 'ν': 'v', 'ο': 'o', 'ρ': 'p', 'υ': 'u', 'χ': 'x',
}

// LookAlikes returns a copy of the default table for the [LookAlike] step:
// digits and symbols that stand for letters ("0" for "o", "1", "l", "!" and
// "|" for "i", "3" for "e", "4" and "@" for "a", "5" and "$" for "s", "7"
// and "+" for "t") and lower-case Cyrillic and Greek letters shaped like
// Latin ones. Change the copy and set it as Options.LookAlikes to adjust it.
func LookAlikes() map[rune]rune { return maps.Clone(lookAlikes) }

// wordRune reports a letter or digit of a script written with spaces between
// words, for Options.WholeWords.
func wordRune(r rune) bool {
	if r < utf8.RuneSelf {
		return 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || '0' <= r && r <= '9'
	}
	if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
		return false
	}
	return !unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul,
		unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar)
}
