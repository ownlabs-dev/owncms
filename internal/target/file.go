package target

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// The settings file of the command line (owncms backup, owncms restore),
// as in OwnMail (backup-target.json there): the settings and secrets of
// one place in JSON, with the same field names as OwnMail's, so a file
// written for one works for the other:
//
//	{"type": "s3", "endpoint": "https://fsn1.your-objectstorage.com",
//	 "region": "fsn1", "bucket": "my-backups", "prefix": "cms",
//	 "access_key_id": "…", "secret_access_key": "…"}
//
//	{"type": "sftp", "addr": "u12345.your-storagebox.de:23", "user": "u12345",
//	 "password": "…", "host_keys": ["ssh-ed25519 AAAA…"], "root": "owncms"}
//
//	{"type": "local", "dir": "/mnt/backup/owncms"}
//
// An SFTP private key is given as private_key_file. Unknown fields are
// refused. Every field but host_keys and private_key_file can be set in
// the environment as OWNCMS_BACKUP_<FIELD>, over the file.

// DefaultFile is where the command line looks for the settings, relative
// to the data directory.
const DefaultFile = "backup-target.json"

// EnvPrefix starts the environment variables ApplyEnv reads.
const EnvPrefix = "OWNCMS_BACKUP_"

// Limits on what Parse accepts.
const (
	maxFileSize    = 256 << 10
	maxKeyFileSize = 64 << 10
)

// fileJSON is the form of the file.
type fileJSON struct {
	Type                 string   `json:"type"`
	Endpoint             string   `json:"endpoint,omitempty"`
	Region               string   `json:"region,omitempty"`
	Bucket               string   `json:"bucket,omitempty"`
	Prefix               string   `json:"prefix,omitempty"`
	PathStyle            bool     `json:"path_style,omitempty"`
	AccessKeyID          string   `json:"access_key_id,omitempty"`
	SecretAccessKey      string   `json:"secret_access_key,omitempty"`
	Addr                 string   `json:"addr,omitempty"`
	User                 string   `json:"user,omitempty"`
	Password             string   `json:"password,omitempty"`
	PrivateKeyFile       string   `json:"private_key_file,omitempty"`
	PrivateKeyPassphrase string   `json:"private_key_passphrase,omitempty"`
	HostKeys             []string `json:"host_keys,omitempty"`
	Root                 string   `json:"root,omitempty"`
	Dir                  string   `json:"dir,omitempty"`
}

// Config is a place read from a settings file: its settings and secrets.
// String leaves the secrets out.
type Config struct {
	Settings Settings
	Secrets  Secrets
}

// String describes the place without secrets.
func (c Config) String() string { return c.Settings.Describe() }

// GoString keeps secrets out of %#v.
func (c Config) GoString() string { return "target.Config{" + c.String() + "}" }

// Validate checks the settings, a folder on this machine included.
func (c Config) Validate() error {
	if msg := c.Settings.Validate(c.Secrets, true); msg != "" {
		return errors.New("backup target: " + msg)
	}
	return nil
}

// Parse reads a settings file. private_key_file is read with readFile
// (nil: not allowed). The result is cleaned, not validated. Errors never
// quote the file.
func Parse(r io.Reader, readFile func(name string) ([]byte, error)) (Config, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxFileSize+1))
	if err != nil {
		return Config{}, fmt.Errorf("backup target: %w", err)
	}
	if len(data) > maxFileSize {
		return Config{}, errors.New("backup target: the settings are too long")
	}
	var f fileJSON
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return Config{}, fmt.Errorf("backup target: %s", jsonProblem(err))
	}
	if dec.More() {
		return Config{}, errors.New("backup target: unexpected data after the settings")
	}
	if len(f.HostKeys) > MaxHostKeys {
		return Config{}, errors.New("backup target: too many host_keys")
	}
	c := Config{
		Settings: Settings{Kind: f.Type, Endpoint: f.Endpoint, Region: f.Region, Bucket: f.Bucket, Prefix: f.Prefix,
			PathStyle: f.PathStyle, AccessKeyID: f.AccessKeyID, Addr: f.Addr, User: f.User, HostKeys: f.HostKeys,
			Root: f.Root, Dir: f.Dir},
		Secrets: Secrets{SecretAccessKey: f.SecretAccessKey, Password: f.Password, PrivateKeyPassphrase: f.PrivateKeyPassphrase},
	}
	if f.PrivateKeyFile != "" {
		if readFile == nil {
			return Config{}, errors.New("backup target: private_key_file is not allowed here")
		}
		key, err := readFile(f.PrivateKeyFile)
		if err != nil {
			return Config{}, fmt.Errorf("backup target: private_key_file: %w", err)
		}
		c.Secrets.PrivateKey = string(key)
	}
	c.Settings = c.Settings.Clean()
	return c, nil
}

