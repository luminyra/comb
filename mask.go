package comb

import (
	"strings"
	"unicode/utf8"
)

// Mask returns text with every rune of each hit [Matcher.Find] reports
// replaced by with, such as '*'. The result has as many runes as text, and
// the text between hits, separators included, is unchanged. Separators
// inside a hit are masked too, so "敏 感 词" becomes "*****".
func (m *Matcher) Mask(text string, with rune) string {
	return m.replace(text, func(b *strings.Builder, text string, _ Match) {
		for range utf8.RuneCountInString(text) {
			b.WriteRune(with)
		}
	})
}

// Replace returns text with each hit [Matcher.Find] reports replaced by what
// fn returns for it. The text between hits is unchanged. Return a constant,
// such as "***", to hide the length of the hit, or choose by Category.
func (m *Matcher) Replace(text string, fn func(Match) string) string {
	return m.replace(text, func(b *strings.Builder, _ string, x Match) {
		b.WriteString(fn(x))
	})
}

func (m *Matcher) replace(text string, write func(b *strings.Builder, hit string, x Match)) string {
	var buf [16]Match
	hits := m.AppendFind(buf[:0], text)
	if len(hits) == 0 {
		return text
	}
	var b strings.Builder
	b.Grow(len(text))
	last := 0
	for _, x := range hits {
		b.WriteString(text[last:x.Start])
		write(&b, text[x.Start:x.End], x)
		last = x.End
	}
	b.WriteString(text[last:])
	return b.String()
}
