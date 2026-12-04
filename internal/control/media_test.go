package control

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/ownlabs-dev/depot"

	"github.com/ownlabs-dev/owncms/internal/store"
	"github.com/ownlabs-dev/owncms/internal/store/storetest"
)

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestDetectType(t *testing.T) {
	webp := []byte("RIFF\x00\x00\x00\x00WEBPVP8X\x0a\x00\x00\x00\x00\x00\x00\x00\x3f\x01\x00\xc7\x00\x00")
	for _, c := range []struct {
		name, head, want string
	}{
		{"a.png", string(pngBytes(t, 1, 1)), "image/png"},
		{"a.webp", string(webp), "image/webp"},
		{"logo.svg", `<?xml version="1.0"?><!-- x --><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 40 20"></svg>`, "image/svg+xml"},
		{"page.svg", `<html><body><svg></svg></body></html>`, ""},
		{"not.svg", `<?xml version="1.0"?><rss></rss>`, ""},
		{"x.jpg", `<!DOCTYPE html><html><script>alert(1)</script></html>`, ""},
		{"data.csv", "a,b\n1,2\n", "text/csv"},
		{"notes.txt", "Hello", "text/plain"},
		{"report.pdf", "%PDF-1.7\n", "application/pdf"},
		{"doc.docx", "PK\x03\x04rest", "application/vnd.openxmlformats-officedocument.wordprocessingml.document"},
		{"a.zip", "PK\x03\x04rest", "application/zip"},
		{"a.avif", "\x00\x00\x00\x1cftypavif\x00\x00\x00\x00", "image/avif"},
		{"a.exe", "MZ\x90\x00\x03\x00\x00\x00", ""},
	} {
		if got := detectType([]byte(c.head), c.name); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	if w, h := webpSize(webp); w != 320 || h != 200 {
		t.Errorf("webp size %dx%d", w, h)
	}
	if w, h := svgSize(strings.NewReader(`<svg width="64px" height="32" viewBox="0 0 1 1"/>`)); w != 64 || h != 32 {
		t.Errorf("svg size %dx%d", w, h)
	}
	for in, want := range map[string]string{"../../etc/passwd": "passwd.png", "  Team Foto.PNG ": "Team Foto.PNG", "": "file.png", "a\"b\x00.png": "ab.png"} {
		if got := cleanName(in, "image/png"); got != want {
			t.Errorf("cleanName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPublicAddr(t *testing.T) {
	for addr, want := range map[string]bool{"93.184.216.34": true, "2606:4700::1111": true, "127.0.0.1": false, "10.1.2.3": false,
		"192.168.1.1": false, "169.254.169.254": false, "100.64.0.1": false, "::1": false, "fd00::1": false, "::ffff:10.0.0.1": false,
		"0.0.0.0": false, "fe80::1": false, "64:ff9b::a00:1": false} {
		if got := publicAddr(netip.MustParseAddr(addr)); got != want {
			t.Errorf("%s: %v", addr, got)
		}
	}
}

func TestMedia(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, admin := setUp(t, st)
		blogSetup(t, svc, admin)

		img := pngBytes(t, 3, 2)
		m, err := svc.UploadMedium(ctx, admin, "blog", NewMedium{Name: "team", Body: bytes.NewReader(img), Alt: map[string]string{"de": " Das  Team "}})
		if err != nil {
			t.Fatal(err)
		}
		if m.Type != "image/png" || m.Name != "team.png" || m.Width != 3 || m.Height != 2 || m.Size != int64(len(img)) || m.Alt["de"] != "Das Team" || m.CreatedBy != "ada@example.com" {
			t.Fatalf("uploaded %+v", m)
		}
		_, err = svc.UploadMedium(ctx, admin, "blog", NewMedium{Name: "x.jpg", Body: strings.NewReader("<html><script></script></html>")})
		wantKind(t, err, Invalid)
		_, err = svc.UploadMedium(ctx, admin, "blog", NewMedium{Name: "x.txt", Body: strings.NewReader("")})
		wantKind(t, err, Invalid)
		_, err = svc.UploadMedium(ctx, admin, "blog", NewMedium{Name: "x.png", Body: bytes.NewReader(img), Alt: map[string]string{"fr": "x"}})
		wantKind(t, err, Invalid)
		svc.maxUpload = 10
		_, err = svc.UploadMedium(ctx, admin, "blog", NewMedium{Name: "x.png", Body: bytes.NewReader(img)})
		wantKind(t, err, TooLarge)
		svc.maxUpload = DefaultMaxUpload
		doc, err := svc.UploadMedium(ctx, admin, "blog", NewMedium{Name: "prices.csv", Body: strings.NewReader("a,b\n1,2\n")})
		if err != nil || doc.Type != "text/csv" {
			t.Fatalf("csv %+v %v", doc, err)
		}

		// Lists, by kind.
		for kind, want := range map[string]string{"": "prices.csv,team.png", "image": "team.png", "file": "prices.csv"} {
			l, err := svc.Media(ctx, admin, "blog", MediaQuery{Kind: kind})
			var names []string
			for _, x := range l.Media {
				names = append(names, x.Name)
			}
			if err != nil || strings.Join(names, ",") != want {
				t.Errorf("media %q: %v %v", kind, names, err)
			}
		}

		// Alternative texts: languages given replace those, "" removes.
		m2, err := svc.UpdateMedium(ctx, admin, "blog", m.ID, MediumChange{Version: m.Version, Alt: map[string]string{"en": "The team"}})
		if err != nil || m2.Alt["de"] != "Das Team" || m2.Alt["en"] != "The team" {
			t.Fatalf("alt %+v %v", m2, err)
		}
		_, err = svc.UpdateMedium(ctx, admin, "blog", m.ID, MediumChange{Version: m.Version, Alt: map[string]string{"de": ""}})
		wantKind(t, err, Conflict)
		m2, err = svc.UpdateMedium(ctx, admin, "blog", m.ID, MediumChange{Alt: map[string]string{"de": ""}})
		if err != nil || len(m2.Alt) != 1 {
			t.Fatalf("alt removed %+v %v", m2, err)
		}

		// Media fields hold media of the site.
		pt, err := svc.ContentType(ctx, admin, "blog", "post")
		if err != nil {
			t.Fatal(err)
		}
		sc := jsonOf(t, pt.Schema)
		sc = strings.TrimSuffix(sc, "]}") + `,{"key":"picture","kind":"medium"}]}`
		if _, err := svc.UpdateContentType(ctx, admin, "blog", "post", ContentTypeChange{Schema: []byte(sc)}); err != nil {
			t.Fatal(err)
		}
		_, err = svc.CreateEntry(ctx, admin, "blog", "post", NewEntry{Values: vals(t, `{"title": {"de": "X"}, "picture": "nope"}`)})
		wantKind(t, err, Invalid)
		post, err := svc.CreateEntry(ctx, admin, "blog", "post", NewEntry{Values: vals(t, `{"title": {"de": "Mit Bild"}, "picture": "`+m.ID+`"}`), Publish: true})
		if err != nil {
			t.Fatal(err)
		}

		// The read API shows the medium with its address and text.
		e, err := svc.ContentEntry(ctx, "blog", "", "post", post.Slug, ContentQuery{Language: "de", Base: "https://cms.example.com"})
		if err != nil {
			t.Fatal(err)
		}
		cm, ok := e.Values["picture"].(ContentMedium)
		if !ok || cm.URL != "https://cms.example.com/content/blog/media/"+m.ID+"/team.png" || cm.Alt != "" || cm.Width != 3 {
			t.Fatalf("medium in the read API: %#v", e.Values["picture"])
		}
		e, _ = svc.ContentEntry(ctx, "blog", "", "post", post.Slug, ContentQuery{Language: "en"})
		if cm := e.Values["picture"].(ContentMedium); cm.Alt != "The team" {
			t.Fatalf("alt in English: %#v", cm)
		}
		fm, f, err := svc.ContentMediumFile(ctx, "blog", "", m.ID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Seek(8, io.SeekStart); err != nil {
			t.Fatal(err)
		}
		rest, err := io.ReadAll(f)
		f.Close()
		if err != nil || !bytes.Equal(rest, img[8:]) || fm.Hash == "" {
			t.Fatalf("content from byte 8: %d bytes, %v", len(rest), err)
		}

		// A medium in use is not deleted, while the draft, the published
		// values or an entry in the bin use it.
		err = svc.DeleteMedium(ctx, admin, "blog", m.ID)
		wantKind(t, err, Conflict)
		if !strings.Contains(err.Error(), `Post "Mit Bild"`) {
			t.Fatalf("names the entry: %v", err)
		}
		if _, err := svc.UpdateEntry(ctx, admin, "blog", post.ID, EntryChange{Values: vals(t, `{"picture": null}`)}); err != nil {
			t.Fatal(err)
		}
		wantKind(t, svc.DeleteMedium(ctx, admin, "blog", m.ID), Conflict)
		if _, err := svc.PublishEntry(ctx, admin, "blog", post.ID, 0, ""); err != nil {
			t.Fatal(err)
		}
		siteID := mustSiteID(t, svc, admin)
		before, _ := st.MediaBlobs(ctx, siteID)
		if err := svc.DeleteMedium(ctx, admin, "blog", m.ID); err != nil {
			t.Fatal(err)
		}
		gone := 0
		for _, b := range before {
			if _, err := svc.media.Stat(ctx, b); errors.Is(err, depot.ErrNotFound) {
				gone++
			}
		}
		if len(before) != 2 || gone != 1 {
			t.Fatalf("content of the deleted medium: %d of %d gone", gone, len(before))
		}
		_, err = svc.Medium(ctx, admin, "blog", m.ID)
		wantKind(t, err, NotFound)

		// Deleting the site removes the content of its media.
		blobs, _ := st.MediaBlobs(ctx, siteID)
		if len(blobs) != 1 {
			t.Fatalf("blobs %v", blobs)
		}
		if err := svc.DeleteSite(ctx, admin, "blog", "Blog"); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.media.Stat(ctx, blobs[0]); !errors.Is(err, depot.ErrNotFound) {
			t.Fatalf("content left after the site was deleted: %v", err)
		}
	})
}

func mustSiteID(t *testing.T, svc *Service, a Actor) string {
	t.Helper()
	s, err := svc.Site(context.Background(), a, "blog")
	if err != nil {
		t.Fatal(err)
	}
	return s.ID
}

func TestFetchMedium(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, admin := setUp(t, st)
		blogSetup(t, svc, admin)
		img := pngBytes(t, 4, 4)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/pics/dog.png":
				w.Header().Set("Content-Type", "text/html") // what the server claims does not count
				w.Write(img)
			case "/moved":
				http.Redirect(w, r, "/pics/dog.png", http.StatusFound)
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()

		// The test server is on loopback, which is never fetched from.
		_, err := svc.FetchMedium(ctx, admin, "blog", srv.URL+"/pics/dog.png", "", nil)
		wantKind(t, err, Invalid)
		if !strings.Contains(err.Error(), "public internet") {
			t.Fatalf("loopback: %v", err)
		}
		_, err = svc.FetchMedium(ctx, admin, "blog", "file:///etc/passwd", "", nil)
		wantKind(t, err, Invalid)

		svc.fetchAddrOK = func(netip.Addr) bool { return true }
		m, err := svc.FetchMedium(ctx, admin, "blog", srv.URL+"/moved", "", map[string]string{"de": "Hund"})
		if err != nil || m.Name != "dog.png" || m.Type != "image/png" || m.Width != 4 || m.Alt["de"] != "Hund" {
			t.Fatalf("fetched %+v %v", m, err)
		}
		_, err = svc.FetchMedium(ctx, admin, "blog", srv.URL+"/nope", "", nil)
		wantKind(t, err, Invalid)
	})
}
