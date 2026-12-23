<img align="right" src="https://images.luminyra.dev/luminyra/github/comb/logo-v5.webp" alt="A wooden comb catching two coral marks in rows of ink." width="96" height="96">

# comb

[![Go Reference](https://pkg.go.dev/badge/github.com/luminyra/comb.svg)](https://pkg.go.dev/github.com/luminyra/comb)
[![CI](https://github.com/luminyra/comb/actions/workflows/ci.yml/badge.svg)](https://github.com/luminyra/comb/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/luminyra/comb)](https://goreportcard.com/report/github.com/luminyra/comb)
[![Go 1.27+](https://img.shields.io/badge/Go-1.27%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/doc/devel/release)

comb finds the words of a word list in text: the sensitive words a chat service filters from messages, nicknames, group names and profiles. Like a comb drawn through hair, it runs through each text once, from start to end, and catches every knot along the way. Each hit carries its position in the original text and the word's category, so the application decides whether to block, mask or send it for review.

- **One pass for any number of words.** An Aho-Corasick automaton over runes, stored as a double-array trie, scans hundreds of megabytes per second whether the list holds ten words or a hundred thousand. Scanning is safe for concurrent use, and `Contains` does not allocate.
- **Evasions folded away.** Full-width and decorative letters, case, and spaces, punctuation, emoji and zero-width characters between letters are normalized in words and texts alike, so "敏 感 词", "ｓ.ｅ.ｘ" and "Ⓢ𝐞x" match. Look-alike digits and letters are optional; Traditional to Simplified folding plugs in.
- **Categories and exceptions.** Each word has a category. Allowed words such as "Scunthorpe" suppress the hits they contain, and an option requires word boundaries for Latin-script words without affecting Chinese.
- **Masking and live reload.** Mask hits rune by rune or replace them through a callback, leaving the rest of the text intact. Reload word lists from files while serving; a `Live` matcher swaps atomically and fits conf triggers and `srv` workers.

<p align="center">
  <img src="https://images.luminyra.dev/luminyra/github/comb/cover-v4.webp" alt="A red comb separates strands of blue thread." width="640">
</p>

## Contents

- [When to use it](#when-to-use-it) · [Install](#install) · [Getting started](#getting-started)
- [Common tasks](#common-tasks) · [How it works](#how-it-works) · [API at a glance](#api-at-a-glance) · [Development](#development)

## When to use it

Use comb to check user-generated text against a list of words or phrases: sensitive-word filtering in chat, moderation of nicknames and group names, spam phrases in profiles. It finds literal words after normalization; it does not understand meaning, so it cannot judge context, paraphrase or images. Pair it with human review or a classifier where that matters.

comb ships no word list and no category scheme. Which words to filter, and what each category means, is the application's responsibility; the tests and examples use made-up words.

## Install

```sh
go get github.com/luminyra/comb
```

Requires Go 1.27 or later. comb depends on the standard library and [conc](https://github.com/luminyra/conc), which itself uses only the standard library.

## Getting started

<p align="center"><a href="https://images.luminyra.dev/luminyra/github/comb/demo-v4.webp"><img src="https://images.luminyra.dev/luminyra/github/comb/demo-v4.webp" alt="comb matches M.E.L.O.N to melon and reports the ads category with the original span." width="760"></a></p>

```go
package main

import (
	"fmt"
	"log"

	"github.com/luminyra/comb"
)

func main() {
	list := comb.List{
		Words: []comb.Word{
			{Text: "蓝莓", Category: "ads"},
			{Text: "melon", Category: "ads"},
			{Text: "kiwi", Category: "fraud"},
		},
	}
	m, err := comb.New(list, comb.Options{})
	if err != nil {
		log.Fatal(err)
	}

	msg := "便宜 蓝 莓, cheap M.E.L.O.N and ｋｉｗｉ!"
	for _, hit := range m.Find(msg) {
		fmt.Printf("%s %q at %d:%d\n", hit.Category, msg[hit.Start:hit.End], hit.Start, hit.End)
	}
	fmt.Println(m.Mask(msg, '*'))
}
```

```text
ads "蓝 莓" at 7:14
ads "M.E.L.O.N" at 22:31
fraud "ｋｉｗｉ" at 36:48
便宜 ***, cheap ********* and ****!
```

Build the matcher once and share it: a `Matcher` is immutable and safe for concurrent use. The zero `Options` folds width and case and skips separators.

## Common tasks

### Decide what to do with a hit

```go
if hit, ok := m.First(nickname); ok {
	return fmt.Errorf("nickname contains a blocked word (%s)", hit.Category)
}
```

| Call | Returns | Use it for |
| --- | --- | --- |
| `m.Contains(text)` | whether any word occurs | blocking: it stops at the first hit |
| `m.First(text)` | the hit that ends first | blocking with a reason |
| `m.Find(text)` | non-overlapping hits, leftmost-longest | reporting what was found; what `Mask` replaces |
| `m.FindAll(text)` | every hit, overlapping ones too | review queues, statistics |
| `m.AppendFind(dst, text)`, `m.AppendAll(dst, text)` | the same, appended to `dst` | scanning without allocating |

Offsets are bytes into the original text: `text[hit.Start:hit.End]` runs from the first matched character to the last, including separators between them. `hit.Word` is the word as listed, before normalization. Words that normalize to the same text are reported once per distinct category.

A typical policy maps categories to actions: block a message when a hit's category is one you block, otherwise mask the hits with `Mask` and flag the rest for review.

### Mask or replace hits

```go
m.Mask("m.e.l.o.n!", '*')        // "*********!" — one mask rune per rune
m.Replace(msg, func(hit comb.Match) string {
	if hit.Category == "fraud" {
		return "[removed]"
	}
	return "***" // a fixed length hides how long the word was
})
```

Text outside the hits, separators included, is kept as is. `Mask` keeps the rune count of the text, so it suits fields with a length limit.

### Choose the normalization

Words and texts pass through the same steps, so a word list needs no variant spellings for width, case or spacing.

| Flag | Effect | Example |
| --- | --- | --- |
| `comb.Width` | full-width ASCII to ASCII, ideographic space to space, half-width katakana and CJK punctuation to full width, a kana and the half-width or combining voiced sound mark after it to one character, circled, parenthesized, squared, mathematical, superscript and regional indicator letters and digits to ASCII | `ＡＢＣ`, `Ⓐ𝐁🅲`, `①`, `ｶﾞｽ` → `ABC`, `1`, `ガス` |
| `comb.Case` | Unicode simple case folding to lower case | `KIWI`, `ΣΑΣ` → `kiwi`, `σασ` |
| `comb.Separators` | drop spaces, punctuation, symbols, emoji and skin tones, control and format characters (zero-width space, joiners, BOM), variation selectors, Latin combining marks and Hangul fillers; reduce Latin letters precomposed with those marks to their base letters | `k i.w-i`, `敏 感·词`, `café` → `kiwi`, `敏感词`, `cafe` |
| `comb.LookAlike` | map look-alike characters | `k1w1`, `@pp`, Cyrillic `кіwі` → `kiwi`, `app` |
| `comb.Exact` | no normalization | |

`Options.Norm` defaults to `comb.DefaultNorm`, which is `Width | Case | Separators`. `LookAlike` is off by default because it equates digits with letters ("0" with "o", "1" and "l" with "i", "3" with "e", "4" and "@" with "a", "5" and "$" with "s", "7" and "+" with "t") and Latin with Cyrillic and Greek letters of the same shape. Change the table by editing the map `comb.LookAlikes()` returns and setting it as `Options.LookAlikes`. Replace `IsSeparator` with `Options.Separator` to choose which characters are skipped.

The separators also leave the words: "C++" becomes "c". A word that normalization leaves empty, such as "...", makes `New` fail with `ErrEmptyWord`. `Options.Normalize(s)` shows what a word or text becomes.

Normalization maps one character to one character or drops it; the only exception is a kana and its voiced sound mark, which become one. It is not Unicode NFKC, which the standard library does not provide: ligatures such as "ﬁ" and other multi-character expansions are not folded. "café" with a precomposed or a decomposed accent normalizes alike only while the Separators step drops the combining marks, as it does by default; Greek, Cyrillic and other non-Latin letters with accents are not reduced.

### Fold Traditional to Simplified Chinese

comb does not embed a Traditional to Simplified table: a complete one is large and depends on regional conventions. Set `Options.Fold` to a function that maps each character, from a table the application maintains:

```go
opts := comb.Options{Fold: func(r rune) rune {
	if s, ok := t2s[r]; ok { // t2s map[rune]rune, loaded by the application
		return s
	}
	return r
}}
```

`Fold` runs on words and texts after the width, case and look-alike steps and before separators are dropped. It must be deterministic and safe for concurrent use.

### Allow exceptions

```go
list := comb.List{
	Words: []comb.Word{{Text: "plum", Category: "custom"}},
	Allow: []string{"plumber"},
}
// m.Mask("call a plumber about the plum", '*') == "call a plumber about the ****"
```

A hit is dropped when an occurrence of an allowed word contains it: the allowed word starts at or before the hit and ends at or after it, comparing the normalized text. "Scunthorpe" excuses the word inside it, but allowing "grape" does not excuse "rapes" in "grapes", since "grape" covers only part of that hit; allow "grapes" for that. Allowed words are normalized like words.

### Require word boundaries for Latin words

With separators skipped, "is excellent" reads as "isexcellent", which contains "sex". Set `Options.WholeWords` to reject a hit on a word that starts or ends with a letter or digit of a script written with spaces, such as Latin, Cyrillic, Greek or Arabic, when the original text continues with such a letter or digit on that side. "s.e.x", "sex!" and "我们sex" still match "sex"; "Essex" and "sexy" do not. Han, kana, Hangul, Thai, Lao, Khmer and Myanmar characters never need a boundary, so Chinese words match inside longer runs of text.

### Load word lists

```text
# lists/ads.txt — the file name is the default category
melon
[fraud]
kiwi
plum	spam
[allow]
plumber
```

`comb.Load(os.DirFS("/etc/words"), "lists/*.txt")` reads every matching file in order and merges them; `comb.Parse(r, "ads")` reads one `io.Reader` with a default category. Lines are trimmed; spaces inside a word are kept. A `[name]` line starts a category, `[]` returns to the default, a tab-separated second column overrides the category of one word, and the `[allow]` section lists allowed words. Lines starting with `#` and blank lines are ignored. A malformed line fails with `ErrSyntax` and its file and line number. Use an `embed.FS` to compile a list into the binary.

### Reload word lists while serving

```go
dir := os.DirFS("/etc/words")
words, err := comb.Watch(func() (comb.List, error) { return comb.Load(dir, "*.txt") },
	comb.Options{}, conf.Poll("/etc/words/ads.txt", 5*time.Second), conf.Signal(syscall.SIGHUP))
if err != nil {
	return err
}
words.OnError(func(err error) { logger.Error("word list rejected", "error", err) })

app.Add(srv.Worker("words", words.Run)) // app is the service's *srv.App

// In each request:
if words.Matcher().Contains(msg) { ... }
```

`Live.Matcher` costs one atomic load. `Watch` loads the list and builds the first matcher, failing if either fails. `Live.Run` runs the triggers and reloads the list each time one fires, building a new matcher only when the list differs from the one the current matcher was built from; a load or build that fails keeps the current matcher and reports the error to the `OnError` functions, or to `slog.Default` without them. `Live.Reload` reloads at once. Reloads run one at a time, and loading and building happen without holding up `Live.Store`; a matcher stored while a reload runs is kept. A `comb.Trigger` is any `func(ctx, notify func()) error`, the signature of conf's triggers, so `conf.Poll`, `conf.Signal`, `conf.Every` and conf's Consul trigger work as they are while comb does not import conf. Triggers fire once when they start and may fire more often than the list changes, such as on every SIGHUP; each fire costs one load and a comparison, and no build when nothing changed.

When the words live in the service's configuration rather than in their own files, use a zero `Live` and store matchers built in conf's change hook:

```go
var words comb.Live
build := func(c *Config) {
	m, err := comb.New(comb.List{Words: c.Words, Allow: c.Allow}, comb.Options{})
	if err != nil {
		logger.Error("word list rejected", "error", err)
		return
	}
	words.Store(m)
}
build(cfg.Get())
cfg.OnChange(func(_, c *Config) { build(c) })
```

## How it works

`New` normalizes every word into a sequence of runes and numbers the distinct runes by frequency. It builds a trie of the codes, then lays it out as a double array: each state's children sit at `base + code`, and a `check` field names their parent, so a transition is two loads and a comparison. Placement searches a free list for a base where all of a state's children fit, retiring cells that fail too many probes. Failure links and output links are computed breadth-first, as in Aho-Corasick; each state also stores the nearest state on its suffix chain with words, so states without output cost nothing.

A scan decodes the text once. ASCII bytes go through a precomputed table that folds and codes them in one load; other runes pass through the normalization steps (Han ideographs take a fast path) and a two-level page table for the code. A rune no word contains resets the automaton to the root. A ring buffer of the byte offsets of the last normalized runes, as long as the longest word, maps each hit back to the original text, so offsets need no extra pass and no allocation. Separators produce no normalized rune, which is how "k i w i" walks the same states as "kiwi".

A hit on an allowed word cancels the hits it contains, at the same end position or ending earlier: until no allowed word ending later could still start at or before a hit's start, that hit is held back, so the longest allowed word bounds the delay. `Contains` stops as soon as a hit is confirmed. `Find` sorts the hits by start and, among those starting together, longest first, and keeps those that do not overlap.

A `Matcher` is never modified after `New`, so any number of goroutines can scan with it. `Live` publishes new matchers through an `atomic.Pointer`; scans in flight finish on the matcher they loaded.

### Benchmarks

Measured with `make bench` on an Apple M4 (Go 1.27). Word lists are made up: half random strings of 2 to 4 common Han characters, half random strings of 5 to 9 lower-case Latin letters. Texts are 64 KiB of random Han characters or Latin words with punctuation, with a listed word about every hundred characters for `FindAll`, and none for `Contains`, which then scans the whole text.

| Words | Build time | Matcher size | Han `FindAll` | Han `Contains` | Latin `FindAll` | Latin `Contains` |
| --- | --- | --- | --- | --- | --- | --- |
| 10,000 | 7.3 ms | 1.9 MiB | 345 MB/s | 390 MB/s | 200 MB/s | 200 MB/s |
| 100,000 | 83 ms | 15.6 MiB | 390 MB/s | 490 MB/s | 130 MB/s | 130 MB/s |

`Contains` and the `Append` forms allocate nothing. `Contains` on a 75-byte Chinese chat message takes about 145 ns, and `Mask` about 285 ns with three allocations for the result. Random Latin text walks deep into a Latin trie at almost every letter, so the Latin numbers are a pessimistic case; real lists share fewer prefixes with ordinary text.

## API at a glance

| Task | API |
| --- | --- |
| Compile a list | `New`, `List`, `Word`, `Options`, `ErrEmptyWord` |
| Check a text | `Matcher.Contains`, `Matcher.First` |
| List hits | `Matcher.Find`, `Matcher.FindAll`, `Matcher.AppendFind`, `Matcher.AppendAll`, `Match` |
| Mask hits | `Matcher.Mask`, `Matcher.Replace` |
| Normalize | `Norm`, `Width`, `Case`, `Separators`, `LookAlike`, `Exact`, `DefaultNorm`, `IsSeparator`, `LookAlikes`, `Options.Normalize`, `Matcher.Normalize` |
| Read word lists | `Parse`, `Load`, `AllowSection`, `ErrSyntax` |
| Reload while serving | `Live`, `Watch`, `Trigger`, `Live.Matcher`, `Live.Store`, `Live.Reload`, `Live.Run`, `Live.OnError` |
| Inspect a matcher | `Matcher.Len`, `Matcher.Options` |

## Development

`make check` checks formatting and module metadata, vets, runs shuffled race tests, enforces 95% statement coverage, fuzzes matching and normalization and runs the examples. To fuzz for longer, run `make fuzz FUZZTIME=1m`.

The tests compare the automaton with a brute-force matcher on thousands of random lists and texts that mix separators, full-width letters, case, Han characters and invalid UTF-8. `FuzzMatch` builds matchers from fuzzed word lists and checks that every offset lies inside the text on a rune boundary, that the hits agree with the brute-force matcher, and that `Mask` keeps the rune count and the text outside hits. `FuzzNormalize` checks that normalization yields valid UTF-8 and that the default normalization is idempotent. The module and its tests depend only on the Go standard library and conc.

Run `make examples` to check the [examples](example_test.go) and `make bench` to measure building and scanning.

## Versioning

comb follows [semantic versioning](https://semver.org/). Minor releases before v1.0 may change the API. Changes are listed in the [changelog](CHANGELOG.md).

## Contributing

Questions, bug reports and pull requests are welcome. See the [contributing guide](https://github.com/luminyra/.github/blob/main/CONTRIBUTING.md) and [security policy](https://github.com/luminyra/.github/blob/main/SECURITY.md).

comb is released under the [MIT License](LICENSE).
