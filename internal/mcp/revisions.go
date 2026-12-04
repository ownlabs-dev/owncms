package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ownlabs-dev/owncms/internal/control"
)

type revisionInfo struct {
	Number int64  `json:"number" jsonschema:"the revision's number, counted from 1"`
	Action string `json:"action" jsonschema:"what was done: create, update, publish, unpublish, archive, unarchive, delete, restore, revert, or fit (the content type's fields changed)"`
	Reason string `json:"reason,omitempty" jsonschema:"why, as given"`
	By     string `json:"by" jsonschema:"who: a person, or a person through an AI program"`
	At     string `json:"at" jsonschema:"when, RFC 3339 (UTC)"`
	Status string `json:"status" jsonschema:"the entry's status after it"`
}

type revisionsOutput struct {
	Revisions []revisionInfo `json:"revisions"`
	Total     int64          `json:"total" jsonschema:"how many revisions the entry has"`
}

type listRevisionsInput struct {
	Site   string `json:"site" jsonschema:"the site's key or id"`
	Entry  string `json:"entry" jsonschema:"the entry's id, or <type key>/<slug>"`
	Limit  int    `json:"limit,omitempty" jsonschema:"how many, newest first, 1 to 200; default 50"`
	Offset int    `json:"offset,omitempty" jsonschema:"how many to skip, for the next page"`
}

type diffInput struct {
	Site  string `json:"site" jsonschema:"the site's key or id"`
	Entry string `json:"entry" jsonschema:"the entry's id, or <type key>/<slug>"`
	From  int64  `json:"from,omitempty" jsonschema:"the older revision; default the one before to"`
	To    int64  `json:"to,omitempty" jsonschema:"the newer revision; default the newest"`
}

type revertInput struct {
	Site     string `json:"site" jsonschema:"the site's key or id"`
	Entry    string `json:"entry" jsonschema:"the entry's id, or <type key>/<slug>"`
	Revision int64  `json:"revision" jsonschema:"the revision whose values become the draft again"`
	Version  int64  `json:"version,omitempty" jsonschema:"the entry's version from get_entry; refused if it changed since"`
	Reason   string `json:"reason" jsonschema:"why, in one sentence"`
}

func addRevisionTools(s *sdk.Server, svc *control.Service) {
	add(s, &sdk.Tool{
		Name:        "list_revisions",
		Title:       "Show an entry's history",
		Description: "List the revisions of an entry, newest first: every change with who made it, when and why.",
		Annotations: annotations("Show an entry's history", true, false, true),
	}, func(ctx context.Context, c call, in listRevisionsInput) (revisionsOutput, error) {
		list, err := svc.Revisions(ctx, c.actor, in.Site, in.Entry, in.Limit, in.Offset)
		out := revisionsOutput{Revisions: []revisionInfo{}, Total: list.Total}
		for _, r := range list.Revisions {
			out.Revisions = append(out.Revisions, revisionInfo{Number: r.Number, Action: r.Action, Reason: r.Reason, By: r.By, At: stamp(r.At), Status: r.Status})
		}
		return out, err
	})

	add(s, &sdk.Tool{
		Name:  "diff_revisions",
		Title: "Compare two revisions",
		Description: "Show what changed between two revisions of an entry, field by field and language by language; texts are " +
			"compared line by line (op = unchanged, - removed, + added). Without from and to: the newest change.",
		Annotations: annotations("Compare two revisions", true, false, true),
	}, func(ctx context.Context, c call, in diffInput) (control.Diff, error) {
		return svc.DiffRevisions(ctx, c.actor, in.Site, in.Entry, in.From, in.To)
	})

	add(s, &sdk.Tool{
		Name:  "revert_entry",
		Title: "Go back to an earlier revision",
		Description: "Make an earlier revision's values the entry's draft again; this is a new revision, so nothing is lost. " +
			"Visitors see it only after publish_entry. Only when the user asked for it.",
		Annotations: annotations("Go back to an earlier revision", false, false, false),
	}, func(ctx context.Context, c call, in revertInput) (entryInfo, error) {
		if err := needReason(in.Reason); err != nil {
			return entryInfo{}, err
		}
		v, err := svc.RevertEntry(ctx, c.actor, in.Site, in.Entry, in.Revision, in.Version, in.Reason)
		return entryOf(v, true), err
	})
}
