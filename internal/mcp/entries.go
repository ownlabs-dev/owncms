package mcp

import (
	"context"
	"errors"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ownlabs-dev/owncms/internal/control"
)

// Entries through MCP. Every change takes a reason, which the activity log
// (and, with revisions, the history of the entry) keeps, so people see why
// an AI program changed something. The tools per content type with typed
// values come with #9; until then values follow describe_content_type's
// entry_schema.

type entryInfo struct {
	ID          string         `json:"id" jsonschema:"the entry's id"`
	Type        string         `json:"type" jsonschema:"the content type's key"`
	Slug        string         `json:"slug" jsonschema:"the entry's short name in addresses"`
	Title       string         `json:"title" jsonschema:"the first text field in the default language"`
	Status      string         `json:"status" jsonschema:"draft, published, changed (published, with draft changes not published yet), archived or deleted (in the bin)"`
	Values      map[string]any `json:"values,omitempty" jsonschema:"the draft's values"`
	Published   map[string]any `json:"published,omitempty" jsonschema:"the values visitors read, when published"`
	Version     int64          `json:"version" jsonschema:"pass it with the next change, so a change made by someone else in between is not overwritten"`
	UpdatedAt   string         `json:"updated_at" jsonschema:"when it was last changed, RFC 3339 (UTC)"`
	UpdatedBy   string         `json:"updated_by" jsonschema:"who changed it last: a person, or a person through an AI program"`
	PublishedAt string         `json:"published_at,omitempty" jsonschema:"when it was last published, RFC 3339 (UTC)"`
}

func entryOf(v control.Entry, full bool) entryInfo {
	out := entryInfo{ID: v.ID, Type: v.Type, Slug: v.Slug, Title: v.Title, Status: v.Status, Version: v.Version,
		UpdatedAt: stamp(v.UpdatedAt), UpdatedBy: v.UpdatedBy}
	if v.PublishedAt != nil {
		out.PublishedAt = stamp(*v.PublishedAt)
	}
	if full {
		out.Values, out.Published = v.Values, v.Published
	}
	return out
}

type listEntriesInput struct {
	Site   string `json:"site" jsonschema:"the site's key or id"`
	Type   string `json:"type" jsonschema:"the content type's key"`
	Status string `json:"status,omitempty" jsonschema:"empty for current entries, or published, archived, deleted (the bin)"`
	Limit  int    `json:"limit,omitempty" jsonschema:"how many, 1 to 200; default 50"`
	Offset int    `json:"offset,omitempty" jsonschema:"how many to skip, for the next page"`
}

type entriesOutput struct {
	Entries []entryInfo `json:"entries"`
	Total   int64       `json:"total" jsonschema:"how many entries there are in all"`
}

type entryRefInput struct {
	Site  string `json:"site" jsonschema:"the site's key or id"`
	Entry string `json:"entry" jsonschema:"the entry's id, or <type key>/<slug>"`
}

type createEntryInput struct {
	Site    string         `json:"site" jsonschema:"the site's key or id"`
	Type    string         `json:"type" jsonschema:"the content type's key"`
	Values  map[string]any `json:"values" jsonschema:"the values, shaped as describe_content_type's entry_schema: translatable fields hold an object with one value per language"`
	Slug    string         `json:"slug,omitempty" jsonschema:"the short name in addresses; made from the title when left out"`
	Publish bool           `json:"publish,omitempty" jsonschema:"publish it right away; only when the user asked for it"`
	Reason  string         `json:"reason" jsonschema:"why, in one sentence, for the people who look at the history"`
}

type updateEntryInput struct {
	Site    string         `json:"site" jsonschema:"the site's key or id"`
	Entry   string         `json:"entry" jsonschema:"the entry's id, or <type key>/<slug>"`
	Version int64          `json:"version,omitempty" jsonschema:"the version from get_entry; the change is refused if the entry changed since"`
	Values  map[string]any `json:"values,omitempty" jsonschema:"the fields to change: a field given replaces it, null removes it; for a translatable field the languages given replace those languages"`
	Replace bool           `json:"replace,omitempty" jsonschema:"replace all values with values instead of changing only the fields given"`
	Slug    *string        `json:"slug,omitempty" jsonschema:"a new short name; changes the entry's address, only when the user asked"`
	Reason  string         `json:"reason" jsonschema:"why, in one sentence, for the people who look at the history"`
}

type entryStateInput struct {
	Site    string `json:"site" jsonschema:"the site's key or id"`
	Entry   string `json:"entry" jsonschema:"the entry's id, or <type key>/<slug>"`
	Version int64  `json:"version,omitempty" jsonschema:"the version from get_entry; refused if the entry changed since"`
	Reason  string `json:"reason" jsonschema:"why, in one sentence, for the people who look at the history"`
}

type deleteEntryInput struct {
	Site   string `json:"site" jsonschema:"the site's key or id"`
	Entry  string `json:"entry" jsonschema:"the entry's id, or <type key>/<slug>"`
	Reason string `json:"reason" jsonschema:"why, in one sentence"`
}

type restoreEntryInput struct {
	Site  string `json:"site" jsonschema:"the site's key or id"`
	Entry string `json:"entry" jsonschema:"the id of an entry in the bin (list_entries with status deleted)"`
}

func needReason(reason string) error {
	if strings.TrimSpace(reason) == "" {
		return errors.New("Give a reason: one sentence on why, for the people who look at the history.")
	}
	return nil
}

