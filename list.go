package comb

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"
	"unicode/utf8"
)

// Word is an entry of a word list: the text to find and the category the
// application uses to decide what to do with a hit, such as "ads" to mask or
// "fraud" to block.
type Word struct {
	Text     string
	Category string
}

// List holds the words a [Matcher] finds and the allowed words that suppress
// them. A hit is dropped when an occurrence of an allowed word contains it,
// so allowing "Scunthorpe" lets it through although it contains a blocked
// word, while "grapes" still matches "rapes" when only "grape" is allowed.
type List struct {
	Words []Word
	Allow []string
}

// AllowSection is the section name that [Parse] and [Load] read as allowed
// words rather than as a category.
const AllowSection = "allow"

// Parse reads a word list in the text format:
//
//	# A line that starts with # is a comment; blank lines are ignored.
//	first word               (category is the default category)
//	[ads]                    (the words that follow have category "ads")
//	second word
//	third word<TAB>fraud     (a tab-separated column overrides the category)
//	[allow]                  (the words that follow are allowed words)
//	fourth word
//
// Each line is trimmed of surrounding white space; spaces inside a word are
// kept. Words are read as UTF-8; a line that is not valid UTF-8, a section
// header without its closing bracket or a line with more than two columns is
// an error that names the line.
func Parse(r io.Reader, category string) (List, error) {
	var l List
	err := parse(&l, r, "", category)
	return l, err
}

// Load reads the files of fsys that match the patterns, as [fs.Glob] matches
// them, in order, and merges them into one [List]. The default category of a
// file is its base name without the extension, so the words of
// "lists/ads.txt" have category "ads" unless a section or column says
// otherwise. A pattern that matches no file is an error.
func Load(fsys fs.FS, patterns ...string) (List, error) {
	var l List
	for _, pattern := range patterns {
		names, err := fs.Glob(fsys, pattern)
		if err != nil {
			return List{}, fmt.Errorf("comb: %w", err)
		}
		if len(names) == 0 {
			return List{}, fmt.Errorf("comb: %q: %w", pattern, fs.ErrNotExist)
		}
		for _, name := range names {
			if err := loadFile(&l, fsys, name); err != nil {
				return List{}, err
			}
		}
	}
	return l, nil
}

func loadFile(l *List, fsys fs.FS, name string) error {
	f, err := fsys.Open(name)
	if err != nil {
		return fmt.Errorf("comb: %w", err)
	}
	defer f.Close()
	base := path.Base(name)
	return parse(l, f, name, strings.TrimSuffix(base, path.Ext(base)))
}

// ErrSyntax reports a malformed line of a word list. The returned error
// wraps it with the file name, if any, and the line number.
var ErrSyntax = errors.New("comb: syntax error")

func parse(l *List, r io.Reader, name, category string) error {
	br := bufio.NewReader(r)
	allow := false
	current := category
	for n := 1; ; n++ {
		line, err := br.ReadString('\n')
		if err != nil && err != io.EOF {
			return fmt.Errorf("comb: %s: %w", where(name, n), err)
		}
		if perr := parseLine(l, line, &current, &allow, category); perr != "" {
			return fmt.Errorf("%w: %s: %s", ErrSyntax, where(name, n), perr)
		}
		if err == io.EOF {
			return nil
		}
	}
}

func where(name string, line int) string {
	if name == "" {
		return fmt.Sprintf("line %d", line)
	}
	return fmt.Sprintf("%s:%d", name, line)
}

// parseLine adds one line to l. It returns a description of a syntax error,
// or "".
func parseLine(l *List, line string, current *string, allow *bool, category string) string {
	line = strings.TrimSpace(strings.TrimPrefix(line, "\uFEFF"))
	switch {
	case line == "" || line[0] == '#':
		return ""
	case !utf8.ValidString(line):
		return "invalid UTF-8"
	case line[0] == '[':
		if line[len(line)-1] != ']' {
			return "section header without ]"
		}
		section := strings.TrimSpace(line[1 : len(line)-1])
		*allow = section == AllowSection
		*current = section
		if section == "" {
			*current = category
		}
		return ""
	}
	text, cat, tab := strings.Cut(line, "\t")
	text = strings.TrimSpace(text)
	if strings.Contains(cat, "\t") {
		return "more than two columns"
	}
	if *allow {
		if tab {
			return "allowed word with a category"
		}
		l.Allow = append(l.Allow, text)
		return ""
	}
	if cat = strings.TrimSpace(cat); !tab || cat == "" {
		cat = *current
	}
	l.Words = append(l.Words, Word{Text: text, Category: cat})
	return ""
}