// jsonProblem describes a decoding error without quoting the input (a
// value pasted at the wrong place must not end up in a log).
func jsonProblem(err error) string {
	var syn *json.SyntaxError
	var typ *json.UnmarshalTypeError
	switch {
	case errors.As(err, &syn):
		return fmt.Sprintf("not valid JSON (at byte %d)", syn.Offset)
	case errors.As(err, &typ):
		return fmt.Sprintf("%s has the wrong type (want %s)", typ.Field, typ.Type)
	case strings.HasPrefix(err.Error(), "json: unknown field"):
		return "unknown setting (a typo?)"
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return "the settings are empty or cut off"
	}
	return "not valid settings"
}

// envKeys are the fields ApplyEnv reads (host keys and the private key
// come only from the file); secretKeys those that hold secrets.
var (
	envKeys = []string{"type", "endpoint", "region", "bucket", "prefix", "path_style", "access_key_id",
		"secret_access_key", "addr", "user", "password", "private_key_passphrase", "root", "dir"}
	secretKeys = map[string]bool{"secret_access_key": true, "password": true, "private_key_passphrase": true}
)

func (c *Config) set(k, v string) error {
	s, sec := &c.Settings, &c.Secrets
	switch k {
	case "type":
		s.Kind = v
	case "endpoint":
		s.Endpoint = v
	case "region":
		s.Region = v
	case "bucket":
		s.Bucket = v
	case "prefix":
		s.Prefix = v
	case "path_style":
		b, err := strconv.ParseBool(v)
		if err != nil {
			return errors.New("path_style must be true or false")
		}
		s.PathStyle = b
	case "access_key_id":
		s.AccessKeyID = v
	case "secret_access_key":
		sec.SecretAccessKey = v
	case "addr":
		s.Addr = v
	case "user":
		s.User = v
	case "password":
		sec.Password = v
	case "private_key_passphrase":
		sec.PrivateKeyPassphrase = v
	case "root":
		s.Root = v
	case "dir":
		s.Dir = v
	default:
		return errors.New("unknown setting")
	}
	return nil
}

// ApplyEnv sets every setting for which getenv returns a value for
// EnvPrefix plus the field in upper case (OWNCMS_BACKUP_SECRET_ACCESS_KEY,
// …), over what the file said. Values are trimmed, except secrets.
func (c *Config) ApplyEnv(getenv func(string) string) error {
	for _, k := range envKeys {
		name := EnvPrefix + strings.ToUpper(k)
		v := getenv(name)
		if !secretKeys[k] {
			v = strings.TrimSpace(v)
		}
		if v != "" {
			if err := c.set(k, v); err != nil {
				return fmt.Errorf("backup target: %s: %w", name, err)
			}
		}
	}
	c.Settings = c.Settings.Clean()
	return nil
}

// Load reads the settings file at path, which must belong to the user
// running this (or root) and must not be readable by others (mode 0600),
// since it holds credentials. A private_key_file must be protected the
// same way.
func Load(path string) (Config, error) {
	data, err := readPrivateFile(path, maxFileSize)
	if err != nil {
		return Config{}, err
	}
	return Parse(bytes.NewReader(data), func(name string) ([]byte, error) {
		if !filepath.IsAbs(name) {
			name = filepath.Join(filepath.Dir(path), name)
		}
		return readPrivateFile(name, maxKeyFileSize)
	})
}

// readPrivateFile reads a regular file that only its owner (us or root)
// can read.
func readPrivateFile(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	if fi.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("%s holds credentials and must not be readable by others (chmod 600 %s)", path, path)
	}
	if err := checkOwner(fi); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s is too large", path)
	}
	return data, nil
}
