package comb

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestMask(t *testing.T) {
	m := mustNew(t, List{Words: append(words("ads", "蓝莓", "melon"), Word{"spam", "fraud"})}, Options{})
	tests := []struct{ in, want string }{
		{"吃 蓝 莓 吧", "吃 *** 吧"},
		{"Melon, MELON!", "*****, *****!"},
		{"ｍｅｌｏｎ", "*****"},
		{"nothing here", "nothing here"},
		{"m.e.l.o.n spam", "********* ****"},
	}
	for _, tt := range tests {
		got := m.Mask(tt.in, '*')
		if got != tt.want {
			t.Errorf("Mask(%q) = %q, want %q", tt.in, got, tt.want)
		}
		if utf8.RuneCountInString(got) != utf8.RuneCountInString(tt.in) {
			t.Errorf("Mask(%q) changed the rune count", tt.in)
		}
	}
	got := m.Replace("melon and spam", func(x Match) string {
		if x.Category == "fraud" {
			return "[removed]"
		}
		return "***"
	})
	if want := "*** and [removed]"; got != want {
		t.Errorf("Replace = %q, want %q", got, want)
	}
	many := strings.Repeat("melon ", 40)
	if got := m.Mask(many, '#'); got != strings.Repeat("##### ", 40) {
		t.Errorf("Mask of many hits = %q", got)
	}
}
