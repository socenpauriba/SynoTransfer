package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"golang.org/x/text/feature/plural"
	"golang.org/x/text/language"
	"io"
	"io/fs"
	"regexp"
	"sort"
	"strings"
)

var variables = regexp.MustCompile(`\{[a-zA-Z0-9_]+\}`)

func placeholders(v string) string {
	p := variables.FindAllString(v, -1)
	sort.Strings(p)
	return strings.Join(p, ",")
}
func checkCatalogs(langs map[string]map[string]string) error {
	base := langs["ca"]
	if len(base) == 0 || langs["en"] == nil {
		return fmt.Errorf("base languages required")
	}
	for code, terms := range langs {
		tag, err := language.Parse(code)
		if err != nil || !localePattern.MatchString(code) || strings.TrimSpace(terms["_name"]) == "" {
			return fmt.Errorf("invalid language %q", code)
		}
		// All counters are integers. Require the additional categories used by
		// this language, retaining the two portable fallbacks in every catalog.
		forms := map[string]bool{"one": true, "other": true}
		names := [...]string{"other", "zero", "one", "two", "few", "many"}
		for n := 0; n <= 250; n++ {
			forms[names[plural.Cardinal.MatchPlural(tag, n, 0, 0, 0, 0)]] = true
		}
		for key, word := range terms {
			if strings.ContainsAny(word, "<>\"\r\x00") || strings.ContainsAny(variables.ReplaceAllString(word, ""), "{}") || strings.TrimSpace(word) == "" {
				return fmt.Errorf("expected plain text in %s/%s", code, key)
			}
			if _, exists := base[key]; !exists {
				at := strings.LastIndexByte(key, '_')
				if at < 1 || !forms[key[at+1:]] || base[key[:at]+"_one"] == "" || placeholders(word) != placeholders(base[key[:at]+"_other"]) {
					return fmt.Errorf("unknown translation %s/%s", code, key)
				}
			}
		}
		for key, source := range base {
			word, ok := terms[key]
			if !ok || strings.TrimSpace(word) == "" || placeholders(source) != placeholders(word) {
				return fmt.Errorf("translation %s/%s", code, key)
			}
			if prefix, ok := strings.CutSuffix(key, "_one"); ok {
				for form := range forms {
					other := prefix + "_" + form
					if terms[other] == "" || placeholders(source) != placeholders(terms[other]) {
						return fmt.Errorf("missing plural %s/%s", code, other)
					}
				}
			}
		}
	}
	return nil
}
func readCatalog(data []byte, dst map[string]string) error {
	d := json.NewDecoder(bytes.NewReader(data))
	first, e := d.Token()
	if e != nil || first != json.Delim('{') {
		return fmt.Errorf("expected a JSON object")
	}
	for d.More() {
		raw, e := d.Token()
		if e != nil {
			return e
		}
		k, ok := raw.(string)
		if !ok || k == "" {
			return fmt.Errorf("missing key")
		}
		if _, found := dst[k]; found {
			return fmt.Errorf("duplicate key %s", k)
		}
		var v string
		if e = d.Decode(&v); e != nil {
			return e
		}
		dst[k] = v
	}
	end, e := d.Token()
	if e != nil || end != json.Delim('}') || d.Decode(new(any)) != io.EOF {
		return fmt.Errorf("invalid JSON")
	}
	return nil
}
func (a *app) loadLang() error {
	paths, e := fs.Glob(assets, "locales/*/*.json")
	if e != nil {
		return e
	}
	a.langs = map[string]map[string]string{}
	for _, p := range paths {
		lang := strings.Split(p, "/")[1]
		v := map[string]string{}
		data, err := assets.ReadFile(p)
		if err != nil {
			return err
		}
		if err = readCatalog(data, v); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		if a.langs[lang] == nil {
			a.langs[lang] = map[string]string{}
		}
		for k, t := range v {
			if _, ok := a.langs[lang][k]; ok {
				return fmt.Errorf("duplicate %s/%s", lang, k)
			}
			a.langs[lang][k] = t
		}
	}
	return checkCatalogs(a.langs)
}
func (a *app) hasLang(code string) bool { _, ok := a.langs[code]; return ok }
func (a *app) tr(language, key string, dict map[string]string) string {
	term := a.langs[language][key]
	if term == "" {
		term = a.langs["ca"][key]
	}
	return variables.ReplaceAllStringFunc(term, func(s string) string { return dict[strings.Trim(s, "{}")] })
}
