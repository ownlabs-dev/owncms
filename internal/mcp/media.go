package mcp

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ownlabs-dev/owncms/internal/control"
)

// maxDataBytes bounds a file sent inside a tool call (base64 grows it by a
// third, and a request may have maxRequestBytes).
const maxDataBytes = 2 << 20

type mediumInfo struct {
	ID        string            `json:"id" jsonschema:"the medium's id; put it into medium fields of entries"`
	Name      string            `json:"name" jsonschema:"the file name it is delivered under"`
	Type      string            `json:"type" jsonschema:"its media type, found in its content"`
	Size      int64             `json:"size" jsonschema:"in bytes"`
	Width     int               `json:"width,omitempty" jsonschema:"of an image, in pixels"`
	Height    int               `json:"height,omitempty" jsonschema:"of an image, in pixels"`
	Alt       map[string]string `json:"alt" jsonschema:"the alternative text per language, for people who cannot see the image"`
	Version   int64             `json:"version" jsonschema:"pass it to update_medium, so a change made by someone else in between is not overwritten"`
	CreatedAt string            `json:"created_at" jsonschema:"when it was uploaded, RFC 3339 (UTC)"`
	CreatedBy string            `json:"created_by" jsonschema:"who uploaded it"`
}

func mediumOf(m control.Medium) mediumInfo {
	return mediumInfo{ID: m.ID, Name: m.Name, Type: m.Type, Size: m.Size, Width: m.Width, Height: m.Height, Alt: m.Alt,
		Version: m.Version, CreatedAt: stamp(m.CreatedAt), CreatedBy: m.CreatedBy}
}

type listMediaInput struct {
	Site   string `json:"site" jsonschema:"the site's key or id"`
	Kind   string `json:"kind,omitempty" jsonschema:"image for images only, file for the other files; empty for all"`
	Limit  int    `json:"limit,omitempty" jsonschema:"how many, at most 200 (default 50)"`
	Offset int    `json:"offset,omitempty" jsonschema:"how many to skip, for the next page"`
}

type mediaOutput struct {
	Media []mediumInfo `json:"media"`
	Total int64        `json:"total" jsonschema:"how many there are in all"`
}

type mediumRefInput struct {
	Site string `json:"site" jsonschema:"the site's key or id"`
	ID   string `json:"id" jsonschema:"the medium's id"`
}

type uploadMediumInput struct {
	Site string            `json:"site" jsonschema:"the site's key or id"`
	URL  string            `json:"url,omitempty" jsonschema:"a public http or https address to fetch the file from; or give data"`
	Data string            `json:"data,omitempty" jsonschema:"the file itself, base64, at most 2 MB; for larger files use url"`
	Name string            `json:"name,omitempty" jsonschema:"the file name, e.g. team.jpg; taken from the address when left out"`
	Alt  map[string]string `json:"alt,omitempty" jsonschema:"the alternative text per language, describing what the image shows"`
}

type updateMediumInput struct {
	Site    string            `json:"site" jsonschema:"the site's key or id"`
	ID      string            `json:"id" jsonschema:"the medium's id"`
	Version int64             `json:"version,omitempty" jsonschema:"the version from get_medium; the change is refused if the medium changed since"`
	Name    *string           `json:"name,omitempty" jsonschema:"a new file name; leave out to keep it"`
	Alt     map[string]string `json:"alt,omitempty" jsonschema:"alternative texts per language to set; an empty text removes that language"`
}

func addMediaTools(s *sdk.Server, svc *control.Service) {
	add(s, &sdk.Tool{
		Name:        "list_media",
		Title:       "List a site's images and files",
		Description: "List the images and files of a site, the newest first.",
		Annotations: annotations("List a site's images and files", true, false, true),
	}, func(ctx context.Context, c call, in listMediaInput) (mediaOutput, error) {
		list, err := svc.Media(ctx, c.actor, in.Site, control.MediaQuery{Kind: in.Kind, Limit: in.Limit, Offset: in.Offset})
		out := mediaOutput{Media: []mediumInfo{}, Total: list.Total}
		for _, m := range list.Media {
			out.Media = append(out.Media, mediumOf(m))
		}
		return out, err
	})

	add(s, &sdk.Tool{
		Name:        "get_medium",
		Title:       "Describe an image or file",
		Description: "Show an image or file of a site: name, type, size, image size and alternative texts.",
		Annotations: annotations("Describe an image or file", true, false, true),
	}, func(ctx context.Context, c call, in mediumRefInput) (mediumInfo, error) {
		m, err := svc.Medium(ctx, c.actor, in.Site, in.ID)
		return mediumOf(m), err
	})

	add(s, &sdk.Tool{
		Name:  "upload_medium",
		Title: "Upload an image or file",
		Description: "Add an image or file to a site, fetched from a public address (url) or sent along (data, base64). " +
			"Images, PDF, videos, audio, text, CSV, ZIP and office documents can be uploaded; the type is found in the content. " +
			"Give images an alternative text in the site's languages. Returns the medium; put its id into medium fields of entries.",
		Annotations: annotations("Upload an image or file", false, false, false),
	}, func(ctx context.Context, c call, in uploadMediumInput) (mediumInfo, error) {
		switch {
		case in.URL != "" && in.Data != "":
			return mediumInfo{}, errors.New("give either url or data, not both")
		case in.URL != "":
			m, err := svc.FetchMedium(ctx, c.actor, in.Site, in.URL, in.Name, in.Alt)
			return mediumOf(m), err
		case in.Data != "":
			if base64.StdEncoding.DecodedLen(len(in.Data)) > maxDataBytes+3 {
				return mediumInfo{}, errors.New("data can hold at most 2 MB; give the file's address as url instead")
			}
			b, err := base64.StdEncoding.DecodeString(in.Data)
			if err != nil {
				return mediumInfo{}, errors.New("data must be the file in base64")
			}
			name := in.Name
			if name == "" {
				name = "file"
			}
			m, err := svc.UploadMedium(ctx, c.actor, in.Site, control.NewMedium{Name: name, Body: bytes.NewReader(b), Alt: in.Alt})
			return mediumOf(m), err
		}
		return mediumInfo{}, errors.New("give the file's address as url, or the file itself as data")
	})

	add(s, &sdk.Tool{
		Name:        "update_medium",
		Title:       "Change an image's or file's name or alternative text",
		Description: "Change the file name or the alternative texts of an image or file. Returns the medium.",
		Annotations: annotations("Change an image's or file's name or alternative text", false, false, true),
	}, func(ctx context.Context, c call, in updateMediumInput) (mediumInfo, error) {
		m, err := svc.UpdateMedium(ctx, c.actor, in.Site, in.ID, control.MediumChange{Version: in.Version, Name: in.Name, Alt: in.Alt})
		return mediumOf(m), err
	})

	add(s, &sdk.Tool{
		Name:  "delete_medium",
		Title: "Delete an image or file",
		Description: "Delete an image or file for good. Refused while entries use it (also entries in the bin); the error names them. " +
			"Only when the user asked for it.",
		Annotations: annotations("Delete an image or file", false, true, true),
	}, func(ctx context.Context, c call, in mediumRefInput) (deletedOutput, error) {
		err := svc.DeleteMedium(ctx, c.actor, in.Site, in.ID)
		return deletedOutput{Deleted: "medium " + in.ID}, err
	})
}
