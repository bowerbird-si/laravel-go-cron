package laravelcron_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	cron "github.com/bowerbird-si/laravel-go-cron"
	"github.com/bowerbird-si/laravel-go-cron/laravelcron"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

func TestPackageRegistersServiceAndClockHelpers(t *testing.T) {
	t.Parallel()

	pkg := laravelcron.New(func(cfg *laravelcron.Config) {
		cfg.Timezone = "America/New_York"
		cfg.MaxIterations = 2000
		cfg.Aliases = map[string]string{
			"@workday": "0 9 * * MON-FRI",
		}
	})

	// Reuse the same Package across two independent applications (zero-value too).
	frozen := time.Date(2026, 6, 12, 13, 0, 0, 0, time.UTC) // 09:00 EDT in America/New_York (Friday)
	app1 := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{pkg},
	}).TravelTo(frozen)
	app2 := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{&laravelcron.Package{}},
	}).TravelTo(frozen)

	ctx1 := app1.Context()
	cfg := laravelcron.ConfigFrom(ctx1)
	if cfg.Timezone != "America/New_York" || cfg.MaxIterations != 2000 {
		t.Fatalf("unexpected ConfigFrom: %+v", cfg)
	}
	// Mutating returned Config.Aliases must not affect the service.
	cfg.Aliases["@leaked"] = "* * * * *"
	if laravelcron.IsValid(ctx1, "@leaked") {
		t.Error("mutating ConfigFrom().Aliases leaked into Service")
	}

	if !laravelcron.IsValid(ctx1, "@workday") {
		t.Fatal("expected @workday alias to be valid")
	}
	due, err := laravelcron.IsDue(ctx1, "@workday")
	if err != nil || !due {
		t.Errorf("IsDue(@workday) at 09:00 EDT = (%v, %v), want (true, nil)", due, err)
	}
	dueUTC, err := laravelcron.IsDueIn(ctx1, "@workday", "UTC")
	if err != nil || dueUTC {
		t.Errorf("IsDueIn(@workday, UTC) at 13:00 UTC = (%v, %v), want (false, nil)", dueUTC, err)
	}

	next, err := laravelcron.NextRunDate(ctx1, "@workday")
	if err != nil {
		t.Fatalf("NextRunDate failed: %v", err)
	}
	if got := next.Format(time.RFC3339); got != "2026-06-15T09:00:00-04:00" {
		t.Errorf("NextRunDate = %s, want 2026-06-15T09:00:00-04:00", got)
	}

	prev, err := laravelcron.PreviousRunDate(ctx1, "@workday")
	if err != nil {
		t.Fatalf("PreviousRunDate failed: %v", err)
	}
	if got := prev.Format(time.RFC3339); got != "2026-06-11T09:00:00-04:00" {
		t.Errorf("PreviousRunDate = %s, want 2026-06-11T09:00:00-04:00", got)
	}

	runs, err := laravelcron.NextRunDates(ctx1, "@workday", 2, cron.WithAllowCurrent(true))
	if err != nil || len(runs) != 2 {
		t.Fatalf("NextRunDates = (%v, %v), want 2 entries", runs, err)
	}
	if runs[0].Format(time.RFC3339) != "2026-06-12T09:00:00-04:00" ||
		runs[1].Format(time.RFC3339) != "2026-06-15T09:00:00-04:00" {
		t.Errorf("unexpected NextRunDates: %v", runs)
	}

	prevRuns, err := laravelcron.PreviousRunDates(ctx1, "@workday", 2)
	if err != nil || len(prevRuns) != 2 {
		t.Fatalf("PreviousRunDates = (%v, %v), want 2 entries", prevRuns, err)
	}
	if prevRuns[0].Format(time.RFC3339) != "2026-06-11T09:00:00-04:00" {
		t.Errorf("unexpected PreviousRunDates[0]: %s", prevRuns[0].Format(time.RFC3339))
	}

	multi, err := laravelcron.MultipleRunDates(ctx1, "@workday", 2, cron.WithInvert(true))
	if err != nil || len(multi) != 2 || !multi[0].Equal(prevRuns[0]) {
		t.Errorf("MultipleRunDates invert mismatch: %v (%v)", multi, err)
	}

	// Zero-value Package does not see app1's custom aliases.
	ctx2 := app2.Context()
	if laravelcron.IsValid(ctx2, "@workday") {
		t.Error("app2 unexpectedly saw app1's custom alias")
	}
	if !laravelcron.IsValid(ctx2, "@daily") {
		t.Error("app2 should support built-in @daily")
	}
}

func TestPackageRejectsInvalidConfig(t *testing.T) {
	t.Parallel()

	if err := (&laravelcron.Package{}).Register(nil); err == nil {
		t.Error("Register(nil) returned nil, want error")
	}

	badConfigs := []struct {
		name string
		fn   func(*laravelcron.Config)
	}{
		{"invalid timezone", func(c *laravelcron.Config) { c.Timezone = "No/Such_Zone" }},
		{"zero iterations", func(c *laravelcron.Config) { c.MaxIterations = 0 }},
		{"huge iterations", func(c *laravelcron.Config) { c.MaxIterations = cron.MaxAllowedIterations + 1 }},
		{"invalid alias name", func(c *laravelcron.Config) { c.Aliases = map[string]string{"bad": "* * * * *"} }},
		{"invalid alias expr", func(c *laravelcron.Config) { c.Aliases = map[string]string{"@bad": "not valid"} }},
	}

	for _, tc := range badConfigs {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			app, err := laravel.New(laravel.Options{
				Config: laraveltest.Config(),
				Packages: []laravel.Package{
					laravelcron.New(tc.fn),
				},
			})
			if err == nil {
				_ = app.Close()
				t.Fatalf("laravel.New with %s succeeded, want error", tc.name)
			}
		})
	}
}

