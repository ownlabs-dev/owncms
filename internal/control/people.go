package control

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/ownlabs-dev/sesam/v2"

	"github.com/ownlabs-dev/owncms/internal/store"
)

// People are managed by admins of all sites, signed in with a password,
// never with an access token: a program must not be able to give itself or
// others more rights. A new person, and one whose password an admin set
// again, gets a password the admin passes on and must change it at the
// next sign-in before anything else (there is no mail yet, #19). The last
// admin of all sites stays one.

// Access is what a person may do: their role, and whether they work on
// all sites or only on Sites (ids or keys).
type Access struct {
	Role     string
	AllSites bool
	Sites    []string
}

// needPeopleManager: adding, changing and removing people.
func needPeopleManager(a Actor, what string) error {
	if err := needSession(a, what); err != nil {
		return err
	}
	return needInstanceAdmin(a)
}

// access checks an Access and returns the role and the site ids (nil for
// all sites).
func (s *Service) access(ctx context.Context, a Actor, acc Access) (string, []string, error) {
	role := strings.ToLower(strings.TrimSpace(acc.Role))
	if role != store.RoleAdmin && role != store.RoleEditor {
		return "", nil, errorf(Invalid, "the role must be %q or %q", store.RoleAdmin, store.RoleEditor)
	}
	if acc.AllSites {
		return role, nil, nil
	}
	ids := []string{}
	for _, ref := range acc.Sites {
		v, err := s.site(ctx, a, ref)
		if err != nil {
			if KindOf(err) == NotFound {
				return "", nil, errorf(Invalid, "there is no site %q", strings.TrimSpace(ref))
			}
			return "", nil, err
		}
		if !slices.Contains(ids, v.ID) {
			ids = append(ids, v.ID)
		}
	}
	if len(ids) == 0 {
		return "", nil, errorf(Invalid, "choose at least one site, or let them work on all sites")
	}
	slices.Sort(ids)
	return role, ids, nil
}

// accessDetail describes an access for the activity log.
func (s *Service) accessDetail(ctx context.Context, role string, sites []string) string {
	if sites == nil {
		return role + " of all sites"
	}
	list, err := s.store.Sites(ctx, sites)
	if err != nil {
		return role + " of some sites"
	}
	names := make([]string, len(list))
	for i, v := range list {
		names[i] = v.Name
	}
	return role + " of " + strings.Join(names, ", ")
}

// People lists everyone who can sign in.
func (s *Service) People(ctx context.Context, a Actor) ([]User, error) {
	if err := needInstanceRead(a); err != nil {
		return nil, err
	}
	list, err := s.store.Users(ctx)
	if err != nil {
		return nil, storeError(err)
	}
	return s.userViews(ctx, list...)
}

// AddPerson adds a person with a password the admin passes on; they
// change it at their first sign-in.
func (s *Service) AddPerson(ctx context.Context, a Actor, email, password string, acc Access) (User, error) {
	if err := needPeopleManager(a, "adding people"); err != nil {
		return User{}, err
	}
	role, sites, err := s.access(ctx, a, acc)
	if err != nil {
		return User{}, err
	}
	e, err := validEmail(email)
	if err != nil {
		return User{}, err
	}
	if err := validatePassword(password); err != nil {
		return User{}, err
	}
	taken := errorf(Conflict, "there is someone with the address %s already", e)
	if _, err := s.store.UserByEmail(ctx, e); err == nil {
		return User{}, taken
	}
	release, ok := s.passwordCheck()
	if !ok {
		return User{}, errThrottled
	}
	au, err := s.pw.CreateUser(ctx, sesam.NewUser{Email: e}, password)
	release()
	if errors.Is(err, sesam.ErrEmailTaken) {
		return User{}, taken
	}
	if err != nil {
		return User{}, authError(err)
	}
	u, err := s.store.CreateUser(ctx, e, au.ID, role, sites, false)
	if err == nil {
		err = s.store.SetPasswordChange(ctx, u.ID, true)
		u.PasswordChange = true
	}
	if err != nil {
		s.dropAuthUser(ctx, au.ID)
		return User{}, storeError(err)
	}
	s.recordAbout(ctx, a, "user.create", store.TargetUser, u.ID, u.Email, s.accessDetail(ctx, role, sites))
	v, err := s.userViews(ctx, u)
	if err != nil {
		return User{}, err
	}
	return v[0], nil
}

// SetPersonAccess changes another person's role and sites. It takes
// effect with their next request, also for their access tokens.
func (s *Service) SetPersonAccess(ctx context.Context, a Actor, id string, acc Access) (User, error) {
	if err := needPeopleManager(a, "changing what people may do"); err != nil {
		return User{}, err
	}
	if id == a.UserID {
		return User{}, errorf(Conflict, "you cannot change your own role or sites; ask another administrator")
	}
	if _, err := s.store.User(ctx, id); err != nil {
		return User{}, storeError(err)
	}
	role, sites, err := s.access(ctx, a, acc)
	if err != nil {
		return User{}, err
	}
	u, err := s.store.SetUserAccess(ctx, id, role, sites)
	if err != nil {
		return User{}, storeError(err)
	}
	s.recordAbout(ctx, a, "user.access", store.TargetUser, u.ID, u.Email, s.accessDetail(ctx, role, sites))
	v, err := s.userViews(ctx, u)
	if err != nil {
		return User{}, err
	}
	return v[0], nil
}

// SetPersonPassword gives another person a new password the admin passes
// on: their two-factor sign-in is turned off (someone who needs a new
// password may have lost their phone too), their sessions end and they
// change it at the next sign-in. Their access tokens keep working.
func (s *Service) SetPersonPassword(ctx context.Context, a Actor, id, password string) error {
	if err := needPeopleManager(a, "setting someone's password"); err != nil {
		return err
	}
	if id == a.UserID {
		return errorf(Conflict, "change your own password under your account instead")
	}
	u, err := s.store.User(ctx, id)
	if err != nil {
		return storeError(err)
	}
	if err := validatePassword(password); err != nil {
		return err
	}
	off, err := s.turnOffTwoFactor(ctx, u.AuthUserID)
	if err != nil {
		return err
	}
	release, ok := s.passwordCheck()
	if !ok {
		return errThrottled
	}
	err = s.pw.SetPassword(ctx, u.AuthUserID, password)
	release()
	if err != nil {
		return authError(err)
	}
	if err := s.store.SetPasswordAt(ctx, u.ID); err != nil {
		return storeError(err)
	}
	if err := s.store.SetPasswordChange(ctx, u.ID, true); err != nil {
		return storeError(err)
	}
	detail := ""
	if off {
		detail = "two-factor sign-in turned off"
	}
	s.recordAbout(ctx, a, "user.password-set", store.TargetUser, u.ID, u.Email, detail)
	return nil
}

// RemovePerson removes another person: their sessions and access tokens
// stop working at once. The last admin of all sites stays.
func (s *Service) RemovePerson(ctx context.Context, a Actor, id string) error {
	if err := needPeopleManager(a, "removing people"); err != nil {
		return err
	}
	if id == a.UserID {
		return errorf(Conflict, "you cannot remove yourself; ask another administrator")
	}
	u, err := s.store.User(ctx, id)
	if err != nil {
		return storeError(err)
	}
	if err := s.store.DeleteUser(ctx, u.ID); err != nil {
		return storeError(err)
	}
	// The sign-in user goes with them, and with it their sessions.
	s.dropAuthUser(ctx, u.AuthUserID)
	s.record(ctx, a, "user.delete", u.Email, "")
	return nil
}
