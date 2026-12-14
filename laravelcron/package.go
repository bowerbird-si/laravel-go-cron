package laravelcron

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	cron "github.com/bowerbird-si/laravel-go-cron"
	laravel "go.laravel.com"
	"go.laravel.com/date"
)

// Package installs the cron expression [*Service] into a Laravel for Go
// application. Its zero value installs [DefaultConfig]. Register builds fresh
// immutable state per application, so one Package value can be reused across
// parallel tests.
type Package struct {
	configure []func(cfg *Config)
}

// New returns a [*Package] with optional configuration callbacks applied in
// order on top of [DefaultConfig]:
//
//	laravel.Options{
//		Packages: []laravel.Package{
//			laravelcron.New(func(cfg *laravelcron.Config) {
//				cfg.Timezone = "UTC"
//				cfg.Aliases = map[string]string{
//					"@workday": "0 9 * * MON-FRI",
//				}
//			}),
//		},
//	}
func New(configure ...func(cfg *Config)) *Package {
	return &Package{configure: slices.Clone(configure)}
}

// Register validates configuration and installs [*Service] into app. Returning
// an error prevents the Laravel application from starting with invalid aliases,
// timezone, or iteration limits.
func (p *Package) Register(app *laravel.Registrar) error {
	if app == nil {
		return errors.New("laravelcron: registrar is nil")
	}

	cfg := DefaultConfig()
	if p != nil {
		for _, change := range p.configure {
			if change != nil {
				change(&cfg)
			}
		}
	}
	if cfg.Message == "" {
		cfg.Message = DefaultValidationMessage
	}

	reg, defaultLoc, err := cfg.build()
	if err != nil {
		return fmt.Errorf("laravelcron: %w", err)
	}

	svc := &Service{
		registry:      reg,
		defaultLoc:    defaultLoc,
		maxIterations: cfg.MaxIterations,
		message:       cfg.Message,
		config:        cfg.Clone(),
	}
	app.Services(svc)
	return nil
}

// Service parses, validates, and evaluates cron expressions using the
// application's configured alias [*cron.Registry], default timezone, iteration
// limit, and Laravel's testable application clock ([date.Now]).
type Service struct {
	registry      *cron.Registry
	defaultLoc    *time.Location
	maxIterations int
	message       string
	config        Config
}

// Registry returns the application's concurrency-safe [*cron.Registry].
func (s *Service) Registry() *cron.Registry {
	return s.registry
}

// Config returns a copy of the validated [Config] installed for this application.
func (s *Service) Config() Config {
	return s.config.Clone()
}

// Parse parses and validates expr using the application's registry and default
// iteration limit. Caller-provided options override the defaults.
//
// PHP equivalent: new Cron\CronExpression($expression).
func (s *Service) Parse(expr string, opts ...cron.ParseOption) (*cron.Expression, error) {
	all := make([]cron.ParseOption, 0, len(opts)+2)
	all = append(all, cron.WithRegistry(s.registry), cron.WithMaxIterations(s.maxIterations))
	all = append(all, opts...)
	return cron.Parse(expr, all...)
}

// IsValid reports whether expr is a valid cron expression or registered alias.
//
// PHP equivalent: Cron\CronExpression::isValidExpression($expression).
func (s *Service) IsValid(expr string) bool {
	return s.registry.IsValid(expr)
}

func (s *Service) runOptions(opts []cron.RunOption) []cron.RunOption {
	if s.defaultLoc == nil {
		return opts
	}
	all := make([]cron.RunOption, 0, len(opts)+1)
	all = append(all, cron.WithLocation(s.defaultLoc))
	all = append(all, opts...)
	return all
}

// IsDue reports whether expr is due at [date.Now](ctx) (or in the configured
// default timezone). Returns an error if expr is invalid.
//
// PHP equivalent: (new Cron\CronExpression($expr))->isDue().
func (s *Service) IsDue(ctx context.Context, expr string) (bool, error) {
	parsed, err := s.Parse(expr)
	if err != nil {
		return false, err
	}
	now := date.Now(ctx)
	if s.defaultLoc != nil {
		now = now.In(s.defaultLoc)
	}
	return parsed.IsDue(now), nil
}

// IsDueIn reports whether expr is due at [date.Now](ctx) evaluated in timezone.
//
// PHP equivalent: (new Cron\CronExpression($expr))->isDue('now', $timeZone).
func (s *Service) IsDueIn(ctx context.Context, expr, timezone string) (bool, error) {
	parsed, err := s.Parse(expr)
	if err != nil {
		return false, err
	}
	return parsed.IsDueIn(date.Now(ctx), timezone)
}

