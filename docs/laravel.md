# Laravel integration

Register `laravelcron.Package` in a Laravel for Go application to share custom `@`-macros, configure a default timezone and iteration budget, validate forms, and test schedules with `laraveltest.TravelTo`.

## Registering the package

Install `laravelcron.New(...)` in `laravel.Options.Packages`:

```go
app, err := laravel.New(laravel.Options{
	Packages: []laravel.Package{
		laravelcron.New(func(cfg *laravelcron.Config) {
			cfg.Timezone = "America/New_York"
			cfg.MaxIterations = 2000
			cfg.Aliases = map[string]string{
				"@workday": "0 9 * * MON-FRI",
			}
			cfg.Message = ":attribute must be a valid five-field cron schedule."
		}),
	},
})
```

The zero value `&laravelcron.Package{}` installs `laravelcron.DefaultConfig()` (default timezone from the clock, `MaxIterations = 1000`, built-in `@`-macros only, and `DefaultValidationMessage`).

`Package.Register` validates the timezone, iteration cap, and every alias at application startup. An invalid timezone, out-of-range iteration cap, malformed alias name, or invalid alias expression prevents the application from booting.

### Configuration reference

| Field | Default | Notes |
| --- | --- | --- |
| `Timezone` | `""` (clock location) | Optional IANA timezone applied to run-date calls unless overridden by `cron.WithTimezone` or `cron.WithLocation`. |
| `MaxIterations` | `1000` | Default iteration budget (`1..cron.MaxAllowedIterations`). |
| `Aliases` | `nil` | Custom `@`-macros registered into the application's `*cron.Registry`. |
| `Message` | `":attribute must be a valid cron expression."` | Default error template for `laravelcron.Rule()`. |

## Context helpers and the application clock

Every context helper resolves the application's `*laravelcron.Service` via `laravelcron.From(ctx)` and reads the current time through `date.Now(ctx)`:

- `laravelcron.Parse(ctx, expr, opts...)`
- `laravelcron.IsValid(ctx, expr)`
- `laravelcron.IsDue(ctx, expr)` and `laravelcron.IsDueIn(ctx, expr, timezone)`
- `laravelcron.NextRunDate(ctx, expr, opts...)`
- `laravelcron.PreviousRunDate(ctx, expr, opts...)`
- `laravelcron.MultipleRunDates(ctx, expr, total, opts...)`
- `laravelcron.NextRunDates(ctx, expr, total, opts...)`
- `laravelcron.PreviousRunDates(ctx, expr, total, opts...)`

Because these helpers read `date.Now(ctx)`, tests can freeze or advance time deterministically with `laraveltest.TravelTo` without sleeping or passing clock parameters manually.

## Validating form input

Attach `laravelcron.Rule()` in your form's `Rules()` method:

```go
type ScheduleForm struct {
	Cron string `json:"cron"`
}

func (f *ScheduleForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Cron, rule.Required, laravelcron.Rule()),
	)
}
```

- Accepts `string`, defined string types (such as `type CronSpec string`), and pointers to them.
- Missing, `nil`, or blank string fields are skipped unless paired with `rule.Required`, matching Laravel for Go's standard validation rules.
- Non-string values (including numbers, booleans, empty slices, and empty maps) fail validation cleanly.
- Custom aliases registered in `laravelcron.Config.Aliases` are accepted automatically.
- Override the message per field with `laravelcron.Rule().Message(":attribute is not a valid schedule.")`.
- Use `laravelcron.Rule().WithRegistry(reg)` to validate against an explicit `*cron.Registry` without a registered `laravelcron.Package`.
