package comb

import (
	"errors"
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
)

func TestParse(t *testing.T) {
	src := "\ufeff# comment\nfirst word\n\n[ads]\n  second  \nthird\tfraud\nfourth\t \n[allow]\nfine\n[]\nfifth\n[ x ]\nsixth" // no final newline
	got, err := Parse(strings.NewReader(src), "base")
	if err != nil {
		t.Fatal(err)
	}
	want := List{
		Words: []Word{{"first word", "base"}, {"second", "ads"}, {"third", "fraud"}, {"fourth", "ads"}, {"fifth", "base"}, {"sixth", "x"}},
		Allow: []string{"fine"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Parse = %+v\nwant %+v", got, want)
	}
}

func TestParseErrors(t *testing.T) {
	for src, line := range map[string]string{
		"ok\n[ads\n":           "line 2",
		"a\tb\tc":              "line 1",
		"\xff\n":               "line 1",
		"[allow]\n\nok\tcat\n": "line 3",
	} {
		_, err := Parse(strings.NewReader(src), "")
		if !errors.Is(err, ErrSyntax) || !strings.Contains(err.Error(), line) {
			t.Errorf("Parse(%q) error = %v, want ErrSyntax at %s", src, err, line)
		}
	}
	_, err := Parse(failingReader{}, "")
	if err == nil || errors.Is(err, ErrSyntax) {
		t.Errorf("read error = %v", err)
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("disk on fire") }

func TestLoad(t *testing.T) {
	fsys := fstest.MapFS{
		"lists/ads.txt":   {Data: []byte("melon\nkiwi\tfraud\n")},
		"lists/fraud.txt": {Data: []byte("[allow]\nkiwifruit\n")},
		"lists/bad.txt":   {Data: []byte("[oops\n")},
		"extra":           {Data: []byte("plum\n")},
	}
	got, err := Load(fsys, "lists/[af]*.txt", "extra")
	if err != nil {
		t.Fatal(err)
	}
	want := List{Words: []Word{{"melon", "ads"}, {"kiwi", "fraud"}, {"plum", "extra"}}, Allow: []string{"kiwifruit"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Load = %+v, want %+v", got, want)
	}
	if _, err := Load(fsys, "lists/bad.txt"); !errors.Is(err, ErrSyntax) || !strings.Contains(err.Error(), "lists/bad.txt:1") {
		t.Errorf("bad file error = %v", err)
	}
	if _, err := Load(fsys, "missing/*.txt"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing error = %v", err)
	}
	if _, err := Load(fsys, "[x"); err == nil {
		t.Error("bad pattern accepted")
	}
	if _, err := Load(openFails{fsys}, "extra"); err == nil {
		t.Error("open error ignored")
	}
}

type openFails struct{ fstest.MapFS }

func (openFails) Open(string) (fs.File, error)      { return nil, fs.ErrPermission }
func (o openFails) Glob(p string) ([]string, error) { return fs.Glob(o.MapFS, p) }
