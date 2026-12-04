package schema

import "slices"

// JSONSchema returns the JSON Schema (draft 2020-12) of an entry's values
// for a site with the languages: what Values accepts, without the checks
// that need the database (that references point to existing entries).
// Descriptions carry the labels and help texts, so an AI program knows
// what each field is for. It is a plain map, ready to be encoded.
func (s Schema) JSONSchema(languages []string) map[string]any {
	props := map[string]any{}
	for _, f := range s.Fields {
		v := s.fieldSchema(f)
		if f.Translatable {
			langs := map[string]any{}
			for _, l := range languages {
				langs[l] = v
			}
			v = map[string]any{
				"type":                 "object",
				"description":          describe(f) + " Translatable: one value per language.",
				"properties":           langs,
				"additionalProperties": false,
			}
		}
		props[f.Key] = v
	}
	return map[string]any{
		"$schema":              "https://json-schema.org/draft/2020-12/schema",
		"type":                 "object",
		"properties":           props,
		"additionalProperties": false,
	}
}

func describe(f Field) string {
	d := f.Label + "."
	if f.Help != "" {
		d += " " + f.Help
	}
	if f.Required {
		d += " Required before publishing."
	}
	return d
}

func (s Schema) fieldSchema(f Field) map[string]any {
	v := map[string]any{"description": describe(f)}
	one := func() map[string]any {
		switch f.Kind {
		case Choice:
			vals := make([]any, len(f.Choices))
			for i, c := range f.Choices {
				vals[i] = c.Value
			}
			return map[string]any{"type": "string", "enum": vals}
		case Reference:
			d := "The id of an entry"
			if len(f.Types) > 0 {
				d += " of the content types " + joinQuoted(f.Types)
			}
			return map[string]any{"type": "string", "pattern": idRe.String(), "description": d + "."}
		default: // Medium
			return map[string]any{"type": "string", "pattern": idRe.String(), "description": "The id of a medium."}
		}
	}
	switch f.Kind {
	case Text, Markdown:
		v["type"] = "string"
		top := MaxTextLen
		if f.Kind == Markdown {
			top = MaxMarkdownLen
			v["contentMediaType"] = "text/markdown"
		}
		if f.MaxLength != nil {
			top = *f.MaxLength
		}
		v["maxLength"] = top
		if f.MinLength != nil {
			v["minLength"] = *f.MinLength
		}
	case Number:
		v["type"] = "number"
		if f.Integer {
			v["type"] = "integer"
		}
		if f.Min != nil {
			v["minimum"] = *f.Min
		}
		if f.Max != nil {
			v["maximum"] = *f.Max
		}
	case Boolean:
		v["type"] = "boolean"
	case Date:
		v["type"] = "string"
		v["format"] = "date"
		if f.WithTime {
			v["format"] = "date-time"
		}
	case Choice, Reference, Medium:
		if !f.Multiple {
			for k, x := range one() {
				if k == "description" {
					x = describe(f) + " " + x.(string)
				}
				v[k] = x
			}
			break
		}
		v["type"] = "array"
		v["items"] = one()
		v["uniqueItems"] = true
		items(v, f, DefaultListItems)
	case List:
		v["type"] = "array"
		top := maxListItemLen
		if f.MaxLength != nil {
			top = *f.MaxLength
		}
		v["items"] = map[string]any{"type": "string", "maxLength": top}
		items(v, f, DefaultListItems)
	case Blocks:
		var kinds []any
		for _, b := range s.Blocks {
			if !slices.Contains(f.AllowedBlocks, b.Key) {
				continue
			}
			bprops := map[string]any{}
			var required []string
			for _, bf := range b.Fields {
				bprops[bf.Key] = s.fieldSchema(bf)
				if bf.Required {
					required = append(required, bf.Key)
				}
			}
			fields := map[string]any{"type": "object", "properties": bprops, "additionalProperties": false}
			if len(required) > 0 {
				fields["required"] = required
			}
			desc := b.Label + "."
			if b.Help != "" {
				desc += " " + b.Help
			}
			kinds = append(kinds, map[string]any{
				"type":                 "object",
				"description":          desc,
				"properties":           map[string]any{"type": map[string]any{"const": b.Key}, "fields": fields},
				"required":             []string{"type", "fields"},
				"additionalProperties": false,
			})
		}
		v["type"] = "array"
		v["items"] = map[string]any{"oneOf": kinds}
		items(v, f, MaxBlocksItems)
	}
	return v
}

func items(v map[string]any, f Field, def int) {
	top := def
	if f.MaxItems != nil {
		top = *f.MaxItems
	}
	v["maxItems"] = top
	if f.MinItems != nil {
		v["minItems"] = *f.MinItems
	}
}

func joinQuoted(keys []string) string {
	out := ""
	for i, k := range keys {
		if i > 0 {
			out += ", "
		}
		out += `"` + k + `"`
	}
	return out
}
