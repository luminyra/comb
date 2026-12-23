# Changelog

All notable changes to this project are documented in this file. The format
is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this
project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.2.2] - 2026-12-23

Released as `v0.2.2`.

### Changed

- `Live.Run` runs on `conc.Coalesce`. It still reloads at once, without a delay. Requires conc v0.6.0, a new dependency that uses only the standard library.

### Fixed

- `Live.Run` no longer reloads once more after its context has ended. When a notification was pending as the context ended, it picked at random whether to stop or to load the list first, which could report a needless error during shutdown.

## [0.2.1] - 2026-12-20

Released as `v0.2.1`.

### Fixed

- `Live.Store` no longer waits for a reload's slow `load` or build: reloads keep running one at a time, but load and build outside the lock that `Store` takes. A matcher stored while a reload runs is kept, as if the reload had finished first.

## [0.2.0] - 2026-12-18

Released as `v0.2.0`.

### Fixed

- The `Width` step joins a kana and the half-width or combining voiced or semi-voiced sound mark after it, so "ｶﾞｽ" matches "ガス" and no longer "カス". Hits keep their offsets into the original text.
- The `Separators` step reduces Latin letters precomposed with the combining marks it drops to their base letters, so "café" normalizes to "cafe" whether its accent is precomposed or decomposed.

## [0.1.0] - 2026-12-14

Released as `v0.1.0`.

### Added

- `New` compiles a `List` of words, each with a category, and allowed words into a `Matcher`: an Aho-Corasick automaton over runes laid out as a double-array trie. A `Matcher` is immutable and safe for concurrent use; a nil `*Matcher` finds nothing.
- `Matcher.Contains` and `Matcher.First` stop at the first hit, `Matcher.FindAll` reports every hit and `Matcher.Find` the leftmost-longest hits that do not overlap. `AppendAll` and `AppendFind` reuse a slice. A `Match` holds byte offsets into the original text, the word as listed and its category. `Contains` and the `Append` forms do not allocate for words of up to 64 normalized characters.
- An occurrence of an allowed word suppresses the hits it contains, so "Scunthorpe" can be allowed while a word inside it is not; allowing "grape" does not excuse "rapes" in "grapes". `Options.WholeWords` requires word boundaries around words of space-separated scripts such as Latin and Cyrillic, but not Chinese, Japanese, Korean or Thai.
- Normalization applied to words and texts alike, selected by `Options.Norm`: `Width` (full-width, half-width katakana and CJK punctuation, circled, parenthesized, squared, mathematical, superscript and regional indicator letters and digits), `Case` (Unicode simple case folding), `Separators` (spaces, punctuation, symbols, emoji, zero-width and format characters, variation selectors, Zalgo marks; `IsSeparator` by default, or `Options.Separator`) and the optional `LookAlike` (`LookAlikes` by default, or `Options.LookAlikes`). `Options.Fold` plugs in foldings comb does not ship, such as Traditional to Simplified Chinese. `Options.Normalize` and `Matcher.Normalize` show what a text becomes.
- `Matcher.Mask` replaces each rune of a hit with a mask rune, keeping the rune count; `Matcher.Replace` replaces each hit with what a function returns.
- `Parse` and `Load` read word lists in a line-based text format with comments, `[category]` sections, a tab-separated category column and an `[allow]` section, from an `io.Reader` or the files of an `fs.FS` that match glob patterns; a file's name is its default category.
- `Live` holds the current `Matcher` in an `atomic.Pointer`. `Watch(load, opts, triggers...)` reloads the `List` when a `Trigger` fires while `Live.Run` runs and builds a new matcher only when the list changed, so the notification a trigger sends on start costs no build; a failed reload keeps the current matcher and goes to the `Live.OnError` functions. `Trigger` has the signature of conf's triggers, so `conf.Poll` and `conf.Signal` work without comb importing conf, and `Live.Store` takes matchers built in a `conf.Live` `OnChange` function.
