package schema

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// idRe is the form of the ids of entries and media that reference and
// medium fields hold.
var idRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// Check is how strictly Values checks.
type Check struct {
	// Languages are the site's languages; Default the one content is
	// written in first.
	Languages []string
	Default   string
	// Complete: required fields must have a value (in the default
	// language, when translatable). Drafts are checked without it, so
	// they can be written a bit at a time.
	Complete bool
}

// Values checks the values of an entry (decoded from JSON) against the
// schema and returns them cleaned up: only the fields of the schema, empty
// values left out. Mistakes come back as Problems that name the field and
// language, in sentences a person or an AI program can act on.
func (s Schema) Values(in map[string]any, c Check) (map[string]any, error) {
	var p Problems
	out := map[string]any{}
	for key := range in {
		if _, ok := s.Field(key); !ok {
			p.add("there is no field %q; the fields are %s", key, strings.Join(s.fieldKeys(), ", "))
		}
	}
	for _, f := range s.Fields {
		v, present := in[f.Key]
		if !f.Translatable {
			if present && !empty(v) {
				if clean, ok := s.value(&p, f, fmt.Sprintf("field %q", f.Key), v); ok {
					out[f.Key] = clean
				}
			} else if c.Complete && f.Required {
				p.add("field %q needs a value", f.Key)
			}
			continue
		}
		perLang := map[string]any{}
		if present && v != nil {
			m, ok := v.(map[string]any)
			if !ok {
				p.add("field %q is translatable: give an object with a value per language, e.g. {%q: …}", f.Key, c.Default)
				continue
			}
			for lang, lv := range m {
				where := fmt.Sprintf("field %q (%s)", f.Key, lang)
				if !slices.Contains(c.Languages, lang) {
					p.add("%s: the site has no language %q; its languages are %s", where, lang, strings.Join(c.Languages, ", "))
					continue
				}
				if empty(lv) {
					continue
				}
				if clean, ok := s.value(&p, f, where, lv); ok {
					perLang[lang] = clean
				}
			}
		}
		if c.Complete && f.Required {
			if _, ok := perLang[c.Default]; !ok {
				p.add("field %q (%s) needs a value", f.Key, c.Default)
			}
		}
		if len(perLang) > 0 {
			out[f.Key] = perLang
		}
	}
	if err := p.err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (s Schema) fieldKeys() []string {
	keys := make([]string, len(s.Fields))
	for i, f := range s.Fields {
		keys[i] = f.Key
	}
	return keys
}

// empty: null, "", or an empty list or object count as no value.
func empty(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case []any:
		return len(x) == 0
	case map[string]any:
		return len(x) == 0
	}
	return false
}

// value checks one value of field f (one language of it).
func (s Schema) value(p *Problems, f Field, where string, v any) (any, bool) {
	n := len(*p)
	var out any
	switch f.Kind {
	case Text, Markdown:
		out = checkString(p, f, where, v)
	case Number:
		x, ok := number(v)
		switch {
		case !ok || math.IsNaN(x) || math.IsInf(x, 0):
			p.add("%s must be a number", where)
		case f.Integer && x != math.Trunc(x):
			p.add("%s must be a whole number", where)
		case f.Min != nil && x < *f.Min:
			p.add("%s must be at least %v", where, *f.Min)
		case f.Max != nil && x > *f.Max:
			p.add("%s must be at most %v", where, *f.Max)
		}
		out = x
	case Boolean:
		if _, ok := v.(bool); !ok {
			p.add("%s must be true or false", where)
		}
		out = v
	case Date:
		out = checkDate(p, f, where, v)
	case Choice, Reference, Medium:
		if f.Multiple {
			list, ok := v.([]any)
			if !ok {
				p.add("%s must be a list", where)
				break
			}
			checkCount(p, f, where, len(list), DefaultListItems)
			vals := []any{}
			for i, item := range list {
				if c, ok := checkOne(p, f, fmt.Sprintf("%s, item %d", where, i+1), item); ok && !slices.Contains(vals, any(c)) {
					vals = append(vals, c)
				}
			}
			out = vals
		} else {
			out, _ = checkOne(p, f, where, v)
		}
	case List:
		list, ok := v.([]any)
		if !ok {
			p.add("%s must be a list of texts", where)
			break
		}
		checkCount(p, f, where, len(list), DefaultListItems)
		vals := []any{}
		for i, item := range list {
			item := checkString(p, f, fmt.Sprintf("%s, item %d", where, i+1), item)
			if item != "" {
				vals = append(vals, item)
			}
		}
		out = vals
	case Blocks:
		out = s.checkBlocks(p, f, where, v)
	}
	return out, len(*p) == n
}

