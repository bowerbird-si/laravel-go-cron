# Getting started

Install `laravel-go-cron`, parse your first five-field cron expression in Go, and wire the `laravelcron` package into a Laravel for Go application.

## Prerequisites

- Go 1.27 or newer (see `go.mod` for the minimum tested toolchain). The root `cron` package also builds and passes tests on 32-bit `GOARCH=386`; the `laravelcron` adapter requires 64-bit targets because `go.laravel.com@v0.3.0/pagination` overflows 32-bit `int`.
- IANA timezone data on your host or `_ "time/tzdata"` imported in your binary when evaluating named timezones (`go.laravel.com/date` already embeds `time/tzdata`).

## Installation

Add the module to your project:

```sh
go get github.com/bowerbird-si/laravel-go-cron
```

## Parse and evaluate an expression

The root `cron` package has zero third-party dependencies. Parse a five-field expression or built-in `@`-macro, check whether a timestamp is due, and compute the next or previous matching run date:

```go
package main

import (
	"fmt"
	"log"
	"time"

	cron "github.com/bowerbird-si/laravel-go-cron"
)

func main() {
	expr, err := cron.Parse("0 9 * * MON-FRI")
	if err != nil {
		log.Fatal(err)
	}

	now := time.Date(2026, 6, 12, 10, 0, 0, 0, time.UTC) // Friday 10:00 UTC
	next, err := expr.NextRunDate(now)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(expr.IsDue(now), next.Format(time.RFC3339))
	// false 2026-06-15T09:00:00Z
}
```

`*cron.Expression` values are immutable and safe to share across goroutines.

## Add the Laravel for Go adapter

Register `laravelcron.New(...)` in `laravel.Options.Packages` to install the application service, custom `@`-macros, default timezone, and validation rule:

```go
app, err := laravel.New(laravel.Options{
	Packages: []laravel.Package{
		laravelcron.New(func(cfg *laravelcron.Config) {
			cfg.Timezone = "UTC"
			cfg.Aliases = map[string]string{
				"@workday": "0 9 * * MON-FRI",
			}
		}),
	},
})
```

Once registered, call `laravelcron.NextRunDate(ctx, "@workday")` or attach `laravelcron.Rule()` to form fields.

## Handling errors

Match error categories with `errors.Is` and inspect structured details with `errors.As`:

```go
expr, err := cron.Parse("0 24 * * *")
if errors.Is(err, cron.ErrInvalidField) {
	var ce *cron.Error
	if errors.As(err, &ce) && ce.HasPosition {
		fmt.Printf("field %s failed: %s\n", ce.Position, ce.Message)
	}
}
```

## Next

- Read [Syntax, timezones, and bounds](syntax-and-dst.md) for `L`, `W`, `LW`, `#`, `?`, DST handling, and input caps.
- Read [Laravel integration](laravel.md) for configuration, validation rules, and clock testing.
- Read [Cookbook](cookbook.md) for complete end-to-end patterns.