func addEntryTools(s *sdk.Server, svc *control.Service) {
	addSearchTool(s, svc)
	add(s, &sdk.Tool{
		Name:        "list_entries",
		Title:       "List entries",
		Description: "List the entries of a content type, the most recently changed first, without their values (get_entry has them).",
		Annotations: annotations("List entries", true, false, true),
	}, func(ctx context.Context, c call, in listEntriesInput) (entriesOutput, error) {
		list, err := svc.Entries(ctx, c.actor, in.Site, in.Type, control.EntryQuery{Status: in.Status, Limit: in.Limit, Offset: in.Offset})
		out := entriesOutput{Entries: []entryInfo{}, Total: list.Total}
		for _, v := range list.Entries {
			out.Entries = append(out.Entries, entryOf(v, false))
		}
		return out, err
	})

	add(s, &sdk.Tool{
		Name:        "get_entry",
		Title:       "Read an entry",
		Description: "Read an entry with its draft values and, when published, the values visitors read.",
		Annotations: annotations("Read an entry", true, false, true),
	}, func(ctx context.Context, c call, in entryRefInput) (entryInfo, error) {
		v, err := svc.Entry(ctx, c.actor, in.Site, in.Entry)
		return entryOf(v, true), err
	})

	add(s, &sdk.Tool{
		Name:  "create_entry",
		Title: "Write a new entry",
		Description: "Add an entry of a content type as a draft (or published, when the user asked). Look up the fields with " +
			"describe_content_type first. Required fields may stay empty in a draft; publishing needs them. Returns the entry.",
		Annotations: annotations("Write a new entry", false, false, false),
	}, func(ctx context.Context, c call, in createEntryInput) (entryInfo, error) {
		if err := needReason(in.Reason); err != nil {
			return entryInfo{}, err
		}
		v, err := svc.CreateEntry(ctx, c.actor, in.Site, in.Type, control.NewEntry{Slug: in.Slug, Values: in.Values, Publish: in.Publish, Reason: in.Reason})
		return entryOf(v, true), err
	})

	add(s, &sdk.Tool{
		Name:  "update_entry",
		Title: "Change an entry",
		Description: "Change an entry's draft; visitors see it only after publish_entry. Give only the fields to change. " +
			"Returns the entry.",
		Annotations: annotations("Change an entry", false, false, false),
	}, func(ctx context.Context, c call, in updateEntryInput) (entryInfo, error) {
		if err := needReason(in.Reason); err != nil {
			return entryInfo{}, err
		}
		v, err := svc.UpdateEntry(ctx, c.actor, in.Site, in.Entry, control.EntryChange{Version: in.Version, Slug: in.Slug,
			Values: in.Values, Replace: in.Replace, Reason: in.Reason})
		return entryOf(v, true), err
	})

	add(s, &sdk.Tool{
		Name:        "publish_entry",
		Title:       "Publish an entry",
		Description: "Publish an entry's draft, so visitors read it. Only when the user asked for it or agreed.",
		Annotations: annotations("Publish an entry", false, false, true),
	}, func(ctx context.Context, c call, in entryStateInput) (entryInfo, error) {
		if err := needReason(in.Reason); err != nil {
			return entryInfo{}, err
		}
		v, err := svc.PublishEntry(ctx, c.actor, in.Site, in.Entry, in.Version, in.Reason)
		return entryOf(v, false), err
	})

	add(s, &sdk.Tool{
		Name:        "unpublish_entry",
		Title:       "Take an entry offline",
		Description: "Take a published entry away from visitors; its draft stays.",
		Annotations: annotations("Take an entry offline", false, false, true),
	}, func(ctx context.Context, c call, in entryStateInput) (entryInfo, error) {
		if err := needReason(in.Reason); err != nil {
			return entryInfo{}, err
		}
		v, err := svc.UnpublishEntry(ctx, c.actor, in.Site, in.Entry, in.Version, in.Reason)
		return entryOf(v, false), err
	})

	add(s, &sdk.Tool{
		Name:        "archive_entry",
		Title:       "Archive an entry",
		Description: "Put an entry away: it is taken offline and left out of lists, but kept.",
		Annotations: annotations("Archive an entry", false, false, true),
	}, func(ctx context.Context, c call, in entryStateInput) (entryInfo, error) {
		if err := needReason(in.Reason); err != nil {
			return entryInfo{}, err
		}
		v, err := svc.ArchiveEntry(ctx, c.actor, in.Site, in.Entry, true, in.Version, in.Reason)
		return entryOf(v, false), err
	})

	add(s, &sdk.Tool{
		Name:        "delete_entry",
		Title:       "Delete an entry",
		Description: "Move an entry to the bin; it can be restored for 30 days. Only when the user asked for it.",
		Annotations: annotations("Delete an entry", false, true, true),
	}, func(ctx context.Context, c call, in deleteEntryInput) (deletedOutput, error) {
		if err := needReason(in.Reason); err != nil {
			return deletedOutput{}, err
		}
		if err := svc.DeleteEntry(ctx, c.actor, in.Site, in.Entry, in.Reason); err != nil {
			return deletedOutput{}, err
		}
		return deletedOutput{Deleted: in.Entry}, nil
	})

	add(s, &sdk.Tool{
		Name:        "restore_entry",
		Title:       "Restore an entry from the bin",
		Description: "Take an entry out of the bin, as it was when it was deleted.",
		Annotations: annotations("Restore an entry from the bin", false, false, true),
	}, func(ctx context.Context, c call, in restoreEntryInput) (entryInfo, error) {
		v, err := svc.RestoreEntry(ctx, c.actor, in.Site, in.Entry)
		return entryOf(v, false), err
	})
}