// NextRunDate computes the next run date of expr relative to [date.Now](ctx).
//
// PHP equivalent: (new Cron\CronExpression($expr))->getNextRunDate().
func (s *Service) NextRunDate(ctx context.Context, expr string, opts ...cron.RunOption) (time.Time, error) {
	parsed, err := s.Parse(expr)
	if err != nil {
		return time.Time{}, err
	}
	return parsed.NextRunDate(date.Now(ctx), s.runOptions(opts)...)
}

// PreviousRunDate computes the previous run date of expr relative to [date.Now](ctx).
//
// PHP equivalent: (new Cron\CronExpression($expr))->getPreviousRunDate().
func (s *Service) PreviousRunDate(ctx context.Context, expr string, opts ...cron.RunOption) (time.Time, error) {
	parsed, err := s.Parse(expr)
	if err != nil {
		return time.Time{}, err
	}
	return parsed.PreviousRunDate(date.Now(ctx), s.runOptions(opts)...)
}

// MultipleRunDates computes up to total run dates of expr relative to [date.Now](ctx).
//
// PHP equivalent: (new Cron\CronExpression($expr))->getMultipleRunDates($total).
func (s *Service) MultipleRunDates(ctx context.Context, expr string, total int, opts ...cron.RunOption) ([]time.Time, error) {
	parsed, err := s.Parse(expr)
	if err != nil {
		return nil, err
	}
	return parsed.MultipleRunDates(total, date.Now(ctx), s.runOptions(opts)...)
}

// NextRunDates computes up to total upcoming run dates relative to [date.Now](ctx).
func (s *Service) NextRunDates(ctx context.Context, expr string, total int, opts ...cron.RunOption) ([]time.Time, error) {
	parsed, err := s.Parse(expr)
	if err != nil {
		return nil, err
	}
	return parsed.NextRunDates(total, date.Now(ctx), s.runOptions(opts)...)
}

// PreviousRunDates computes up to total past run dates relative to [date.Now](ctx).
func (s *Service) PreviousRunDates(ctx context.Context, expr string, total int, opts ...cron.RunOption) ([]time.Time, error) {
	parsed, err := s.Parse(expr)
	if err != nil {
		return nil, err
	}
	return parsed.PreviousRunDates(total, date.Now(ctx), s.runOptions(opts)...)
}

// From returns the application's registered [*Service]. Like [laravel.ServicesOf],
// it panics when ctx does not carry an application that registered [Package].
func From(ctx context.Context) *Service {
	return laravel.ServicesOf[*Service](ctx)
}

// ConfigFrom returns a copy of the application's validated [Config].
func ConfigFrom(ctx context.Context) Config {
	return From(ctx).Config()
}

// Parse parses expr using the application's [*Service].
func Parse(ctx context.Context, expr string, opts ...cron.ParseOption) (*cron.Expression, error) {
	return From(ctx).Parse(expr, opts...)
}

// IsValid reports whether expr is valid using the application's [*Service].
func IsValid(ctx context.Context, expr string) bool {
	return From(ctx).IsValid(expr)
}

// IsDue reports whether expr is due at [date.Now](ctx) using the application's [*Service].
func IsDue(ctx context.Context, expr string) (bool, error) {
	return From(ctx).IsDue(ctx, expr)
}

// IsDueIn reports whether expr is due at [date.Now](ctx) in timezone using the application's [*Service].
func IsDueIn(ctx context.Context, expr, timezone string) (bool, error) {
	return From(ctx).IsDueIn(ctx, expr, timezone)
}

// NextRunDate computes the next run date of expr at [date.Now](ctx) using the application's [*Service].
func NextRunDate(ctx context.Context, expr string, opts ...cron.RunOption) (time.Time, error) {
	return From(ctx).NextRunDate(ctx, expr, opts...)
}

// PreviousRunDate computes the previous run date of expr at [date.Now](ctx) using the application's [*Service].
func PreviousRunDate(ctx context.Context, expr string, opts ...cron.RunOption) (time.Time, error) {
	return From(ctx).PreviousRunDate(ctx, expr, opts...)
}

// MultipleRunDates computes up to total run dates of expr at [date.Now](ctx) using the application's [*Service].
func MultipleRunDates(ctx context.Context, expr string, total int, opts ...cron.RunOption) ([]time.Time, error) {
	return From(ctx).MultipleRunDates(ctx, expr, total, opts...)
}

// NextRunDates computes up to total upcoming run dates of expr at [date.Now](ctx).
func NextRunDates(ctx context.Context, expr string, total int, opts ...cron.RunOption) ([]time.Time, error) {
	return From(ctx).NextRunDates(ctx, expr, total, opts...)
}

// PreviousRunDates computes up to total past run dates of expr at [date.Now](ctx).
func PreviousRunDates(ctx context.Context, expr string, total int, opts ...cron.RunOption) ([]time.Time, error) {
	return From(ctx).PreviousRunDates(ctx, expr, total, opts...)
}
