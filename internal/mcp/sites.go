package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ownlabs-dev/owncms/internal/control"
)

type siteInfo struct {
	ID              string   `json:"id" jsonschema:"the site's id"`
	Key             string   `json:"key" jsonschema:"the site's key, used in addresses of its content"`
	Name            string   `json:"name" jsonschema:"the site's name"`
	Languages       []string `json:"languages" jsonschema:"the languages content is written in, as language codes"`
	DefaultLanguage string   `json:"default_language" jsonschema:"the language content is written in first"`
	Public          bool     `json:"public" jsonschema:"whether published content can be read by anyone (false: only with a read key)"`
	Version         int64    `json:"version" jsonschema:"pass it to update_site, so a change made by someone else in between is not overwritten"`
	UpdatedAt       string   `json:"updated_at" jsonschema:"when it was last changed, RFC 3339 (UTC)"`
}

func siteOf(v control.Site) siteInfo {
	return siteInfo{ID: v.ID, Key: v.Key, Name: v.Name, Languages: v.Languages, DefaultLanguage: v.DefaultLanguage,
		Public: v.Public, Version: v.Version, UpdatedAt: stamp(v.UpdatedAt)}
}

type siteDescription struct {
	siteInfo
	Types []typeSummary `json:"content_types" jsonschema:"the site's content types; describe_content_type shows their fields"`
}

type sitesOutput struct {
	Sites []siteInfo `json:"sites"`
}

type siteRefInput struct {
	Site string `json:"site" jsonschema:"the site's key or id"`
}

type createSiteInput struct {
	Name            string   `json:"name" jsonschema:"the site's name, e.g. Company blog"`
	Key             string   `json:"key,omitempty" jsonschema:"lowercase letters, digits and hyphens; made from the name when left out"`
	Languages       []string `json:"languages,omitempty" jsonschema:"language codes such as en, de, de-CH; default: only the default language"`
	DefaultLanguage string   `json:"default_language,omitempty" jsonschema:"the language content is written in first; default: the first of languages, or en"`
	Public          *bool    `json:"public,omitempty" jsonschema:"whether published content can be read by anyone; default true"`
}

type updateSiteInput struct {
	Site            string    `json:"site" jsonschema:"the site's key or id"`
	Version         int64     `json:"version,omitempty" jsonschema:"the version from list_sites or describe_site; the change is refused if the site changed since"`
	Name            *string   `json:"name,omitempty" jsonschema:"new name; leave out to keep it"`
	Key             *string   `json:"key,omitempty" jsonschema:"new key; changes the addresses of the site's content, only when the user asked. Leave out to keep it"`
	Languages       *[]string `json:"languages,omitempty" jsonschema:"the complete new list of languages; leave out to keep them"`
	DefaultLanguage *string   `json:"default_language,omitempty" jsonschema:"new default language; leave out to keep it"`
	Public          *bool     `json:"public,omitempty" jsonschema:"whether published content can be read by anyone; leave out to keep it"`
	KeepRevisions   *int      `json:"keep_revisions,omitempty" jsonschema:"how many revisions of each entry to keep, 0 for all; leave out to keep the setting"`
}

type deleteSiteInput struct {
	Site    string `json:"site" jsonschema:"the site's key or id"`
	Confirm string `json:"confirm" jsonschema:"the site's name, repeated, to confirm that it and all its content are deleted"`
}

type deletedOutput struct {
	Deleted string `json:"deleted" jsonschema:"what was deleted"`
}

func addSiteTools(s *sdk.Server, svc *control.Service) {
	add(s, &sdk.Tool{
		Name:        "list_sites",
		Title:       "List the sites",
		Description: "List the sites you may work on, with their languages.",
		Annotations: annotations("List the sites", true, false, true),
	}, func(ctx context.Context, c call, _ noInput) (sitesOutput, error) {
		list, err := svc.Sites(ctx, c.actor)
		out := sitesOutput{Sites: []siteInfo{}}
		for _, v := range list {
			out.Sites = append(out.Sites, siteOf(v))
		}
		return out, err
	})

	add(s, &sdk.Tool{
		Name:        "describe_site",
		Title:       "Describe a site",
		Description: "Show a site's settings (name, key, languages, whether its published content is public) and its content types.",
		Annotations: annotations("Describe a site", true, false, true),
	}, func(ctx context.Context, c call, in siteRefInput) (siteDescription, error) {
		v, err := svc.Site(ctx, c.actor, in.Site)
		if err != nil {
			return siteDescription{}, err
		}
		types, err := svc.ContentTypes(ctx, c.actor, in.Site)
		out := siteDescription{siteInfo: siteOf(v), Types: []typeSummary{}}
		for _, t := range types {
			out.Types = append(out.Types, typeOf(t).typeSummary)
		}
		return out, err
	})

	add(s, &sdk.Tool{
		Name:        "create_site",
		Title:       "Add a site",
		Description: "Add a site. Only administrators of all sites can. Returns the new site.",
		Annotations: annotations("Add a site", false, false, false),
	}, func(ctx context.Context, c call, in createSiteInput) (siteInfo, error) {
		v, err := svc.CreateSite(ctx, c.actor, control.NewSite{Key: in.Key, Name: in.Name, Languages: in.Languages,
			DefaultLanguage: in.DefaultLanguage, Public: in.Public})
		return siteOf(v), err
	})

	add(s, &sdk.Tool{
		Name:  "update_site",
		Title: "Change a site's settings",
		Description: "Change a site's name, key, languages or whether its published content is public; fields left out stay as they are. " +
			"Administrators only. Returns the site.",
		Annotations: annotations("Change a site's settings", false, false, true),
	}, func(ctx context.Context, c call, in updateSiteInput) (siteInfo, error) {
		v, err := svc.UpdateSite(ctx, c.actor, in.Site, control.SiteChange{Version: in.Version, Key: in.Key, Name: in.Name,
			Languages: in.Languages, DefaultLanguage: in.DefaultLanguage, Public: in.Public, KeepRevisions: in.KeepRevisions})
		return siteOf(v), err
	})

	add(s, &sdk.Tool{
		Name:  "delete_site",
		Title: "Delete a site",
		Description: "Delete a site with all its content. It cannot be undone: only do it when the user asked for it, and repeat the site's name in confirm. " +
			"Only administrators of all sites can.",
		Annotations: annotations("Delete a site", false, true, true),
	}, func(ctx context.Context, c call, in deleteSiteInput) (deletedOutput, error) {
		if err := svc.DeleteSite(ctx, c.actor, in.Site, in.Confirm); err != nil {
			return deletedOutput{}, err
		}
		return deletedOutput{Deleted: in.Site}, nil
	})
}
