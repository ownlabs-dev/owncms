package control

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ownlabs-dev/owncms/internal/store"
	"github.com/ownlabs-dev/owncms/internal/updates"
)

// Updates (copied from OwnMail and adapted): OwnCMS looks for a new
// release of ownlabs-dev/owncms every 6 hours (unless turned off, and
// never for a development build) and can move to it in one of three ways,
// chosen on the Updates page:
//
//	container  the update container of the Docker Compose setup
//	           (`owncms updater`, -updates-dir shared with it): a request
//	           file it acts on, a status file it reports in
//	hook       a deploy hook (Coolify's deploy webhook or similar): an
//	           address OwnCMS calls with an optional token; the platform
//	           pulls the image again
//	manual     a notice with instructions only
//
// Everything here concerns the whole instance and can restart it, so only
// administrators of all sites signed in with a password see or change it;
// access tokens never do.

// Update methods.
const (
	UpdateContainer = "container"
	UpdateHook      = "hook"
	UpdateManual    = "manual"
)

// updateHookTokenPurpose seals the deploy hook's token. Part of the stored
// format: never change it.
const updateHookTokenPurpose = "owncms:update-hook-token"

const (
	updateCheckEvery = 6 * time.Hour
	// updateFirstCheck: the first check after the start, so a restart loop
	// does not ask every few seconds.
	updateFirstCheck = time.Minute
	// manualCheckGap: "Check now" asks at most this often.
	manualCheckGap  = 30 * time.Second
	hookTimeout     = 15 * time.Second
	maxHookURL      = 2048
	maxHookToken    = 4096
	updateCheckTime = 20 * time.Second
	// updateUnderWay: how long a requested or running update counts as
	// under way; after it, a new one may be started (the update container
	// or the platform behind the deploy hook may have lost it).
	updateUnderWay = 15 * time.Minute
)

// updateState is the cached answer of the release list.
type updateState struct {
	mu        sync.Mutex
	latest    *updates.Release
	checkedAt time.Time
	checkErr  string
	lastAsk   time.Time
	// checking serializes checks; write serializes changes of the stored
	// settings.
	checking sync.Mutex
	write    sync.Mutex
}

// latestState is the last answer of the release list as stored.
type latestState struct {
	Release   *updates.Release `json:"release"`
	CheckedAt time.Time        `json:"checked_at"`
}

// ReleaseInfo is a release as the administration shows it.
type ReleaseInfo struct {
	Version     string    `json:"version"`
	Notes       string    `json:"notes"`
	URL         string    `json:"url"`
	PublishedAt time.Time `json:"published_at"`
}

