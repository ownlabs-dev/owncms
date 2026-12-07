package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ownlabs-dev/panzerschrank"

	"github.com/ownlabs-dev/owncms/internal/api"
	"github.com/ownlabs-dev/owncms/internal/control"
	"github.com/ownlabs-dev/owncms/internal/store/storetest"
	"github.com/ownlabs-dev/owncms/internal/target"
	"github.com/ownlabs-dev/owncms/internal/webui"
)

// instance is OwnCMS on a data directory (and a Postgres database), as
// owncms serve sets it up, behind its HTTP handler.
type instance struct {
	data, database string
	svc            *control.Service
	srv            *httptest.Server
	cancel         context.CancelFunc
	done           chan struct{}
}

func startInstance(t *testing.T, data, database string) *instance {
	t.Helper()
	if err := prepareDataDir(data); err != nil {
		t.Fatal(err)
	}
	st, err := openStore(data, database)
	if err != nil {
		t.Fatal(err)
	}
	box, err := panzerschrank.OpenKeyFile(filepath.Join(data, panzerschrank.KeyFile))
	if err != nil {
		t.Fatal(err)
	}
	media, tmp, err := mediaDirs(data)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	svc, err := control.New(ctx, control.Config{Store: st, Secrets: box, Version: "test", Media: media, TempDir: tmp, DataDir: data})
	if err != nil {
		t.Fatal(err)
	}
	in := &instance{data: data, database: database, svc: svc, cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(in.done)
		svc.Run(ctx)
	}()
	in.srv = httptest.NewServer(handler(&api.Server{Control: svc}, svc, webui.Handler(nil), ""))
	t.Cleanup(func() {
		in.stop()
		st.Close()
	})
	return in
}

func (in *instance) stop() {
	if in.cancel == nil {
		return
	}
	in.srv.Close()
	in.cancel()
	<-in.done
	in.cancel = nil
}

