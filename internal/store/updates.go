package store

import (
	"context"
	"errors"

	"github.com/ownlabs-dev/ablage"
)

// UpdateSettings is how OwnCMS updates itself (see updateSettingsRow).
type UpdateSettings struct {
	CheckOff  bool
	Method    string
	HookURL   string
	HookToken string
	Last      string
	Latest    string
}

// updateSettingsID is the id of the one row.
const updateSettingsID = "updates"

func updateSettingsOf(r updateSettingsRow) UpdateSettings {
	return UpdateSettings{CheckOff: r.CheckOff, Method: r.Method, HookURL: r.HookURL, HookToken: r.HookToken, Last: r.Last, Latest: r.Latest}
}

// UpdateSettings returns how OwnCMS updates itself; the zero value until
// something was saved.
func (s *Store) UpdateSettings(ctx context.Context) (UpdateSettings, error) {
	row, err := s.r.updates.Get(ctx, updateSettingsID)
	if errors.Is(err, ablage.ErrNotFound) {
		return UpdateSettings{}, nil
	}
	if err != nil {
		return UpdateSettings{}, err
	}
	return updateSettingsOf(row), nil
}

// ChangeUpdateSettings changes the settings with fn, in one transaction,
// and returns them as saved.
func (s *Store) ChangeUpdateSettings(ctx context.Context, fn func(*UpdateSettings) error) (UpdateSettings, error) {
	var out UpdateSettings
	err := s.tx(ctx, func(r repos) error {
		row, err := r.updates.Get(ctx, updateSettingsID)
		exists := err == nil
		if err != nil && !errors.Is(err, ablage.ErrNotFound) {
			return err
		}
		v := updateSettingsOf(row)
		if err := fn(&v); err != nil {
			return err
		}
		row = updateSettingsRow{ID: updateSettingsID, CheckOff: v.CheckOff, Method: v.Method, HookURL: v.HookURL,
			HookToken: v.HookToken, Last: v.Last, Latest: v.Latest}
		if exists {
			err = r.updates.Replace(ctx, &row)
		} else {
			err = r.updates.Create(ctx, &row)
		}
		out = v
		return err
	})
	return out, err
}
