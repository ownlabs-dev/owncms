// Package schema describes the fields of a content type and checks them:
// the schema itself (Parse, Schema.Check), the values of an entry against
// it (Schema.Values) and the JSON Schema that tells an AI program which
// values it may send (Schema.JSONSchema). It knows nothing about sites,
// entries or the database; internal/control uses it.
//
// Values of an entry are a JSON object with one member per field. A field
// that is translatable holds an object with one member per language
// ({"de": "…", "en": "…"}); any other field holds its value directly.
//
//	text, markdown  string
//	number          number
//	boolean         true or false
//	date            "2026-12-04", or "2026-12-04T10:00:00Z" WithTime
//	choice          one of Choices' values; a list of them when Multiple
//	reference       the id of an entry; a list of ids when Multiple
//	medium          the id of a medium; a list of ids when Multiple
//	list            a list of short texts
//	blocks          a list of {"type": "<block key>", "fields": {…}}
//
// Fields inside blocks are never translatable on their own: a blocks field
// that is translatable holds a list of blocks per language. Blocks do not
// hold blocks.
package schema

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Kinds of fields.
const (
	Text      = "text"
	Markdown  = "markdown"
	Number    = "number"
	Boolean   = "boolean"
	Date      = "date"
	Choice    = "choice"
	Reference = "reference"
	Medium    = "medium"
	List      = "list"
	Blocks    = "blocks"
)

// Kinds lists every kind of field, in the order they are offered.
var Kinds = []string{Text, Markdown, Number, Boolean, Date, Choice, Reference, Medium, List, Blocks}

// Limits of a schema and of values. They bound what one schema or entry
// can cost to check and store.
const (
	MaxSchemaBytes   = 256 << 10
	MaxFields        = 100
	MaxBlockTypes    = 50
	MaxChoices       = 500
	MaxLabelLen      = 100
	MaxHelpLen       = 500
	MaxTextLen       = 10_000 // default and highest max_length of text
	MaxMarkdownLen   = 500_000
	MaxListItems     = 1_000
	DefaultListItems = 100
	MaxBlocksItems   = 500
	maxListItemLen   = 500
)

// reservedKeys name what every entry has besides its fields.
var reservedKeys = []string{"id", "key", "slug", "type", "status", "state", "language", "languages", "version",
	"created_at", "updated_at", "published_at", "fields", "site"}

var keyRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

// Schema is the fields of a content type and the block types its blocks
// fields may hold.
type Schema struct {
	Fields []Field     `json:"fields"`
	Blocks []BlockType `json:"blocks,omitempty"`
}

// BlockType is one kind of block (a hero, a call to action, a gallery)
// with its own fields.
type BlockType struct {
	Key    string  `json:"key"`
	Label  string  `json:"label,omitempty"`
	Help   string  `json:"help,omitempty"`
	Fields []Field `json:"fields"`
}

// Field is one field. Which options apply depends on Kind.
type Field struct {
	Key          string `json:"key"`
	Label        string `json:"label,omitempty"`
	Kind         string `json:"kind"`
	Help         string `json:"help,omitempty"`
	Required     bool   `json:"required,omitempty"`
	Translatable bool   `json:"translatable,omitempty"`

	// text, markdown, list items: lengths in characters.
	MinLength *int `json:"min_length,omitempty"`
	MaxLength *int `json:"max_length,omitempty"`
	// Multiline: text with line breaks.
	Multiline bool `json:"multiline,omitempty"`

	// number
	Min     *float64 `json:"min,omitempty"`
	Max     *float64 `json:"max,omitempty"`
	Integer bool     `json:"integer,omitempty"`

	// date
	WithTime bool `json:"with_time,omitempty"`

	// choice
	Choices []ChoiceOption `json:"choices,omitempty"`

	// choice, reference, medium: a list of values instead of one.
	Multiple bool `json:"multiple,omitempty"`

	// reference: the keys of the content types it may point to; empty
	// means any.
	Types []string `json:"types,omitempty"`

	// list, blocks, and Multiple: how many items.
	MinItems *int `json:"min_items,omitempty"`
	MaxItems *int `json:"max_items,omitempty"`

	// blocks: the keys of the block types allowed.
	AllowedBlocks []string `json:"allowed_blocks,omitempty"`
}

// ChoiceOption is one value of a choice field.
type ChoiceOption struct {
	Value string `json:"value"`
	Label string `json:"label,omitempty"`
}

