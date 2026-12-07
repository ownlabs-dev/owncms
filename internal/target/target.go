// Package target holds the settings of a place outside OwnCMS that data
// is kept in, and opens a depot.Store from them: S3 or S3-compatible object
// storage, an SFTP server, or a folder on this machine. Storages for media
// (internal/control, storages.go) and backup targets (internal/control,
// backups.go, and the command line) both use it.
//
// Adapted from OwnMail's backup targets (internal/backup/target there).
// What is secret is kept apart (Secrets): internal/control seals it with
// panzerschrank, the command line reads it from a file only its owner can
// read (file.go). It never appears in Describe or in errors.
package target

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ownlabs-dev/depot"
	"github.com/ownlabs-dev/depot/local"
	"github.com/ownlabs-dev/depot/s3"
	"github.com/ownlabs-dev/depot/sftp"
)

// Kinds of places.
const (
	// Local is a folder on this machine: for backups a folder given by
	// Dir, for media the data directory (without Dir).
	Local = "local"
	S3    = "s3"
	SFTP  = "sftp"
)

// MaxHostKeys bounds the public keys of an SFTP server.
const MaxHostKeys = 32

// Settings is what is not secret about a place. Only the fields of its
// Kind are used.
type Settings struct {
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

	// Local: Dir is an absolute folder that exists (backup targets only).
	Dir string `json:"dir,omitempty"`
}

// Secrets are the keys and passwords of a place. In a change, an empty
// field keeps what was set (Merge).
type Secrets struct {
	SecretAccessKey      string `json:"secret_access_key,omitempty"`
	Password             string `json:"password,omitempty"`
	PrivateKey           string `json:"private_key,omitempty"`
	PrivateKeyPassphrase string `json:"private_key_passphrase,omitempty"`
}

