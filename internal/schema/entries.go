package schema

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Prune keeps the values that still fit the schema after it changed and
// says what it dropped ("field \"price\"", "field \"title\" (fr)"): fields
// the schema no longer has, languages the site no longer has, and values
// that no longer pass their field's checks. It never fails.
func (s Schema) Prune(in map[string]any, c Check) (map[string]any, []string) {
	c.Complete = false
	out := map[string]any{}
	var dropped []string
	for _, key := range slices.Sorted(maps.Keys(in)) {
		v := in[key]
		f, ok := s.Field(key)
		if !ok {
			dropped = append(dropped, fmt.Sprintf("field %q", key))
			continue
		}
		if !f.Translatable {
			if clean, err := s.Values(map[string]any{key: v}, c); err == nil {
				if cv, ok := clean[key]; ok {
					out[key] = cv
				}
			} else {
				dropped = append(dropped, fmt.Sprintf("field %q", key))
			}
			continue
		}
		m, ok := v.(map[string]any)
		if !ok {
			dropped = append(dropped, fmt.Sprintf("field %q", key))
			continue
		}
		kept := map[string]any{}
		for _, lang := range slices.Sorted(maps.Keys(m)) {
			clean, err := s.Values(map[string]any{key: map[string]any{lang: m[lang]}}, c)
			if err != nil {
				dropped = append(dropped, fmt.Sprintf("field %q (%s)", key, lang))
				continue
			}
			if cv, ok := clean[key].(map[string]any); ok {
				maps.Copy(kept, cv)
			}
		}
		if len(kept) > 0 {
			out[key] = kept
		}
	}
	return out, dropped
}

// Ref is a reference to another entry in an entry's values.
type Ref struct {
	ID string
	// Types are the content types it may point to; empty means any.
	Types []string
	// Where names the field for messages.
	Where string
}

// References lists the references to other entries in values that Values
// returned, also those inside blocks.
func (s Schema) References(values map[string]any) []Ref { return s.refs(values, Reference) }

// Media lists the media that medium fields in values hold, also inside
// blocks (Types is empty).
func (s Schema) Media(values map[string]any) []Ref { return s.refs(values, Medium) }

// refs lists the ids that fields of the kind hold in values.
func (s Schema) refs(values map[string]any, kind string) []Ref {
	var out []Ref
	var walk func(fields []Field, vals map[string]any, prefix string)
	collect := func(f Field, v any, where string) {
		switch x := v.(type) {
		case string:
			out = append(out, Ref{ID: x, Types: f.Types, Where: where})
		case []any:
			for _, item := range x {
				if id, ok := item.(string); ok {
					out = append(out, Ref{ID: id, Types: f.Types, Where: where})
				}
			}
		}
	}
	walk = func(fields []Field, vals map[string]any, prefix string) {
		for _, f := range fields {
			v, ok := vals[f.Key]
			if !ok {
				continue
			}
			each := map[string]any{"": v}
			if f.Translatable && prefix == "" {
				if m, ok := v.(map[string]any); ok {
					each = m
				}
			}
			for lang, lv := range each {
				where := prefix + fmt.Sprintf("field %q", f.Key)
				if lang != "" {
					where += " (" + lang + ")"
				}
				switch f.Kind {
				case kind:
					collect(f, lv, where)
				case Blocks:
					list, _ := lv.([]any)
					for i, item := range list {
						b, _ := item.(map[string]any)
						typ, _ := b["type"].(string)
						bt, ok := s.Block(typ)
						fields, _ := b["fields"].(map[string]any)
						if ok {
							walk(bt.Fields, fields, fmt.Sprintf("%s, block %d (%s), ", where, i+1, typ))
						}
					}
				}
			}
		}
	}
	walk(s.Fields, values, "")
	slices.SortFunc(out, func(a, b Ref) int { return strings.Compare(a.Where+a.ID, b.Where+b.ID) })
	return out
}

// Title is the first text field's value, to name an entry in lists: for a
// translatable field in the first of the languages that has one, else in
// any language; "" if there is none.
func (s Schema) Title(values map[string]any, languages ...string) string {
	for _, f := range s.Fields {
		if f.Kind != Text {
			continue
		}
		v := values[f.Key]
		if !f.Translatable {
			t, _ := v.(string)
			return t
		}
		m, _ := v.(map[string]any)
		for _, l := range languages {
			if t, ok := m[l].(string); ok && t != "" {
				return t
			}
		}
		for _, l := range slices.Sorted(maps.Keys(m)) {
			if t, ok := m[l].(string); ok && t != "" {
				return t
			}
		}
		return ""
	}
	return ""
}

// Localize returns values in one language: each translatable field holds
// its value in lang, else in fallback, else it is left out. Fields that are
// not translatable stay as they are.
func (s Schema) Localize(values map[string]any, lang, fallback string) map[string]any {
	out := map[string]any{}
	for _, f := range s.Fields {
		v, ok := values[f.Key]
		if !ok {
			continue
		}
		if !f.Translatable {
			out[f.Key] = v
			continue
		}
		m, _ := v.(map[string]any)
		if lv, ok := m[lang]; ok {
			out[f.Key] = lv
		} else if lv, ok := m[fallback]; ok {
			out[f.Key] = lv
		}
	}
	return out
}
