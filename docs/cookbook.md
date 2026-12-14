# Cookbook

Task-oriented recipes for validating user schedules in HTTP endpoints, managing tenant-specific aliases, computing DST-safe run previews, and testing time-dependent handlers.

Every recipe below is verified by `cookbook_test.go` and `laravelcron/cookbook_test.go` in CI.

## Preview upcoming runs in an HTTP API

**Goal:** accept a user-supplied cron expression and IANA timezone in a JSON endpoint, validate the expression with `laravelcron.Rule()`, and return the next five matching run dates.

**Setup:** register `laravelcron.New()` in `laravel.Options.Packages` and mount a JSON API route.

```go
type previewRequest struct {
	Schedule string `json:"schedule"`
	Timezone string `json:"timezone"`
}

func (f *previewRequest) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Schedule, rule.Required, laravelcron.Rule()),
		rule.Field(&f.Timezone, rule.Required, rule.String),
	)
}

func previewHandler(r *web.Request) *web.Response {
	var form previewRequest
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}

	runs, err := laravelcron.NextRunDates(r, form.Schedule, 5, cron.WithTimezone(form.Timezone))
	if errors.Is(err, cron.ErrInvalidTimezone) {
		return web.JSON(map[string]string{"error": "unknown timezone"}).WithStatus(http.StatusUnprocessableEntity)
	}
	if err != nil {
		return web.Abort(http.StatusInternalServerError)
	}

	formatted := make([]string, len(runs))
	for i, ts := range runs {
		formatted[i] = ts.Format(time.RFC3339)
	}
	return web.JSON(map[string]any{"runs": formatted})
}
```

**How it works and pitfalls:** `laravelcron.Rule()` rejects malformed expressions and oversized inputs (`> 1024` bytes or `> 128` list items) before the handler runs. Always check `errors.Is(err, cron.ErrInvalidTimezone)` so unknown user-supplied timezones return HTTP 422 rather than HTTP 500.

## Define scoped custom aliases without global state

**Goal:** let a subsystem or tenant register custom `@`-macros without affecting other tenants or parallel tests.

```go
reg := cron.NewRegistry()
if err := reg.RegisterAlias("@billing_close", "0 18 LW * *"); err != nil {
	return err
}

expr, err := reg.Parse("@billing_close")
if err != nil {
	return err
}

// February 2026 ends on Saturday the 28th, so LW resolves to Friday the 27th.
next, err := expr.NextRunDate(time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC))
if err != nil {
	return err
}
fmt.Println(next.Format(time.RFC3339))
// 2026-02-27T18:00:00Z
```

**How it works and pitfalls:** each `*cron.Registry` has its own `sync.RWMutex` and enforces a cap of `cron.MaxAliases` (256) custom aliases. Built-in aliases (`@daily`, `@weekly`, etc.) are always available and cannot be overwritten or unregistered.

## Compute runs across a DST spring-forward weekend

**Goal:** schedule a Sunday 01:00 London maintenance job and list its exact RFC 3339 timestamps across the March DST switch.

```go
expr, err := cron.Parse("0 1 * * 0")
if err != nil {
	return err
}

loc, err := time.LoadLocation("Europe/London")
if err != nil {
	return err
}

start := time.Date(2021, 3, 20, 0, 0, 0, 0, loc)
runs, err := expr.NextRunDates(3, start)
if err != nil {
	return err
}
// 2021-03-21T01:00:00Z
// 2021-03-28T02:00:00+01:00  (01:00 was skipped by BST start)
// 2021-04-04T01:00:00+01:00
```

**How it works and pitfalls:** on 2021-03-28 in `Europe/London`, clocks jump from `00:59+00:00` straight to `02:00+01:00`. Passing a `time.Time` in `loc` (or `cron.WithTimezone("Europe/London")`) keeps wall-clock alignment after the switch and fires the skipped 01:00 slot at `02:00+01:00`, matching PHP `dragonmantank/cron-expression`.

## Test due checks with a frozen Laravel clock

**Goal:** verify a handler or background job triggers only on the exact minute a schedule is due, without sleeping.

```go
frozen := time.Date(2026, 6, 15, 9, 0, 42, 0, time.UTC) // Monday 09:00:42 UTC
client := laraveltest.New(t, laravel.Options{
	Packages: []laravel.Package{
		laravelcron.New(func(cfg *laravelcron.Config) {
			cfg.Timezone = "UTC"
		}),
	},
}).TravelTo(frozen)

due, err := laravelcron.IsDue(client.Context(), "0 9 * * MON-FRI")
if err != nil {
	t.Fatal(err)
}
// due == true (seconds are dropped before checking)
```

**How it works and pitfalls:** `IsDue` truncates seconds and subseconds from `date.Now(ctx)`, matching PHP's once-per-minute evaluation contract. Calling `TravelTo` freezes the application clock for the test without affecting parallel tests.
