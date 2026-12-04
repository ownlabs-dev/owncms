package control

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ownlabs-dev/owncms/internal/store"
	"github.com/ownlabs-dev/owncms/internal/store/storetest"
)

// Storages on real servers: MinIO and an SFTP server, as depot's
// scripts/test-services.sh starts them and describes them in DEPOT_TEST_*
// variables (see CONTRIBUTING.md). Without them the test is skipped.

func serviceStorages(t *testing.T) map[string]NewStorage {
	t.Helper()
	out := map[string]NewStorage{}
	if ep := os.Getenv("DEPOT_TEST_S3_ENDPOINT"); ep != "" {
		// The bucket must exist (see CONTRIBUTING.md); each run uses a
		// prefix of its own.
		prefix := fmt.Sprintf("owncms-test-%d", time.Now().UnixNano())
		out["s3"] = NewStorage{Name: "MinIO", Settings: StorageSettings{Kind: StorageS3, Endpoint: strings.Replace(ep, "localhost", "127.0.0.1", 1),
			Region: os.Getenv("DEPOT_TEST_S3_REGION"), Bucket: os.Getenv("DEPOT_TEST_S3_BUCKET"), Prefix: prefix, PathStyle: true, AccessKeyID: os.Getenv("DEPOT_TEST_S3_ACCESS_KEY")},
			Secrets: StorageSecrets{SecretAccessKey: os.Getenv("DEPOT_TEST_S3_SECRET_KEY")}}
	}
	if addr := os.Getenv("DEPOT_TEST_SFTP_ADDR"); addr != "" {
		key, err := os.ReadFile(os.Getenv("DEPOT_TEST_SFTP_KEY"))
		if err != nil {
			t.Fatal(err)
		}
		out["sftp"] = NewStorage{Name: "SFTP", Settings: StorageSettings{Kind: StorageSFTP, Addr: addr, User: os.Getenv("DEPOT_TEST_SFTP_USER"),
			HostKeys: []string{os.Getenv("DEPOT_TEST_SFTP_HOSTKEY")}, Root: os.Getenv("DEPOT_TEST_SFTP_ROOT")},
			Secrets: StorageSecrets{PrivateKey: string(key)}}
	}
	return out
}

func TestStoragesOnServers(t *testing.T) {
	services := serviceStorages(t)
	if len(services) == 0 {
		t.Skip("no test services (DEPOT_TEST_S3_ENDPOINT, DEPOT_TEST_SFTP_ADDR)")
	}
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		ctx := context.Background()
		svc, admin := setUp(t, st)
		fakeStorages(t, svc)
		svc.openStorage = openStorage // the real servers
		blogSetup(t, svc, admin)
		img := pngBytes(t, 900, 600)
		for kind, n := range services {
			n.Use = true
			s, err := svc.CreateStorage(ctx, admin, n)
			if err != nil {
				t.Fatalf("%s: %v", kind, err)
			}
			m, err := svc.UploadMedium(ctx, admin, "blog", NewMedium{Name: kind + ".png", Body: bytes.NewReader(img)})
			if err != nil {
				t.Fatalf("%s upload: %v", kind, err)
			}
			for _, v := range []Variant{{}, {Width: 640, Format: "webp"}, {Width: 640, Format: "webp"}} {
				c, err := svc.ContentMediumFile(ctx, "blog", "", m.ID, v)
				if err != nil {
					t.Fatalf("%s %+v: %v", kind, v, err)
				}
				// A range, as browsers ask for video.
				if _, err := c.Body.Seek(4, io.SeekStart); err != nil {
					t.Fatal(err)
				}
				b, err := io.ReadAll(c.Body)
				c.Body.Close()
				if err != nil || int64(len(b)) != c.Size-4 {
					t.Fatalf("%s %+v: %d of %d bytes, %v", kind, v, len(b), c.Size, err)
				}
			}
			if err := svc.CheckStorage(ctx, admin, s.ID); err != nil {
				t.Fatalf("%s check: %v", kind, err)
			}
			if err := svc.DeleteMedium(ctx, admin, "blog", m.ID); err != nil {
				t.Fatal(err)
			}
			if err := svc.UseStorage(ctx, admin, LocalStorageID); err != nil {
				t.Fatal(err)
			}
			if err := svc.DeleteStorage(ctx, admin, s.ID); err != nil {
				t.Fatalf("%s: storage left with media: %v", kind, err)
			}
		}
		svc.stores.close()
	})
}
