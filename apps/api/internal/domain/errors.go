package domain

import "errors"

var (
	ErrMissing      = errors.New("not found")
	ErrForbidden    = errors.New("forbidden")
	ErrInvalid      = errors.New("invalid")
	ErrConflict     = errors.New("conflict")
	ErrPending      = errors.New("not admitted to any organization")
	ErrUnverified   = errors.New("the identity provider gave no verified email")
	ErrNoManager    = errors.New("no manager")
	ErrTooLarge     = errors.New("too large")
	ErrInactive     = errors.New("inactive")
	ErrImpersonated = errors.New("impersonated")
	ErrCursor       = errors.New("invalid cursor")
	ErrUnbound      = errors.New("unbound account")
)

type Reason struct {
	Kind    error
	Message string
}

func (r Reason) Error() string {
	return r.Message
}

func (r Reason) Unwrap() error {
	return r.Kind
}

func Invalid(message string) error {
	return Reason{Kind: ErrInvalid, Message: message}
}

func Forbidden(message string) error {
	return Reason{Kind: ErrForbidden, Message: message}
}

func Missing(message string) error {
	return Reason{Kind: ErrMissing, Message: message}
}

func Conflict(message string) error {
	return Reason{Kind: ErrConflict, Message: message}
}

type Denial struct {
	Permission string
}

func (d Denial) Error() string {
	return "This needs the permission " + d.Permission
}

func (d Denial) Unwrap() error {
	return ErrForbidden
}
