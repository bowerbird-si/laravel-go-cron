# Troubleshooting

Diagnose common parsing failures, impossible-date errors, timezone loading problems, validation mismatches, and DST edge cases.

## `cron.ErrInvalidField` on `0/5` or `1/10`

**Symptom:** `cron.Parse("0/5 * * * *")` or `cron.Parse("1/10 * * * *")` fails with `cron.ErrInvalidField`.

**Cause:** Matching PHP `dragonmantank/cron-expression` v3.6.1, a plain number cannot precede `/` in a step expression.

**Fix:** Use a wildcard (`*/5`) or an explicit range (`0-59/5`, `1-59/10`).

## `cron.ErrInvalidExpression` on `0 8 ? * ?` or 6-field expressions

**Symptom:** Expressions with two `?` wildcards or a leading seconds field (`0 */5 * * * *`) fail to parse.

**Cause:** `laravel-go-cron` parses standard five-field cron expressions (`minute hour day month weekday`). The `?` placeholder is allowed in day-of-month or day-of-week, never in both simultaneously, and never in minute, hour, or month.

**Fix:** Drop the seconds field (or use `*` on one of the two day fields, such as `0 8 ? * *` or `0 8 * * ?`).

## `cron.ErrImpossibleExpression` on rare or impossible dates

**Symptom:** `NextRunDate` or `PreviousRunDate` returns `cron.ErrImpossibleExpression`.

**Cause:** Either the date cannot occur on the Gregorian calendar (for example `0 0 30 2 *`, February 30), or finding the next match required more than the default `1000` iterations (for example skipping many years with `WithNth` or far-future dates).

**Fix:** Check the expression for impossible month/day combinations. If the schedule is valid but sparse, raise the iteration cap with `cron.WithMaxIterations(5000)` (up to `cron.MaxAllowedIterations`, `100000`).

## `cron.ErrInvalidTimezone` in minimal containers

**Symptom:** `cron.WithTimezone("Europe/London")` or `IsDueIn` fails with `cron.ErrInvalidTimezone` inside a scratch or distroless container even though the timezone name is valid.

**Cause:** The root `cron` package imports only the Go standard library and relies on the host's IANA zoneinfo database unless the binary embeds it.

**Fix:** Import `_ "time/tzdata"` in your `main` package (applications that already use `laravelcron` or `go.laravel.com/date` embed `time/tzdata` automatically).

## `laravelcron.From` panics at runtime

**Symptom:** Calling `laravelcron.From(ctx)`, `laravelcron.IsDue(ctx, ...)`, or `laravelcron.Rule()` panics.

**Cause:** Either `ctx` does not carry a Laravel application scope, or `laravelcron.New()` was not added to `laravel.Options.Packages`.

**Fix:** Add `laravelcron.New()` to `laravel.Options.Packages` and pass a request or application context. For standalone validation outside a Laravel app, use `laravelcron.Rule().WithRegistry(cron.NewRegistry())`.

## Unexpected fire time during DST spring-forward or fall-back

**Symptom:** A job scheduled for `0 1 * * 0` in `Europe/London` reports `02:00+01:00` on the March DST Sunday, or `30 */1 * * *` in `America/Chicago` fires twice at `01:30` in November.

**Cause:** This matches PHP `dragonmantank/cron-expression` DST semantics: a skipped hour fires at the first valid minute after the spring-forward gap, and an ambiguous fall-back hour fires in both the DST and standard-time folds.

**Fix:** If your job must never run twice during fall-back or must follow fixed UTC intervals, evaluate in UTC (`cron.WithTimezone("UTC")`) or deduplicate executions by wall-clock window in your job runner.
