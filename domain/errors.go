package domain

import (
	"errors"
	"fmt"
)

var (
	ErrNotFound = errors.New("not found")
	ErrInvalid  = errors.New("invalid")
	ErrConflict = errors.New("conflict")
	ErrTooLarge = errors.New("too large")

	ErrPushTokenGone         = errors.New("the push token may belong to another project")
	ErrPushTokenUnregistered = errors.New("the push token is no longer registered")
	ErrPushSenderMismatch    = errors.New("the push token belongs to another project")
	ErrPushKeyRejected       = errors.New("the push service rejected the key")
	ErrPushUnreachable       = errors.New("the push service could not be reached")
)

type ValidationError struct {
	Field  string
	Reason string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("%s: %s", e.Field, e.Reason)
}

func (e *ValidationError) Is(target error) bool {
	return target == ErrInvalid
}

func invalid(field, reason string) error {
	return &ValidationError{Field: field, Reason: reason}
}

func NotFound(what string, id fmt.Stringer) error {
	return fmt.Errorf("%w: %s %s", ErrNotFound, what, id)
}

type ConflictError struct {
	Reason string
}

func (e *ConflictError) Error() string {
	return fmt.Sprintf("%s: %s", ErrConflict, e.Reason)
}

func (e *ConflictError) Is(target error) bool {
	return target == ErrConflict
}

func conflict(reason string) error {
	return &ConflictError{Reason: reason}
}
