package control

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/ownlabs-dev/depot"
	"github.com/ownlabs-dev/depot/local"
	"github.com/ownlabs-dev/panzerschrank"

	"github.com/ownlabs-dev/owncms/internal/store"
	"github.com/ownlabs-dev/owncms/internal/store/storetest"
	"github.com/ownlabs-dev/owncms/internal/target"
)

// fakeStorages lets an "S3" storage be a directory per bucket, reachable
// only with the secret key "right".
func fakeStorages(t *testing.T, svc *Service) map[string]depot.Store {
	t.Helper()
	box, err := panzerschrank.New(panzerschrank.GenerateKey())
	if err != nil {
		t.Fatal(err)
	}
	svc.secrets = box
	stores := map[string]depot.Store{}
	svc.openStorage = func(_ context.Context, set StorageSettings, sec StorageSecrets) (openedStore, error) {
		if sec.SecretAccessKey != "right" {
			return nil, errors.New("s3: access denied")
		}
		st, ok := stores[set.Bucket]
		if !ok {
			l, err := local.New(t.TempDir())
			if err != nil {
				return nil, err
			}
			stores[set.Bucket], st = l, l
		}
		return target.NopCloser{Store: st}, nil
	}
	return stores
}

func s3Settings(bucket string) StorageSettings {
	return StorageSettings{Kind: StorageS3, Endpoint: "https://s3.example.com", Region: "eu-central-1", Bucket: bucket, AccessKeyID: "AKID"}
}

func TestStorageSettings(t *testing.T) {
	ok := StorageSecrets{SecretAccessKey: "x", Password: "p"}
	for _, c := range []struct {
		set  StorageSettings
		want string
	}{
		{StorageSettings{Kind: "ftp"}, "must be \"s3\""},
		{StorageSettings{Kind: StorageS3, Bucket: "b", AccessKeyID: "a"}, "enter the region"},
		{StorageSettings{Kind: StorageS3, Region: "EU 1", Bucket: "b", AccessKeyID: "a"}, "lowercase letters"},
		{StorageSettings{Kind: StorageS3, Region: "r", Bucket: "b", AccessKeyID: "a", Endpoint: "http://s3.example.com"}, "must use https"},
		{StorageSettings{Kind: StorageS3, Region: "r", Bucket: "b", AccessKeyID: "a", Endpoint: "http://127.0.0.1:9000"}, ""},
		{StorageSettings{Kind: StorageS3, Region: "r", Bucket: "b", AccessKeyID: "a", Prefix: "../x"}, "the prefix"},
		{StorageSettings{Kind: StorageSFTP, Addr: "h", User: "u"}, "public key"},
		{StorageSettings{Kind: StorageSFTP, Addr: "u@h", User: "u", HostKeys: []string{"ssh-ed25519 AAAA"}}, "host name"},
		{StorageSettings{Kind: StorageSFTP, Addr: "h:23", User: "u", HostKeys: []string{"ssh-ed25519 AAAA"}}, ""},
	} {
		err := validateStorage(c.set.Clean(), ok)
		if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%+v: %v, want %q", c.set, err, c.want)
		}
	}
	if err := validateStorage(s3Settings("b"), StorageSecrets{}); err == nil || !strings.Contains(err.Error(), "secret key") {
		t.Errorf("no secret key: %v", err)
	}
	keys := StorageSettings{HostKeys: []string{"# comment\nhost ssh-ed25519 AAAA\n\n"}}.Clean().HostKeys
	if len(keys) != 1 || keys[0] != "host ssh-ed25519 AAAA" {
		t.Errorf("host keys %q", keys)
	}
	if got := (StorageSecrets{}).Merge(StorageSecrets{SecretAccessKey: "old"}); got.SecretAccessKey != "old" {
		t.Errorf("merge %+v", got)
	}
}

