package control

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"slices"
	"strings"

	"github.com/ownlabs-dev/depot"
	"github.com/ownlabs-dev/depot/s3"
	"github.com/ownlabs-dev/depot/sftp"
)

// The settings of a storage and how it is opened, adapted from OwnMail's
// backup targets (internal/backup/target there). What is secret is kept
// apart (StorageSecrets) and sealed; it never comes back out.

// Kinds of storages.
const (
	StorageLocal = "local" // the data directory, always there
	StorageS3    = "s3"
	StorageSFTP  = "sftp"
)

// LocalStorageID names the data directory among the storages.
const LocalStorageID = "local"

const maxHostKeys = 32

// StorageSettings is what is not secret about a storage. Only the fields
// of its Kind are used.
type StorageSettings struct {
	Kind string `json:"kind"`

	// S3: Endpoint is the service's base URL ("" means Amazon S3 in
	// Region); https is required except on a loopback address. Prefix is
	// put before every name, so several programs can share a bucket.
	Endpoint    string `json:"endpoint,omitempty"`
	Region      string `json:"region,omitempty"`
	Bucket      string `json:"bucket,omitempty"`
	Prefix      string `json:"prefix,omitempty"`
	PathStyle   bool   `json:"path_style,omitempty"`
	AccessKeyID string `json:"access_key_id,omitempty"`

	// SFTP: Addr is host:port (port 22 if left out); HostKeys the server's
	// public keys in authorized_keys or known_hosts form; Root the
	// directory on the server.
	Addr     string   `json:"addr,omitempty"`
	User     string   `json:"user,omitempty"`
	HostKeys []string `json:"host_keys,omitempty"`
	Root     string   `json:"root,omitempty"`
}

// StorageSecrets are the keys and passwords of a storage. In a change, an
// empty field keeps what was set.
type StorageSecrets struct {
	SecretAccessKey      string `json:"secret_access_key,omitempty"`
	Password             string `json:"password,omitempty"`
	PrivateKey           string `json:"private_key,omitempty"`
	PrivateKeyPassphrase string `json:"private_key_passphrase,omitempty"`
}

// merge keeps the secrets of old that next leaves empty.
func (next StorageSecrets) merge(old StorageSecrets) StorageSecrets {
	if next.SecretAccessKey == "" {
		next.SecretAccessKey = old.SecretAccessKey
	}
	if next.Password == "" {
		next.Password = old.Password
	}
	// A new private key comes with its own passphrase (or none).
	if next.PrivateKey == "" {
		next.PrivateKey, next.PrivateKeyPassphrase = old.PrivateKey, old.PrivateKeyPassphrase
	}
	return next
}

// clean trims what people paste around values (not secrets: a password
// may start or end with a space).
func (c StorageSettings) clean() StorageSettings {
	c.Kind = strings.TrimSpace(c.Kind)
	c.Endpoint = strings.TrimRight(strings.TrimSpace(c.Endpoint), "/")
	c.Region = strings.TrimSpace(c.Region)
	c.Bucket = strings.TrimSpace(c.Bucket)
	c.Prefix = strings.Trim(strings.TrimSpace(c.Prefix), "/")
	c.AccessKeyID = strings.TrimSpace(c.AccessKeyID)
	c.Addr = strings.TrimSpace(c.Addr)
	c.User = strings.TrimSpace(c.User)
	c.Root = strings.TrimSpace(c.Root)
	var keys []string
	for _, k := range c.HostKeys {
		for _, line := range strings.Split(k, "\n") {
			if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
				keys = append(keys, line)
			}
		}
	}
	c.HostKeys = keys
	return c
}

// validate checks the settings without contacting the storage. Messages
// name the setting, as people and AI programs read them.
func (c StorageSettings) validate(sec StorageSecrets) error {
	var msg string
	switch c.Kind {
	case StorageS3:
		msg = c.validateS3(sec)
	case StorageSFTP:
		msg = c.validateSFTP(sec)
	default:
		msg = "the kind of storage must be \"s3\" (S3 or S3-compatible object storage) or \"sftp\" (an SFTP server)"
	}
	if msg != "" {
		return errorf(Invalid, "%s", msg)
	}
	return nil
}

func validRegion(s string) bool {
	if s == "" || len(s) > 64 {
		return false
	}
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return false
		}
	}
	return true
}

