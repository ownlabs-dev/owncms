package content

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ownlabs-dev/owncms/internal/control"
	"github.com/ownlabs-dev/owncms/internal/schema"
)

// Markdown writes an entry as a Markdown document: a front matter with
// what it is and its short values (numbers, dates, choices, one-line
// texts), then the title and the long ones (Markdown, texts with lines,
// references as links, blocks). e must be in one language, with its
// references resolved (control.ContentQuery.Resolve) so they can be
// linked. base is where the read API of the site is ("https://…/content/<site>").
func Markdown(t control.ContentTypeInfo, e control.ContentEntry, base string) []byte {
	var b strings.Builder
	b.WriteString("---\n")
	meta := func(k string, v any) {
		j, _ := json.Marshal(v)
		fmt.Fprintf(&b, "%s: %s\n", k, j)
	}
	if _, ok := t.Schema.Field("title"); !ok {
		meta("title", e.Title)
	}
	meta("type", e.Type)
	meta("slug", e.Slug)
	if e.Language != "" {
		meta("language", e.Language)
	}
	if e.PublishedAt != nil {
		meta("published_at", e.PublishedAt)
	}
	if e.Status != "" {
		meta("status", e.Status)
	}
	var body []schema.Field
	for _, f := range t.Schema.Fields {
		v, ok := e.Values[f.Key]
		if !ok || v == nil {
			continue
		}
		if long(f) {
			body = append(body, f)
			continue
		}
		meta(f.Key, v)
	}
	b.WriteString("---\n\n")
	title := e.Title
	if title == "" {
		title = e.Slug
	}
	b.WriteString("# " + oneLine(title) + "\n")

	// One long text alone needs no heading of its own.
	bare := len(body) == 1 && (body[0].Kind == schema.Markdown || body[0].Kind == schema.Text)
	for _, f := range body {
		b.WriteString("\n")
		if !bare {
			b.WriteString("## " + oneLine(label(f)) + "\n\n")
		}
		writeLong(&b, t.Schema, f, e.Values[f.Key], base)
	}
	out := b.String()
	for strings.Contains(out, "\n\n\n") {
		out = strings.ReplaceAll(out, "\n\n\n", "\n\n")
	}
	return []byte(strings.TrimRight(out, "\n") + "\n")
}

// long: the field goes into the body, not the front matter.
func long(f schema.Field) bool {
	switch f.Kind {
	case schema.Markdown, schema.Blocks, schema.Reference, schema.Medium:
		return true
	case schema.Text:
		return f.Multiline
	}
	return false
}

func label(f schema.Field) string {
	if f.Label != "" {
		return f.Label
	}
	return f.Key
}

func writeLong(b *strings.Builder, sc schema.Schema, f schema.Field, v any, base string) {
	switch f.Kind {
	case schema.Markdown, schema.Text:
		s, _ := v.(string)
		b.WriteString(strings.TrimRight(s, "\n") + "\n")
	case schema.Medium:
		b.WriteString(media(v))
	case schema.Reference:
		list, isList := v.([]any)
		if !isList {
			list = []any{v}
		}
		for _, item := range list {
			if e, ok := item.(control.ContentEntry); ok {
				title := e.Title
				if title == "" {
					title = e.Slug
				}
				fmt.Fprintf(b, "- [%s](%s/%s/%s.md)\n", linkText(title), base, e.Type, e.Slug)
			}
		}
	case schema.Blocks:
		list, _ := v.([]any)
		for i, item := range list {
			m, _ := item.(map[string]any)
			typ, _ := m["type"].(string)
			bt, ok := sc.Block(typ)
			if !ok {
				continue
			}
			if i > 0 {
				b.WriteString("\n")
			}
			name := bt.Label
			if name == "" {
				name = bt.Key
			}
			b.WriteString("### " + oneLine(name) + "\n\n")
			fields, _ := m["fields"].(map[string]any)
			var short []string
			for _, bf := range bt.Fields {
				fv, ok := fields[bf.Key]
				if !ok {
					continue
				}
				if bf.Kind == schema.Medium {
					if len(short) > 0 {
						b.WriteString(strings.Join(short, "") + "\n")
						short = nil
					}
					b.WriteString(media(fv) + "\n")
					continue
				}
				if s, isText := fv.(string); isText && (bf.Kind == schema.Markdown || bf.Multiline) {
					if len(short) > 0 {
						b.WriteString(strings.Join(short, "") + "\n")
						short = nil
					}
					b.WriteString(strings.TrimRight(s, "\n") + "\n\n")
					continue
				}
				short = append(short, fmt.Sprintf("- %s: %s\n", oneLine(label(bf)), plain(fv)))
			}
			if len(short) > 0 {
				b.WriteString(strings.Join(short, ""))
			}
		}
	}
}

// plain writes a short value for people: texts as they are, lists joined.
func plain(v any) string {
	switch x := v.(type) {
	case string:
		return oneLine(x)
	case []any:
		parts := make([]string, len(x))
		for i, item := range x {
			parts[i] = plain(item)
		}
		return strings.Join(parts, ", ")
	}
	j, _ := json.Marshal(v)
	return string(j)
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// linkText escapes what would end a link's text.
func linkText(s string) string {
	return strings.NewReplacer(`\`, `\\`, `[`, `\[`, `]`, `\]`).Replace(oneLine(s))
}

// media writes media as Markdown: images as images, other files as links,
// one per line.
func media(v any) string {
	list, isList := v.([]any)
	if !isList {
		list = []any{v}
	}
	var b strings.Builder
	for _, item := range list {
		m, ok := item.(control.ContentMedium)
		if !ok {
			continue
		}
		if strings.HasPrefix(m.Type, "image/") {
			alt, _ := m.Alt.(string)
			fmt.Fprintf(&b, "![%s](%s)\n", linkText(alt), m.URL)
		} else {
			fmt.Fprintf(&b, "[%s](%s)\n", linkText(m.Name), m.URL)
		}
	}
	return b.String()
}
