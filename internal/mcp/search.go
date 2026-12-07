package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ownlabs-dev/owncms/internal/control"
)

// Search through MCP: the same search as the administration's, drafts by
// default, for every token that sees the site (read-only ones too).

type searchInput struct {
	Site     string `json:"site" jsonschema:"the site's key or id"`
	Query    string `json:"query" jsonschema:"the words to look for (at most 10); entries with every word are found, each word also as the start of a longer one; signs such as quotes or * are ignored"`
	Type     string `json:"type,omitempty" jsonschema:"only entries of this content type (its key)"`
	Language string `json:"language,omitempty" jsonschema:"only text in this language of the site"`
	Status   string `json:"status,omitempty" jsonschema:"empty or draft to search the drafts, published for what visitors read"`
	Limit    int    `json:"limit,omitempty" jsonschema:"how many, 1 to 100; default 20"`
	Offset   int    `json:"offset,omitempty" jsonschema:"how many to skip, for the next page"`
}

type searchResult struct {
	ID       string  `json:"id" jsonschema:"the entry's id, for get_entry"`
	Type     string  `json:"type" jsonschema:"the content type's key"`
	Slug     string  `json:"slug" jsonschema:"the entry's short name in addresses"`
	Title    string  `json:"title" jsonschema:"the entry's title in the language it was found in"`
	Language string  `json:"language" jsonschema:"the language it was found in"`
	Snippet  string  `json:"snippet" jsonschema:"the part of its text with the first match, as plain text"`
	Status   string  `json:"status" jsonschema:"draft, published or changed (published, with draft changes not published yet)"`
	Rank     float64 `json:"rank" jsonschema:"how well it matched, higher is better; compare only within one search"`
}

type searchOutput struct {
	Results []searchResult `json:"results" jsonschema:"the best matches first: entries whose title has every word, then by rank"`
	Total   int64          `json:"total" jsonschema:"how many entries match in all (at most 1000)"`
}

func addSearchTool(s *sdk.Server, svc *control.Service) {
	add(s, &sdk.Tool{
		Name:  "search",
		Title: "Search entries",
		Description: "Find entries of a site by words in their title and text (text, markdown and list fields, also inside blocks), " +
			"in the drafts or the published values. Archived entries and the bin are never searched. Read an entry found with get_entry.",
		Annotations: annotations("Search entries", true, false, true),
	}, func(ctx context.Context, c call, in searchInput) (searchOutput, error) {
		r, err := svc.Search(ctx, c.actor, in.Site, control.SearchQuery{Text: in.Query, Type: in.Type, Language: in.Language,
			Status: in.Status, Limit: in.Limit, Offset: in.Offset})
		out := searchOutput{Results: []searchResult{}, Total: r.Total}
		for _, v := range r.Results {
			out.Results = append(out.Results, searchResult{ID: v.ID, Type: v.Type, Slug: v.Slug, Title: v.Title, Language: v.Language,
				Snippet: v.Snippet, Status: v.Status, Rank: v.Rank})
		}
		return out, err
	})
}
