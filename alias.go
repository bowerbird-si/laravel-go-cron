// Provenance: ported from dragonmantank/cron-expression v3.6.1 (commit 4189372ffeff09bf14f731f67a9de90c7b413ebe), MIT License.

package cron

import (
	"fmt"
	"maps"
	"strings"
	"sync"
)

// builtinAliases holds the seven predefined @-macros from CronExpression::MAPPINGS.
var builtinAliases = map[string]string{
	"@yearly":   "0 0 1 1 *",
	"@annually": "0 0 1 1 *",
	"@monthly":  "0 0 1 * *",
	"@weekly":   "0 0 * * 0",
	"@daily":    "0 0 * * *",
	"@midnight": "0 0 * * *",
	"@hourly":   "0 * * * *",
}

// DefaultAliases returns a fresh map containing the seven built-in @-macro
// aliases mapped to their canonical five-field cron expressions.
//
// PHP equivalent: Cron\CronExpression::MAPPINGS.
func DefaultAliases() map[string]string {
	out := make(map[string]string, len(builtinAliases))
	maps.Copy(out, builtinAliases)
	return out
}

// Registry stores built-in and user-defined cron expression aliases safely for
// concurrent use. Its zero value is ready to use with the seven built-in
// aliases; call [NewRegistry] when you want an explicit instance.
//
// PHP equivalent: the static alias registry on Cron\CronExpression
// (registerAlias, unregisterAlias, supportsAlias, getAliases).
type Registry struct {
	mu     sync.RWMutex
	custom map[string]string
}

// NewRegistry returns a new [*Registry] preloaded with the built-in @-macros.
func NewRegistry() *Registry {
	return &Registry{
		custom: make(map[string]string),
	}
}

// RegisterAlias registers a user-defined cron expression alias.
//
// Alias names are matched ASCII case-insensitively and must start with '@'
// followed by one or more ASCII letters, digits, or underscores (`^@[A-Za-z0-9_]+$`)
// within [MaxAliasLength] bytes. The expression must parse cleanly against this
// registry. Registering an existing alias fails with [ErrAliasExists], and
// exceeding [MaxAliases] custom aliases fails with [ErrAliasLimit].
//
// PHP equivalent: Cron\CronExpression::registerAlias($alias, $expression).
func (r *Registry) RegisterAlias(alias, expression string) error {
	if r == nil {
		return newError(ErrInvalidOption, "registerAlias", "registry is nil")
	}

	if !isValidAliasName(alias) {
		snippet := truncateSnippet(alias)
		return &Error{
			Kind:    ErrInvalidAlias,
			Op:      "registerAlias",
			Value:   snippet,
			Message: fmt.Sprintf("the alias %q is invalid; it must start with '@' and contain only ASCII letters, digits, or '_'", snippet),
		}
	}

	parsed, err := r.Parse(expression)
	if err != nil {
		snippet := truncateSnippet(expression)
		return &Error{
			Kind:    ErrInvalidExpression,
			Op:      "registerAlias",
			Value:   snippet,
			Message: fmt.Sprintf("the expression %q is invalid", snippet),
			Err:     err,
		}
	}

	shortcut := strings.ToLower(alias)

	r.mu.Lock()
	defer r.mu.Unlock()

	if _, isBuiltin := builtinAliases[shortcut]; isBuiltin {
		return &Error{
			Kind:    ErrAliasExists,
			Op:      "registerAlias",
			Value:   alias,
			Message: fmt.Sprintf("the alias %q is already registered", alias),
		}
	}
	if _, exists := r.custom[shortcut]; exists {
		return &Error{
			Kind:    ErrAliasExists,
			Op:      "registerAlias",
			Value:   alias,
			Message: fmt.Sprintf("the alias %q is already registered", alias),
		}
	}
	if len(r.custom) >= MaxAliases {
		return &Error{
			Kind:    ErrAliasLimit,
			Op:      "registerAlias",
			Value:   alias,
			Message: fmt.Sprintf("cannot register more than %d custom aliases", MaxAliases),
		}
	}

	if r.custom == nil {
		r.custom = make(map[string]string)
	}
	// Store the canonical five-field expression so alias-to-alias registration
	// (for example RegisterAlias("@close", "@daily")) always parses reliably.
	r.custom[shortcut] = parsed.Expression()
	return nil
}

// UnregisterAlias removes a user-defined alias. It returns (true, nil) when the
// alias was removed, (false, nil) when it was not registered, or
// [ErrBuiltinAlias] when alias names one of the built-in @-macros.
//
// PHP equivalent: Cron\CronExpression::unregisterAlias($alias).
func (r *Registry) UnregisterAlias(alias string) (bool, error) {
	if r == nil {
		return false, newError(ErrInvalidOption, "unregisterAlias", "registry is nil")
	}
	// Bound length and ASCII syntax before case-folding to avoid allocating on oversized input.
	if !isValidAliasName(alias) {
		return false, nil
	}

	shortcut := strings.ToLower(alias)
	if _, isBuiltin := builtinAliases[shortcut]; isBuiltin {
		return false, &Error{
			Kind:    ErrBuiltinAlias,
			Op:      "unregisterAlias",
			Value:   alias,
			Message: fmt.Sprintf("the alias %q is a built-in alias and cannot be unregistered", alias),
		}
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.custom[shortcut]; !exists {
		return false, nil
	}
	delete(r.custom, shortcut)
	return true, nil
}

// SupportsAlias reports whether alias (built-in or custom, case-insensitive) is
// registered in r.
//
// PHP equivalent: Cron\CronExpression::supportsAlias($alias).
func (r *Registry) SupportsAlias(alias string) bool {
	if !isValidAliasName(alias) {
		return false
	}
	shortcut := strings.ToLower(alias)
	if _, ok := builtinAliases[shortcut]; ok {
		return true
	}
	if r == nil {
		return false
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	_, ok := r.custom[shortcut]
	return ok
}

// Aliases returns a copy of all registered aliases (built-in and custom) keyed
// by their lowercase alias name.
//
// PHP equivalent: Cron\CronExpression::getAliases().
func (r *Registry) Aliases() map[string]string {
	out := DefaultAliases()
	if r == nil {
		return out
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	maps.Copy(out, r.custom)
	return out
}

// Parse parses a cron expression using r for alias lookup.
func (r *Registry) Parse(expr string, opts ...ParseOption) (*Expression, error) {
	combined := make([]ParseOption, 0, len(opts)+1)
	combined = append(combined, WithRegistry(r))
	combined = append(combined, opts...)
	return Parse(expr, combined...)
}

// IsValid reports whether expr is a valid cron expression or registered alias in r.
func (r *Registry) IsValid(expr string) bool {
	_, err := r.Parse(expr)
	return err == nil
}

func (r *Registry) lookup(expr string) (string, bool) {
	if len(expr) == 0 || expr[0] != '@' || len(expr) > MaxAliasLength {
		return "", false
	}
	shortcut := strings.ToLower(expr)
	if mapped, ok := builtinAliases[shortcut]; ok {
		return mapped, true
	}
	if r == nil {
		return "", false
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	mapped, ok := r.custom[shortcut]
	return mapped, ok
}

func isValidAliasName(alias string) bool {
	if len(alias) < 2 || len(alias) > MaxAliasLength || alias[0] != '@' {
		return false
	}
	for i := 1; i < len(alias); i++ {
		c := alias[i]
		isLetter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		isDigit := c >= '0' && c <= '9'
		if !isLetter && !isDigit && c != '_' {
			return false
		}
	}
	return true
}
