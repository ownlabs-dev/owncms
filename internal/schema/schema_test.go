package schema

import (
	"encoding/json"
	"strings"
	"testing"
)

const blogPost = `{
  "fields": [
    {"key": "title", "kind": "text", "required": true, "translatable": true, "max_length": 120},
    {"key": "body", "label": "Text", "kind": "markdown", "translatable": true},
    {"key": "price", "kind": "number", "min": 0, "integer": true},
    {"key": "featured", "kind": "boolean"},
    {"key": "published_on", "kind": "date"},
    {"key": "category", "kind": "choice", "choices": [{"value": "news", "label": "News"}, {"value": "howto"}]},
    {"key": "tags", "kind": "list", "max_items": 5},
    {"key": "related", "kind": "reference", "multiple": true, "types": ["post"]},
    {"key": "cover", "kind": "medium"},
    {"key": "sections", "kind": "blocks", "allowed_blocks": ["hero", "cta"], "translatable": true}
  ],
  "blocks": [
    {"key": "hero", "fields": [{"key": "heading", "kind": "text", "required": true}, {"key": "image", "kind": "medium"}]},
    {"key": "cta", "label": "Call to action", "fields": [{"key": "label", "kind": "text"}, {"key": "url", "kind": "text"}]}
  ]
}`

func mustParse(t *testing.T, s string) Schema {
	t.Helper()
	sc, err := Parse([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return sc
}

func TestParse(t *testing.T) {
	s := mustParse(t, blogPost)
	if f, _ := s.Field("published_on"); f.Label != "Published on" {
		t.Fatalf("label from key: %q", f.Label)
	}
	if f, _ := s.Field("category"); f.Choices[1].Label != "howto" {
		t.Fatalf("choice label: %+v", f.Choices)
	}
	for _, c := range []struct{ in, want string }{
		{`{"fields": []}`, "at least one field"},
		{`{"fields": [{"key": "Title", "kind": "text"}]}`, "the key must start"},
		{`{"fields": [{"key": "status", "kind": "text"}]}`, "used by OwnCMS itself"},
		{`{"fields": [{"key": "a", "kind": "text"}, {"key": "a", "kind": "text"}]}`, "two fields"},
		{`{"fields": [{"key": "a", "kind": "rich"}]}`, "the kind must be one of"},
		{`{"fields": [{"key": "a", "kind": "text", "min": 1}]}`, "min does not apply to a text field"},
		{`{"fields": [{"key": "a", "kind": "text", "max_lenght": 1}]}`, "unknown field"},
		{`{"fields": [{"key": "a", "kind": "choice"}]}`, "needs choices"},
		{`{"fields": [{"key": "a", "kind": "number", "min": 5, "max": 1}]}`, "min is larger than max"},
		{`{"fields": [{"key": "a", "kind": "text", "max_length": 0}]}`, "max_length must be between"},
		{`{"fields": [{"key": "a", "kind": "blocks", "allowed_blocks": ["x"]}]}`, `no block type "x"`},
		{`{"fields": [{"key": "a", "kind": "text"}], "blocks": [{"key": "x", "fields": [{"key": "b", "kind": "text"}]}]}`, "not allowed in any blocks field"},
		{`{"fields": [{"key": "a", "kind": "blocks", "allowed_blocks": ["x"]}], "blocks": [{"key": "x", "fields": [{"key": "b", "kind": "text", "translatable": true}]}]}`, "cannot be translatable on their own"},
		{`{"fields": [{"key": "a", "kind": "blocks", "allowed_blocks": ["x"]}], "blocks": [{"key": "x", "fields": [{"key": "b", "kind": "blocks", "allowed_blocks": ["x"]}]}]}`, "blocks cannot hold blocks"},
		{`{"fields": [{"key": "a", "kind": "text"}]} {}`, "one JSON object"},
	} {
		_, err := Parse([]byte(c.in))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.in, err, c.want)
		}
	}
}

