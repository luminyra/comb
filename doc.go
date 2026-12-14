// Package comb finds the words of a word list in text, such as the sensitive
// words a chat service filters from messages, nicknames, group names and
// profiles. It runs through each text once, from start to end, and catches
// every word along the way.
//
// # Matching
//
// [New] compiles a [List] of words, each with a category, into a
// [Matcher]: an Aho-Corasick automaton over runes stored as a double-array
// trie. A Matcher is immutable and safe for concurrent use. [Matcher.Contains]
// and [Matcher.First] stop at the first hit, [Matcher.FindAll] reports every
// hit and [Matcher.Find] the leftmost-longest hits that do not overlap. A
// [Match] holds the byte offsets of the hit in the original text, the word
// and its category, so the application decides whether to block, mask or
// review it. A hit inside an occurrence of an allowed word is dropped.
//
// # Normalization
//
// Words and texts are normalized the same way before matching, as selected
// by Options.Norm: [Width] folds full-width and decorative forms, [Case]
// folds case, [Separators] skips spaces, punctuation, symbols and invisible
// characters between letters, and [LookAlike] maps characters such as "0"
// and "@" to the letters they resemble. Options.Fold adds foldings comb does
// not ship, such as Traditional to Simplified Chinese. Offsets always refer
// to the original text.
//
// # Masking
//
// [Matcher.Mask] replaces each rune of a hit with a mask rune and
// [Matcher.Replace] replaces each hit with what a function returns; the rest
// of the text is unchanged.
//
// # Word lists
//
// [Parse] and [Load] read word lists in a line-based text format with
// sections for categories and allowed words. comb ships no word list:
// choosing the words is the application's responsibility. A [Live] holds
// the current Matcher and swaps it atomically when the list is reloaded.
package comb