// Parse reads a schema from JSON and checks it. Unknown members are an
// error, so a misspelt option is not silently ignored.
func Parse(data []byte) (Schema, error) {
	if len(data) > MaxSchemaBytes {
		return Schema{}, fmt.Errorf("the schema is larger than %d KB", MaxSchemaBytes>>10)
	}
	var s Schema
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return Schema{}, fmt.Errorf("the schema is not valid JSON of fields and blocks: %s", plainJSONError(err))
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return Schema{}, errors.New("the schema must be one JSON object")
	}
	if err := s.Check(); err != nil {
		return Schema{}, err
	}
	return s, nil
}

// plainJSONError shortens encoding/json's messages.
func plainJSONError(err error) string {
	return strings.TrimPrefix(err.Error(), "json: ")
}

// Problems are the mistakes found in a schema or in values; Error joins
// them into one message.
type Problems []string

func (p Problems) Error() string {
	if len(p) == 1 {
		return p[0]
	}
	return strings.Join(p, "; ")
}

func (p *Problems) add(format string, args ...any) {
	if len(*p) < 50 {
		*p = append(*p, fmt.Sprintf(format, args...))
	}
}

func (p Problems) err() error {
	if len(p) == 0 {
		return nil
	}
	return p
}

// Check checks a schema and fills in defaults (labels from keys). It
// returns Problems.
func (s *Schema) Check() error {
	var p Problems
	if len(s.Fields) == 0 {
		p.add("a content type needs at least one field")
	}
	if len(s.Fields) > MaxFields {
		p.add("a content type can have at most %d fields", MaxFields)
	}
	if len(s.Blocks) > MaxBlockTypes {
		p.add("a content type can have at most %d block types", MaxBlockTypes)
	}
	blockKeys := map[string]bool{}
	for i := range s.Blocks {
		b := &s.Blocks[i]
		where := fmt.Sprintf("block type %q", b.Key)
		if !keyRe.MatchString(b.Key) {
			p.add("block type %q: the key must start with a lowercase letter and have only lowercase letters, digits and underscores (at most 63)", b.Key)
		} else if blockKeys[b.Key] {
			p.add("there are two block types %q", b.Key)
		}
		blockKeys[b.Key] = true
		b.Label = checkLabel(&p, where, b.Label, b.Key)
		checkHelp(&p, where, b.Help)
		if len(b.Fields) == 0 {
			p.add("%s needs at least one field", where)
		}
		if len(b.Fields) > MaxFields {
			p.add("%s can have at most %d fields", where, MaxFields)
		}
		checkFields(&p, b.Fields, where+", ", nil, true)
	}
	checkFields(&p, s.Fields, "", blockKeys, false)
	for _, b := range s.Blocks {
		if !slices.ContainsFunc(s.Fields, func(f Field) bool { return slices.Contains(f.AllowedBlocks, b.Key) }) {
			p.add("block type %q is not allowed in any blocks field; add it to one or remove it", b.Key)
		}
	}
	return p.err()
}

func checkLabel(p *Problems, where, label, key string) string {
	label = strings.TrimSpace(label)
	if label == "" {
		label = strings.ToUpper(key[:min(1, len(key))]) + strings.ReplaceAll(key[min(1, len(key)):], "_", " ")
	}
	if utf8.RuneCountInString(label) > MaxLabelLen || strings.ContainsAny(label, "\r\n") {
		p.add("%s: the label must be one line of at most %d characters", where, MaxLabelLen)
	}
	return label
}

func checkHelp(p *Problems, where, help string) {
	if utf8.RuneCountInString(help) > MaxHelpLen {
		p.add("%s: the help text can have at most %d characters", where, MaxHelpLen)
	}
}

// checkFields checks one list of fields; inBlock is true for the fields of
// a block type, which may not be translatable or hold blocks.
func checkFields(p *Problems, fields []Field, prefix string, blockKeys map[string]bool, inBlock bool) {
	keys := map[string]bool{}
	for i := range fields {
		f := &fields[i]
		where := fmt.Sprintf("%sfield %q", prefix, f.Key)
		switch {
		case !keyRe.MatchString(f.Key):
			p.add("%sfield %q: the key must start with a lowercase letter and have only lowercase letters, digits and underscores (at most 63)", prefix, f.Key)
		case slices.Contains(reservedKeys, f.Key):
			p.add("%s: the key is used by OwnCMS itself; choose another one", where)
		case keys[f.Key]:
			p.add("%sthere are two fields %q", prefix, f.Key)
		}
		keys[f.Key] = true
		f.Label = checkLabel(p, where, f.Label, f.Key)
		checkHelp(p, where, f.Help)
		if !slices.Contains(Kinds, f.Kind) {
			p.add("%s: the kind must be one of %s", where, strings.Join(Kinds, ", "))
			continue
		}
		if inBlock && f.Translatable {
			p.add("%s: fields of a block cannot be translatable on their own; make the blocks field translatable instead", where)
		}
		if inBlock && f.Kind == Blocks {
			p.add("%s: blocks cannot hold blocks", where)
		}
		checkOptions(p, where, f, blockKeys)
	}
}

