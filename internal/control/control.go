// Package control is the single place where OwnCMS's operations are
// defined, including who may do what. The HTTP API (internal/api) and the
// endpoint for AI programs (internal/mcp) only authenticate and translate
// to and from it, so a person in the browser and an AI program with their
// access token can do exactly the same, checked in the same place.
package control

import (
	"context"
	"log/slog"
	"net/netip"
	"time"

	"github.com/ownlabs-dev/depot"
	"github.com/ownlabs-dev/panzerschrank"
	"github.com/ownlabs-dev/sesam/v2"
	"github.com/ownlabs-dev/sesam/v2/plugins/password"
	"github.com/ownlabs-dev/sesam/v2/plugins/twofactor"

	"github.com/ownlabs-dev/owncms/internal/store"
)

// Config is what New needs.
type Config struct {
	Store *store.Store
	// Secrets seals secrets kept in the database (<data>/secret.key); nil
	// in tests that keep none.
	Secrets *panzerschrank.Box
	// Now is the clock; nil means time.Now.
	Now func() time.Time
	// Version is the version the binary was built as (main.version); ""
	// means "dev".
	Version string
	// Media keeps the content of media; nil refuses uploads.
	Media depot.Store
	// TempDir holds uploads while they are checked ("" is the system's).
	TempDir string
	// MaxUpload is the largest file in bytes (0: DefaultMaxUpload).
	MaxUpload int64
}

// Service owns every operation of OwnCMS.
type Service struct {
	store   *store.Store
	secrets *panzerschrank.Box

	// media, tempDir and maxUpload: see Config. fetchAddrOK decides which
	// addresses media may be fetched from (publicAddr; tests allow their
	// own server).
	media       depot.Store
	tempDir     string
	maxUpload   int64
	fetchAddrOK func(netip.Addr) bool
	renders     *renders
	stores      *storeCache
	// openStorage opens a storage (openStorage; tests open a directory).
	openStorage func(context.Context, StorageSettings, StorageSecrets) (openedStore, error)
	now         func() time.Time
	version     string

	// signin holds the setup code and the slots for password checks
	// (auth.go); auth and pw are sesam and its password plugin, which keep
	// the sign-in (signin.go).
	signin signin
	auth   *sesam.Auth
	pw     *password.Plugin
	// tf is sesam's two-factor plugin (twofactor.go); it cannot be set up
	// when twoFactorSetupOff (no secret key, the command line).
	tf                *twofactor.Plugin
	twoFactorSetupOff bool
}

// New returns a Service.
func New(ctx context.Context, cfg Config) (*Service, error) {
	s := &Service{store: cfg.Store, secrets: cfg.Secrets, now: cfg.Now, version: cfg.Version,
		media: cfg.Media, tempDir: cfg.TempDir, maxUpload: cfg.MaxUpload, fetchAddrOK: publicAddr, renders: newRenders(),
		stores: &storeCache{open: map[string]cachedStore{}}, openStorage: openStorage}
	if s.maxUpload <= 0 {
		s.maxUpload = DefaultMaxUpload
	}
	if s.version == "" {
		s.version = "dev"
	}
	if s.now == nil {
		s.now = time.Now
	}
	if err := s.initSignIn(ctx); err != nil {
		return nil, err
	}
	return s, nil
}

// Version is the version OwnCMS was built as.
func (s *Service) Version() string { return s.version }

// Run does the background work until ctx ends: removing ended sessions
// and emptying the bin of entries.
func (s *Service) Run(ctx context.Context) {
	defer s.stores.close()
	go s.runBinCleanup(ctx)
	s.runSessionCleanup(ctx)
}

// record writes an entry of the activity log; failures are logged only.
func (s *Service) record(ctx context.Context, a Actor, action, target, detail string) {
	err := s.store.AddActivity(context.WithoutCancel(ctx), store.Activity{Actor: a.label(), Action: action, Target: target, Detail: detail})
	if err != nil {
		slog.Error("could not write the activity log", "action", action, "err", err)
	}
}

// Activity is one entry of the activity log.
type Activity struct {
	At     time.Time `json:"at"`
	Actor  string    `json:"actor"`
	Action string    `json:"action"`
	Target string    `json:"target"`
	Detail string    `json:"detail"`
}

// Activities returns the newest entries of the activity log first.
func (s *Service) Activities(ctx context.Context, a Actor, limit int) ([]Activity, error) {
	// The log names every site, so only admins of all sites read it.
	if err := needInstanceRead(a); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	list, err := s.store.Activities(ctx, limit)
	if err != nil {
		return nil, storeError(err)
	}
	out := make([]Activity, len(list))
	for i, e := range list {
		out[i] = Activity{At: e.At, Actor: e.Actor, Action: e.Action, Target: e.Target, Detail: e.Detail}
	}
	return out, nil
}
