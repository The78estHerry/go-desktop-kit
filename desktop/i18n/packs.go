package i18n

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// MaxPackSize is the largest language pack file LoadFS and LoadDir read.
const MaxPackSize = 256 << 10

var (
	packTagRe   = regexp.MustCompile(`^[A-Za-z]{2,3}(?:[-_][A-Za-z0-9]{2,8})*$`)
	htmlTagRe   = regexp.MustCompile(`<[A-Za-z/!?]`)
	placeholdRe = regexp.MustCompile(`\{[A-Za-z0-9_]+\}`)
)

// Problem is a language pack file, or one message in it, that was not
// loaded. The rest of the pack is still used.
type Problem struct {
	File string // pack file name, such as "fr.json"
	Key  string // message key; "" when the whole file was rejected
	Err  error
}

func (p Problem) Error() string {
	if p.Key == "" {
		return fmt.Sprintf("%s: %v", p.File, p.Err)
	}
	return fmt.Sprintf("%s: %s: %v", p.File, p.Key, p.Err)
}

// LoadFS adds every language pack in directory dir of fsys. A pack is a
// file named <language tag>.json (such as "zh-TW.json") holding a JSON
// object of message keys to text. Messages are merged into the language
// as Add does, so a later pack overrides an earlier one key by key.
//
// Files that are too large, badly named or not a JSON object of strings
// are skipped, as are messages that are not plain text (see PlainText).
// Each one is reported as a Problem; nothing else fails. Use it with
// embed.FS for the built-in packs:
//
//	//go:embed locales/*.json
//	var locales embed.FS
//	if p := cat.LoadFS(locales, "locales"); len(p) > 0 { panic(p) }
func (c *Catalog) LoadFS(fsys fs.FS, dir string) []Problem {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return []Problem{{File: dir, Err: err}}
	}
	var probs []Problem
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.EqualFold(path.Ext(name), ".json") {
			continue
		}
		msgs, p := readPack(fsys, path.Join(dir, name), name)
		probs = append(probs, p...)
		if msgs != nil {
			c.Add(strings.TrimSuffix(name, path.Ext(name)), msgs)
		}
	}
	return probs
}

// LoadDir is LoadFS for a folder on disk, typically one next to the
// executable where users drop extra languages. A folder that does not
// exist is not a problem.
func (c *Catalog) LoadDir(dir string) []Problem {
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return c.LoadFS(os.DirFS(dir), ".")
}

// readPack reads one pack; it returns the plain-text messages, or nil if
// the whole file is rejected.
func readPack(fsys fs.FS, file, name string) (map[string]string, []Problem) {
	tag := strings.TrimSuffix(name, path.Ext(name))
	if !packTagRe.MatchString(tag) || Canonical(tag) == "" {
		return nil, []Problem{{File: name, Err: errors.New("file name is not a language tag")}}
	}
	info, err := fs.Stat(fsys, file)
	if err != nil {
		return nil, []Problem{{File: name, Err: err}}
	}
	if info.Size() > MaxPackSize {
		return nil, []Problem{{File: name, Err: fmt.Errorf("larger than %d bytes", MaxPackSize)}}
	}
	data, err := fs.ReadFile(fsys, file)
	if err != nil {
		return nil, []Problem{{File: name, Err: err}}
	}
	var raw map[string]string
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, []Problem{{File: name, Err: fmt.Errorf("not a JSON object of strings: %w", err)}}
	}
	var probs []Problem
	msgs := make(map[string]string, len(raw))
	for k, v := range raw {
		if err := PlainText(v); err != nil {
			probs = append(probs, Problem{File: name, Key: k, Err: err})
			continue
		}
		msgs[k] = v
	}
	return msgs, probs
}

// PlainText reports why s is not acceptable as message text, or nil.
// Message text may hold newlines and tabs but no other control
// characters (they could rewrite a terminal), no bidirectional control
// characters (they can disguise text such as file names), no HTML tags,
// and it may not be blank.
func PlainText(s string) error {
	if strings.TrimSpace(s) == "" {
		return errors.New("blank")
	}
	for _, r := range s {
		switch {
		case r == '\n' || r == '\t':
		case unicode.IsControl(r):
			return fmt.Errorf("control character %U", r)
		case r >= 0x202A && r <= 0x202E, r >= 0x2066 && r <= 0x2069, r == 0x200E, r == 0x200F:
			return fmt.Errorf("bidirectional control %U", r)
		}
	}
	if htmlTagRe.MatchString(s) {
		return errors.New("looks like HTML")
	}
	return nil
}

// Lint compares lang with the base language (or the fallback language if
// no base is set) and returns, sorted, one line per problem: a key it
// lacks, a key the reference does not have, or a message whose {name}
// placeholders differ. Use it in a test to keep translations complete.
func (c *Catalog) Lint(lang string) []string {
	lang = Canonical(lang)
	c.mu.RLock()
	defer c.mu.RUnlock()
	ref := c.base
	if ref == "" {
		ref = c.fallback
	}
	want, have := c.msgs[ref], c.msgs[lang]
	var out []string
	for k, v := range want {
		hv, ok := have[k]
		switch {
		case !ok:
			out = append(out, "missing: "+k)
		case placeholders(v) != placeholders(hv):
			out = append(out, fmt.Sprintf("placeholders differ: %s: %s vs %s", k, placeholders(v), placeholders(hv)))
		}
	}
	for k := range have {
		if _, ok := want[k]; !ok {
			out = append(out, "extra: "+k)
		}
	}
	slices.Sort(out)
	return out
}

func placeholders(s string) string {
	m := placeholdRe.FindAllString(s, -1)
	slices.Sort(m)
	return strings.Join(slices.Compact(m), "")
}
