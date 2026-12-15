package laravelcron

import (
	"fmt"
	"maps"
	"slices"
	"time"

	cron "github.com/bowerbird-si/laravel-go-cron"
)

// DefaultValidationMessage is the default error message template used by [Rule].
const DefaultValidationMessage = ":attribute must be a valid cron expression."

// Config configures the [Package] service registered into a Laravel for Go
// application.
type Config struct {
	// Timezone is an optional default IANA timezone name (such as "UTC" or
	// "Europe/Amsterdam") used when evaluating expressions without an explicit
	// [cron.WithLocation] or [cron.WithTimezone] option. When empty, evaluations
	// use the location of [date.Now].
	Timezone string

	// MaxIterations sets the default iteration limit for parsed expressions.
	// Defaults to [cron.DefaultMaxIterations] (1000) and must stay within
	// 1..[cron.MaxAllowedIterations].
	MaxIterations int

	// Aliases registers custom @-macro aliases into the application's
	// [*cron.Registry] during [Package.Register]. Keys are matched
	// case-insensitively and must follow ^@[A-Za-z0-9_]+$.
	Aliases map[string]string

	// Message overrides the default validation failure message template used by
	// [Rule]. Supports :attribute substitution.
	Message string
}

// DefaultConfig returns a [Config] populated with safe defaults.
func DefaultConfig() Config {
	return Config{
		MaxIterations: cron.DefaultMaxIterations,
		Message:       DefaultValidationMessage,
	}
}

// Clone returns a copy of c with a freshly cloned [Config.Aliases] map.
func (c Config) Clone() Config {
	if c.Aliases != nil {
		c.Aliases = maps.Clone(c.Aliases)
	}
	return c
}

// Validate checks every field of c and returns an error if the timezone,
// iteration limit, or any custom alias is invalid.
func (c Config) Validate() error {
	if _, _, err := c.build(); err != nil {
		return err
	}
	return nil
}

func (c Config) build() (*cron.Registry, *time.Location, error) {
	if c.MaxIterations < 1 || c.MaxIterations > cron.MaxAllowedIterations {
		return nil, nil, fmt.Errorf("max iterations %d out of range [1, %d]", c.MaxIterations, cron.MaxAllowedIterations)
	}

	var defaultLoc *time.Location
	if c.Timezone != "" {
		if len(c.Timezone) > cron.MaxTimezoneLength {
			return nil, nil, fmt.Errorf("invalid timezone length %d exceeds %d", len(c.Timezone), cron.MaxTimezoneLength)
		}
		loc, err := time.LoadLocation(c.Timezone)
		if err != nil {
			return nil, nil, fmt.Errorf("invalid timezone %q: %w", c.Timezone, err)
		}
		defaultLoc = loc
	}

	reg := cron.NewRegistry()
	if len(c.Aliases) > 0 {
		// Register in deterministic key order so validation errors are stable.
		keys := slices.Sorted(maps.Keys(c.Aliases))
		for _, alias := range keys {
			if err := reg.RegisterAlias(alias, c.Aliases[alias]); err != nil {
				return nil, nil, fmt.Errorf("register alias %q: %w", alias, err)
			}
		}
	}

	return reg, defaultLoc, nil
}
