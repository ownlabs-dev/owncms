package control

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ownlabs-dev/depot"

	"github.com/ownlabs-dev/owncms/internal/imaging"
	"github.com/ownlabs-dev/owncms/internal/schema"
	"github.com/ownlabs-dev/owncms/internal/store"
)

// Media are the images and files of a site. Their content lives in the
// media storage (a depot.Store: a directory in the data directory by
// default), their name, type, size, image size and alternative text per
// language in the database. Admins and editors who see the site upload,
// change and delete them; media fields of entries hold their ids. A
// medium that entries use cannot be deleted. Content never changes: a new
// file is a new medium.

const (
	// DefaultMaxUpload is the largest file that can be uploaded unless
	// Config.MaxUpload says otherwise.
	DefaultMaxUpload = 50 << 20
	maxAltLen        = 500
	maxMediaPage     = 200
)

// Medium is what callers see of a medium. Alt is the alternative text
// per language; Width and Height are 0 for files that are not images or
// whose size is unknown.
type Medium struct {
	ID        string            `json:"id"`
	Site      string            `json:"site"`
	Name      string            `json:"name"`
	Type      string            `json:"type"`
	Size      int64             `json:"size"`
	Width     int               `json:"width,omitempty"`
	Height    int               `json:"height,omitempty"`
	Alt       map[string]string `json:"alt"`
	Hash      string            `json:"hash"`
	Version   int64             `json:"version"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
	CreatedBy string            `json:"created_by"`
	UpdatedBy string            `json:"updated_by"`
}

// MediaList is one page of media and how many there are in all.
type MediaList struct {
	Media []Medium `json:"media"`
	Total int64    `json:"total"`
}

// MediaQuery selects media: Kind "" (all), "image" or "file" (not an
// image).
type MediaQuery struct {
	Kind   string
	Limit  int
	Offset int
}

// NewMedium is a file to upload: its name (the type comes from its
// content), the content and the alternative text per language.
type NewMedium struct {
	Name string
	Body io.Reader
	Alt  map[string]string
}

// MediumChange changes a medium's name or alternative text; nil stays.
// For Alt, the languages given replace those languages, "" removes one.
// Version is the version the change was made on (0: whatever is current).
type MediumChange struct {
	Version int64
	Name    *string
	Alt     map[string]string
}

var errMediumNotFound = errorf(NotFound, "image or file not found")

func mediumView(site store.Site, m store.Medium) Medium {
	alt := map[string]string{}
	if m.Alt != "" {
		if err := json.Unmarshal([]byte(m.Alt), &alt); err != nil {
			slog.Error("stored alternative text of a medium is not JSON", "err", err)
		}
	}
	return Medium{ID: m.ID, Site: site.Key, Name: m.Name, Type: m.Type, Size: m.Size, Width: m.Width, Height: m.Height,
		Alt: alt, Hash: m.Hash, Version: m.Version, CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt, CreatedBy: m.CreatedBy, UpdatedBy: m.UpdatedBy}
}

// validAlt checks alternative texts: languages of the site, one line, at
// most maxAltLen characters; empty ones are left out.
func validAlt(site store.Site, in map[string]string, keep map[string]string) (map[string]string, error) {
	out := map[string]string{}
	maps.Copy(out, keep)
	for lang, text := range in {
		l, ok := normalizeLanguage(lang)
		if !ok || !slices.Contains(site.Languages, l) {
			return nil, errorf(Invalid, "alternative text (%s): the site has no language %q; its languages are %s", lang, lang, strings.Join(site.Languages, ", "))
		}
		text = strings.Join(strings.Fields(text), " ")
		if !utf8.ValidString(text) {
			return nil, errorf(Invalid, "alternative text (%s) has characters that are not text", l)
		}
		if n := utf8.RuneCountInString(text); n > maxAltLen {
			return nil, errorf(Invalid, "alternative text (%s) can have at most %d characters, it has %d", l, maxAltLen, n)
		}
		if text == "" {
			delete(out, l)
		} else {
			out[l] = text
		}
	}
	return out, nil
}

func encodeAlt(alt map[string]string) string {
	if len(alt) == 0 {
		return ""
	}
	b, _ := json.Marshal(alt)
	return string(b)
}

// Media lists the media of a site, the newest first.
func (s *Service) Media(ctx context.Context, a Actor, siteRef string, q MediaQuery) (MediaList, error) {
	site, err := s.site(ctx, a, siteRef)
	if err != nil {
		return MediaList{}, err
	}
	f := store.MediaFilter{SiteID: site.ID, Limit: q.Limit, Offset: max(q.Offset, 0)}
	switch q.Kind {
	case "":
	case "image":
		f.Images = true
	case "file":
		f.Files = true
	default:
		return MediaList{}, errorf(Invalid, "the kind of media to list must be empty, \"image\" or \"file\"")
	}
	if f.Limit <= 0 || f.Limit > maxMediaPage {
		f.Limit = 50
	}
	list, total, err := s.store.Media(ctx, f)
	if err != nil {
		return MediaList{}, storeError(err)
	}
	out := MediaList{Media: make([]Medium, len(list)), Total: total}
	for i, m := range list {
		out.Media[i] = mediumView(site, m)
	}
	return out, nil
}

func (s *Service) medium(ctx context.Context, a Actor, siteRef, id string) (store.Site, store.Medium, error) {
	site, err := s.site(ctx, a, siteRef)
	if err != nil {
		return store.Site{}, store.Medium{}, err
	}
	m, err := s.store.Medium(ctx, site.ID, id)
	if errors.Is(err, store.ErrNotFound) {
		return store.Site{}, store.Medium{}, errMediumNotFound
	}
	if err != nil {
		return store.Site{}, store.Medium{}, storeError(err)
	}
	return site, m, nil
}

// Medium returns a medium of a site.
func (s *Service) Medium(ctx context.Context, a Actor, siteRef, id string) (Medium, error) {
	site, m, err := s.medium(ctx, a, siteRef, id)
	if err != nil {
		return Medium{}, err
	}
	return mediumView(site, m), nil
}

// UploadMedium stores a file as a new medium of a site. Its type is found
// in its content; types that may not be uploaded and files over the limit
// are refused.
func (s *Service) UploadMedium(ctx context.Context, a Actor, siteRef string, n NewMedium) (Medium, error) {
	site, err := s.site(ctx, a, siteRef)
	if err != nil {
		return Medium{}, err
	}
	if err := needWriter(a); err != nil {
		return Medium{}, err
	}
	storageID, dest, err := s.uploadStore(ctx)
	if err != nil {
		return Medium{}, err
	}
	alt, err := validAlt(site, n.Alt, nil)
	if err != nil {
		return Medium{}, err
	}

	// The file goes to a temporary file first: its size, hash and type
	// must be known before it is stored.
	tmp, err := os.CreateTemp(s.tempDir, "upload-*")
	if err != nil {
		return Medium{}, newError(Internal, err)
	}
	defer func() {
		tmp.Close()
		os.Remove(tmp.Name())
	}()
	h := sha256.New()
	size, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(n.Body, s.maxUpload+1))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return Medium{}, errorf(TooLarge, "the file is larger than %d MB", s.maxUpload>>20)
		}
		return Medium{}, errorf(Invalid, "the file could not be read: %v", err)
	}
	if size > s.maxUpload {
		return Medium{}, errorf(TooLarge, "the file is larger than %d MB", s.maxUpload>>20)
	}
	if size == 0 {
		return Medium{}, errorf(Invalid, "the file is empty")
	}
	head := make([]byte, sniffLen)
	k, _ := tmp.ReadAt(head, 0)
	head = head[:k]
	typ := detectType(head, n.Name)
	if typ == "" {
		return Medium{}, errorf(Invalid, "this kind of file cannot be uploaded; upload images (JPEG, PNG, GIF, WebP, AVIF, SVG), PDF, MP4 or WebM videos, MP3 or WAV audio, text, CSV, ZIP or office documents")
	}
	m := store.Medium{SiteID: site.ID, Name: cleanName(n.Name, typ), Type: typ, Size: size, Hash: hex.EncodeToString(h.Sum(nil)),
		Alt: encodeAlt(alt), CreatedBy: a.label()}
	if strings.HasPrefix(typ, "image/") {
		switch {
		case typ == "image/svg+xml":
			m.Width, m.Height = imageSize(typ, bytes.NewReader(head))
		case imaging.Convertible(typ):
			// Also WebP and AVIF, and turned photos the way they are seen.
			src := make([]byte, size)
			if _, err := tmp.ReadAt(src, 0); err == nil {
				m.Width, m.Height = imaging.Size(src, typ)
			}
		default:
			m.Width, m.Height = imageSize(typ, io.NewSectionReader(tmp, 0, size))
		}
	}
	m.Blob = "sites/" + site.ID + "/" + strings.ToLower(randomString(18))
	m.Storage = storageID
	if err := dest.Put(ctx, m.Blob, io.NewSectionReader(tmp, 0, size), size, &depot.PutOptions{ContentType: typ}); err != nil {
		return Medium{}, newError(Internal, fmt.Errorf("store a medium: %w", err))
	}
	created, err := s.store.CreateMedium(ctx, m)
	if err != nil {
		removeBlob(dest, m.Blob)
		return Medium{}, storeError(err)
	}
	v := mediumView(site, created)
	s.record(ctx, a, "medium.upload", site.Name+" / "+v.Name, fmt.Sprintf("%s, %s", typ, SizeText(size)))
	return v, nil
}

// SizeText writes a size for people, the same way everywhere (the activity
// log, the command line and the web interface): "512 bytes", "820 KB",
// "3.4 MB", "1.2 GB", in steps of 1024.
func SizeText(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%d KB", n>>10)
	}
	return fmt.Sprintf("%d bytes", n)
}

// removeBlob deletes the content of a medium; failures leave it behind
// and are logged.
func removeBlob(st depot.Store, name string) {
	if st == nil || name == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := st.Delete(ctx, name); err != nil && !errors.Is(err, depot.ErrNotFound) {
		slog.Warn("could not remove the content of a medium", "blob", name, "err", err)
	}
}

// UpdateMedium changes a medium's name or alternative text.
func (s *Service) UpdateMedium(ctx context.Context, a Actor, siteRef, id string, c MediumChange) (Medium, error) {
	site, m, err := s.medium(ctx, a, siteRef, id)
	if err != nil {
		return Medium{}, err
	}
	if err := needWriter(a); err != nil {
		return Medium{}, err
	}
	cur := mediumView(site, m)
	if c.Version != 0 {
		m.Version = c.Version
	}
	if c.Name != nil {
		if strings.TrimSpace(*c.Name) == "" {
			return Medium{}, errorf(Invalid, "enter a file name")
		}
		m.Name = cleanName(*c.Name, m.Type)
	}
	alt, err := validAlt(site, c.Alt, cur.Alt)
	if err != nil {
		return Medium{}, err
	}
	m.Alt, m.UpdatedBy = encodeAlt(alt), a.label()
	saved, err := s.store.UpdateMedium(ctx, m)
	if err != nil {
		return Medium{}, storeError(err)
	}
	v := mediumView(site, saved)
	s.record(ctx, a, "medium.update", site.Name+" / "+v.Name, "")
	return v, nil
}

// DeleteMedium deletes a medium that no entry uses, also none in the bin.
func (s *Service) DeleteMedium(ctx context.Context, a Actor, siteRef, id string) error {
	site, m, err := s.medium(ctx, a, siteRef, id)
	if err != nil {
		return err
	}
	if err := needWriter(a); err != nil {
		return err
	}
	users, err := s.mediumUsers(ctx, site, m.ID)
	if err != nil {
		return err
	}
	if len(users) > 0 {
		more := ""
		if len(users) > 5 {
			more = fmt.Sprintf(" and %d more", len(users)-5)
			users = users[:5]
		}
		return errorf(Conflict, "this image or file is used by %s%s; take it out of them first (also of entries in the bin)", strings.Join(users, ", "), more)
	}
	st, err := s.mediaStore(ctx, m.Storage)
	if err != nil {
		return err
	}
	if err := s.store.DeleteMedium(ctx, site.ID, m.ID); err != nil {
		return storeError(err)
	}
	removeBlob(st, m.Blob)
	removePrefix(st, m.Blob+"-")
	s.record(ctx, a, "medium.delete", site.Name+" / "+m.Name, "")
	return nil
}

// mediumUsers names the entries of a site (also in the bin) whose draft or
// published values use the medium.
func (s *Service) mediumUsers(ctx context.Context, site store.Site, id string) ([]string, error) {
	types, err := s.store.ContentTypes(ctx, site.ID)
	if err != nil {
		return nil, storeError(err)
	}
	var out []string
	for _, st := range types {
		t, err := typeView(site, st)
		if err != nil {
			return nil, err
		}
		if !hasKind(t.Schema, schema.Medium) {
			continue
		}
		entries, err := s.store.AllEntries(ctx, st.ID)
		if err != nil {
			return nil, storeError(err)
		}
		for _, e := range entries {
			uses := false
			for _, raw := range []string{e.Draft, e.Published} {
				for _, r := range t.Schema.Media(decodeValues(raw)) {
					uses = uses || r.ID == id
				}
			}
			if uses {
				out = append(out, fmt.Sprintf("%s %q", t.Name, s.entryView(site, t, e).Title))
			}
		}
	}
	return out, nil
}

// hasKind: the schema has a field of the kind, also in a block type.
func hasKind(sc schema.Schema, kind string) bool {
	for _, f := range sc.Fields {
		if f.Kind == kind {
			return true
		}
	}
	for _, b := range sc.Blocks {
		for _, f := range b.Fields {
			if f.Kind == kind {
				return true
			}
		}
	}
	return false
}

// MediumFile opens the content of a medium, or of a variant of an image,
// for the administration.
func (s *Service) MediumFile(ctx context.Context, a Actor, siteRef, id string, v Variant) (MediumContent, error) {
	site, m, err := s.medium(ctx, a, siteRef, id)
	if err != nil {
		return MediumContent{}, err
	}
	return s.mediumContent(ctx, site, m, v)
}

// openBlob reads a medium's content from the storage, a range at a time as
// it is asked for.
func openBlob(ctx context.Context, st depot.Store, m store.Medium) io.ReadSeekCloser {
	return &blobReader{ctx: ctx, st: st, name: m.Blob, size: m.Size}
}

// blobReader reads a blob of known size from a depot.Store; seeking is
// free, the next Read asks for the rest from there.
type blobReader struct {
	ctx  context.Context
	st   depot.Store
	name string
	size int64
	off  int64
	rc   io.ReadCloser
}

func (b *blobReader) Read(p []byte) (int, error) {
	if b.off >= b.size {
		return 0, io.EOF
	}
	if b.rc == nil {
		if b.st == nil {
			return 0, errors.New("there is no storage for media")
		}
		rc, err := b.st.GetRange(b.ctx, b.name, b.off, b.size-b.off)
		if err != nil {
			return 0, err
		}
		b.rc = rc
	}
	n, err := b.rc.Read(p)
	b.off += int64(n)
	return n, err
}

func (b *blobReader) Seek(offset int64, whence int) (int64, error) {
	next := offset
	switch whence {
	case io.SeekCurrent:
		next += b.off
	case io.SeekEnd:
		next += b.size
	}
	if next < 0 {
		return 0, errors.New("seek before the start")
	}
	if next != b.off && b.rc != nil {
		b.rc.Close()
		b.rc = nil
	}
	b.off = next
	return next, nil
}

func (b *blobReader) Close() error {
	if b.rc != nil {
		return b.rc.Close()
	}
	return nil
}

// Attachment tells whether browsers should download a medium of the type
// instead of showing it.
func Attachment(typ string) bool { return mediaTypes[typ].attachment }

// checkMedia checks that the media in values are media of the site.
func (s *Service) checkMedia(ctx context.Context, site store.Site, sc schema.Schema, values map[string]any) error {
	refs := sc.Media(values)
	if len(refs) == 0 {
		return nil
	}
	ids := []string{}
	for _, r := range refs {
		if !slices.Contains(ids, r.ID) {
			ids = append(ids, r.ID)
		}
	}
	found, err := s.store.MediaByID(ctx, site.ID, ids)
	if err != nil {
		return storeError(err)
	}
	var p schema.Problems
	for _, r := range refs {
		if !slices.ContainsFunc(found, func(m store.Medium) bool { return m.ID == r.ID }) {
			p = append(p, fmt.Sprintf("%s: there is no medium %q on this site", r.Where, r.ID))
		}
	}
	if len(p) > 0 {
		return valuesError(p)
	}
	return nil
}

// removePrefix removes every blob whose name starts with prefix: the
// variants of a medium, the media of a deleted site. Failures are logged.
func removePrefix(st depot.Store, prefix string) {
	if st == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	var names []string
	err := st.List(ctx, prefix, func(i depot.Info) error {
		names = append(names, i.Name)
		return nil
	})
	if err != nil {
		slog.Warn("could not list content of media to remove", "prefix", prefix, "err", err)
	}
	for _, n := range names {
		removeBlob(st, n)
	}
}

// MaxUpload is the largest file in bytes that can be uploaded.
func (s *Service) MaxUpload() int64 { return s.maxUpload }