func TestStorages(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, admin := setUp(t, st)
		buckets := fakeStorages(t, svc)
		blogSetup(t, svc, admin)
		img := pngBytes(t, 700, 350)

		// A medium uploaded before stays in the data directory.
		before, err := svc.UploadMedium(ctx, admin, "blog", NewMedium{Name: "before.png", Body: bytes.NewReader(img)})
		if err != nil {
			t.Fatal(err)
		}

		// A storage is only added when it works.
		_, err = svc.CreateStorage(ctx, admin, NewStorage{Name: "Bucket", Settings: s3Settings("media"), Secrets: StorageSecrets{SecretAccessKey: "wrong"}})
		wantKind(t, err, Invalid)
		if !strings.Contains(err.Error(), "access denied") {
			t.Fatalf("names the reason: %v", err)
		}
		s3, err := svc.CreateStorage(ctx, admin, NewStorage{Name: "Bucket", Settings: s3Settings("media"), Secrets: StorageSecrets{SecretAccessKey: "right"}, Use: true})
		if err != nil {
			t.Fatal(err)
		}
		if !s3.Current || strings.Join(s3.Secrets, ",") != "secret_access_key" || s3.Settings.AccessKeyID != "AKID" {
			t.Fatalf("storage %+v", s3)
		}
		// The secret key is sealed in the database.
		row, _ := st.Storage(ctx, s3.ID)
		if strings.Contains(row.Secret, "right") || row.Secret == "" {
			t.Fatalf("secret stored as %q", row.Secret)
		}

		// New media go to the current storage; both are read from where
		// they are, also their variants.
		after, err := svc.UploadMedium(ctx, admin, "blog", NewMedium{Name: "after.png", Body: bytes.NewReader(img)})
		if err != nil {
			t.Fatal(err)
		}
		var inBucket []string
		buckets["media"].List(ctx, "", func(i depot.Info) error { inBucket = append(inBucket, i.Name); return nil })
		if len(inBucket) != 1 {
			t.Fatalf("bucket holds %v", inBucket)
		}
		for _, m := range []Medium{before, after} {
			c, err := svc.ContentMediumFile(ctx, "blog", "", m.ID, Variant{Width: 320, Format: "webp"})
			if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(c.Body)
			c.Body.Close()
			if len(b) == 0 || c.Type != "image/webp" {
				t.Fatalf("%s: %d bytes of %s", m.Name, len(b), c.Type)
			}
		}
		inBucket = nil
		buckets["media"].List(ctx, "", func(i depot.Info) error { inBucket = append(inBucket, i.Name); return nil })
		if len(inBucket) != 2 {
			t.Fatalf("the variant is not next to its original: %v", inBucket)
		}

		list, err := svc.Storages(ctx, admin)
		if err != nil || len(list) != 2 || list[0].ID != LocalStorageID || list[0].Current || list[0].Media != 1 || list[1].Media != 1 {
			t.Fatalf("storages %+v %v", list, err)
		}

		// A change keeps the secret key when none is given, and is checked.
		name := "Media bucket"
		s3, err = svc.UpdateStorage(ctx, admin, s3.ID, StorageChange{Version: s3.Version, Name: &name})
		if err != nil || s3.Name != name {
			t.Fatalf("renamed %+v %v", s3, err)
		}
		_, err = svc.UpdateStorage(ctx, admin, s3.ID, StorageChange{Secrets: StorageSecrets{SecretAccessKey: "wrong"}})
		wantKind(t, err, Invalid)
		sftpSet := StorageSettings{Kind: StorageSFTP}
		_, err = svc.UpdateStorage(ctx, admin, s3.ID, StorageChange{Settings: &sftpSet})
		wantKind(t, err, Invalid)
		if err := svc.CheckStorage(ctx, admin, s3.ID); err != nil {
			t.Fatal(err)
		}
		if err := svc.CheckStorage(ctx, admin, LocalStorageID); err != nil {
			t.Fatal(err)
		}

		// A storage in use or with media stays.
		wantKind(t, svc.DeleteStorage(ctx, admin, s3.ID), Conflict)
		if err := svc.UseStorage(ctx, admin, LocalStorageID); err != nil {
			t.Fatal(err)
		}
		err = svc.DeleteStorage(ctx, admin, s3.ID)
		wantKind(t, err, Conflict)
		if !strings.Contains(err.Error(), "1 images and files") {
			t.Fatalf("names the media: %v", err)
		}
		wantKind(t, svc.DeleteStorage(ctx, admin, LocalStorageID), Invalid)

		// Only a person signed in with a password manages storages.
		tok, err := svc.CreateToken(ctx, admin, "Claude", "write", 0)
		if err != nil {
			t.Fatal(err)
		}
		ta, _ := svc.TokenActor(ctx, tok.Secret)
		_, err = svc.Storages(ctx, ta)
		wantKind(t, err, Forbidden)

		// Deleting the site removes its media from every storage; then the
		// storage can go.
		if err := svc.DeleteSite(ctx, admin, "blog", "Blog"); err != nil {
			t.Fatal(err)
		}
		left := 0
		buckets["media"].List(ctx, "", func(depot.Info) error { left++; return nil })
		if left != 0 {
			t.Fatalf("%d blobs left in the bucket", left)
		}
		if err := svc.DeleteStorage(ctx, admin, s3.ID); err != nil {
			t.Fatal(err)
		}
		acts, _ := svc.Activities(ctx, admin, 20)
		var actions []string
		for _, a := range acts {
			if strings.HasPrefix(a.Action, "storage.") {
				actions = append(actions, a.Action)
			}
		}
		if strings.Join(actions, ",") != "storage.delete,storage.use,storage.update,storage.use,storage.create" {
			t.Fatalf("activity %v", actions)
		}
	})
}