// Merge keeps the secrets of old that next leaves empty.
func (next Secrets) Merge(old Secrets) Secrets {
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

// Names returns the names of the secrets that are set, sorted.
func (sec Secrets) Names() []string {
	out := []string{}
	for _, s := range []struct {
		name, v string
	}{{"password", sec.Password}, {"private_key", sec.PrivateKey},
		{"private_key_passphrase", sec.PrivateKeyPassphrase}, {"secret_access_key", sec.SecretAccessKey}} {
		if s.v != "" {
			out = append(out, s.name)
		}
	}
	return out
}

// Values returns the secrets that are set, to keep them out of error text.
func (sec Secrets) Values() []string {
	var out []string
	for _, v := range []string{sec.SecretAccessKey, sec.Password, sec.PrivateKey, sec.PrivateKeyPassphrase} {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

// Clean trims what people paste around values (not secrets: a password
// may start or end with a space) and drops the fields of other kinds.
func (c Settings) Clean() Settings {
	c.Kind = strings.TrimSpace(c.Kind)
	c.Endpoint = strings.TrimRight(strings.TrimSpace(c.Endpoint), "/")
	c.Region = strings.TrimSpace(c.Region)
	c.Bucket = strings.TrimSpace(c.Bucket)
	c.Prefix = strings.Trim(strings.TrimSpace(c.Prefix), "/")
	c.AccessKeyID = strings.TrimSpace(c.AccessKeyID)
	c.Addr = strings.TrimSpace(c.Addr)
	c.User = strings.TrimSpace(c.User)
	c.Root = strings.TrimSpace(c.Root)
	c.Dir = strings.TrimSpace(c.Dir)
	var keys []string
	for _, k := range c.HostKeys {
		for line := range strings.SplitSeq(k, "\n") {
			if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
				keys = append(keys, line)
			}
		}
	}
	c.HostKeys = keys
	switch c.Kind {
	case S3:
		c.Addr, c.User, c.HostKeys, c.Root, c.Dir = "", "", nil, "", ""
	case SFTP:
		c.Endpoint, c.Region, c.Bucket, c.Prefix, c.PathStyle, c.AccessKeyID, c.Dir = "", "", "", "", false, "", ""
	case Local:
		c = Settings{Kind: Local, Dir: c.Dir}
	}
	return c
}

// Validate checks the settings without contacting the place. It returns
// what is wrong in words for people and AI programs, naming the setting,
// or "". withLocal allows a folder on this machine (Kind Local with Dir).
func (c Settings) Validate(sec Secrets, withLocal bool) string {
	switch c.Kind {
	case S3:
		return c.validateS3(sec)
	case SFTP:
		return c.validateSFTP(sec)
	case Local:
		if withLocal {
			if c.Dir == "" || !filepath.IsAbs(c.Dir) || filepath.Clean(c.Dir) != c.Dir {
				return "the folder must be a full path such as /srv/backups"
			}
			return ""
		}
	}
	if withLocal {
		return "the kind must be \"s3\" (S3 or S3-compatible object storage), \"sftp\" (an SFTP server) or \"local\" (a folder on this server)"
	}
	return "the kind of storage must be \"s3\" (S3 or S3-compatible object storage) or \"sftp\" (an SFTP server)"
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

func (c Settings) validateS3(sec Secrets) string {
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
			if !Loopback(u.Hostname()) {
				return "the endpoint must use https (http only on this machine, for testing)"
			}
		default:
			return "the endpoint must use https"
		}
	}
	return ""
}

func (c Settings) validateSFTP(sec Secrets) string {
	switch {
	case c.Addr == "":
		return "enter the server's address, such as storage.example.com or storage.example.com:23"
	case c.User == "":
		return "enter the user name"
	case sec.Password == "" && sec.PrivateKey == "":
		return "enter a password or a private key"
	case len(c.HostKeys) == 0:
		return "enter the server's public key, as ssh-keyscan prints it, so OwnCMS only talks to that server"
	case len(c.HostKeys) > MaxHostKeys:
		return fmt.Sprintf("at most %d public keys of the server", MaxHostKeys)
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

// Loopback reports whether host names this machine.
func Loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// SameS3 tells whether next signs in to the same storage as old, so old's
// secret key may stay. A saved secret never goes somewhere new.
func SameS3(next, old Settings) bool {
	return next.Endpoint == old.Endpoint && next.Region == old.Region && next.Bucket == old.Bucket && next.AccessKeyID == old.AccessKeyID
}

// SameSFTP tells whether next signs in to the same server, as the same
// user, as old, so old's password or key may stay.
func SameSFTP(next, old Settings) bool {
	return next.Addr == old.Addr && next.User == old.User && next.Root == old.Root && slices.Equal(next.HostKeys, old.HostKeys)
}

// Store is an opened place; Close ends its connection. Local and SFTP
// stores also implement depot.TempCleaner (see RemoveTemp).
type Store interface {
	depot.Store
	io.Closer
}

// NopCloser makes a Store of a depot.Store without a connection.
type NopCloser struct{ depot.Store }

// Close does nothing.
func (NopCloser) Close() error { return nil }

// Open opens a place (SFTP connects and checks the host key; S3 is only
// contacted by the first request; a folder must exist).
func Open(ctx context.Context, c Settings, sec Secrets) (Store, error) {
	switch c.Kind {
	case S3:
		st, err := s3.New(s3.Config{Endpoint: c.Endpoint, Region: c.Region, Bucket: c.Bucket, Prefix: c.Prefix,
			PathStyle: c.PathStyle, AccessKeyID: c.AccessKeyID, SecretAccessKey: sec.SecretAccessKey})
		if err != nil {
			return nil, err
		}
		return NopCloser{st}, nil
	case SFTP:
		var key []byte
		if sec.PrivateKey != "" {
			key = []byte(sec.PrivateKey)
		}
		return sftp.New(ctx, sftp.Config{Addr: c.Addr, User: c.User, Password: sec.Password, PrivateKey: key,
			PrivateKeyPassphrase: sec.PrivateKeyPassphrase, HostKeys: slices.Clone(c.HostKeys), Root: c.Root})
	case Local:
		if c.Dir == "" {
			return nil, errors.New("no folder given")
		}
		return local.New(c.Dir)
	}
	return nil, errors.New("unknown kind of place")
}

// Probe checks that a place can be written, read and cleaned up, with a
// small blob named name that it removes again.
func Probe(ctx context.Context, st depot.Store, name string, body []byte) error {
	if err := st.Put(ctx, name, strings.NewReader(string(body)), int64(len(body)), nil); err != nil {
		return fmt.Errorf("writing failed: %w", err)
	}
	rc, err := st.Get(ctx, name)
	if err != nil {
		return fmt.Errorf("reading failed: %w", err)
	}
	got, err := io.ReadAll(io.LimitReader(rc, int64(len(body))+1))
	rc.Close()
	if err != nil || string(got) != string(body) {
		return errors.New("what was written came back different")
	}
	if err := st.Delete(ctx, name); err != nil {
		return fmt.Errorf("deleting failed: %w", err)
	}
	return nil
}

// RemoveTemp deletes temporary files that uploads cut off by a crash left
// on the place more than a day ago, if the store keeps such files (local,
// SFTP); it returns how many it deleted.
func RemoveTemp(ctx context.Context, s depot.Store) (int, error) {
	tc, ok := s.(depot.TempCleaner)
	if !ok {
		return 0, nil
	}
	return tc.RemoveTemp(ctx, 24*time.Hour)
}

// Describe names a place without secrets, for the activity log and the
// server log.
func (c Settings) Describe() string {
	switch c.Kind {
	case S3:
		where := c.Bucket
		if c.Prefix != "" {
			where += "/" + c.Prefix
		}
		endpoint := c.Endpoint
		if endpoint == "" {
			endpoint = "Amazon S3 " + c.Region
		}
		return fmt.Sprintf("S3 bucket %s at %s", where, endpoint)
	case SFTP:
		root := c.Root
		if root == "" {
			root = "the home folder"
		}
		return fmt.Sprintf("SFTP %s@%s in %s", c.User, c.Addr, root)
	case Local:
		if c.Dir != "" {
			return "the folder " + c.Dir
		}
	}
	return "the data directory"
}