// checkOptions checks the options of one field against its kind.
func checkOptions(p *Problems, where string, f *Field, blockKeys map[string]bool) {
	only := func(ok bool, option string) {
		if !ok {
			p.add("%s: %s does not apply to a %s field", where, option, f.Kind)
		}
	}
	textual := f.Kind == Text || f.Kind == Markdown || f.Kind == List
	only(f.MinLength == nil || textual, "min_length")
	only(f.MaxLength == nil || textual, "max_length")
	only(!f.Multiline || f.Kind == Text, "multiline")
	only(f.Min == nil || f.Kind == Number, "min")
	only(f.Max == nil || f.Kind == Number, "max")
	only(!f.Integer || f.Kind == Number, "integer")
	only(!f.WithTime || f.Kind == Date, "with_time")
	only(len(f.Choices) == 0 || f.Kind == Choice, "choices")
	only(!f.Multiple || f.Kind == Choice || f.Kind == Reference || f.Kind == Medium, "multiple")
	only(len(f.Types) == 0 || f.Kind == Reference, "types")
	items := f.Kind == List || f.Kind == Blocks || f.Multiple
	only(f.MinItems == nil || items, "min_items")
	only(f.MaxItems == nil || items, "max_items")
	only(len(f.AllowedBlocks) == 0 || f.Kind == Blocks, "allowed_blocks")

	if textual {
		top := MaxTextLen
		switch f.Kind {
		case Markdown:
			top = MaxMarkdownLen
		case List:
			top = maxListItemLen
		}
		checkRange(p, where, "length", f.MinLength, f.MaxLength, top)
	}
	if f.Min != nil && f.Max != nil && *f.Min > *f.Max {
		p.add("%s: min is larger than max", where)
	}
	if items {
		top := MaxListItems
		if f.Kind == Blocks {
			top = MaxBlocksItems
		}
		checkRange(p, where, "items", f.MinItems, f.MaxItems, top)
	}
	switch f.Kind {
	case Choice:
		if len(f.Choices) == 0 {
			p.add("%s: a choice field needs choices", where)
		}
		if len(f.Choices) > MaxChoices {
			p.add("%s: at most %d choices", where, MaxChoices)
		}
		seen := map[string]bool{}
		for i := range f.Choices {
			c := &f.Choices[i]
			c.Value = strings.TrimSpace(c.Value)
			if c.Value == "" || utf8.RuneCountInString(c.Value) > MaxLabelLen {
				p.add("%s: every choice needs a value of 1 to %d characters", where, MaxLabelLen)
			} else if seen[c.Value] {
				p.add("%s: the choice %q is there twice", where, c.Value)
			}
			seen[c.Value] = true
			if strings.TrimSpace(c.Label) == "" {
				c.Label = c.Value
			}
		}
	case Reference:
		for _, t := range f.Types {
			if !keyRe.MatchString(t) {
				p.add("%s: %q is not the key of a content type", where, t)
			}
		}
	case Blocks:
		if len(f.AllowedBlocks) == 0 {
			p.add("%s: a blocks field needs at least one allowed block type", where)
		}
		for _, b := range f.AllowedBlocks {
			if !blockKeys[b] {
				p.add("%s: there is no block type %q", where, b)
			}
		}
	}
}

func checkRange(p *Problems, where, what string, lo, hi *int, top int) {
	if lo != nil && (*lo < 0 || *lo > top) {
		p.add("%s: min_%s must be between 0 and %d", where, what, top)
	}
	if hi != nil && (*hi < 1 || *hi > top) {
		p.add("%s: max_%s must be between 1 and %d", where, what, top)
	}
	if lo != nil && hi != nil && *lo > *hi {
		p.add("%s: min_%s is larger than max_%s", where, what, what)
	}
}

// Field returns the field with the key.
func (s Schema) Field(key string) (Field, bool) {
	i := slices.IndexFunc(s.Fields, func(f Field) bool { return f.Key == key })
	if i < 0 {
		return Field{}, false
	}
	return s.Fields[i], true
}

// Block returns the block type with the key.
func (s Schema) Block(key string) (BlockType, bool) {
	i := slices.IndexFunc(s.Blocks, func(b BlockType) bool { return b.Key == key })
	if i < 0 {
		return BlockType{}, false
	}
	return s.Blocks[i], true
}
