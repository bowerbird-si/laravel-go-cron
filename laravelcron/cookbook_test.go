package laravelcron_test

import (
	"errors"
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

func TestCookbookHTTPPreviewEndpoint(t *testing.T) {
	t.Parallel()

	frozen := time.Date(2026, 6, 12, 10, 0, 0, 0, time.UTC)
	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{laravelcron.New()},
		Routes: laravel.Routes{
			API: func(r *routing.Router, _ *config.Config) {
				r.Post("/preview", func(r *web.Request) *web.Response {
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
				})
			},
		},
	}).TravelTo(frozen)

	res := client.PostJSON("/api/preview", map[string]any{
		"schedule": "0 9 * * MON-FRI",
		"timezone": "UTC",
	})
	res.AssertStatus(http.StatusOK)
	res.AssertJSONPath("runs.0", "2026-06-15T09:00:00Z")
	res.AssertJSONPath("runs.4", "2026-06-19T09:00:00Z")

	badTZ := client.PostJSON("/api/preview", map[string]any{
		"schedule": "0 9 * * MON-FRI",
		"timezone": "No/Such_Zone",
	})
	badTZ.AssertStatus(http.StatusUnprocessableEntity)
}

func TestCookbookFrozenClockIsDue(t *testing.T) {
	t.Parallel()

	frozen := time.Date(2026, 6, 15, 9, 0, 42, 0, time.UTC)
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
	if !due {
		t.Error("expected Monday 09:00:42 UTC to be due for '0 9 * * MON-FRI'")
	}
}
