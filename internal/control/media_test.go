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
	"sync"
	"testing"

	"github.com/ownlabs-dev/depot"

	"github.com/ownlabs-dev/owncms/internal/imaging"
	"github.com/ownlabs-dev/owncms/internal/schema"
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
		c, err := svc.ContentMediumFile(ctx, "blog", "", m.ID, Variant{})
		if err != nil {
			t.Fatal(err)
		}
		fm, f := c.Medium, c.Body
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

func TestMediaVariants(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, admin := setUp(t, st)
		blogSetup(t, svc, admin)
		m, err := svc.UploadMedium(ctx, admin, "blog", NewMedium{Name: "wide.png", Body: bytes.NewReader(pngBytes(t, 1000, 500))})
		if err != nil {
			t.Fatal(err)
		}
		read := func(c MediumContent) []byte {
			t.Helper()
			defer c.Body.Close()
			b, err := io.ReadAll(c.Body)
			if err != nil {
				t.Fatal(err)
			}
			return b
		}

		// Made the first time, kept and read back after; many at once get
		// the same.
		var wg sync.WaitGroup
		got := make([][]byte, 5)
		for i := range got {
			wg.Add(1)
			go func() {
				defer wg.Done()
				c, err := svc.MediumFile(ctx, admin, "blog", m.ID, Variant{Width: 640, Format: "webp"})
				if err != nil {
					t.Error(err)
					return
				}
				got[i] = read(c)
			}()
		}
		wg.Wait()
		for i := range got {
			if !bytes.Equal(got[i], got[0]) || len(got[0]) == 0 {
				t.Fatalf("variant %d differs", i)
			}
		}
		c, err := svc.ContentMediumFile(ctx, "blog", "", m.ID, Variant{Width: 640, Format: "webp"})
		if err != nil || c.Type != "image/webp" || c.ETag != m.Hash+"-w640.webp" || c.Vary || !bytes.Equal(read(c), got[0]) {
			t.Fatalf("kept variant %+v %v", c, err)
		}
		if w, h := imaging.Size(got[0], "image/webp"); w != 640 || h != 320 {
			t.Fatalf("variant size %dx%d", w, h)
		}

		// auto follows Accept; the original when nothing would change.
		c, _ = svc.ContentMediumFile(ctx, "blog", "", m.ID, Variant{Format: "auto", Accept: "image/avif,image/webp,*/*"})
		if c.Type != "image/avif" || !c.Vary || c.ETag != m.Hash+"-full.avif" {
			t.Fatalf("auto with AVIF: %+v", c)
		}
		read(c)
		c, _ = svc.ContentMediumFile(ctx, "blog", "", m.ID, Variant{Format: "auto", Accept: "*/*"})
		if c.Type != "image/png" || c.ETag != m.Hash || !c.Vary {
			t.Fatalf("auto without web formats: %+v", c)
		}
		read(c)
		c, _ = svc.ContentMediumFile(ctx, "blog", "", m.ID, Variant{Width: 2560, Format: "png"})
		if c.ETag != m.Hash {
			t.Fatalf("not larger than the original: %+v", c)
		}
		read(c)
		for _, v := range []Variant{{Width: 641}, {Format: "gif"}} {
			_, err := svc.ContentMediumFile(ctx, "blog", "", m.ID, v)
			wantKind(t, err, Invalid)
		}

		// SVG is delivered as it is.
		svg, err := svc.UploadMedium(ctx, admin, "blog", NewMedium{Name: "a.svg", Body: strings.NewReader(`<svg viewBox="0 0 10 10"/>`)})
		if err != nil {
			t.Fatal(err)
		}
		c, err = svc.ContentMediumFile(ctx, "blog", "", svg.ID, Variant{Width: 320, Format: "webp"})
		if err != nil || c.Type != "image/svg+xml" {
			t.Fatalf("svg %+v %v", c, err)
		}
		read(c)

		// The read API offers the widths.
		pt, _ := svc.ContentType(ctx, admin, "blog", "person")
		pt.Schema.Fields = append(pt.Schema.Fields, schema.Field{Key: "photo", Kind: schema.Medium})
		if _, err := svc.UpdateContentType(ctx, admin, "blog", "person", ContentTypeChange{Schema: []byte(jsonOf(t, pt.Schema))}); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.CreateEntry(ctx, admin, "blog", "person", NewEntry{Values: vals(t, `{"name": "Ada", "photo": "`+m.ID+`"}`), Publish: true}); err != nil {
			t.Fatal(err)
		}
		e, err := svc.ContentEntry(ctx, "blog", "", "person", "ada", ContentQuery{Base: "https://x"})
		if err != nil {
			t.Fatal(err)
		}
		set := e.Values["photo"].(ContentMedium).Srcset
		if !strings.Contains(set, "/wide.png?w=320&format=webp 320w, ") || !strings.HasSuffix(set, "/wide.png?w=1280&format=webp 1000w") {
			t.Fatalf("srcset %q", set)
		}

		// The variants go with the medium.
		if _, err := svc.UpdateEntry(ctx, admin, "blog", "person/ada", EntryChange{Values: vals(t, `{"photo": null}`)}); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.PublishEntry(ctx, admin, "blog", "person/ada", 0, ""); err != nil {
			t.Fatal(err)
		}
		if err := svc.DeleteMedium(ctx, admin, "blog", m.ID); err != nil {
			t.Fatal(err)
		}
		left := 0
		svc.media.List(ctx, "sites/", func(depot.Info) error { left++; return nil })
		if left != 1 { // the SVG
			t.Fatalf("%d blobs left", left)
		}
	})
}

// Sizes are written the same way in the activity log, on the command line
// and in the web interface.
func TestSizeText(t *testing.T) {
	for n, want := range map[int64]string{
		512:           "512 bytes",
		657613:        "642 KB",
		1<<20 - 1:     "1023 KB",
		3565158:       "3.4 MB",
		5 * (1 << 30): "5.0 GB",
	} {
		if got := SizeText(n); got != want {
			t.Errorf("SizeText(%d) = %q, want %q", n, got, want)
		}
	}
}