func TestFromPanicsWithoutRegisteredPackage(t *testing.T) {
	t.Parallel()

	defer func() {
		if recover() == nil {
			t.Fatal("expected From(context.Background()) to panic")
		}
	}()
	_ = laravelcron.From(context.Background())
}

type scheduleForm struct {
	Schedule string `json:"schedule"`
	Optional string `json:"optional"`
}

func (f *scheduleForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Schedule, rule.Required, laravelcron.Rule()),
		rule.Field(&f.Optional, laravelcron.Rule().Message(":attribute is not a valid cron schedule.")),
	)
}

func TestValidationRuleEndToEndHTTP(t *testing.T) {
	t.Parallel()

	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{
			laravelcron.New(func(cfg *laravelcron.Config) {
				cfg.Aliases = map[string]string{
					"@workday": "0 9 * * MON-FRI",
				}
			}),
		},
		Routes: laravel.Routes{
			API: func(r *routing.Router, _ *config.Config) {
				r.Post("/schedules", func(r *web.Request) *web.Response {
					var form scheduleForm
					if err := r.ValidateInto(&form); err != nil {
						return web.Fail(err)
					}
					parsed, err := laravelcron.Parse(r, form.Schedule)
					if err != nil {
						return web.Abort(http.StatusInternalServerError)
					}
					return web.JSON(map[string]string{
						"expression": parsed.Expression(),
					})
				})
			},
		},
	})

	// Valid custom alias + omitted optional field
	res := client.PostJSON("/api/schedules", map[string]any{
		"schedule": "@workday",
	})
	res.AssertStatus(http.StatusOK)
	res.AssertJSONPath("expression", "0 9 * * MON-FRI")

	// Invalid schedule fails with default message
	resBad := client.PostJSON("/api/schedules", map[string]any{
		"schedule": "not a cron",
	})
	resBad.AssertStatus(http.StatusUnprocessableEntity)
	resBad.AssertJSONPath("errors.schedule.0", "schedule must be a valid cron expression.")

	// Invalid optional field fails with custom message
	resOpt := client.PostJSON("/api/schedules", map[string]any{
		"schedule": "@daily",
		"optional": "0 24 * * *",
	})
	resOpt.AssertStatus(http.StatusUnprocessableEntity)
	resOpt.AssertJSONPath("errors.optional.0", "optional is not a valid cron schedule.")

	// Non-string value fails cleanly
	resType := client.PostJSON("/api/schedules", map[string]any{
		"schedule": 12345,
	})
	resType.AssertStatus(http.StatusUnprocessableEntity)

	// Standalone Rule().WithRegistry works without Package registered
	reg := cron.NewRegistry()
	if err := reg.RegisterAlias("@standalone", "*/10 * * * *"); err != nil {
		t.Fatal(err)
	}
	var standalone struct {
		Expr string `json:"expr"`
	}
	standalone.Expr = "@standalone"
	if errs, err := validation.Validate(context.Background(), &standalone,
		rule.Field(&standalone.Expr, laravelcron.Rule().WithRegistry(reg)),
	); err != nil || len(errs) != 0 {
		t.Errorf("standalone rule failed: errs=%v err=%v", errs, err)
	}
	standalone.Expr = "invalid"
	if errs, err := validation.Validate(context.Background(), &standalone,
		rule.Field(&standalone.Expr, laravelcron.Rule().WithRegistry(reg)),
	); err != nil || len(errs) == 0 {
		t.Errorf("standalone invalid = (errs=%v, err=%v), want validation failure", errs, err)
	}

	// Defined string type passes when valid and fails when invalid
	type cronSpec string
	var typedForm struct {
		Spec cronSpec `json:"spec"`
	}
	typedForm.Spec = "@daily"
	if errs, err := validation.Validate(context.Background(), &typedForm,
		rule.Field(&typedForm.Spec, laravelcron.Rule().WithRegistry(reg)),
	); err != nil || len(errs) != 0 {
		t.Errorf("defined string type @daily failed: errs=%v err=%v", errs, err)
	}
	typedForm.Spec = "bad"
	if errs, err := validation.Validate(context.Background(), &typedForm,
		rule.Field(&typedForm.Spec, laravelcron.Rule().WithRegistry(reg)),
	); err != nil || len(errs) == 0 {
		t.Errorf("defined string type bad = (errs=%v, err=%v), want failure", errs, err)
	}

	// Nil *string is skipped on optional field; empty slice and empty map fail validation
	var ptrForm struct {
		Optional *string `json:"optional"`
		AnyField any     `json:"any_field"`
	}
	ptrForm.Optional = nil
	ptrForm.AnyField = nil
	if errs, err := validation.Validate(context.Background(), &ptrForm,
		rule.Field(&ptrForm.Optional, laravelcron.Rule().WithRegistry(reg)),
		rule.Field(&ptrForm.AnyField, laravelcron.Rule().WithRegistry(reg)),
	); err != nil || len(errs) != 0 {
		t.Errorf("nil optional fields failed: errs=%v err=%v", errs, err)
	}
	for _, nonStr := range []any{[]string{}, map[string]any{}, 0, false} {
		ptrForm.AnyField = nonStr
		if errs, err := validation.Validate(context.Background(), &ptrForm,
			rule.Field(&ptrForm.AnyField, laravelcron.Rule().WithRegistry(reg)),
		); err != nil || len(errs) == 0 {
			t.Errorf("non-string optional value %#v = (errs=%v, err=%v), want failure", nonStr, errs, err)
		}
	}
}