func checkString(p *Problems, f Field, where string, v any) string {
	str, ok := v.(string)
	if !ok {
		p.add("%s must be a text", where)
		return ""
	}
	if !utf8.ValidString(str) || strings.ContainsRune(str, 0) {
		p.add("%s has characters that are not text", where)
		return ""
	}
	if f.Kind == Text && !f.Multiline {
		str = strings.TrimSpace(str)
		if strings.ContainsAny(str, "\r\n") {
			p.add("%s must be one line", where)
		}
	}
	top := MaxTextLen
	switch f.Kind {
	case Markdown:
		top = MaxMarkdownLen
	case List:
		top = maxListItemLen
	}
	if f.MaxLength != nil {
		top = *f.MaxLength
	}
	n := utf8.RuneCountInString(str)
	if n > top {
		p.add("%s can have at most %d characters, it has %d", where, top, n)
	}
	if f.MinLength != nil && n < *f.MinLength {
		p.add("%s needs at least %d characters, it has %d", where, *f.MinLength, n)
	}
	return str
}

func checkDate(p *Problems, f Field, where string, v any) string {
	str, ok := v.(string)
	if !ok {
		p.add("%s must be a date as text", where)
		return ""
	}
	if f.WithTime {
		t, err := time.Parse(time.RFC3339, str)
		if err != nil {
			p.add("%s must be a date and time like 2026-12-04T10:00:00Z", where)
			return ""
		}
		return t.UTC().Format(time.RFC3339)
	}
	if _, err := time.Parse(time.DateOnly, str); err != nil {
		p.add("%s must be a date like 2026-12-04", where)
		return ""
	}
	return str
}

// checkOne checks one value of a choice, reference or medium field.
func checkOne(p *Problems, f Field, where string, v any) (string, bool) {
	str, ok := v.(string)
	if !ok {
		p.add("%s must be a text", where)
		return "", false
	}
	switch f.Kind {
	case Choice:
		if !slices.ContainsFunc(f.Choices, func(c ChoiceOption) bool { return c.Value == str }) {
			vals := make([]string, len(f.Choices))
			for i, c := range f.Choices {
				vals[i] = c.Value
			}
			p.add("%s must be one of %s", where, strings.Join(vals, ", "))
			return "", false
		}
	default:
		if !idRe.MatchString(str) {
			what := "an entry"
			if f.Kind == Medium {
				what = "a medium"
			}
			p.add("%s must be the id of %s", where, what)
			return "", false
		}
	}
	return str, true
}

func checkCount(p *Problems, f Field, where string, n, def int) {
	top := def
	if f.MaxItems != nil {
		top = *f.MaxItems
	}
	if n > top {
		p.add("%s can have at most %d items, it has %d", where, top, n)
	}
	if f.MinItems != nil && n < *f.MinItems {
		p.add("%s needs at least %d items, it has %d", where, *f.MinItems, n)
	}
}

// checkBlocks checks the list of blocks of field f.
func (s Schema) checkBlocks(p *Problems, f Field, where string, v any) []any {
	list, ok := v.([]any)
	if !ok {
		p.add("%s must be a list of blocks like {\"type\": %q, \"fields\": {…}}", where, f.AllowedBlocks[0])
		return nil
	}
	checkCount(p, f, where, len(list), MaxBlocksItems)
	out := []any{}
	for i, item := range list {
		bw := fmt.Sprintf("%s, block %d", where, i+1)
		m, ok := item.(map[string]any)
		if !ok {
			p.add("%s must be an object like {\"type\": %q, \"fields\": {…}}", bw, f.AllowedBlocks[0])
			continue
		}
		for k := range m {
			if k != "type" && k != "fields" {
				p.add("%s: a block has only \"type\" and \"fields\", not %q", bw, k)
			}
		}
		typ, _ := m["type"].(string)
		if !slices.Contains(f.AllowedBlocks, typ) {
			p.add("%s: the type must be one of %s", bw, strings.Join(f.AllowedBlocks, ", "))
			continue
		}
		bt, _ := s.Block(typ)
		fields, _ := m["fields"].(map[string]any)
		if m["fields"] != nil && fields == nil {
			p.add("%s: \"fields\" must be an object", bw)
			continue
		}
		clean := map[string]any{}
		for key := range fields {
			if !slices.ContainsFunc(bt.Fields, func(bf Field) bool { return bf.Key == key }) {
				p.add("%s (%s): there is no field %q", bw, typ, key)
			}
		}
		for _, bf := range bt.Fields {
			fw := fmt.Sprintf("%s (%s), field %q", bw, typ, bf.Key)
			fv := fields[bf.Key]
			if empty(fv) {
				if bf.Required {
					p.add("%s needs a value", fw)
				}
				continue
			}
			if c, ok := s.value(p, bf, fw, fv); ok {
				clean[bf.Key] = c
			}
		}
		out = append(out, map[string]any{"type": typ, "fields": clean})
	}
	return out
}

// number reads a number as JSON decodes it (float64) or as Go code passes
// it (any integer or float type, json.Number).
func number(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int8:
		return float64(x), true
	case int16:
		return float64(x), true
	case int32:
		return float64(x), true
	case int64:
		return float64(x), true
	case uint:
		return float64(x), true
	case uint8:
		return float64(x), true
	case uint16:
		return float64(x), true
	case uint32:
		return float64(x), true
	case uint64:
		return float64(x), true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	}
	return 0, false
}
