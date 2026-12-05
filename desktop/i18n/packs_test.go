package i18n

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func TestLoadFS(t *testing.T) {
	fsys := fstest.MapFS{
		"locales/en.json":    {Data: []byte(`{"hello":"Hello, {name}","bye":"Bye"}`)},
		"locales/zh-TW.json": {Data: []byte(`{"hello":"你好，{name}","bye":"再見","only":"只有繁中"}`)},
		"locales/ja.json":    {Data: []byte(`{"hello":"こんにちは、{name}"}`)},
		"locales/readme.txt": {Data: []byte(`ignored`)},
	}
	c := New("en")
	c.SetBase("zh-TW")
	if p := c.LoadFS(fsys, "locales"); len(p) > 0 {
		t.Fatalf("problems: %v", p)
	}
	if got := c.Languages(); len(got) != 3 {
		t.Fatalf("languages = %v", got)
	}
	c.SetLanguage("ja-JP")
	if got := c.TNamed("hello", "name", "Ann"); got != "こんにちは、Ann" {
		t.Errorf("TNamed = %q", got)
	}
	if got := c.T("bye"); got != "Bye" {
		t.Errorf("missing in ja should fall back to en, got %q", got)
	}
	if got := c.T("only"); got != "只有繁中" {
		t.Errorf("missing in ja and en should fall back to the base, got %q", got)
	}
	if got := c.T("nope"); got != "nope" {
		t.Errorf("unknown key = %q", got)
	}
}

func TestLoadDirRejects(t *testing.T) {
	dir := t.TempDir()
	write := func(name, data string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("fr.json", `{"ok":"Bonjour","esc":"\u001b[31mred","html":"<b>x</b>","bidi":"a\u202Eb","blank":"  "}`)
	write("bad.json", `{"x":1}`)
	write("not a tag.json", `{}`)
	write("de.json", `[1,2]`)
	write("big.json", `{"x":"`+strings.Repeat("a", MaxPackSize)+`"}`)

	c := New("en")
	c.Add("en", map[string]string{"esc": "Escape"})
	probs := c.LoadDir(dir)
	var keys []string
	for _, p := range probs {
		keys = append(keys, p.File+"/"+p.Key)
	}
	slices.Sort(keys)
	want := []string{"bad.json/", "big.json/", "de.json/", "fr.json/bidi", "fr.json/blank", "fr.json/esc", "fr.json/html", "not a tag.json/"}
	if !slices.Equal(keys, want) {
		t.Fatalf("problems = %v, want %v", keys, want)
	}
	c.SetLanguage("fr")
	if c.T("ok") != "Bonjour" || c.T("esc") != "Escape" {
		t.Errorf("accepted text should load and rejected text should fall back: %q %q", c.T("ok"), c.T("esc"))
	}
	if got := c.LoadDir(filepath.Join(dir, "nope")); got != nil {
		t.Errorf("a missing folder is not a problem: %v", got)
	}
}

func TestPlainText(t *testing.T) {
	for s, ok := range map[string]bool{
		"Hello":            true,
		"line 1\nline 2\t": true,
		"日本語":              true,
		"a < b":            true,
		"":                 false,
		"\n":               false,
		"\x07bell":         false,
		"x\u2067y":         false,
		"<script>":         false,
		"</p>":             false,
	} {
		if got := PlainText(s) == nil; got != ok {
			t.Errorf("PlainText(%q) ok = %v, want %v", s, got, ok)
		}
	}
}

func TestTNamed(t *testing.T) {
	c := New("en")
	c.Add("en", map[string]string{"m": "{a} and {b}, not {c}"})
	if got := c.TNamed("m", "a", "{b}", "b", "2"); got != "{b} and 2, not {c}" {
		t.Errorf("TNamed = %q", got)
	}
	if got := c.TNamed("m"); got != "{a} and {b}, not {c}" {
		t.Errorf("TNamed without pairs = %q", got)
	}
}

func TestLint(t *testing.T) {
	c := New("en")
	c.Add("en", map[string]string{"a": "A {x}", "b": "B"})
	c.Add("ja", map[string]string{"a": "A {y}", "c": "C"})
	want := []string{"extra: c", "missing: b", "placeholders differ: a: {x} vs {y}"}
	if got := c.Lint("ja"); !slices.Equal(got, want) {
		t.Errorf("Lint = %v, want %v", got, want)
	}
	c.SetBase("ja")
	if got := c.Lint("ja"); len(got) != 0 {
		t.Errorf("the base compared with itself = %v", got)
	}
}
