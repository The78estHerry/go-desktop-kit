package i18n

import (
	"sync"
	"testing"
)

func TestTInDoesNotChangeCurrent(t *testing.T) {
	c := New("en")
	c.Add("en", map[string]string{"hi": "Hello, %s", "only.en": "English only", "named": "Hi {who}"})
	c.Add("zh-TW", map[string]string{"hi": "你好，%s", "named": "嗨，{who}"})
	c.Add("ja", map[string]string{"hi": "こんにちは、%s"})
	c.SetBase("zh-TW")
	c.SetLanguage("ja")

	for _, tc := range []struct{ lang, key, want string }{
		{"zh-TW", "hi", "你好，Ann"},
		{"zh-CN", "hi", "你好，Ann"},    // any Chinese matches zh-TW
		{"ja-JP", "hi", "こんにちは、Ann"}, // region dropped
		{"fr", "hi", "Hello, Ann"},   // unknown → fallback
		{"", "hi", "Hello, Ann"},     // empty → fallback
		{"zh-TW", "only.en", "English only"},
		{"zh-TW", "nope", "nope"},
	} {
		got := c.TIn(tc.lang, tc.key, "Ann")
		if tc.key != "hi" {
			got = c.TIn(tc.lang, tc.key)
		}
		if got != tc.want {
			t.Errorf("TIn(%q, %q) = %q, want %q", tc.lang, tc.key, got, tc.want)
		}
	}
	if got := c.TNamedIn("zh-TW", "named", "who", "Ann"); got != "嗨，Ann" {
		t.Errorf("TNamedIn zh-TW = %q", got)
	}
	if got := c.TNamedIn("ja", "named", "who", "Ann"); got != "Hi Ann" {
		t.Errorf("TNamedIn ja (missing → fallback) = %q", got)
	}
	if c.Language() != "ja" || c.T("hi", "Ann") != "こんにちは、Ann" {
		t.Errorf("current language changed: %q", c.Language())
	}
}

func TestTInConcurrent(t *testing.T) {
	c := New("en")
	c.Add("en", map[string]string{"k": "en"})
	c.Add("ja", map[string]string{"k": "ja"})
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			lang, want := "en", "en"
			if i%2 == 0 {
				lang, want = "ja", "ja"
			}
			if got := c.TIn(lang, "k"); got != want {
				t.Errorf("TIn(%s) = %s", lang, got)
			}
			c.SetLanguage(lang)
		}(i)
	}
	wg.Wait()
}
