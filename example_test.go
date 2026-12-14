package comb_test

import (
	"fmt"
	"log"
	"strings"
	"testing/fstest"

	"github.com/luminyra/comb"
)

func Example() {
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
	// Output:
	// ads "蓝 莓" at 7:14
	// ads "M.E.L.O.N" at 22:31
	// fraud "ｋｉｗｉ" at 36:48
	// 便宜 ***, cheap ********* and ****!
}

func ExampleMatcher_Contains() {
	m, err := comb.New(comb.List{Words: []comb.Word{{Text: "kiwi"}}}, comb.Options{})
	if err != nil {
		log.Fatal(err)
	}
	for _, nickname := range []string{"KiWi_99", "k i w i", "plum"} {
		fmt.Println(nickname, m.Contains(nickname))
	}
	// Output:
	// KiWi_99 true
	// k i w i true
	// plum false
}

func ExampleMatcher_Replace() {
	list := comb.List{Words: []comb.Word{
		{Text: "melon", Category: "ads"},
		{Text: "kiwi", Category: "fraud"},
	}}
	m, err := comb.New(list, comb.Options{})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(m.Replace("buy melon, buy kiwi", func(hit comb.Match) string {
		if hit.Category == "fraud" {
			return "[removed]"
		}
		return "***" // a fixed length hides the word's length
	}))
	// Output: buy ***, buy [removed]
}

func ExampleList_allow() {
	list := comb.List{
		Words: []comb.Word{{Text: "plum", Category: "custom"}},
		Allow: []string{"plumber"},
	}
	m, err := comb.New(list, comb.Options{})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(m.Mask("call a plumber about the plum", '*'))
	// Output: call a plumber about the ****
}

func ExampleOptions_wholeWords() {
	list := comb.List{Words: []comb.Word{{Text: "ass"}}}
	loose, _ := comb.New(list, comb.Options{})
	whole, _ := comb.New(list, comb.Options{WholeWords: true})
	for _, text := range []string{"a.s.s", "class", "pass the salt"} {
		fmt.Printf("%-14q loose=%v whole=%v\n", text, loose.Contains(text), whole.Contains(text))
	}
	// Output:
	// "a.s.s"        loose=true whole=true
	// "class"        loose=true whole=false
	// "pass the salt" loose=true whole=false
}

func ExampleOptions_lookAlike() {
	opts := comb.Options{Norm: comb.DefaultNorm | comb.LookAlike}
	fmt.Println(opts.Normalize("K1W1 @pp"))
	// Output: kiwiapp
}

func ExampleOptions_fold() {
	// comb ships no Traditional to Simplified table; plug one in.
	t2s := map[rune]rune{'藍': '蓝'}
	opts := comb.Options{Fold: func(r rune) rune {
		if s, ok := t2s[r]; ok {
			return s
		}
		return r
	}}
	m, err := comb.New(comb.List{Words: []comb.Word{{Text: "蓝莓"}}}, opts)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(m.Contains("藍莓"))
	// Output: true
}

func ExampleParse() {
	src := `# made-up words
melon
[fraud]
kiwi
plum	ads
[allow]
plumber
`
	list, err := comb.Parse(strings.NewReader(src), "ads")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(list.Words, list.Allow)
	// Output: [{melon ads} {kiwi fraud} {plum ads}] [plumber]
}

func ExampleLoad() {
	fsys := fstest.MapFS{ // use os.DirFS or an embed.FS
		"words/ads.txt":   {Data: []byte("melon\n")},
		"words/fraud.txt": {Data: []byte("kiwi\n")},
	}
	list, err := comb.Load(fsys, "words/*.txt")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(list.Words)
	// Output: [{melon ads} {kiwi fraud}]
}

func ExampleWatch() {
	fsys := fstest.MapFS{"words/ads.txt": {Data: []byte("melon\n")}}
	load := func() (comb.List, error) { return comb.Load(fsys, "words/*.txt") }
	// In a service, pass triggers such as conf.Poll(path, time.Second) and
	// run words.Run with srv.Worker.
	words, err := comb.Watch(load, comb.Options{})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(words.Matcher().Contains("melon"), words.Matcher().Contains("kiwi"))

	fsys["words/ads.txt"] = &fstest.MapFile{Data: []byte("melon\nkiwi\n")}
	if err := words.Reload(); err != nil {
		log.Fatal(err)
	}
	fmt.Println(words.Matcher().Contains("melon"), words.Matcher().Contains("kiwi"))
	// Output:
	// true false
	// true true
}