// UpdateResult is how the last update went.
type UpdateResult struct {
	Version string `json:"version"`
	From    string `json:"from,omitempty"`
	// State: "requested" (handed to the update container or the deploy
	// hook, not done yet), "running", "done", "failed", "rolled_back".
	State      string     `json:"state"`
	Message    string     `json:"message"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	Method     string     `json:"method"`
}

// UpdateStateRequested: handed over, not started or not confirmed yet.
const UpdateStateRequested = "requested"

// UpdateInfo is everything the Updates page shows.
type UpdateInfo struct {
	Version     string `json:"version"`
	Development bool   `json:"development"`
	// CheckEnabled: looking for new versions is on. CheckLocked: turned off
	// when OwnCMS was started (-update-check=false).
	CheckEnabled bool         `json:"check_enabled"`
	CheckLocked  bool         `json:"check_locked"`
	CheckedAt    *time.Time   `json:"checked_at"`
	CheckError   string       `json:"check_error"`
	Latest       *ReleaseInfo `json:"latest"`
	// Available: Latest is newer than this version, which is a release.
	Available bool `json:"available"`
	// Method is how this server updates; Methods those that can be chosen.
	Method  string   `json:"method"`
	Methods []string `json:"methods"`
	// UpdaterSeen is the update container's last sign of life;
	// UpdaterRunning tells whether it is recent.
	UpdaterSeen    *time.Time `json:"updater_seen"`
	UpdaterRunning bool       `json:"updater_running"`
	HookURL        string     `json:"hook_url"`
	HookToken      bool       `json:"hook_token"`
	// Last is how the last update went; InProgress while one runs.
	Last       *UpdateResult `json:"last"`
	InProgress bool          `json:"in_progress"`
}

// UpdateSettingsChange changes how updates work; nil fields stay.
type UpdateSettingsChange struct {
	Check     *bool
	Method    *string
	HookURL   *string
	HookToken *string // "" removes it
}

func needUpdateAdmin(a Actor, what string) error {
	if err := needSession(a, what); err != nil {
		return err
	}
	return needInstanceAdmin(a)
}

// coded is an error with a code for programs (Error.Code).
func coded(kind Kind, code, msg string) *Error { return &Error{Kind: kind, Code: code, Msg: msg} }

func (s *Service) development() bool { return !updates.IsRelease(s.version) }

func (s *Service) checkEnabled(set store.UpdateSettings) bool {
	return !s.updateCheckOff && !set.CheckOff
}

// updateMethod is the chosen method, or the default: the update container
// when it is set up, else by hand.
func (s *Service) updateMethod(set store.UpdateSettings) string {
	switch v := set.Method; v {
	case UpdateContainer:
		if s.updatesDir != "" {
			return v
		}
	case UpdateHook, UpdateManual:
		return v
	}
	if s.updatesDir != "" {
		return UpdateContainer
	}
	return UpdateManual
}

func (s *Service) updateMethods() []string {
	if s.updatesDir != "" {
		return []string{UpdateContainer, UpdateHook, UpdateManual}
	}
	return []string{UpdateHook, UpdateManual}
}

// Updates returns the update state.
func (s *Service) Updates(ctx context.Context, a Actor) (UpdateInfo, error) {
	if err := needUpdateAdmin(a, "seeing updates"); err != nil {
		return UpdateInfo{}, err
	}
	set, err := s.store.UpdateSettings(ctx)
	if err != nil {
		return UpdateInfo{}, storeError(err)
	}
	return s.updateInfo(set), nil
}

// hookSite is the scheme and host of a deploy hook's address, without its
// path and query, where some platforms keep a secret. "" stays "".
func hookSite(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

func (s *Service) updateInfo(set store.UpdateSettings) UpdateInfo {
	v := UpdateInfo{
		Version:      s.version,
		Development:  s.development(),
		CheckEnabled: s.checkEnabled(set),
		CheckLocked:  s.updateCheckOff,
		Method:       s.updateMethod(set),
		Methods:      s.updateMethods(),
		HookURL:      set.HookURL,
		HookToken:    set.HookToken != "",
	}
	s.updates.mu.Lock()
	if s.updates.checkedAt.IsZero() && set.Latest != "" {
		// The answer from before the last restart.
		var st latestState
		if json.Unmarshal([]byte(set.Latest), &st) == nil && (st.Release == nil || updates.IsRelease(st.Release.Version)) {
			s.updates.latest, s.updates.checkedAt = st.Release, st.CheckedAt
		}
	}
	if !s.updates.checkedAt.IsZero() {
		at := s.updates.checkedAt
		v.CheckedAt = &at
	}
	v.CheckError = s.updates.checkErr
	if r := s.updates.latest; r != nil {
		v.Latest = &ReleaseInfo{Version: r.Version, Notes: r.Notes, URL: r.URL, PublishedAt: r.PublishedAt}
	}
	s.updates.mu.Unlock()
	v.Available = !v.Development && v.Latest != nil && updates.Compare(v.Latest.Version, s.version) > 0
	if dir := s.updatesDir; dir != "" {
		var hb updates.Heartbeat
		if err := updates.ReadFile(dir, updates.HeartbeatFile, &hb); err == nil && !hb.At.IsZero() {
			at := hb.At
			v.UpdaterSeen = &at
			v.UpdaterRunning = s.now().Sub(at) < updates.HeartbeatStale
		}
	}
	v.Last = s.lastUpdate(set)
	v.InProgress = s.underWay(v.Last)
	return v
}

func (s *Service) underWay(last *UpdateResult) bool {
	return last != nil && (last.State == UpdateStateRequested || last.State == updates.StateRunning) &&
		s.now().Sub(last.StartedAt) < updateUnderWay
}

// lastUpdate: the newer of the update container's report (or its pending
// request) and the last call of the deploy hook.
func (s *Service) lastUpdate(set store.UpdateSettings) *UpdateResult {
	var out *UpdateResult
	if dir := s.updatesDir; dir != "" {
		var req updates.Request
		if err := updates.ReadFile(dir, updates.RequestFile, &req); err == nil {
			var at time.Time
			if st, err := fileTime(dir, updates.RequestFile); err == nil {
				at = st
			}
			out = &UpdateResult{Version: req.Version, From: s.version, State: UpdateStateRequested, Method: UpdateContainer,
				Message: "Waiting for the update container to start the update.", StartedAt: at}
		} else {
			var st updates.Status
			if err := updates.ReadFile(dir, updates.StatusFile, &st); err == nil {
				out = &UpdateResult{Version: st.Version, From: st.From, State: st.State, Message: st.Message,
					StartedAt: st.StartedAt, FinishedAt: st.FinishedAt, Method: UpdateContainer}
			}
		}
	}
	if set.Last != "" {
		var hook UpdateResult
		if json.Unmarshal([]byte(set.Last), &hook) == nil && (out == nil || hook.StartedAt.After(out.StartedAt)) {
			// The platform has done it once this version runs.
			if hook.State == UpdateStateRequested && updates.Compare(s.version, hook.Version) >= 0 {
				hook.State = updates.StateDone
				hook.Message = "Version " + hook.Version + " runs."
			}
			out = &hook
		}
	}
	return out
}

func fileTime(dir, name string) (time.Time, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return time.Time{}, err
	}
	defer root.Close()
	st, err := root.Stat(name)
	if err != nil {
		return time.Time{}, err
	}
	return st.ModTime().UTC(), nil
}

// CheckForUpdates asks the release list now ("Check now").
func (s *Service) CheckForUpdates(ctx context.Context, a Actor) (UpdateInfo, error) {
	if err := needUpdateAdmin(a, "looking for updates"); err != nil {
		return UpdateInfo{}, err
	}
	set, err := s.store.UpdateSettings(ctx)
	if err != nil {
		return UpdateInfo{}, storeError(err)
	}
	switch {
	case s.development():
		return UpdateInfo{}, coded(Conflict, "dev_build_no_updates", "this is a development build; new versions are not looked for")
	case !s.checkEnabled(set):
		return UpdateInfo{}, coded(Conflict, "update_check_off", "looking for new versions is turned off; turn it on first")
	}
	s.updates.mu.Lock()
	recent := s.now().Sub(s.updates.lastAsk) < manualCheckGap
	s.updates.mu.Unlock()
	if !recent {
		s.checkNow(ctx)
	}
	if set, err = s.store.UpdateSettings(ctx); err != nil {
		return UpdateInfo{}, storeError(err)
	}
	return s.updateInfo(set), nil
}

// checkNow asks the release list for the newest release and keeps the
// answer.
func (s *Service) checkNow(ctx context.Context) {
	if s.releases == nil {
		return
	}
	s.updates.checking.Lock()
	defer s.updates.checking.Unlock()
	s.updates.mu.Lock()
	s.updates.lastAsk = s.now()
	s.updates.mu.Unlock()
	cctx, cancel := context.WithTimeout(ctx, updateCheckTime)
	defer cancel()
	r, err := s.releases.Latest(cctx)
	s.updates.mu.Lock()
	now := s.now().UTC()
	s.updates.checkedAt = now
	var keep *updates.Release
	switch {
	case errors.Is(err, updates.ErrNoRelease):
		s.updates.latest, s.updates.checkErr = nil, ""
	case err != nil:
		s.updates.checkErr = "Could not look for new versions: " + err.Error()
		s.updates.mu.Unlock()
		slog.Warn("could not look for new versions", "err", err)
		return
	default:
		keep = &r
		s.updates.latest, s.updates.checkErr = keep, ""
	}
	s.updates.mu.Unlock()
	if keep != nil && updates.Compare(keep.Version, s.version) > 0 {
		slog.Info("a new version of OwnCMS is available", "version", keep.Version, "running", s.version)
	}
	b, _ := json.Marshal(latestState{Release: keep, CheckedAt: now})
	if err := s.changeUpdateSettings(context.WithoutCancel(ctx), func(set *store.UpdateSettings) error {
		set.Latest = string(b)
		return nil
	}); err != nil {
		slog.Warn("could not keep the answer of the release list", "err", err)
	}
}

func (s *Service) changeUpdateSettings(ctx context.Context, fn func(*store.UpdateSettings) error) error {
	s.updates.write.Lock()
	defer s.updates.write.Unlock()
	_, err := s.store.ChangeUpdateSettings(ctx, fn)
	return err
}

// runUpdateChecks looks for new versions every updateCheckEvery.
func (s *Service) runUpdateChecks(ctx context.Context) {
	if s.releases == nil || s.development() {
		return
	}
	wait := updateFirstCheck
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = updateCheckEvery
		set, err := s.store.UpdateSettings(ctx)
		if err != nil || !s.checkEnabled(set) {
			continue
		}
		s.checkNow(ctx)
	}
}

// ChangeUpdateSettings changes how updates work.
func (s *Service) ChangeUpdateSettings(ctx context.Context, a Actor, u UpdateSettingsChange) (UpdateInfo, error) {
	if err := needUpdateAdmin(a, "changing how OwnCMS updates"); err != nil {
		return UpdateInfo{}, err
	}
	var changed []string
	s.updates.write.Lock()
	defer s.updates.write.Unlock()
	set, err := s.store.ChangeUpdateSettings(ctx, func(set *store.UpdateSettings) error {
		changed = nil
		return s.applyUpdateSettings(set, u, &changed)
	})
	if err != nil {
		var e *Error
		if errors.As(err, &e) {
			return UpdateInfo{}, e
		}
		return UpdateInfo{}, storeError(err)
	}
	if len(changed) > 0 {
		s.record(ctx, a, "update.settings", "", strings.Join(changed, "; "))
	}
	return s.updateInfo(set), nil
}

func (s *Service) applyUpdateSettings(set *store.UpdateSettings, u UpdateSettingsChange, changed *[]string) error {
	if u.Check != nil {
		if s.updateCheckOff && *u.Check {
			return coded(Conflict, "update_check_locked", "looking for new versions was turned off when OwnCMS was started (-update-check=false or OWNCMS_UPDATE_CHECK=false); change it there")
		}
		if set.CheckOff == *u.Check {
			set.CheckOff = !*u.Check
			*changed = append(*changed, map[bool]string{true: "looks for new versions", false: "does not look for new versions"}[*u.Check])
		}
	}
	oldURL := set.HookURL
	if u.HookURL != nil {
		v, err := validHookURL(*u.HookURL)
		if err != nil {
			return err
		}
		if v != set.HookURL {
			set.HookURL = v
			*changed = append(*changed, "deploy hook "+orRemoved(hookSite(v)))
		}
	}
	if u.HookToken != nil {
		t := strings.TrimSpace(*u.HookToken)
		if len(t) > maxHookToken || strings.ContainsFunc(t, func(r rune) bool { return r < 0x21 || r == 0x7f }) {
			return coded(Invalid, "hook_token_invalid", "the token must be one line of at most "+strconv.Itoa(maxHookToken)+" characters without spaces")
		}
		if t == "" {
			if set.HookToken != "" {
				set.HookToken = ""
				*changed = append(*changed, "deploy hook token removed")
			}
		} else {
			if s.secrets == nil {
				return coded(Unavailable, "no_secret_key", "OwnCMS has no secret key to keep the token with; start it with its data directory")
			}
			set.HookToken = base64.StdEncoding.EncodeToString(s.secrets.Seal([]byte(t), updateHookTokenPurpose))
			*changed = append(*changed, "deploy hook token changed")
		}
	}
	// The saved token was meant for the site of the saved address: it is
	// never sent to another one. A new site needs the token entered again
	// (or removed); removing the address removes the token with it.
	if set.HookToken != "" && u.HookToken == nil && hookSite(set.HookURL) != hookSite(oldURL) {
		if set.HookURL != "" {
			return coded(Invalid, "hook_token_again", "the deploy hook's address goes to another site now: enter the token for it again, or remove the saved token")
		}
		set.HookToken = ""
		*changed = append(*changed, "deploy hook token removed")
	}
	current := s.updateMethod(*set)
	if u.Method != nil {
		method := *u.Method
		switch method {
		case UpdateContainer:
			if s.updatesDir == "" {
				return coded(Conflict, "no_update_container", "this server has no update container; see the instructions for setting one up, or choose another way")
			}
		case UpdateHook:
			if set.HookURL == "" {
				return coded(Invalid, "hook_address_needed", "enter the address of the deploy hook")
			}
		case UpdateManual:
		default:
			return errorf(Invalid, "unknown way of updating %q: use container, hook or manual", method)
		}
		if method != set.Method {
			set.Method = method
			if method != current {
				*changed = append(*changed, "updates "+map[string]string{UpdateContainer: "with the update container", UpdateHook: "with the deploy hook", UpdateManual: "by hand"}[method])
			}
		}
	} else if current == UpdateHook && set.HookURL == "" {
		return coded(Invalid, "hook_in_use", "the deploy hook is in use; choose another way of updating before removing its address")
	}
	return nil
}

func orRemoved(v string) string {
	if v == "" {
		return "removed"
	}
	return v
}

// validHookURL: empty, or an http(s) URL without user and password (the
// token goes in its own field) and without a fragment.
func validHookURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil || len(raw) > maxHookURL || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.Hostname() == "" ||
		u.User != nil || u.Fragment != "" || strings.ContainsAny(raw, " \t\r\n") {
		return "", coded(Invalid, "hook_address_form", "enter the deploy hook's full address, starting with https://, without a user name or password")
	}
	return u.String(), nil
}

// UpdateNow starts the update to version.
func (s *Service) UpdateNow(ctx context.Context, a Actor, version string) (UpdateInfo, error) {
	if err := needUpdateAdmin(a, "updating OwnCMS"); err != nil {
		return UpdateInfo{}, err
	}
	if s.development() {
		return UpdateInfo{}, coded(Conflict, "dev_build_by_hand", "this is a development build; update it by hand")
	}
	if !updates.IsRelease(version) {
		return UpdateInfo{}, coded(Invalid, "version_invalid", fmt.Sprintf("%q is not a version like 1.2.3", version))
	}
	if updates.Compare(version, s.version) <= 0 {
		return UpdateInfo{}, coded(Conflict, "version_not_newer", "version "+version+" is not newer than the running "+s.version)
	}
	if s.releases == nil {
		return UpdateInfo{}, coded(Unavailable, "no_release_lookup", "this server cannot look up releases")
	}
	s.updates.write.Lock()
	defer s.updates.write.Unlock()
	set, err := s.store.UpdateSettings(ctx)
	if err != nil {
		return UpdateInfo{}, storeError(err)
	}
	if last := s.lastUpdate(set); s.underWay(last) {
		return UpdateInfo{}, coded(Conflict, "update_running", "an update to version "+last.Version+" is already under way")
	}
	method := s.updateMethod(set)
	if method == UpdateManual {
		return UpdateInfo{}, coded(Conflict, "updated_by_hand", "this server is updated by hand; follow the instructions on the Updates page, or choose another way of updating")
	}
	cctx, cancel := context.WithTimeout(ctx, updateCheckTime)
	rel, err := s.releases.Release(cctx, version)
	cancel()
	if errors.Is(err, updates.ErrNoRelease) {
		return UpdateInfo{}, coded(NotFound, "version_not_released", "version "+version+" is not a published release of OwnCMS")
	} else if err != nil {
		return UpdateInfo{}, &Error{Kind: Unavailable, Msg: "could not look up version " + version + ": " + err.Error(), Err: err}
	}

	switch method {
	case UpdateContainer:
		if !s.updateInfo(set).UpdaterRunning {
			return UpdateInfo{}, coded(Unavailable, "update_container_down", "the update container is not running; start it on the server (docker compose up -d)")
		}
		if err := updates.WriteFile(s.updatesDir, updates.RequestFile, updates.Request{Version: rel.Version}, 0o660); err != nil {
			return UpdateInfo{}, fmt.Errorf("writing the update request: %w", err)
		}
	case UpdateHook:
		if err := s.callHook(ctx, set); err != nil {
			return UpdateInfo{}, err
		}
		b, _ := json.Marshal(UpdateResult{Version: rel.Version, From: s.version, State: UpdateStateRequested, Method: UpdateHook,
			Message: "The deploy hook took the request. OwnCMS restarts with the new version once the platform has downloaded it.", StartedAt: s.now().UTC()})
		if set, err = s.store.ChangeUpdateSettings(ctx, func(set *store.UpdateSettings) error {
			set.Last = string(b)
			return nil
		}); err != nil {
			return UpdateInfo{}, storeError(err)
		}
	}
	s.record(ctx, a, "update.start", rel.Version, "from "+s.version+" "+map[string]string{UpdateContainer: "with the update container", UpdateHook: "with the deploy hook"}[method])
	return s.updateInfo(set), nil
}

// callHook calls the deploy hook: POST, the token as a bearer token, no
// redirects, a short time limit. Neither the token nor the answer's body
// end up in messages or logs.
func (s *Service) callHook(ctx context.Context, set store.UpdateSettings) error {
	raw := set.HookURL
	if raw == "" {
		return coded(Invalid, "hook_address_first", "enter the address of the deploy hook first")
	}
	var token string
	if sealed := set.HookToken; sealed != "" {
		if s.secrets == nil {
			return errors.New("no secret key to open the deploy hook token")
		}
		b, err := base64.StdEncoding.DecodeString(sealed)
		if err == nil {
			b, err = s.secrets.Open(b, updateHookTokenPurpose)
		}
		if err != nil {
			return fmt.Errorf("opening the deploy hook token: %w", err)
		}
		token = string(b)
	}
	cctx, cancel := context.WithTimeout(ctx, hookTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodPost, raw, nil)
	if err != nil {
		return coded(Invalid, "hook_address_invalid", "the deploy hook's address is not valid; enter it again")
	}
	req.Header.Set("User-Agent", "OwnCMS")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := s.deployHookClient.Do(req)
	if err != nil {
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return coded(Unavailable, "hook_timeout", "the deploy hook did not answer within "+strconv.Itoa(int(hookTimeout.Seconds()))+" seconds")
		}
		return coded(Unavailable, "hook_unreachable", "could not reach the deploy hook at "+req.URL.Host)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		status := strconv.Itoa(resp.StatusCode)
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return coded(Unavailable, "hook_refused", "the deploy hook answered "+status+"; check the token")
		}
		return coded(Unavailable, "hook_status", "the deploy hook answered "+status)
	}
	return nil
}

func newDeployHookClient() *http.Client {
	return &http.Client{
		Timeout: hookTimeout,
		Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			DialContext:           (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
			TLSHandshakeTimeout:   5 * time.Second,
			ResponseHeaderTimeout: hookTimeout,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
