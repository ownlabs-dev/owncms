package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ownlabs-dev/owncms/internal/control"
)

// Who the caller acts as and the activity log. People, access tokens and
// passwords are managed only in the web interface (signed in with a
// password), never through these tools.

type whoamiOutput struct {
	Email    string `json:"email" jsonschema:"the person whose access token is used"`
	Role     string `json:"role" jsonschema:"admin (manages everything) or editor (writes and publishes entries and media)"`
	AllSites bool   `json:"all_sites" jsonschema:"whether the person works on every site (false: only on the sites list_sites shows)"`
	ReadOnly bool   `json:"read_only" jsonschema:"whether the access token may only read"`
	Version  string `json:"version" jsonschema:"the version of OwnCMS"`
}

type activityInput struct {
	Limit int `json:"limit,omitempty" jsonschema:"how many entries, newest first, 1 to 500; default 100"`
}

type activityInfo struct {
	At     string `json:"at" jsonschema:"when, RFC 3339 (UTC)"`
	Actor  string `json:"actor" jsonschema:"who: a person, a person via an access token, or OwnCMS itself"`
	Action string `json:"action" jsonschema:"what was done, e.g. token.create"`
	Target string `json:"target" jsonschema:"what it was done to"`
	Detail string `json:"detail" jsonschema:"more about it"`
}

type activityOutput struct {
	Entries []activityInfo `json:"entries"`
}

func addServerTools(s *sdk.Server, svc *control.Service) {
	add(s, &sdk.Tool{
		Name:        "whoami",
		Title:       "Show who you act as",
		Description: "Show the person whose access token is used, their role, whether the token may only read, and the version of OwnCMS.",
		Annotations: annotations("Show who you act as", true, false, true),
	}, func(ctx context.Context, c call, _ noInput) (whoamiOutput, error) {
		me, err := svc.Me(ctx, c.actor)
		if err != nil {
			return whoamiOutput{}, err
		}
		return whoamiOutput{Email: me.Email, Role: me.Role, AllSites: me.AllSites, ReadOnly: c.actor.ReadOnly, Version: svc.Version()}, nil
	})

	add(s, &sdk.Tool{
		Name:        "list_activity",
		Title:       "Show the activity log",
		Description: "Show what was changed, by whom and when, newest first. Only for administrators of all sites.",
		Annotations: annotations("Show the activity log", true, false, true),
	}, func(ctx context.Context, c call, in activityInput) (activityOutput, error) {
		list, err := svc.Activities(ctx, c.actor, in.Limit)
		if err != nil {
			return activityOutput{}, err
		}
		out := activityOutput{Entries: []activityInfo{}}
		for _, e := range list {
			out.Entries = append(out.Entries, activityInfo{At: stamp(e.At), Actor: e.Actor, Action: e.Action, Target: e.Target, Detail: e.Detail})
		}
		return out, nil
	})
}
