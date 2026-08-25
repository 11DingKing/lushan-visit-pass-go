package domain

import (
	"errors"
	"fmt"
)

var (
	ErrNotFound          = errors.New("not found")
	ErrConflict          = errors.New("conflict")
	ErrCapacityExhausted = errors.New("capacity exhausted")
	ErrInvalidTransition = errors.New("invalid state transition")
	ErrUnauthorized      = errors.New("authentication required")
	ErrForbidden         = errors.New("operation forbidden")
	ErrValidation        = errors.New("validation failed")
	ErrExpired           = errors.New("expired")
	ErrClosed            = errors.New("venue closed")
	ErrIdempotencyReuse  = errors.New("idempotency key reused with another request")
	ErrVersionConflict   = errors.New("version conflict")
)

type FieldError struct {
	Field   string
	Problem string
}

func (e FieldError) Error() string {
	return fmt.Sprintf("%s: %s", e.Field, e.Problem)
}

func (e FieldError) Unwrap() error { return ErrValidation }

type TransitionError struct {
	Entity string
	From   string
	To     string
}

func (e TransitionError) Error() string {
	return fmt.Sprintf("%s cannot transition from %s to %s", e.Entity, e.From, e.To)
}

func (e TransitionError) Unwrap() error { return ErrInvalidTransition }

type ConflictError struct {
	Resource string
	Key      string
}

func (e ConflictError) Error() string {
	return fmt.Sprintf("%s %s already exists", e.Resource, e.Key)
}

func (e ConflictError) Unwrap() error { return ErrConflict }
