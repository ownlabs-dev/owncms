package target

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const secret = "very-secret-value-123"

func parse(t *testing.T, text string) (Config, error) {
	t.Helper()
	return Parse(strings.NewReader(text), func(name string) ([]byte, error) {
		if name == "/keys/id" {
			return []byte("PRIVATE " + secret), nil
		}
		return nil, os.ErrNotExist
	})
}

func TestParse(t *testing.T) {
	c, err := parse(t, `{"type": "s3", "endpoint": "https://fsn1.your-objectstorage.com/", "region": "fsn1", "bucket": "backups",
	  "prefix": "/cms/", "path_style": true, "access_key_id": "AKID", "secret_access_key": "`+secret+`"}`)
	if err != nil {
		t.Fatal(err)
	}
	if c.Settings.Kind != S3 || c.Settings.Endpoint != "https://fsn1.your-objectstorage.com" || c.Settings.Prefix != "cms" ||
		!c.Settings.PathStyle || c.Secrets.SecretAccessKey != secret {
		t.Fatalf("got %#v %+v", c, c.Settings)
	}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	c, err = parse(t, `{"type": "sftp", "addr": "u1.your-storagebox.de:23", "user": "u1", "private_key_file": "/keys/id",
	  "host_keys": ["# comment\n[u1.your-storagebox.de]:23 ssh-ed25519 AAAA"], "root": "owncms"}`)
	if err != nil || c.Secrets.PrivateKey != "PRIVATE "+secret || len(c.Settings.HostKeys) != 1 || c.Validate() != nil {
		t.Fatalf("sftp %+v %v", c.Settings, err)
	}
	c, err = parse(t, `{"type": "local", "dir": "/srv/backups", "bucket": "dropped"}`)
	if err != nil || c.Settings.Kind != Local || c.Settings.Dir != "/srv/backups" || c.Settings.Bucket != "" || c.Validate() != nil {
		t.Fatalf("local %+v %v", c.Settings, err)
	}
	// Secrets never show in what is printed.
	for _, s := range []string{c.String(), fmt.Sprintf("%v %+v %#v", c, c, c)} {
		if strings.Contains(s, secret) {
			t.Fatalf("secret in %q", s)
		}
	}
}

func TestParseRefuses(t *testing.T) {
	for text, want := range map[string]string{
		`{"type": "s3", "colour": "red"}`:            "unknown setting",
		`{"type": "s3"`:                              "cut off",
		`{"type": "sftp", "private_key_file": "/x"}`: "private_key_file",
		`{"type": "s3", "region": 5}`:                "wrong type",
		`{} {}`:                                      "unexpected data",
	} {
		if _, err := parse(t, text); err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "red") {
			t.Errorf("%s: %v, want %q", text, err, want)
		}
	}
	for _, c := range []Config{
		{Settings: Settings{Kind: Local, Dir: "relative"}},
		{Settings: Settings{Kind: "ftp"}},
		{Settings: Settings{Kind: S3, Region: "r", Bucket: "b", AccessKeyID: "a", Endpoint: "http://example.com"}, Secrets: Secrets{SecretAccessKey: "x"}},
		{Settings: Settings{Kind: SFTP, Addr: "h", User: "u"}, Secrets: Secrets{Password: "p"}},
	} {
		if c.Validate() == nil {
			t.Errorf("%+v passed", c.Settings)
		}
	}
	// A folder on this machine is only a place for backups, never for media.
	if (Settings{Kind: Local, Dir: "/srv"}).Validate(Secrets{}, false) == "" {
		t.Error("a folder passed as a storage for media")
	}
}

func TestApplyEnv(t *testing.T) {
	c, _ := parse(t, `{"type": "s3", "region": "fsn1", "bucket": "b", "access_key_id": "a"}`)
	env := map[string]string{"OWNCMS_BACKUP_SECRET_ACCESS_KEY": " spaced ", "OWNCMS_BACKUP_BUCKET": " other ", "OWNCMS_BACKUP_PATH_STYLE": "true"}
	if err := c.ApplyEnv(func(k string) string { return env[k] }); err != nil {
		t.Fatal(err)
	}
	if c.Secrets.SecretAccessKey != " spaced " || c.Settings.Bucket != "other" || !c.Settings.PathStyle {
		t.Fatalf("%+v", c)
	}
	env = map[string]string{"OWNCMS_BACKUP_PATH_STYLE": "maybe"}
	if err := c.ApplyEnv(func(k string) string { return env[k] }); err == nil {
		t.Fatal("a bad path_style passed")
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, DefaultFile)
	os.WriteFile(filepath.Join(dir, "id"), []byte("KEY"), 0o600)
	os.WriteFile(file, []byte(`{"type": "sftp", "addr": "h", "user": "u", "private_key_file": "id", "host_keys": ["ssh-ed25519 AAAA"]}`), 0o600)
	c, err := Load(file)
	if err != nil || c.Secrets.PrivateKey != "KEY" {
		t.Fatalf("%v %+v", err, c.Settings)
	}
	os.Chmod(file, 0o644)
	if _, err := Load(file); err == nil || !strings.Contains(err.Error(), "chmod 600") {
		t.Fatalf("readable by others: %v", err)
	}
}

func TestOpenAndProbe(t *testing.T) {
	ctx := context.Background()
	st, err := Open(ctx, Settings{Kind: Local, Dir: t.TempDir()}, Secrets{})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := Probe(ctx, st, "check", []byte("hello")); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(ctx, Settings{Kind: Local, Dir: filepath.Join(t.TempDir(), "missing")}, Secrets{}); err == nil {
		t.Fatal("a missing folder opened")
	}
	if got := (Settings{Kind: S3, Bucket: "b", Prefix: "p", Region: "fsn1"}).Describe(); got != "S3 bucket b/p at Amazon S3 fsn1" {
		t.Errorf("describe %q", got)
	}
}