func (c StorageSettings) validateS3(sec StorageSecrets) string {
	switch {
	case c.Region == "":
		return "enter the region, such as eu-central-1 or fsn1"
	case !validRegion(c.Region):
		return "the region may only hold lowercase letters, digits and hyphens, such as eu-central-1 or fsn1"
	case c.Bucket == "":
		return "enter the bucket"
	case c.AccessKeyID == "" || sec.SecretAccessKey == "":
		return "enter the access key and the secret key"
	}
	if c.Prefix != "" {
		if err := depot.ValidPrefix(c.Prefix); err != nil {
			return "the prefix may hold letters, digits, -, _, . and / between parts"
		}
	}
	if c.Endpoint != "" {
		u, err := url.Parse(c.Endpoint)
		if err != nil || u.Host == "" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
			return "the endpoint must be the service's address, such as https://fsn1.your-objectstorage.com"
		}
		switch u.Scheme {
		case "https":
		case "http":
			if !loopbackHost(u.Hostname()) {
				return "the endpoint must use https (http only on this machine, for testing)"
			}
		default:
			return "the endpoint must use https"
		}
	}
	return ""
}

func (c StorageSettings) validateSFTP(sec StorageSecrets) string {
	switch {
	case c.Addr == "":
		return "enter the server's address, such as storage.example.com or storage.example.com:23"
	case c.User == "":
		return "enter the user name"
	case sec.Password == "" && sec.PrivateKey == "":
		return "enter a password or a private key"
	case len(c.HostKeys) == 0:
		return "enter the server's public key, as ssh-keyscan prints it, so OwnCMS only talks to that server"
	case len(c.HostKeys) > maxHostKeys:
		return fmt.Sprintf("at most %d public keys of the server", maxHostKeys)
	}
	host := c.Addr
	if h, _, err := net.SplitHostPort(c.Addr); err == nil {
		host = h
	}
	if host == "" || strings.ContainsAny(host, " /@") {
		return "the server's address must be a host name, optionally with :port"
	}
	if c.Root != "" {
		if err := depot.ValidPrefix(strings.TrimPrefix(c.Root, "/")); err != nil {
			return "the folder on the server is not a valid folder name"
		}
	}
	return ""
}

func loopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// openedStore is an opened storage; Close ends its connection.
type openedStore interface {
	depot.Store
	io.Closer
}

type nopCloser struct{ depot.Store }

func (nopCloser) Close() error { return nil }

// openStorage opens a storage (SFTP connects and checks the host key; S3
// is only contacted by the first request).
func openStorage(ctx context.Context, c StorageSettings, sec StorageSecrets) (openedStore, error) {
	switch c.Kind {
	case StorageS3:
		st, err := s3.New(s3.Config{Endpoint: c.Endpoint, Region: c.Region, Bucket: c.Bucket, Prefix: c.Prefix,
			PathStyle: c.PathStyle, AccessKeyID: c.AccessKeyID, SecretAccessKey: sec.SecretAccessKey})
		if err != nil {
			return nil, err
		}
		return nopCloser{st}, nil
	case StorageSFTP:
		var key []byte
		if sec.PrivateKey != "" {
			key = []byte(sec.PrivateKey)
		}
		return sftp.New(ctx, sftp.Config{Addr: c.Addr, User: c.User, Password: sec.Password, PrivateKey: key,
			PrivateKeyPassphrase: sec.PrivateKeyPassphrase, HostKeys: slices.Clone(c.HostKeys), Root: c.Root})
	}
	return nil, errors.New("unknown kind of storage")
}

// probeStorage checks that a storage can be written, read and cleaned up,
// with a small blob it removes again.
func probeStorage(ctx context.Context, st depot.Store) error {
	name := "owncms-check-" + strings.ToLower(randomString(9))
	body := []byte("OwnCMS checks that it can keep images and files here.\n")
	if err := st.Put(ctx, name, strings.NewReader(string(body)), int64(len(body)), nil); err != nil {
		return fmt.Errorf("writing failed: %w", err)
	}
	rc, err := st.Get(ctx, name)
	if err != nil {
		return fmt.Errorf("reading failed: %w", err)
	}
	got, err := io.ReadAll(io.LimitReader(rc, 1024))
	rc.Close()
	if err != nil || string(got) != string(body) {
		return errors.New("what was written came back different")
	}
	if err := st.Delete(ctx, name); err != nil {
		return fmt.Errorf("deleting failed: %w", err)
	}
	return nil
}
