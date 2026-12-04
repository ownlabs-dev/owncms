package mcp

import (
	"context"
	"encoding/json"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ownlabs-dev/owncms/internal/control"
	"github.com/ownlabs-dev/owncms/internal/schema"
)

type typeSummary struct {
	Key         string `json:"key" jsonschema:"the content type's key, which never changes"`
	Name        string `json:"name" jsonschema:"the content type's name"`
	Description string `json:"description,omitempty" jsonschema:"what entries of this type are for"`
}

type typeInfo struct {
	typeSummary
	Schema      schema.Schema  `json:"schema" jsonschema:"the fields and block types"`
	EntrySchema map[string]any `json:"entry_schema,omitempty" jsonschema:"the JSON Schema of an entry's values: exactly what may be written"`
	Version     int64          `json:"version" jsonschema:"pass it to update_content_type, so a change made by someone else in between is not overwritten"`
}

func typeOf(v control.ContentType) typeInfo {
	return typeInfo{typeSummary: typeSummary{Key: v.Key, Name: v.Name, Description: v.Description}, Schema: v.Schema, Version: v.Version}
}

type typesOutput struct {
	Types []typeSummary `json:"types"`
}

type typeRefInput struct {
	Site string `json:"site" jsonschema:"the site's key or id"`
	Type string `json:"type" jsonschema:"the content type's key"`
}

type createTypeInput struct {
	Site        string        `json:"site" jsonschema:"the site's key or id"`
	Key         string        `json:"key" jsonschema:"lowercase letters, digits and underscores, starting with a letter, e.g. blog_post; it never changes"`
	Name        string        `json:"name" jsonschema:"the name people see, e.g. Blog post"`
	Description string        `json:"description,omitempty" jsonschema:"what entries of this type are for"`
	Schema      schema.Schema `json:"schema" jsonschema:"the fields: each with key, label, kind (text, markdown, number, boolean, date, choice, reference, medium, list, blocks) and its options; blocks lists the block types blocks fields may hold"`
}

type updateTypeInput struct {
	Site        string         `json:"site" jsonschema:"the site's key or id"`
	Type        string         `json:"type" jsonschema:"the content type's key"`
	Version     int64          `json:"version,omitempty" jsonschema:"the version from describe_content_type; the change is refused if the type changed since"`
	Name        *string        `json:"name,omitempty" jsonschema:"new name; leave out to keep it"`
	Description *string        `json:"description,omitempty" jsonschema:"new description; leave out to keep it"`
	Schema      *schema.Schema `json:"schema,omitempty" jsonschema:"the complete new fields and block types; leave out to keep them"`
	Confirm     bool           `json:"confirm,omitempty" jsonschema:"set only after the user agreed that values of existing entries are removed (the first attempt says which)"`
}

type deleteTypeInput struct {
	Site    string `json:"site" jsonschema:"the site's key or id"`
	Type    string `json:"type" jsonschema:"the content type's key"`
	Confirm string `json:"confirm" jsonschema:"the content type's name, repeated, to confirm that it is deleted"`
}

func addTypeTools(s *sdk.Server, svc *control.Service) {
	add(s, &sdk.Tool{
		Name:        "list_content_types",
		Title:       "List a site's content types",
		Description: "List the content types of a site: the kinds of content it has, such as pages, articles or products.",
		Annotations: annotations("List a site's content types", true, false, true),
	}, func(ctx context.Context, c call, in siteRefInput) (typesOutput, error) {
		list, err := svc.ContentTypes(ctx, c.actor, in.Site)
		out := typesOutput{Types: []typeSummary{}}
		for _, v := range list {
			out.Types = append(out.Types, typeOf(v).typeSummary)
		}
		return out, err
	})

	add(s, &sdk.Tool{
		Name:  "describe_content_type",
		Title: "Describe a content type",
		Description: "Show a content type's fields and block types, and the JSON Schema of an entry's values: which fields exist, " +
			"what they accept, which are translatable (one value per language) and which are required before publishing.",
		Annotations: annotations("Describe a content type", true, false, true),
	}, func(ctx context.Context, c call, in typeRefInput) (typeInfo, error) {
		v, err := svc.ContentType(ctx, c.actor, in.Site, in.Type)
		if err != nil {
			return typeInfo{}, err
		}
		js, err := svc.EntrySchema(ctx, c.actor, in.Site, in.Type)
		out := typeOf(v)
		out.EntrySchema = js
		return out, err
	})

	add(s, &sdk.Tool{
		Name:  "create_content_type",
		Title: "Add a content type",
		Description: "Add a content type to a site with its fields. Administrators only. Think about what people will write and " +
			"which fields need a value in every language (translatable). Returns the content type.",
		Annotations: annotations("Add a content type", false, false, false),
	}, func(ctx context.Context, c call, in createTypeInput) (typeInfo, error) {
		raw, err := json.Marshal(in.Schema)
		if err != nil {
			return typeInfo{}, err
		}
		v, err := svc.CreateContentType(ctx, c.actor, in.Site, control.NewContentType{Key: in.Key, Name: in.Name,
			Description: in.Description, Schema: raw})
		return typeOf(v), err
	})

	add(s, &sdk.Tool{
		Name:  "update_content_type",
		Title: "Change a content type",
		Description: "Change a content type's name, description or fields; what is left out stays as it is. The schema, when given, " +
			"replaces all fields and block types: start from describe_content_type. Administrators only.",
		Annotations: annotations("Change a content type", false, true, true),
	}, func(ctx context.Context, c call, in updateTypeInput) (typeInfo, error) {
		var raw []byte
		if in.Schema != nil {
			var err error
			if raw, err = json.Marshal(in.Schema); err != nil {
				return typeInfo{}, err
			}
		}
		v, err := svc.UpdateContentType(ctx, c.actor, in.Site, in.Type, control.ContentTypeChange{Version: in.Version,
			Name: in.Name, Description: in.Description, Schema: raw, Confirm: in.Confirm})
		return typeOf(v), err
	})

	add(s, &sdk.Tool{
		Name:  "delete_content_type",
		Title: "Delete a content type",
		Description: "Delete a content type with all its entries. It cannot be undone: only do it when the user asked for it, and repeat " +
			"its name in confirm. Administrators only.",
		Annotations: annotations("Delete a content type", false, true, true),
	}, func(ctx context.Context, c call, in deleteTypeInput) (deletedOutput, error) {
		if err := svc.DeleteContentType(ctx, c.actor, in.Site, in.Type, in.Confirm); err != nil {
			return deletedOutput{}, err
		}
		return deletedOutput{Deleted: in.Type}, nil
	})
}
