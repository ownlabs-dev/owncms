package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ownlabs-dev/owncms/internal/control"
)

// Tools per content type: for every content type of every site the caller
// may write to, create_<site>_<type> and update_<site>_<type> take the
// entry's values with exactly the type's JSON Schema (internal/schema), so
// an AI program sees which fields exist, what they accept and which are
// translatable, without reading describe_content_type first. They are made
// for each request from the sites and types as they are then, so a changed
// type shows at the next tools/list.
//
// The names are unambiguous: site keys have no "_" and type keys no "-".
// MCP clients accept tool names of at most 64 characters; a type whose
// name would be longer gets no tools of its own (create_entry and
// update_entry still work for it).

const maxToolName = 64

func typedName(op, site, typ string) string { return op + "_" + site + "_" + typ }

// addTypedTools registers the tools per content type for the caller.
// Failures only leave them out: the fixed tools still work.
func addTypedTools(ctx context.Context, s *sdk.Server, svc *control.Service, c call) {
	if c.actor.ReadOnly {
		return
	}
	sites, err := svc.Sites(ctx, c.actor)
	if err != nil {
		slog.Error("mcp: sites for the tools per content type", "err", err)
		return
	}
	for _, site := range sites {
		types, err := svc.ContentTypes(ctx, c.actor, site.Key)
		if err != nil {
			slog.Error("mcp: content types for the tools per content type", "site", site.Key, "err", err)
			continue
		}
		for _, t := range types {
			if len(typedName("create", site.Key, t.Key)) > maxToolName || len(typedName("update", site.Key, t.Key)) > maxToolName {
				continue
			}
			addTypedType(s, svc, site, t)
		}
	}
}

func addTypedType(s *sdk.Server, svc *control.Service, site control.Site, t control.ContentType) {
	values := t.Schema.JSONSchema(site.Languages)
	about := t.Name + " on " + site.Name
	if t.Description != "" {
		about += " (" + t.Description + ")"
	}
	reason := map[string]any{"type": "string", "minLength": 1, "description": "why, in one sentence, for the people who look at the history"}

	s.AddTool(&sdk.Tool{
		Name:  typedName("create", site.Key, t.Key),
		Title: "Write a new " + t.Name,
		Description: "Write a new entry: " + about + ". Saved as a draft unless publish is true (only when the user asked). " +
			"Translatable fields take one value per language (" + strings.Join(site.Languages, ", ") + "); required fields may stay empty in a draft.",
		Annotations: annotations("Write a new "+t.Name, false, false, false),
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"values":  values,
				"slug":    map[string]any{"type": "string", "description": "the short name in addresses; made from the title when left out"},
				"publish": map[string]any{"type": "boolean", "description": "publish it right away; only when the user asked for it"},
				"reason":  reason,
			},
			"required":             []string{"values", "reason"},
			"additionalProperties": false,
		},
	}, func(ctx context.Context, req *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		c, ok := callFrom(ctx)
		if !ok {
			return toolError("Please sign in."), nil
		}
		var in struct {
			Values  map[string]any `json:"values"`
			Slug    string         `json:"slug"`
			Publish bool           `json:"publish"`
			Reason  string         `json:"reason"`
		}
		if err := json.Unmarshal(req.Params.Arguments, &in); err != nil {
			return toolError("The arguments must be an object with values and reason."), nil
		}
		if err := needReason(in.Reason); err != nil {
			return toolError(err.Error()), nil
		}
		v, err := svc.CreateEntry(ctx, c.actor, site.Key, t.Key, control.NewEntry{Values: in.Values, Slug: in.Slug, Publish: in.Publish, Reason: in.Reason})
		return toolResult(req.Params.Name, entryOf(v, true), err), nil
	})

	partial := map[string]any{}
	for k, v := range values {
		partial[k] = v
	}
	partial["description"] = "the fields to change: a field given replaces it, null removes it; for a translatable field the languages given replace those languages"
	s.AddTool(&sdk.Tool{
		Name:        typedName("update", site.Key, t.Key),
		Title:       "Change a " + t.Name,
		Description: "Change the draft of an entry: " + about + ". Give only the fields to change; visitors see it after publish_entry.",
		Annotations: annotations("Change a "+t.Name, false, false, false),
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"entry":   map[string]any{"type": "string", "description": "the entry's id, or its short name"},
				"version": map[string]any{"type": "integer", "description": "the version from get_entry; the change is refused if the entry changed since"},
				"values":  partial,
				"replace": map[string]any{"type": "boolean", "description": "replace all values instead of changing only the fields given"},
				"slug":    map[string]any{"type": "string", "description": "a new short name; changes the entry's address, only when the user asked"},
				"reason":  reason,
			},
			"required":             []string{"entry", "reason"},
			"additionalProperties": false,
		},
	}, func(ctx context.Context, req *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		c, ok := callFrom(ctx)
		if !ok {
			return toolError("Please sign in."), nil
		}
		var in struct {
			Entry   string         `json:"entry"`
			Version int64          `json:"version"`
			Values  map[string]any `json:"values"`
			Replace bool           `json:"replace"`
			Slug    *string        `json:"slug"`
			Reason  string         `json:"reason"`
		}
		if err := json.Unmarshal(req.Params.Arguments, &in); err != nil {
			return toolError("The arguments must be an object with entry, values and reason."), nil
		}
		if err := needReason(in.Reason); err != nil {
			return toolError(err.Error()), nil
		}
		// The entry by its short name within this type, else by id; it
		// must be of this type before anything changes.
		cur, err := svc.Entry(ctx, c.actor, site.Key, t.Key+"/"+in.Entry)
		if control.KindOf(err) == control.NotFound {
			cur, err = svc.Entry(ctx, c.actor, site.Key, in.Entry)
		}
		if control.KindOf(err) == control.NotFound {
			err = plainErr(fmt.Sprintf("there is no %s with the short name or id %q on %s", t.Name, in.Entry, site.Name))
		}
		if err == nil && cur.Type != t.Key {
			err = errNotThisType
		}
		if err != nil {
			return toolResult(req.Params.Name, nil, err), nil
		}
		v, err := svc.UpdateEntry(ctx, c.actor, site.Key, cur.ID, control.EntryChange{Version: in.Version, Values: in.Values,
			Replace: in.Replace, Slug: in.Slug, Reason: in.Reason})
		return toolResult(req.Params.Name, entryOf(v, true), err), nil
	})
}

type plainErr string

func (e plainErr) Error() string { return string(e) }

const errNotThisType = plainErr("that entry is of another content type; use the tool of its own type or update_entry")

func toolError(msg string) *sdk.CallToolResult {
	return &sdk.CallToolResult{IsError: true, Content: []sdk.Content{&sdk.TextContent{Text: msg}}}
}

// toolResult turns a result or an error of internal/control into a tool
// result, as add does for the fixed tools.
func toolResult(tool string, out any, err error) *sdk.CallToolResult {
	if err != nil {
		if pe, ok := err.(plainErr); ok {
			return toolError(capitalize(pe.Error()))
		}
		return toolError(readable(tool, err).Error())
	}
	b, merr := json.Marshal(out)
	if merr != nil {
		slog.Error("mcp: encode a tool result", "tool", tool, "err", merr)
		return toolError("Something went wrong on the server.")
	}
	return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: string(b)}}, StructuredContent: json.RawMessage(b)}
}
