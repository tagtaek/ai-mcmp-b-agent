package domain

import "fmt"

// ValidationError carries a JSON-oriented path so callers can fix the contract
// violation without reverse-engineering a generic decode or arithmetic error.
type ValidationError struct {
	Path    string
	Message string
}

func (e *ValidationError) Error() string {
	if e.Path == "" {
		return e.Message
	}
	return fmt.Sprintf("%s: %s", e.Path, e.Message)
}

func NewValidationError(path, format string, args ...any) error {
	return &ValidationError{Path: path, Message: fmt.Sprintf(format, args...)}
}
