package laravelcron_test

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/bowerbird-si/laravel-go-cron/laravelcron"
	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
)

// Register laravelcron in a Laravel for Go application with a custom alias and
// default timezone, then compute the next run date using the application clock.
func Example() {
	app, err := laravel.New(laravel.Options{
		Config: laraveltest.Config(),
		Packages: []laravel.Package{
			laravelcron.New(func(cfg *laravelcron.Config) {
				cfg.Timezone = "UTC"
				cfg.Aliases = map[string]string{
					"@workday": "0 9 * * MON-FRI",
				}
			}),
		},
	})
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = app.Close() }()

	ctx := app.Context(context.Background())

	expr, err := laravelcron.Parse(ctx, "@workday")
	if err != nil {
		log.Fatal(err)
	}
	next, err := expr.NextRunDate(time.Date(2026, 6, 12, 10, 0, 0, 0, time.UTC))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(expr.Expression(), next.Format(time.RFC3339))
	// Output: 0 9 * * MON-FRI 2026-06-15T09:00:00Z
}
