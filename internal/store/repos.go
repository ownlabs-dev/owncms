package store

import (
	"errors"
	"time"

	"github.com/ownlabs-dev/ablage"
	"github.com/ownlabs-dev/sesam/v2"
)

// The rows as stored. A change to a row struct is a change of the schema:
// ablage only adds tables, fields and indexes, so fields are never renamed
// or retyped. Times are whole seconds (see Store.now); a time.Time that is
// not a pointer and is zero means "never".

// userRow is a person who signs in to the administration. Email is unique,
// kept lowercased. How they sign in (password hash, sessions, attempt
// counters) lives in sesam's auth_* tables in the same database;
// AuthUserID points at their sesam user. While a user points at it, the
// sesam user cannot be deleted (restrict): the user goes first.
type userRow struct {
	ID         string
	Email      string `db:",unique"`
	AuthUserID string `db:",ref=auth_users,unique"`
	// Role is "admin" (sites, content types, people, everything) or
	// "editor" (entries and media).
	Role      string
	CreatedAt time.Time
	// PasswordAt is when the password was last set.
	PasswordAt time.Time
	// SitesOnly: the user works only on the sites in user_sites; false,
	// the default, on all of them.
	SitesOnly bool
	// PasswordChange: the password was set by an admin and must be
	// changed at the next sign-in before anything else.
	PasswordChange bool
}

// siteRow is a website whose content OwnCMS keeps. Key is unique and
// names it in addresses. Languages are language tags, DefaultLanguage one
// of them. Version guards against two changes overwriting each other.
type siteRow struct {
	ID              string
	Version         int64  `db:",version"`
	Key             string `db:",unique"`
	Name            string
	Languages       []string
	DefaultLanguage string
	Public          bool
	CreatedAt       time.Time
	UpdatedAt       time.Time
	// KeepRevisions is how many revisions of each entry are kept; 0 keeps
	// all of them.
	KeepRevisions int
}

