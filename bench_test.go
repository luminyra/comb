package comb

import (
	"context"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
	"unsafe"
)

// The benchmarks use made-up words: random strings of common Han characters
// and of lower-case Latin letters.

func hanWord(rng *rand.Rand) string {
	var b strings.Builder
	for range 2 + rng.IntN(3) {
		b.WriteRune(rune(0x4E00 + rng.IntN(3500)))
	}
	return b.String()
}

func latinWord(rng *rand.Rand) string {
	var b strings.Builder
	for range 5 + rng.IntN(5) {
		b.WriteByte(byte('a' + rng.IntN(26)))
	}
	return b.String()
}

func benchList(n int) List {
	rng := rand.New(rand.NewPCG(7, uint64(n)))
	l := List{Words: make([]Word, n)}
	for i := range l.Words {
		w := hanWord(rng)
		if i%2 == 1 {
			w = latinWord(rng)
		}
		l.Words[i] = Word{Text: w, Category: "c" + strconv.Itoa(i%4)}
	}
	return l
}

// benchText returns about size bytes of random Han or Latin text with
// punctuation and a word of the list every few hundred bytes.
func benchText(l List, han bool, size int, hits bool) string {
	rng := rand.New(rand.NewPCG(9, 9))
	var b strings.Builder
	for b.Len() < size {
		switch k := rng.IntN(100); {
		case k == 0 && hits:
			b.WriteString(l.Words[rng.IntN(len(l.Words))].Text)
		case k < 8:
			if han {
				b.WriteString("，")
			} else {
				b.WriteString(", ")
			}
		case han:
			b.WriteRune(rune(0x4E00 + rng.IntN(3500)))
		default:
			b.WriteString(latinWord(rng))
			b.WriteByte(' ')
		}
	}
	return b.String()
}

func BenchmarkNew(b *testing.B) {
	for _, n := range []int{10_000, 100_000} {
		l := benchList(n)
		b.Run("words="+strconv.Itoa(n), func(b *testing.B) {
			var m *Matcher
			for b.Loop() {
				var err error
				if m, err = New(l, Options{}); err != nil {
					b.Fatal(err)
				}
			}
			b.ReportMetric(float64(m.footprint())/(1<<20), "MiB")
			b.ReportMetric(float64(len(m.cells)), "cells")
		})
	}
}

func BenchmarkScan(b *testing.B) {
	for _, n := range []int{10_000, 100_000} {
		l := benchList(n)
		m, err := New(l, Options{})
		if err != nil {
			b.Fatal(err)
		}
		for _, script := range []string{"han", "latin"} {
			text := benchText(l, script == "han", 64<<10, true)
			clean := cleanText(m, benchText(l, script == "han", 64<<10, false))
			name := "words=" + strconv.Itoa(n) + "/" + script
			b.Run(name+"/FindAll", func(b *testing.B) {
				var dst []Match
				b.SetBytes(int64(len(text)))
				for b.Loop() {
					dst = m.AppendAll(dst[:0], text)
				}
			})
			b.Run(name+"/Contains", func(b *testing.B) {
				b.SetBytes(int64(len(clean)))
				for b.Loop() {
					m.Contains(clean)
				}
			})
		}
	}
}

func BenchmarkMessage(b *testing.B) {
	l := benchList(10_000)
	m, err := New(l, Options{})
	if err != nil {
		b.Fatal(err)
	}
	msg := "今天晚上一起去吃饭吗？我在公司楼下等你，带上" + l.Words[0].Text + "。"
	b.Run("Contains", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			m.Contains(msg)
		}
	})
	b.Run("Mask", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			m.Mask(msg, '*')
		}
	})
}

// cleanText cuts the hits out of text until none is left, for measuring a
// full scan with Contains.
func cleanText(m *Matcher, text string) string {
	for {
		hits := m.Find(text)
		if len(hits) == 0 {
			return text
		}
		text = m.Replace(text, func(Match) string { return "" })
	}
}

// footprint estimates the bytes the matcher holds, for the benchmarks.
func (m *Matcher) footprint() int {
	n := cap(m.cells)*16 + cap(m.out)*4 + cap(m.link)*4 + cap(m.pats)*int(unsafe.Sizeof(pattern{}))
	for _, p := range m.pages {
		if p != nil {
			n += len(p) * 4
		}
	}
	return n + len(m.astral)*16
}

// BenchmarkRun measures one notification through Live.Run to the end of the
// load it causes, with a list that did not change.
func BenchmarkRun(b *testing.B) {
	list := List{Words: words("x", "kiwi")}
	ready, loaded := make(chan func(), 1), make(chan struct{}, 1)
	l, err := Watch(func() (List, error) { loaded <- struct{}{}; return list, nil }, Options{},
		func(ctx context.Context, notify func()) error { ready <- notify; <-ctx.Done(); return nil })
	if err != nil {
		b.Fatal(err)
	}
	<-loaded
	ctx, cancel := context.WithCancel(b.Context())
	done := make(chan error)
	go func() { done <- l.Run(ctx) }()
	notify := <-ready
	b.ReportAllocs()
	for b.Loop() {
		notify()
		<-loaded
	}
	cancel()
	if err := <-done; err != nil {
		b.Fatal(err)
	}
}
