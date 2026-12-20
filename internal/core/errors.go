package core

import (
	"errors"
	"fmt"
)

// ErrNotFound is returned when an item or project doesn't exist.
var ErrNotFound = errors.New("not found")

// ValidationError explains what was wrong and what to do instead.
// Messages are written for agents: they should be able to fix the call
// and retry from the message alone.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	if e.Field == "" {
		return e.Message
	}
	return e.Field + ": " + e.Message
}

func invalid(field, format string, args ...any) error {
	return &ValidationError{Field: field, Message: fmt.Sprintf(format, args...)}
}

func notFound(what, id string) error {
	return fmt.Errorf("%s %q %w. Use list_items to find the right id", what, id, ErrNotFound)
}
