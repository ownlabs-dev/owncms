package control

import (
	"errors"
	"fmt"

	"github.com/ownlabs-dev/owncms/internal/store"
)

// Kind tells callers what went wrong without string matching.
type Kind int

const (
	// Internal is everything that is not the caller's fault (the zero value,
	// so unclassified errors land here).
	Internal Kind = iota
	// NotFound: the thing does not exist, or the actor may not see it.
	NotFound
	// Invalid: bad input (name, field value, password, setup code).
	Invalid
	// Conflict: the request is fine but cannot be done in the current state
	// (address taken, someone else changed it first, last admin).
	Conflict
	// Forbidden: the actor is known but may not do this.
	Forbidden
	// Unauthenticated: nobody is signed in, or the credentials are wrong.
	Unauthenticated
	// Throttled: too many failed attempts; try again later.
	Throttled
	// TooLarge: an upload or a value is over the limit.
	TooLarge
	// Unavailable: something OwnCMS depends on cannot be used right now.
	Unavailable
)

func (k Kind) String() string {
	switch k {
	case NotFound:
		return "not found"
	case Invalid:
		return "invalid"
	case Conflict:
		return "conflict"
	case Forbidden:
		return "forbidden"
	case Unauthenticated:
		return "unauthenticated"
	case Throttled:
		return "throttled"
	case TooLarge:
		return "too large"
	case Unavailable:
		return "unavailable"
	}
	return "internal"
}

// Error is the error type of every Service method.
type Error struct {
	Kind Kind
	// Msg is meant to be shown to people (and AI programs) as it is; for
	// Internal errors it may contain details, so front doors must not
	// forward it.
	Msg string
	Err error // underlying cause, if any
	// Code, when set, tells programs what happened independent of Msg
	// (the API answers it as "code").
	Code string
}

// CodeOf returns the code of err, or "".
func CodeOf(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func (e *Error) Error() string { return e.Msg }
func (e *Error) Unwrap() error { return e.Err }

// KindOf returns the kind of err, or Internal if it is not an *Error.
func KindOf(err error) Kind {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind
	}
	return Internal
}

func newError(kind Kind, err error) *Error {
	return &Error{Kind: kind, Msg: err.Error(), Err: err}
}

func errorf(kind Kind, format string, args ...any) *Error {
	return &Error{Kind: kind, Msg: fmt.Sprintf(format, args...)}
}

// storeError classifies errors of the store.
func storeError(err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return newError(NotFound, err)
	case errors.Is(err, store.ErrInvalid):
		return newError(Invalid, err)
	case errors.Is(err, store.ErrConflict):
		return newError(Conflict, err)
	}
	return newError(Internal, err)
}