// contentTypeRow is a content type of a site. Key is unique per site and
// never changes (AI programs' tools are named after it). Schema is the
// JSON of internal/schema.Schema, checked by internal/control.
type contentTypeRow struct {
	ID          string
	Version     int64  `db:",version"`
	SiteID      string `db:",ref=sites,cascade"`
	Key         string
	Name        string
	Description string
	Schema      string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// entryRow is an entry of a content type. Draft holds the values being
// worked on, Published the values visitors read (nil: not published), both
// as JSON of the values internal/schema checks. Slug is unique per content
// type among entries that are not deleted. DeletedAt puts it in the bin
// (soft delete); Archived hides it from lists without deleting it.
// CreatedBy and UpdatedBy name the actor as the activity log does.
type entryRow struct {
	ID          string
	Version     int64  `db:",version"`
	SiteID      string `db:",ref=sites,cascade,index"`
	TypeID      string `db:",ref=content_types,cascade"`
	Slug        string
	Draft       string
	Published   *string
	Archived    bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
	PublishedAt *time.Time
	CreatedBy   string
	UpdatedBy   string
	DeletedAt   *time.Time `db:",deleted"`
}

// revisionRow is the complete state of an entry after one change: its
// slug, draft and published values (JSON, Published nil while it was not
// published), whether it was archived, what was done (Action), by whom and
// why. Number counts the revisions of an entry from 1. Revisions go with
// their entry.
type revisionRow struct {
	ID        string
	EntryID   string `db:",ref=entries,cascade"`
	Number    int64
	Action    string
	Reason    string
	By        string
	At        time.Time
	Slug      string
	Draft     string
	Published *string
	Archived  bool
}

// userSiteRow is a site a user with SitesOnly works on. It goes with the
// user and with the site.
type userSiteRow struct {
	ID     string
	UserID string `db:",ref=users,cascade"`
	SiteID string `db:",ref=sites,cascade,index"`
}

// tokenRow is an access token of a user for AI programs and scripts (the
// administration API and its MCP endpoint). Hash is the hex SHA-256 of the
// token, so the database never holds a usable one. Access is "read" or
// "write"; ExpiresAt nil means it never expires.
type tokenRow struct {
	ID         string
	UserID     string `db:",ref=users,cascade,index"`
	Name       string
	Hash       string `db:",unique"`
	Access     string
	CreatedAt  time.Time
	LastUsedAt *time.Time
	ExpiresAt  *time.Time
}

// contentKeyRow is a key a website uses to read a site's content through
// the read API (/content/...): Kind "read" reads what is published (needed
// when the site is not public), "preview" also the drafts. Hash is the hex
// SHA-256 of the key; the key itself is never stored. CreatedBy names the
// actor as the activity log does. It goes with its site.
type contentKeyRow struct {
	ID         string
	SiteID     string `db:",ref=sites,cascade,index"`
	Name       string
	Kind       string
	Hash       string `db:",unique"`
	CreatedAt  time.Time
	CreatedBy  string
	LastUsedAt *time.Time
}

// mediumRow is an image or file of a site. Name is the file name it is
// delivered under, Type its media type as found in its content, Size in
// bytes, Width and Height for images (0 when unknown). Hash is the hex
// SHA-256 of the content, Blob the name of the content in the media
// storage (depot). Alt is the JSON of the alternative text per language.
// CreatedBy and UpdatedBy name the actor as the activity log does. It goes
// with its site; the blob is removed by internal/control.
type mediumRow struct {
	ID        string
	Version   int64  `db:",version"`
	SiteID    string `db:",ref=sites,cascade,index"`
	Name      string
	Type      string
	Size      int64
	Width     int
	Height    int
	Hash      string
	Blob      string
	Alt       string
	CreatedAt time.Time
	UpdatedAt time.Time
	CreatedBy string
	UpdatedBy string
	// Storage is the id of the storage the content is in; "" is the data
	// directory.
	Storage string
}

// storageRow is a place media are kept besides the data directory: S3 or
// S3-compatible object storage, or an SFTP server. Settings is the JSON of
// what is not secret, Secret the sealed JSON of the keys and passwords
// (panzerschrank, purpose "owncms:storage:<id>"). Current: new media go
// here (at most one row; none means the data directory).
type storageRow struct {
	ID        string
	Version   int64 `db:",version"`
	Name      string
	Kind      string
	Settings  string
	Secret    string
	Current   bool
	CreatedAt time.Time
	UpdatedAt time.Time
	CreatedBy string
	UpdatedBy string
}

// searchDocRow is what search finds an entry by in one language, for its
// draft (Published false) or its published values: Title and Body are the
// words of its title and of its other text, as SearchTerms makes them
// (lowercase, without accents, separated by spaces). Only entries that
// are neither archived nor in the bin have rows. Num is a random number
// that is unique, the key of the row in SQLite's full-text index. On
// Postgres the table has a column of its own besides these, doc, the
// tsvector of Title and Body (see search.go). Rows go with their entry.
type searchDocRow struct {
	ID        string
	EntryID   string `db:",ref=entries,cascade,index"`
	SiteID    string `db:",index"`
	TypeID    string
	Lang      string
	Published bool
	Title     string
	Body      string
	Num       int64 `db:",unique"`
}

// webhookRow is an address of a site that is called when its content
// changes. Events are the events it wants (entry.publish, …), Types the
// keys of the content types it wants ([]: all). Secret is the sealed
// signing secret (panzerschrank, purpose "owncms:webhook:<id>"). It goes
// with its site.
type webhookRow struct {
	ID        string
	Version   int64  `db:",version"`
	SiteID    string `db:",ref=sites,cascade,index"`
	Name      string
	URL       string
	Events    []string
	Types     []string
	Enabled   bool
	Secret    string
	CreatedAt time.Time
	UpdatedAt time.Time
	CreatedBy string
	UpdatedBy string
	// Headers are the extra headers sent with every delivery, as sealed
	// JSON (purpose "owncms:webhook-headers:<id>"); "" when there are none.
	Headers string
}

// webhookDeliveryRow is one event sent (or to be sent) to a webhook.
// Payload is the JSON body; EventID is the same for every webhook the event
// went to. NextAt is when the next attempt is due (nil: none, it was
// delivered or given up); State "pending", "delivered" or "failed".
// StatusCode, Response (shortened), DurationMS and Error describe the last
// attempt. It goes with its webhook.
type webhookDeliveryRow struct {
	ID         string
	WebhookID  string `db:",ref=webhooks,cascade"`
	EventID    string
	Event      string
	Payload    string
	State      string
	Attempts   int
	NextAt     *time.Time
	LastAt     *time.Time
	StatusCode int
	Response   string
	DurationMS int64
	Error      string
	CreatedAt  time.Time
}

// backupTargetRow is a place backups go to (internal/control,
// backups.go): S3, SFTP or a folder on this server. Settings is the JSON
// of what is not secret, Secret the sealed JSON of the rest (panzerschrank,
// purpose "owncms:backup-target:<id>"). RepositoryID is the id of the
// backups there (fixed when it was set up). Schedule holds the daily times
// ("03:00 15:30", server time; "" only on demand), Keep* the retention.
// DueFrom: scheduled times at or before it are done.
type backupTargetRow struct {
	ID           string
	Name         string `db:",unique"`
	Kind         string
	Settings     string
	Secret       string
	RepositoryID string
	Schedule     string
	KeepLast     int
	KeepDaily    int
	KeepWeekly   int
	KeepMonthly  int
	DueFrom      *time.Time
	CreatedBy    string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// backupRunRow is one backup to a target. Trigger is "schedule" or
// "manual", Status "succeeded" or "failed"; Error says what went wrong in
// words for people (the technical text only goes to the server log).
// Skipped counts the files left out, SkippedPaths and SkippedReasons name
// the first few; Parts are the sizes of the parts. It goes with its
// target; the newest runs of each target are kept.
type backupRunRow struct {
	ID             string
	TargetID       string `db:",ref=backup_targets,cascade,index"`
	Trigger        string
	Status         string
	StartedAt      time.Time
	FinishedAt     time.Time
	SnapshotID     string
	Files          int64
	Bytes          int64
	NewBytes       int64
	Uploaded       int64
	Pruned         int
	Error          string
	Skipped        int64
	SkippedPaths   []string
	SkippedReasons []string
	Parts          []BackupRunPart
}

// backupKeyRow is the recovery key of the backup targets (one row, id
// "recovery"), sealed (purpose "owncms:backup:recovery-key"). Confirmed is
// set once an admin said it is kept safe; until then it is handed out.
type backupKeyRow struct {
	ID        string
	Sealed    string
	Confirmed bool
	CreatedAt time.Time
}

// activityRow: Seq numbers the entries in the order they were written.
// TargetKind and TargetID name the thing the entry is about by its id (see
// the Target… kinds in activity.go); entries written before they existed,
// and entries about things without a page, leave them empty.
type activityRow struct {
	ID         string
	Seq        int64 `db:",unique"`
	At         time.Time
	Actor      string
	Action     string
	Target     string
	Detail     string
	TargetKind string
	TargetID   string
}

// updateSettingsRow is how OwnCMS updates itself: one row, id "updates"
// (internal/control/updates.go). CheckOff: looking for new versions is
// turned off. Method is "container", "hook", "manual" or "" (the
// default). HookToken is sealed (panzerschrank, purpose
// "owncms:update-hook-token"), base64. Last is the JSON of the last update
// started with the deploy hook, Latest the JSON of the last answer of the
// release list, kept across restarts.
type updateSettingsRow struct {
	ID        string
	CheckOff  bool
	Method    string
	HookURL   string
	HookToken string
	Last      string
	Latest    string
}

type repos struct {
	users     *ablage.Repository[userRow]
	tokens    *ablage.Repository[tokenRow]
	activity  *ablage.Repository[activityRow]
	sites     *ablage.Repository[siteRow]
	userSites *ablage.Repository[userSiteRow]
	types     *ablage.Repository[contentTypeRow]
	entries   *ablage.Repository[entryRow]
	revisions *ablage.Repository[revisionRow]
	keys      *ablage.Repository[contentKeyRow]
	media     *ablage.Repository[mediumRow]
	storages  *ablage.Repository[storageRow]
	search    *ablage.Repository[searchDocRow]
	webhooks  *ablage.Repository[webhookRow]
	hookSends *ablage.Repository[webhookDeliveryRow]

	backupTargets *ablage.Repository[backupTargetRow]
	backupRuns    *ablage.Repository[backupRunRow]
	backupKeys    *ablage.Repository[backupKeyRow]
	updates       *ablage.Repository[updateSettingsRow]
}

func newRepos(st ablage.Store) (repos, error) {
	var r repos
	var errs []error
	add := func(err error) { errs = append(errs, err) }
	var err error
	// sesam's tables (auth_*) live in the same store: users reference
	// auth_users, and one Migrate covers both.
	add(declareSignIn(st))
	r.users, err = ablage.NewRepository[userRow](st, "users")
	add(err)
	r.tokens, err = ablage.NewRepository[tokenRow](st, "tokens")
	add(err)
	r.activity, err = ablage.NewRepository[activityRow](st, "activity")
	add(err)
	r.sites, err = ablage.NewRepository[siteRow](st, "sites")
	add(err)
	r.userSites, err = ablage.NewRepository[userSiteRow](st, "user_sites", ablage.WithUniqueIndex("user_id", "site_id"))
	add(err)
	r.types, err = ablage.NewRepository[contentTypeRow](st, "content_types", ablage.WithUniqueIndex("site_id", "key"))
	add(err)
	r.entries, err = ablage.NewRepository[entryRow](st, "entries", ablage.WithUniqueIndex("type_id", "slug"),
		ablage.WithIndex("type_id", "updated_at"))
	add(err)
	r.revisions, err = ablage.NewRepository[revisionRow](st, "revisions", ablage.WithUniqueIndex("entry_id", "number"))
	add(err)
	r.keys, err = ablage.NewRepository[contentKeyRow](st, "content_keys")
	add(err)
	r.media, err = ablage.NewRepository[mediumRow](st, "media", ablage.WithIndex("site_id", "created_at"), ablage.WithIndex("storage"))
	add(err)
	r.storages, err = ablage.NewRepository[storageRow](st, "storages")
	add(err)
	r.search, err = ablage.NewRepository[searchDocRow](st, "search_docs")
	add(err)
	r.webhooks, err = ablage.NewRepository[webhookRow](st, "webhooks")
	add(err)
	r.hookSends, err = ablage.NewRepository[webhookDeliveryRow](st, "webhook_deliveries",
		ablage.WithIndex("webhook_id", "created_at"), ablage.WithIndex("next_at"))
	add(err)
	r.backupTargets, err = ablage.NewRepository[backupTargetRow](st, "backup_targets")
	add(err)
	r.backupRuns, err = ablage.NewRepository[backupRunRow](st, "backup_runs", ablage.WithIndex("target_id", "finished_at"))
	add(err)
	r.backupKeys, err = ablage.NewRepository[backupKeyRow](st, "backup_keys")
	add(err)
	r.updates, err = ablage.NewRepository[updateSettingsRow](st, "update_settings")
	add(err)
	return r, errors.Join(errs...)
}

// with binds every repository to the transaction tx.
func (r repos) with(tx ablage.Store) repos {
	return repos{
		users:     r.users.With(tx),
		tokens:    r.tokens.With(tx),
		activity:  r.activity.With(tx),
		sites:     r.sites.With(tx),
		userSites: r.userSites.With(tx),
		types:     r.types.With(tx),
		entries:   r.entries.With(tx),
		revisions: r.revisions.With(tx),
		keys:      r.keys.With(tx),
		media:     r.media.With(tx),
		storages:  r.storages.With(tx),
		search:    r.search.With(tx),
		webhooks:  r.webhooks.With(tx),
		hookSends: r.hookSends.With(tx),

		backupTargets: r.backupTargets.With(tx),
		backupRuns:    r.backupRuns.With(tx),
		backupKeys:    r.backupKeys.With(tx),
		updates:       r.updates.With(tx),
	}
}

// declareSignIn declares sesam's tables (auth_users, auth_sessions,
// auth_accounts, auth_verifications, auth_rate_limits) on st, so they are
// created and migrated with OwnCMS's own and users can reference
// auth_users. internal/control sets up sesam with its full configuration on
// the same store; declaring the same tables again there changes nothing.
// sesam.New does not touch the database.
func declareSignIn(st ablage.Store) error {
	_, err := sesam.New(sesam.Config{Store: st, BaseURL: "http://localhost"})
	return err
}

// Ablage is the store OwnCMS's data lives in, for sesam (internal/control),
// which keeps its tables next to OwnCMS's.
func (s *Store) Ablage() ablage.Store { return s.st }