func (in *instance) do(t *testing.T, c *http.Client, method, path, body string, header map[string]string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(method, in.srv.URL+path, strings.NewReader(body))
	for k, v := range header {
		req.Header.Set(k, v)
	}
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func pngImage(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 64, 32))
	for x := range 64 {
		img.Set(x, x%32, color.RGBA{R: uint8(x * 4), A: 255})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestBackupRoundTrip backs up a data directory with a site, entries,
// media and the secret key from the administration, restores it on the
// command line into an empty directory (and database), starts OwnCMS on
// it and reads the content, the media and the sign-in back. Once with the
// data in SQLite, once in Postgres.
func TestBackupRoundTrip(t *testing.T) {
	for _, db := range []string{"sqlite", "postgres"} {
		t.Run(db, func(t *testing.T) {
			ctx := context.Background()
			database := ""
			if db == "postgres" {
				database = storetest.PostgresDatabase(t)
			}
			in := startInstance(t, filepath.Join(t.TempDir(), "data"), database)
			jar, _ := cookiejar.New(nil)
			browser := &http.Client{Jar: jar}
			csrf := map[string]string{api.CSRFHeader: "1"}
			setup, _ := json.Marshal(map[string]string{"code": in.svc.SetupCode(), "email": "ada@example.com", "password": "correct horse battery"})
			if code, body := in.do(t, browser, "POST", "/api/setup", string(setup), nil); code != 201 {
				t.Fatalf("setup: %d %s", code, body)
			}
			for _, c := range []struct{ path, body string }{
				{"/api/sites", `{"name":"Company blog","languages":["en","de"],"public":true}`},
				{"/api/sites/company-blog/types", `{"key":"post","name":"Post","schema":{"fields":[{"key":"title","kind":"text","required":true,"translatable":true},{"key":"image","kind":"medium"}]}}`},
			} {
				if code, body := in.do(t, browser, "POST", c.path, c.body, csrf); code != 201 {
					t.Fatalf("%s: %d %s", c.path, code, body)
				}
			}
			admin := adminActor(t, in, browser)
			img := pngImage(t)
			m, err := in.svc.UploadMedium(ctx, admin, "company-blog", control.NewMedium{Name: "photo.png", Body: bytes.NewReader(img)})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := in.svc.CreateEntry(ctx, admin, "company-blog", "post", control.NewEntry{Slug: "hello", Publish: true,
				Values: map[string]any{"title": map[string]any{"en": "Hello world", "de": "Hallo Welt"}, "image": m.ID}}); err != nil {
				t.Fatal(err)
			}
			// A variant is made and kept next to the original; backups
			// leave it out.
			if code, _ := in.do(t, http.DefaultClient, "GET", "/content/company-blog/media/"+m.ID+"/photo.png?w=320&format=webp", "", nil); code != 200 {
				t.Fatalf("variant: %d", code)
			}

			// A place for backups in the administration; back up now.
			dir := t.TempDir()
			code, body := in.do(t, browser, "POST", "/api/backups/targets", `{"name":"Disk","settings":{"kind":"local","dir":"`+dir+`"}}`, csrf)
			if code != 201 || !strings.Contains(body, `"recovery_key":"`) {
				t.Fatalf("add place: %d %s", code, body)
			}
			var added control.BackupTargetAdded
			json.Unmarshal([]byte(body), &added)
			if code, body := in.do(t, browser, "POST", "/api/backups/targets/"+added.Target.ID+"/run", "", csrf); code != 202 {
				t.Fatalf("run: %d %s", code, body)
			}
			var runs []control.BackupRun
			for i := 0; i < 600 && len(runs) == 0; i++ {
				_, body := in.do(t, browser, "GET", "/api/backups/targets/"+added.Target.ID+"/runs", "", nil)
				json.Unmarshal([]byte(body), &runs)
				if len(runs) == 0 {
					waitABit()
				}
			}
			if len(runs) != 1 || runs[0].Status != "succeeded" {
				t.Fatalf("runs %+v", runs)
			}
			for _, p := range runs[0].Parts {
				if p.Name == "media" && p.Files != 1 {
					t.Fatalf("media part %+v (the variant must be left out)", p)
				}
			}
			oldKey, _ := os.ReadFile(filepath.Join(in.data, panzerschrank.KeyFile))
			in.stop()

			// Restore on the command line into an empty directory (and
			// database), with the place's settings in a file.
			to := filepath.Join(t.TempDir(), "restored")
			os.MkdirAll(to, 0o700)
			settings := filepath.Join(t.TempDir(), "target.json")
			os.WriteFile(settings, []byte(`{"type":"local","dir":"`+dir+`"}`), 0o600)
			restoreDB := ""
			args := []string{"-data", to, "-target", settings, "-snapshot", "latest"}
			if db == "postgres" {
				restoreDB = storetest.PostgresDatabase(t)
				args = append(args, "-database", restoreDB)
			}
			var out, errOut bytes.Buffer
			if err := runRestore(args, strings.NewReader(added.RecoveryKey+"\n"), &out, &errOut); err != nil {
				t.Fatalf("restore: %v\n%s", err, errOut.String())
			}
			// Not twice.
			if err := runRestore(args, strings.NewReader(added.RecoveryKey+"\n"), &out, &errOut); err == nil {
				t.Fatal("a second restore wrote over the first")
			}
			if newKey, _ := os.ReadFile(filepath.Join(to, panzerschrank.KeyFile)); !bytes.Equal(newKey, oldKey) {
				t.Fatal("the secret key differs")
			}

			// The restored instance: sign-in, content, media and the place
			// for backups with its sealed settings.
			back := startInstance(t, to, restoreDB)
			jar2, _ := cookiejar.New(nil)
			browser2 := &http.Client{Jar: jar2}
			if code, body := back.do(t, browser2, "POST", "/api/session", `{"email":"ada@example.com","password":"correct horse battery"}`, nil); code != 200 && code != 201 {
				t.Fatalf("sign in: %d %s", code, body)
			}
			if code, body := back.do(t, http.DefaultClient, "GET", "/content/company-blog/post/hello?lang=de", "", nil); code != 200 || !strings.Contains(body, "Hallo Welt") {
				t.Fatalf("entry: %d %s", code, body)
			}
			if code, body := back.do(t, http.DefaultClient, "GET", "/content/company-blog/media/"+m.ID+"/photo.png", "", nil); code != 200 || body != string(img) {
				t.Fatalf("medium: %d (%d bytes)", code, len(body))
			}
			if code, _ := back.do(t, http.DefaultClient, "GET", "/content/company-blog/media/"+m.ID+"/photo.png?w=320&format=webp", "", nil); code != 200 {
				t.Fatalf("variant made again: %d", code)
			}
			code, body = back.do(t, browser2, "POST", "/api/backups/targets/"+added.Target.ID+"/test", "", csrf)
			if code != 200 || !strings.Contains(body, `"state":"ours"`) {
				t.Fatalf("the place after the restore: %d %s", code, body)
			}
		})
	}
}

// adminActor is the actor of the person signed in with browser.
func adminActor(t *testing.T, in *instance, browser *http.Client) control.Actor {
	t.Helper()
	u, _ := http.NewRequest("GET", in.srv.URL, nil)
	for _, c := range browser.Jar.Cookies(u.URL) {
		if strings.Contains(c.Name, "owncms_session") {
			a, err := in.svc.SessionActor(context.Background(), c.Value)
			if err != nil {
				t.Fatal(err)
			}
			return a
		}
	}
	t.Fatal("no session cookie")
	return control.Actor{}
}

// The command line: a place in a file, set up once, backed up to, listed,
// pruned and checked.
func TestBackupCommand(t *testing.T) {
	ctx := context.Background()
	in := startInstance(t, filepath.Join(t.TempDir(), "data"), "")
	in.stop()
	dir := t.TempDir()
	settings := filepath.Join(in.data, target.DefaultFile)
	os.WriteFile(settings, []byte(`{"type":"local","dir":"`+dir+`"}`), 0o600)
	run := func(args ...string) (string, string, error) {
		var out, errOut bytes.Buffer
		err := backupCommand(ctx, append(args, "-data", in.data), &out, &errOut)
		return out.String(), errOut.String(), err
	}
	out, _, err := run("init")
	if err != nil || !strings.Contains(out, "Recovery key:") {
		t.Fatalf("init: %v %s", err, out)
	}
	if _, _, err := run("init"); err == nil {
		t.Fatal("init twice")
	}
	id, errOut, err := run("run")
	if err != nil || strings.TrimSpace(id) == "" {
		t.Fatalf("run: %v %s", err, errOut)
	}
	if out, _, err := run("list"); err != nil || !strings.Contains(out, strings.TrimSpace(id)) || !strings.Contains(out, "owncms.db secret.key media") {
		t.Fatalf("list: %v %s", err, out)
	}
	if _, errOut, err := run("prune", "-keep-last", "1"); err != nil || !strings.Contains(errOut, "kept 1 backups") {
		t.Fatalf("prune: %v %s", err, errOut)
	}
	if _, errOut, err := run("check", "-read-data"); err != nil || !strings.Contains(errOut, "No problems found") {
		t.Fatalf("check: %v %s", err, errOut)
	}
	// The settings file must be private.
	os.Chmod(settings, 0o644)
	if _, _, err := run("list"); err == nil || !strings.Contains(err.Error(), "chmod 600") {
		t.Fatalf("readable settings: %v", err)
	}
}

func waitABit() { time.Sleep(50 * time.Millisecond) }
