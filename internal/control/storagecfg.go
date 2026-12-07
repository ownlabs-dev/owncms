package control

import (
	"context"
	"strings"

	"github.com/ownlabs-dev/depot"

	"github.com/ownlabs-dev/owncms/internal/target"
)

// The settings of a storage and how it is opened are those of
// internal/target, shared with backup targets. What is secret is kept
// apart (StorageSecrets) and sealed; it never comes back out.

// Kinds of storages.
const (
	StorageLocal = target.Local // the data directory, always there
	StorageS3    = target.S3
	StorageSFTP  = target.SFTP
)

// LocalStorageID names the data directory among the storages.
const LocalStorageID = "local"

// StorageSettings is what is not secret about a storage.
type StorageSettings = target.Settings

// StorageSecrets are the keys and passwords of a storage. In a change, an
// empty field keeps what was set.
type StorageSecrets = target.Secrets

// validateStorage checks a storage's settings without contacting it
// (never a folder on this machine: media are in the data directory or
// outside).
func validateStorage(c StorageSettings, sec StorageSecrets) error {
	if msg := c.Validate(sec, false); msg != "" {
		return errorf(Invalid, "%s", msg)
	}
	return nil
}

// openedStore is an opened storage; Close ends its connection.
type openedStore = target.Store

// openStorage opens a storage (SFTP connects and checks the host key; S3
// is only contacted by the first request).
func openStorage(ctx context.Context, c StorageSettings, sec StorageSecrets) (openedStore, error) {
	return target.Open(ctx, c, sec)
}

// probeStorage checks that a storage can be written, read and cleaned up,
// with a small blob it removes again.
func probeStorage(ctx context.Context, st depot.Store) error {
	name := "owncms-check-" + strings.ToLower(randomString(9))
	return target.Probe(ctx, st, name, []byte("OwnCMS checks that it can keep images and files here.\n"))
}
