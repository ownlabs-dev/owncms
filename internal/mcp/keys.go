package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ownlabs-dev/owncms/internal/control"
)

type contentKeyInfo struct {
	ID         string `json:"id" jsonschema:"the key's id, for delete_content_key"`
	Name       string `json:"name" jsonschema:"the website or program that uses it"`
	Kind       string `json:"kind" jsonschema:"read: published content; preview: drafts too"`
	CreatedAt  string `json:"created_at" jsonschema:"when it was made, RFC 3339 (UTC)"`
	CreatedBy  string `json:"created_by" jsonschema:"who made it"`
	LastUsedAt string `json:"last_used_at,omitempty" jsonschema:"when it was last used, RFC 3339 (UTC); empty if never"`
}

func contentKeyOf(k control.ContentKey) contentKeyInfo {
	v := contentKeyInfo{ID: k.ID, Name: k.Name, Kind: k.Kind, CreatedAt: stamp(k.CreatedAt), CreatedBy: k.CreatedBy}
	if k.LastUsedAt != nil {
		v.LastUsedAt = stamp(*k.LastUsedAt)
	}
	return v
}

type contentKeysOutput struct {
	Keys []contentKeyInfo `json:"keys"`
}

type createContentKeyInput struct {
	Site string `json:"site" jsonschema:"the site's key or id"`
	Name string `json:"name" jsonschema:"the website or program that will use the key, e.g. Website preview"`
	Kind string `json:"kind" jsonschema:"read: published content (needed when the site is not public); preview: drafts too"`
}

type newContentKeyOutput struct {
	contentKeyInfo
	Key string `json:"key" jsonschema:"the key itself; it is shown only now. Send it as Authorization: Bearer <key> to /content/<site>/..."`
}

type deleteContentKeyInput struct {
	Site string `json:"site" jsonschema:"the site's key or id"`
	ID   string `json:"id" jsonschema:"the key's id from list_content_keys"`
}

func addKeyTools(s *sdk.Server, svc *control.Service) {
	add(s, &sdk.Tool{
		Name:        "list_content_keys",
		Title:       "List a site's keys for websites",
		Description: "List the keys websites read a site's content with (read keys and preview keys), without the keys themselves. Administrators only.",
		Annotations: annotations("List a site's keys for websites", true, false, true),
	}, func(ctx context.Context, c call, in siteRefInput) (contentKeysOutput, error) {
		list, err := svc.ContentKeys(ctx, c.actor, in.Site)
		out := contentKeysOutput{Keys: []contentKeyInfo{}}
		for _, k := range list {
			out.Keys = append(out.Keys, contentKeyOf(k))
		}
		return out, err
	})

	add(s, &sdk.Tool{
		Name:  "create_content_key",
		Title: "Make a key for a website",
		Description: "Make a key a website reads the site's content with at /content/<site>/...: a read key for published content " +
			"(needed when the site is not public), a preview key to also read drafts. The key is shown once; hand it to the user " +
			"to keep it, it is a secret. Administrators only, and only when the user asked for one.",
		Annotations: annotations("Make a key for a website", false, false, false),
	}, func(ctx context.Context, c call, in createContentKeyInput) (newContentKeyOutput, error) {
		k, err := svc.CreateContentKey(ctx, c.actor, in.Site, in.Name, in.Kind)
		return newContentKeyOutput{contentKeyInfo: contentKeyOf(k.ContentKey), Key: k.Secret}, err
	})

	add(s, &sdk.Tool{
		Name:        "delete_content_key",
		Title:       "Revoke a key for a website",
		Description: "Revoke a key of a site; websites that use it can no longer read with it. Administrators only.",
		Annotations: annotations("Revoke a key for a website", false, true, true),
	}, func(ctx context.Context, c call, in deleteContentKeyInput) (deletedOutput, error) {
		err := svc.DeleteContentKey(ctx, c.actor, in.Site, in.ID)
		return deletedOutput{Deleted: "key " + in.ID}, err
	})
}
