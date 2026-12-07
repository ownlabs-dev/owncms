package control

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/ownlabs-dev/owncms/internal/store"
)

// A site is one website whose content OwnCMS keeps. Everything that
// belongs to a site (content types, entries, media, webhooks) goes with it.
// Admins of all sites create and delete sites; admins who see a site
// change its settings; people limited to some sites see only those.

// maxSiteLanguages bounds the languages of one site.
const maxSiteLanguages = 50

var (
	siteKeyRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	// languageRe is a language tag: a language of 2 or 3 letters and
	// optional subtags (script, region, variant), e.g. "en", "de-CH",
	// "zh-Hant-TW".
	languageRe = regexp.MustCompile(`^[a-zA-Z]{2,3}(-[a-zA-Z0-9]{2,8}){0,3}$`)
)

// Site is what callers see of a site.
type Site struct {
	ID              string    `json:"id"`
	Key             string    `json:"key"`
	Name            string    `json:"name"`
	Languages       []string  `json:"languages"`
	DefaultLanguage string    `json:"default_language"`
	Public          bool      `json:"public"`
	KeepRevisions   int       `json:"keep_revisions"`
	Version         int64     `json:"version"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

func siteView(v store.Site) Site {
	return Site{ID: v.ID, Key: v.Key, Name: v.Name, Languages: v.Languages, DefaultLanguage: v.DefaultLanguage,
		Public: v.Public, KeepRevisions: v.KeepRevisions, Version: v.Version, CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt}
}

// NewSite is a site to create. Key empty is made from the name; Languages
// empty means only DefaultLanguage, and DefaultLanguage empty the first of
// Languages ("en" if there are none). Public nil means true.
type NewSite struct {
	Key             string
	Name            string
	Languages       []string
	DefaultLanguage string
	Public          *bool
}

// SiteChange changes a site; nil fields stay as they are. Version is the
// version the change was made on: if someone else changed the site since,
// it answers Conflict instead of overwriting their change. 0 changes
// whatever version is current.
type SiteChange struct {
	Version         int64
	Key             *string
	Name            *string
	Languages       *[]string
	DefaultLanguage *string
	Public          *bool
	// KeepRevisions: how many revisions of each entry to keep; 0 all.
	KeepRevisions *int
}

var errSiteNotFound = errorf(NotFound, "site not found")

// Sites lists the sites the actor sees, by name.
func (s *Service) Sites(ctx context.Context, a Actor) ([]Site, error) {
	if err := needAuth(a); err != nil {
		return nil, err
	}
	list, err := s.store.Sites(ctx, a.visibleSites())
	if err != nil {
		return nil, storeError(err)
	}
	out := make([]Site, len(list))
	for i, v := range list {
		out[i] = siteView(v)
	}
	return out, nil
}

// Site returns the site with the id or key ref, if the actor sees it.
func (s *Service) Site(ctx context.Context, a Actor, ref string) (Site, error) {
	v, err := s.site(ctx, a, ref)
	if err != nil {
		return Site{}, err
	}
	return siteView(v), nil
}

// site finds the site with the id or key ref; one the actor may not see
// is not found.
func (s *Service) site(ctx context.Context, a Actor, ref string) (store.Site, error) {
	if err := needAuth(a); err != nil {
		return store.Site{}, err
	}
	v, err := s.store.Site(ctx, ref)
	if errors.Is(err, store.ErrNotFound) {
		v, err = s.store.SiteByKey(ctx, strings.ToLower(strings.TrimSpace(ref)))
	}
	if errors.Is(err, store.ErrNotFound) || (err == nil && !a.seesSite(v.ID)) {
		return store.Site{}, errSiteNotFound
	}
	if err != nil {
		return store.Site{}, storeError(err)
	}
	return v, nil
}

// CreateSite adds a site. Only admins of all sites add sites.
func (s *Service) CreateSite(ctx context.Context, a Actor, n NewSite) (Site, error) {
	if err := needInstanceAdmin(a); err != nil {
		return Site{}, err
	}
	name, err := shortName(n.Name, "site")
	if err != nil {
		return Site{}, err
	}
	key := n.Key
	if strings.TrimSpace(key) == "" {
		key = keyFromName(name)
	}
	if key, err = validSiteKey(key); err != nil {
		return Site{}, err
	}
	langs, def, err := validLanguages(n.Languages, n.DefaultLanguage)
	if err != nil {
		return Site{}, err
	}
	public := n.Public == nil || *n.Public
	v, err := s.store.CreateSite(ctx, store.Site{Key: key, Name: name, Languages: langs, DefaultLanguage: def, Public: public})
	if err != nil {
		return Site{}, storeError(err)
	}
	s.recordAbout(ctx, a, "site.create", store.TargetSite, v.ID, v.Name, fmt.Sprintf("key %s, languages %s", v.Key, strings.Join(v.Languages, ", ")))
	return siteView(v), nil
}

// UpdateSite changes a site's name, key, languages or whether its
// published content is public. Admins who see the site may.
func (s *Service) UpdateSite(ctx context.Context, a Actor, ref string, c SiteChange) (Site, error) {
	cur, err := s.site(ctx, a, ref)
	if err != nil {
		return Site{}, err
	}
	if err := needAdmin(a); err != nil {
		return Site{}, err
	}
	next := cur
	if c.Version != 0 {
		next.Version = c.Version
	}
	var changed []string
	if c.Name != nil {
		if next.Name, err = shortName(*c.Name, "site"); err != nil {
			return Site{}, err
		}
		if next.Name != cur.Name {
			changed = append(changed, "name "+next.Name)
		}
	}
	if c.Key != nil {
		if next.Key, err = validSiteKey(*c.Key); err != nil {
			return Site{}, err
		}
		if next.Key != cur.Key {
			changed = append(changed, "key "+next.Key)
		}
	}
	if c.Languages != nil || c.DefaultLanguage != nil {
		langs, def := cur.Languages, ""
		if c.Languages != nil {
			langs = *c.Languages
		}
		if c.DefaultLanguage != nil {
			def = *c.DefaultLanguage
		} else if slices.Contains(langs, cur.DefaultLanguage) {
			def = cur.DefaultLanguage
		}
		if next.Languages, next.DefaultLanguage, err = validLanguages(langs, def); err != nil {
			return Site{}, err
		}
		if !slices.Equal(next.Languages, cur.Languages) || next.DefaultLanguage != cur.DefaultLanguage {
			changed = append(changed, fmt.Sprintf("languages %s (default %s)", strings.Join(next.Languages, ", "), next.DefaultLanguage))
		}
	}
	if c.Public != nil {
		next.Public = *c.Public
		if next.Public != cur.Public {
			changed = append(changed, map[bool]string{true: "published content public", false: "published content only with a read key"}[next.Public])
		}
	}
	if c.KeepRevisions != nil {
		k := *c.KeepRevisions
		if k < 0 || k > maxKeepRevisions || (k > 0 && k < 2) {
			return Site{}, errorf(Invalid, "keep 2 to %d revisions of each entry, or 0 to keep all", maxKeepRevisions)
		}
		next.KeepRevisions = k
		if k != cur.KeepRevisions {
			if k == 0 {
				changed = append(changed, "all revisions kept")
			} else {
				changed = append(changed, fmt.Sprintf("the newest %d revisions kept", k))
			}
		}
	}
	v, err := s.store.UpdateSite(ctx, next)
	if err != nil {
		return Site{}, storeError(err)
	}
	if !slices.Equal(v.Languages, cur.Languages) || v.DefaultLanguage != cur.DefaultLanguage {
		// Entries are found per language: index them in the new ones.
		if _, err := s.indexSite(ctx, v); err != nil {
			slog.Error("could not index the entries of a site in its new languages", "site", v.Key, "err", err)
		}
	}
	if len(changed) > 0 {
		s.recordAbout(ctx, a, "site.update", store.TargetSite, v.ID, v.Name, strings.Join(changed, "; "))
	}
	return siteView(v), nil
}

// DeleteSite removes a site with everything that belongs to it. confirm
// must repeat the site's name or key. Only admins of all sites delete
// sites.
func (s *Service) DeleteSite(ctx context.Context, a Actor, ref, confirm string) error {
	v, err := s.site(ctx, a, ref)
	if err != nil {
		return err
	}
	if err := needInstanceAdmin(a); err != nil {
		return err
	}
	confirm = strings.TrimSpace(confirm)
	if confirm != v.Name && confirm != v.Key {
		return errorf(Invalid, "to delete the site, repeat its name %q", v.Name)
	}
	if err := s.store.DeleteSite(ctx, v.ID); err != nil {
		return storeError(err)
	}
	for _, st := range s.allStores(ctx) {
		removePrefix(st, "sites/"+v.ID+"/")
	}
	s.record(ctx, a, "site.delete", v.Name, "key "+v.Key)
	return nil
}

func validSiteKey(v string) (string, error) {
	k := strings.ToLower(strings.TrimSpace(v))
	if !siteKeyRe.MatchString(k) {
		return "", errorf(Invalid, "the key %q is not valid: use 1 to 63 lowercase letters, digits and hyphens, not starting or ending with a hyphen", strings.TrimSpace(v))
	}
	return k, nil
}

// keyFromName makes a key from a site's name: lowercase letters and
// digits, everything else a single hyphen ("Mein Blog!" is "mein-blog").
// Letters with accents lose them where that is simple; what is left over
// is dropped.
func keyFromName(name string) string {
	repl := strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss", "à", "a", "á", "a", "â", "a", "è", "e", "é", "e",
		"ê", "e", "ì", "i", "í", "i", "î", "i", "ò", "o", "ó", "o", "ô", "o", "ù", "u", "ú", "u", "û", "u", "ç", "c", "ñ", "n")
	var b strings.Builder
	hyphen := false
	for _, r := range repl.Replace(strings.ToLower(name)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			hyphen = false
		case !hyphen && b.Len() > 0:
			b.WriteByte('-')
			hyphen = true
		}
	}
	k := strings.Trim(b.String(), "-")
	if len(k) > 63 {
		k = strings.Trim(k[:63], "-")
	}
	if k == "" {
		k = "site"
	}
	return k
}

// normalizeLanguage writes a language tag the usual way: the language in
// lowercase, a region of two letters in uppercase, a script with a capital
// ("zh-hant-tw" is "zh-Hant-TW").
func normalizeLanguage(v string) (string, bool) {
	v = strings.ReplaceAll(strings.TrimSpace(v), "_", "-")
	if !languageRe.MatchString(v) {
		return "", false
	}
	parts := strings.Split(v, "-")
	parts[0] = strings.ToLower(parts[0])
	for i := 1; i < len(parts); i++ {
		switch p := parts[i]; {
		case len(p) == 2 && isLetters(p):
			parts[i] = strings.ToUpper(p)
		case len(p) == 4 && isLetters(p):
			parts[i] = strings.ToUpper(p[:1]) + strings.ToLower(p[1:])
		default:
			parts[i] = strings.ToLower(p)
		}
	}
	return strings.Join(parts, "-"), true
}

func isLetters(s string) bool {
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') {
			return false
		}
	}
	return true
}

// validLanguages checks a site's languages and default language. The
// default language is added to the languages if it is missing; without
// one it is the first language, and without any languages "en".
func validLanguages(langs []string, def string) ([]string, string, error) {
	out := []string{}
	for _, l := range langs {
		n, ok := normalizeLanguage(l)
		if !ok {
			return nil, "", errorf(Invalid, "%q is not a language; use a language code such as \"en\", \"de\" or \"de-CH\"", strings.TrimSpace(l))
		}
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	if strings.TrimSpace(def) != "" {
		n, ok := normalizeLanguage(def)
		if !ok {
			return nil, "", errorf(Invalid, "%q is not a language; use a language code such as \"en\", \"de\" or \"de-CH\"", strings.TrimSpace(def))
		}
		def = n
		if !slices.Contains(out, def) {
			out = append([]string{def}, out...)
		}
	} else if len(out) > 0 {
		def = out[0]
	} else {
		def = "en"
		out = []string{def}
	}
	if len(out) > maxSiteLanguages {
		return nil, "", errorf(Invalid, "a site can have at most %d languages", maxSiteLanguages)
	}
	return out, def, nil
}
