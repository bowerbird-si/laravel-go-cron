package cron

import (
	"errors"
	"fmt"
)

// Sentinel errors returned by this package. Use [errors.Is] to match error
// categories and [errors.As] with [*Error] for structured context.
var (
	// ErrInvalidExpression reports a malformed cron expression structure (for
	// example, wrong field count, misplaced question marks, or exceeding
	// [MaxExpressionLength]).
	ErrInvalidExpression = errors.New("cron: invalid expression")

	// ErrInvalidField reports an invalid cron field expression (out-of-range
	// value, invalid syntax, or exceeding [MaxListItems]).
	ErrInvalidField = errors.New("cron: invalid field")

	// ErrInvalidPosition reports a field position outside Minute..Weekday (0..4).
	ErrInvalidPosition = errors.New("cron: invalid field position")

	// ErrInvalidAlias reports a malformed alias name (must match ^@[A-Za-z0-9_]+$
	// and fit within [MaxAliasLength]).
	ErrInvalidAlias = errors.New("cron: invalid alias")

	// ErrAliasExists reports an attempt to register an alias that is already
	// registered (case-insensitively).
	ErrAliasExists = errors.New("cron: alias already registered")

	// ErrBuiltinAlias reports an attempt to unregister one of the built-in
	// @-macros.
	ErrBuiltinAlias = errors.New("cron: cannot unregister built-in alias")

	// ErrAliasLimit reports an attempt to register more than [MaxAliases] custom
	// aliases in a single [*Registry].
	ErrAliasLimit = errors.New("cron: custom alias limit reached")

	// ErrInvalidTimezone reports a timezone name that [time.LoadLocation] could
	// not resolve.
	ErrInvalidTimezone = errors.New("cron: invalid timezone")

	// ErrInvalidOption reports an out-of-bounds option value (for example,
	// max iterations outside 1..MaxAllowedIterations, negative nth, or negative
	// or oversized total).
	ErrInvalidOption = errors.New("cron: invalid option")

	// ErrImpossibleExpression reports that no matching run date was found within
	// the configured iteration limit (for example, February 30).
	ErrImpossibleExpression = errors.New("cron: impossible expression")
)

// Error provides structured details about a cron parsing, validation, alias, or
// calculation error. It wraps one of the sentinel errors via [Error.Unwrap].
type Error struct {
	// Kind is the sentinel error category (such as [ErrInvalidExpression]).
	Kind error
	// Op is the operation that failed (such as "parse", "validate", "runDate").
	Op string
	// Position is the 0-based field position when [HasPosition] is true.
	Position FieldPosition
	// HasPosition reports whether [Position] is populated.
	HasPosition bool
	// Value is the offending input snippet when available.
	Value string
	// Message explains the failure.
	Message string
	// Err is the underlying cause when another error triggered this failure.
	Err error
}

// Error formats the error as a readable string.
func (e *Error) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.Message != "" {
		if e.Err != nil {
			return fmt.Sprintf("cron %s: %s: %v", e.Op, e.Message, e.Err)
		}
		return fmt.Sprintf("cron %s: %s", e.Op, e.Message)
	}
	if e.Err != nil {
		return fmt.Sprintf("cron %s: %v", e.Op, e.Err)
	}
	if e.Kind != nil {
		return e.Kind.Error()
	}
	return "cron: unknown error"
}

// Unwrap returns the sentinel error category (and underlying cause if present)
// so [errors.Is] and [errors.As] work against both [Error.Kind] and [Error.Err].
func (e *Error) Unwrap() []error {
	if e == nil {
		return nil
	}
	if e.Err != nil && e.Kind != nil {
		return []error{e.Kind, e.Err}
	}
	if e.Kind != nil {
		return []error{e.Kind}
	}
	if e.Err != nil {
		return []error{e.Err}
	}
	return nil
}

func newError(kind error, op, message string) *Error {
	return &Error{
		Kind:    kind,
		Op:      op,
		Message: message,
	}
}

const maxErrorSnippetBytes = 64

// truncateSnippet bounds untrusted input stored in Error.Value or formatted
// into error messages so rejecting oversized inputs stays O(1) in memory.
func truncateSnippet(s string) string {
	if len(s) <= maxErrorSnippetBytes {
		return s
	}
	return s[:maxErrorSnippetBytes] + "..."
}
