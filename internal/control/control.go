// Package control is the single place where OwnCMS's operations are
// defined, including who may do what. The HTTP API (internal/api) and the
// endpoint for AI programs (internal/mcp) only authenticate and translate
// to and from it, so a person in the browser and an AI program with their
// access token can do exactly the same, checked in the same place.
package control

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"slices"
	"time"

	"github.com/ownlabs-dev/depot"
	"github.com/ownlabs-dev/panzerschrank"
	"github.com/ownlabs-dev/sesam/v2"
	"github.com/ownlabs-dev/sesam/v2/plugins/password"
	"github.com/ownlabs-dev/sesam/v2/plugins/twofactor"

	"github.com/ownlabs-dev/owncms/internal/store"
	"github.com/ownlabs-dev/owncms/internal/updates"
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
	// WebhooksAllowPrivate lets webhooks call addresses that are not on
	// the public internet (loopback, the local network) and plain http.
	// Only for trying webhooks out locally and for tests.
	WebhooksAllowPrivate bool
	// DataDir is the data directory that backups hold ("": backups cannot
	// run, only be set up; tests).
	DataDir string
	// Releases looks up OwnCMS's releases (updates.NewClient()); nil
	// never looks (tests, the command line).
	Releases updates.Source
	// UpdatesDir is the volume shared with the update container
	// (-updates-dir); "" means there is none.
	UpdatesDir string
	// UpdateCheckOff turns looking for new versions off for good
	// (-update-check=false).
	UpdateCheckOff bool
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
	// hooks is the state of sending webhooks (webhooks.go).
	hooks *hooks
	// backups are the places for backups and the backup under way
	// (backups.go, backuprun.go).
	backups *backups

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

	// releases, updatesDir, updateCheckOff, updates and deployHookClient:
	// updates.go.
	releases         updates.Source
	updatesDir       string
	updateCheckOff   bool
	updates          updateState
	deployHookClient *http.Client
}

// New returns a Service.
func New(ctx context.Context, cfg Config) (*Service, error) {
	s := &Service{store: cfg.Store, secrets: cfg.Secrets, now: cfg.Now, version: cfg.Version,
		media: cfg.Media, tempDir: cfg.TempDir, maxUpload: cfg.MaxUpload, fetchAddrOK: publicAddr, renders: newRenders(),
		stores: &storeCache{open: map[string]cachedStore{}}, openStorage: openStorage,
		hooks:    &hooks{wake: make(chan struct{}, 1), private: cfg.WebhooksAllowPrivate},
		backups:  newBackups(cfg.DataDir),
		releases: cfg.Releases, updatesDir: cfg.UpdatesDir, updateCheckOff: cfg.UpdateCheckOff, deployHookClient: newDeployHookClient()}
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
	if err := s.buildSearchIndex(ctx); err != nil {
		return nil, fmt.Errorf("build the search index: %w", err)
	}
	return s, nil
}

// Version is the version OwnCMS was built as.
func (s *Service) Version() string { return s.version }

// WebhooksAllowPrivate tells whether webhooks may call addresses on this
// machine and the local network (-webhooks-allow-private), so the web
// interface can say which addresses are called.
func (s *Service) WebhooksAllowPrivate() bool { return s.hooks.private }

// Run does the background work until ctx ends: removing ended sessions,
// emptying the bin of entries, sending webhooks, the backups that are due
// and looking for new versions.
func (s *Service) Run(ctx context.Context) {
	defer s.stores.close()
	go s.runBinCleanup(ctx)
	go s.runWebhooks(ctx)
	go s.runUpdateChecks(ctx)
	backupsDone := make(chan struct{})
	go func() {
		defer close(backupsDone)
		s.runBackups(ctx)
	}()
	s.runSessionCleanup(ctx)
	<-backupsDone
}

// record writes an entry of the activity log; failures are logged only.
func (s *Service) record(ctx context.Context, a Actor, action, target, detail string) {
	s.recordAbout(ctx, a, action, "", "", target, detail)
}

// recordAbout writes an entry about a thing with a page of its own (kind is
// one of store.Target…, id its id), so the log can point to it while it
// exists.
func (s *Service) recordAbout(ctx context.Context, a Actor, action, kind, id, target, detail string) {
	err := s.store.AddActivity(context.WithoutCancel(ctx), store.Activity{Actor: a.label(), Action: action, Target: target, Detail: detail, TargetKind: kind, TargetID: id})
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
	// TargetKind says what Target is ("token", "user", "site" or
	// "storage") while it still exists and the reader may see it; empty
	// when it is gone, when it has no page, and for entries written before
	// OwnCMS kept track of it.
	TargetKind string `json:"target_kind,omitempty"`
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
	exists, err := s.existingTargets(ctx, a, list)
	if err != nil {
		return nil, err
	}
	out := make([]Activity, len(list))
	for i, e := range list {
		out[i] = Activity{At: e.At, Actor: e.Actor, Action: e.Action, Target: e.Target, Detail: e.Detail}
		if e.TargetKind != "" && exists[e.TargetKind][e.TargetID] {
			out[i].TargetKind = e.TargetKind
		}
	}
	return out, nil
}

// existingTargets says, per kind and id, which of the things the entries
// name still exist for the reader: one query per kind, however many entries.
// Access tokens count only when they are the reader's own, since nobody sees
// another person's tokens; the data directory always exists.
func (s *Service) existingTargets(ctx context.Context, a Actor, list []store.Activity) (map[string]map[string]bool, error) {
	ids := map[string][]string{}
	for _, e := range list {
		if e.TargetKind != "" && e.TargetID != "" {
			ids[e.TargetKind] = append(ids[e.TargetKind], e.TargetID)
		}
	}
	exists := map[string]map[string]bool{}
	for kind, some := range ids {
		var found map[string]bool
		var err error
		if kind == store.TargetToken {
			found, err = s.ownTokens(ctx, a)
		} else {
			found, err = s.store.ExistingTargets(ctx, kind, slices.Compact(slices.Sorted(slices.Values(some))))
		}
		if err != nil {
			return nil, storeError(err)
		}
		exists[kind] = found
	}
	if exists[store.TargetStorage] != nil {
		exists[store.TargetStorage][LocalStorageID] = true
	}
	return exists, nil
}

func (s *Service) ownTokens(ctx context.Context, a Actor) (map[string]bool, error) {
	found := map[string]bool{}
	if a.UserID == "" {
		return found, nil
	}
	list, err := s.store.Tokens(ctx, a.UserID)
	for _, t := range list {
		found[t.ID] = true
	}
	return found, err
}