func decode(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestValues(t *testing.T) {
	s := mustParse(t, blogPost)
	c := Check{Languages: []string{"de", "en"}, Default: "de"}

	ok := `{
	  "title": {"de": "  Hallo  ", "en": ""},
	  "price": 12, "featured": true, "published_on": "2026-12-04",
	  "category": "news", "tags": ["a", "", "b"], "related": ["abc", "abc", "def"], "cover": "m1",
	  "sections": {"de": [{"type": "hero", "fields": {"heading": "Willkommen"}}, {"type": "cta", "fields": {}}]}
	}`
	out, err := s.Values(decode(t, ok), c)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(out)
	want := `{"category":"news","cover":"m1","featured":true,"price":12,"published_on":"2026-12-04","related":["abc","def"],` +
		`"sections":{"de":[{"fields":{"heading":"Willkommen"},"type":"hero"},{"fields":{},"type":"cta"}]},"tags":["a","b"],"title":{"de":"Hallo"}}`
	if string(got) != want {
		t.Fatalf("clean values\n got %s\nwant %s", got, want)
	}

	// A draft may leave required fields out; a complete entry may not.
	if _, err := s.Values(map[string]any{}, c); err != nil {
		t.Fatalf("empty draft: %v", err)
	}
	c.Complete = true
	_, err = s.Values(decode(t, `{"title": {"en": "Hello"}}`), c)
	if err == nil || !strings.Contains(err.Error(), `field "title" (de) needs a value`) {
		t.Fatalf("complete: %v", err)
	}
	c.Complete = false

	for _, cs := range []struct{ in, want string }{
		{`{"nope": 1}`, `there is no field "nope"`},
		{`{"title": "Hallo"}`, "translatable: give an object"},
		{`{"title": {"fr": "Salut"}}`, `no language "fr"`},
		{`{"title": {"de": "` + strings.Repeat("x", 121) + `"}}`, "at most 120 characters"},
		{`{"title": {"de": "two\nlines"}}`, "must be one line"},
		{`{"price": 1.5}`, "whole number"},
		{`{"price": -1}`, "at least 0"},
		{`{"price": "12"}`, "must be a number"},
		{`{"featured": "yes"}`, "true or false"},
		{`{"published_on": "04.12.2026"}`, "date like 2026-12-04"},
		{`{"category": "sport"}`, "must be one of news, howto"},
		{`{"tags": ["a","b","c","d","e","f"]}`, "at most 5 items"},
		{`{"related": "abc"}`, "must be a list"},
		{`{"cover": "../etc"}`, "the id of a medium"},
		{`{"sections": {"de": [{"type": "gallery", "fields": {}}]}}`, "the type must be one of hero, cta"},
		{`{"sections": {"de": [{"type": "hero", "fields": {}}]}}`, `field "heading" needs a value`},
		{`{"sections": {"de": [{"type": "hero", "fields": {"x": 1, "heading": "h"}}]}}`, `no field "x"`},
		{`{"sections": {"de": [{"type": "hero", "fields": {"heading": "h"}, "id": 1}]}}`, `not "id"`},
	} {
		_, err := s.Values(decode(t, cs.in), c)
		if err == nil || !strings.Contains(err.Error(), cs.want) {
			t.Errorf("%s: %v, want %q", cs.in, err, cs.want)
		}
	}
}

func TestJSONSchema(t *testing.T) {
	s := mustParse(t, blogPost)
	js := s.JSONSchema([]string{"de", "en"})
	b, err := json.Marshal(js)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"additionalProperties":false`,
		`"title":{"additionalProperties":false,"description":"Title. Required before publishing. Translatable: one value per language."`,
		`"de":{"description":"Title. Required before publishing.","maxLength":120,"type":"string"}`,
		`"price":{"description":"Price.","minimum":0,"type":"integer"}`,
		`"category":{"description":"Category.","enum":["news","howto"],"type":"string"}`,
		`"type":{"const":"hero"}`,
		`"required":["heading"]`,
		`"format":"date"`,
	} {
		if !strings.Contains(string(b), want) {
			t.Errorf("JSON Schema lacks %s\n%s", want, b)
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add([]byte(blogPost))
	f.Add([]byte(`{"fields":[{"key":"a","kind":"text"}]}`))
	f.Add([]byte(`{"fields":[{"key":"a","kind":"blocks","allowed_blocks":["b"]}],"blocks":[{"key":"b","fields":[{"key":"c","kind":"choice","choices":[{"value":"x"}]}]}]}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		s, err := Parse(data)
		if err != nil {
			return
		}
		// A schema that parsed checks again, makes a JSON Schema and
		// takes empty values.
		if err := s.Check(); err != nil {
			t.Fatalf("parsed schema fails its check: %v", err)
		}
		if _, err := json.Marshal(s.JSONSchema([]string{"en"})); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Values(map[string]any{}, Check{Languages: []string{"en"}, Default: "en"}); err != nil {
			t.Fatal(err)
		}
	})
}

func TestPruneReferencesTitle(t *testing.T) {
	s := mustParse(t, blogPost)
	c := Check{Languages: []string{"de", "en"}, Default: "de"}
	vals, err := s.Values(decode(t, `{"title": {"de": "Hallo", "en": "Hello"}, "price": 5, "related": ["a1", "b2"],
	  "sections": {"en": [{"type": "hero", "fields": {"heading": "Hi"}}]}}`), c)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Title(vals, "en", "de"); got != "Hello" {
		t.Fatalf("title %q", got)
	}
	if got := s.Title(vals, "fr", "de"); got != "Hallo" {
		t.Fatalf("title fallback %q", got)
	}
	if got := s.Title(map[string]any{"title": map[string]any{"en": "Only English"}}, "de"); got != "Only English" {
		t.Fatalf("title in another language %q", got)
	}
	refs := s.References(vals)
	if len(refs) != 2 || refs[0].ID != "a1" || refs[0].Types[0] != "post" || refs[0].Where != `field "related"` {
		t.Fatalf("refs %+v", refs)
	}

	// The schema changes: price becomes text with a choice, English goes.
	changed := mustParse(t, `{"fields": [{"key": "title", "kind": "text", "translatable": true, "max_length": 3}, {"key": "price", "kind": "choice", "choices": [{"value": "low"}]}]}`)
	kept, dropped := changed.Prune(vals, Check{Languages: []string{"de"}, Default: "de"})
	got, _ := json.Marshal(kept)
	if string(got) != `{}` {
		t.Fatalf("kept %s", got)
	}
	want := `field "price"; field "related"; field "sections"; field "title" (de); field "title" (en)`
	if strings.Join(dropped, "; ") != want {
		t.Fatalf("dropped %q", dropped)
	}
	kept, dropped = s.Prune(vals, c)
	if len(dropped) != 0 || len(kept) != len(vals) {
		t.Fatalf("unchanged schema dropped %v", dropped)
	}
}
