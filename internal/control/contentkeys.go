package control

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/ownlabs-dev/owncms/internal/store"
)

// Content keys let a website read a site's content through the read API
// (/content/<site>/..., internal/content), sent as "Authorization: Bearer
// <key>". A read key reads what is published, which a site that is not
// public needs; a preview key also reads the drafts, for the preview of a
// site's frontend. They belong to the site, not to a person: they stay
// when the person who made them leaves. Admins who see the site manage
// them. Only the SHA-256 of a key is stored; the key is shown once.

// Kinds of content keys and the prefixes of their secrets, so programs
// that look for leaked secrets can find them and a key tells what it is.
const (
	KeyRead          = "read"
	KeyPreview       = "preview"
	ReadKeyPrefix    = "ocmr_"
	PreviewKeyPrefix = "ocmp_"
)

// maxContentKeys bounds the keys of one site.
const maxContentKeys = 100

// ContentKey is what callers see of a content key; the secret is only
// shown once, in NewContentKey.
type ContentKey struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Kind       string     `json:"kind"`
	CreatedAt  time.Time  `json:"created_at"`
	CreatedBy  string     `json:"created_by"`
	LastUsedAt *time.Time `json:"last_used_at"`
}

// NewContentKey is a freshly made key with its secret.
type NewContentKey struct {
	ContentKey
	Secret string `json:"key"`
}

func contentKeyView(k store.ContentKey) ContentKey {
	return ContentKey{ID: k.ID, Name: k.Name, Kind: k.Kind, CreatedAt: k.CreatedAt, CreatedBy: k.CreatedBy, LastUsedAt: k.LastUsedAt}
}

// ContentKeys lists the keys of a site.
func (s *Service) ContentKeys(ctx context.Context, a Actor, siteRef string) ([]ContentKey, error) {
	site, err := s.site(ctx, a, siteRef)
	if err != nil {
		return nil, err
	}
	if err := needAdminRead(a); err != nil {
		return nil, err
	}
	list, err := s.store.ContentKeys(ctx, site.ID)
	if err != nil {
		return nil, storeError(err)
	}
	out := make([]ContentKey, len(list))
	for i, k := range list {
		out[i] = contentKeyView(k)
	}
	return out, nil
}

// CreateContentKey makes a key of a site: kind "read" or "preview", name
// the website or program that uses it.
func (s *Service) CreateContentKey(ctx context.Context, a Actor, siteRef, name, kind string) (NewContentKey, error) {
	site, err := s.site(ctx, a, siteRef)
	if err != nil {
		return NewContentKey{}, err
	}
	if err := needAdmin(a); err != nil {
		return NewContentKey{}, err
	}
	name, err = shortName(name, "key (the website that uses it)")
	if err != nil {
		return NewContentKey{}, err
	}
	prefix := ""
	switch kind {
	case KeyRead:
		prefix = ReadKeyPrefix
	case KeyPreview:
		prefix = PreviewKeyPrefix
	default:
		return NewContentKey{}, errorf(Invalid, "the kind of key must be %q (published content) or %q (drafts too)", KeyRead, KeyPreview)
	}
	list, err := s.store.ContentKeys(ctx, site.ID)
	if err != nil {
		return NewContentKey{}, storeError(err)
	}
	if len(list) >= maxContentKeys {
		return NewContentKey{}, errorf(Conflict, "a site can have at most %d keys; delete one that is no longer used", maxContentKeys)
	}
	secret := prefix + randomString(32)
	k, err := s.store.CreateContentKey(ctx, store.ContentKey{SiteID: site.ID, Name: name, Kind: kind, Hash: sha256Hex(secret), CreatedBy: a.label()})
	if err != nil {
		return NewContentKey{}, storeError(err)
	}
	s.record(ctx, a, "key.create", site.Name+" / "+name, kind)
	return NewContentKey{ContentKey: contentKeyView(k), Secret: secret}, nil
}

// DeleteContentKey revokes a key of a site; it stops working at once.
func (s *Service) DeleteContentKey(ctx context.Context, a Actor, siteRef, id string) error {
	site, err := s.site(ctx, a, siteRef)
	if err != nil {
		return err
	}
	if err := needAdmin(a); err != nil {
		return err
	}
	k, err := s.store.DeleteContentKey(ctx, site.ID, id)
	if errors.Is(err, store.ErrNotFound) {
		return errorf(NotFound, "key not found")
	}
	if err != nil {
		return storeError(err)
	}
	s.record(ctx, a, "key.delete", site.Name+" / "+k.Name, k.Kind)
	return nil
}

// contentReader is who reads a site's content through the read API: the
// site, and whether drafts are shown (a preview key).
type contentReader struct {
	site    store.Site
	preview bool
}

// reader checks who may read the site with the key siteKey: anyone when
// it is public, else only with one of its keys; a preview key shows the
// drafts. key is the secret sent, "" for none.
func (s *Service) reader(ctx context.Context, siteKey, key string) (contentReader, error) {
	site, err := s.store.SiteByKey(ctx, strings.ToLower(strings.TrimSpace(siteKey)))
	if errors.Is(err, store.ErrNotFound) {
		return contentReader{}, errSiteNotFound
	}
	if err != nil {
		return contentReader{}, storeError(err)
	}
	if key == "" {
		if !site.Public {
			return contentReader{}, errorf(Unauthenticated, "the content of this site can only be read with a key; send it as \"Authorization: Bearer %s...\"", ReadKeyPrefix)
		}
		return contentReader{site: site}, nil
	}
	invalid := errorf(Unauthenticated, "the key is not valid for this site")
	if (!strings.HasPrefix(key, ReadKeyPrefix) && !strings.HasPrefix(key, PreviewKeyPrefix)) || len(key) > 128 {
		return contentReader{}, invalid
	}
	k, err := s.store.ContentKeyByHash(ctx, sha256Hex(key))
	if errors.Is(err, store.ErrNotFound) || (err == nil && k.SiteID != site.ID) {
		return contentReader{}, invalid
	}
	if err != nil {
		return contentReader{}, storeError(err)
	}
	now := s.now()
	if k.LastUsedAt == nil || now.Sub(*k.LastUsedAt) >= tokenTouchEvery || now.Before(*k.LastUsedAt) {
		if err := s.store.TouchContentKey(ctx, k.ID, now); err != nil && !errors.Is(err, store.ErrNotFound) {
			slog.Warn("could not record the use of a key", "err", err)
		}
	}
	return contentReader{site: site, preview: k.Kind == KeyPreview}, nil
}
