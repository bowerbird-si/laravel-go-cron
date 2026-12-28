# laravel-go-cron

<!-- kit:badges -->
[![CI](https://img.shields.io/github/actions/workflow/status/bowerbird-si/laravel-go-cron/ci.yml?branch=main&style=flat&logo=githubactions&logoColor=white&label=CI)](https://github.com/bowerbird-si/laravel-go-cron/actions/workflows/ci.yml) [![status: alpha](https://img.shields.io/badge/status-alpha-orange?style=flat)](#status-and-licence) [![Go reference](https://img.shields.io/badge/pkg.go.dev-reference-blue?style=flat&logo=go)](https://pkg.go.dev/github.com/bowerbird-si/laravel-go-cron) [![docs](https://img.shields.io/badge/docs-guide-blue?style=flat&logo=readthedocs)](https://oss.bowerbird.si/go-cron/) [![PHP parity: full](https://img.shields.io/badge/parity-full%20%C2%B7%20183%20fixtures-brightgreen?style=flat&logo=php)](#php-parity) [![Go 1.27](https://img.shields.io/badge/Go-1.27-blue?style=flat&logo=go)](#compatibility) [![Licence: MIT](https://img.shields.io/badge/licence-MIT-blue?style=flat)](LICENSE) [![Discord](https://img.shields.io/badge/community-Discord-5865F2?style=flat&logo=discord)](https://bowerbird.si/community)
<!-- /kit:badges -->

Go port of [`dragonmantank/cron-expression`](https://github.com/dragonmantank/cron-expression): parse and validate cron expressions, check due times, and compute next and previous run dates with timezones and DST.

It aims to produce the same output as the PHP package on Laravel for Go, and is tested against fixtures
that PHP itself generates.

## Quick start

```sh
go get github.com/bowerbird-si/laravel-go-cron
```

```go
package cron_test

import (
	"fmt"
	"time"

	cron "github.com/bowerbird-si/laravel-go-cron"
)

// The quick start: the README shows this example, and CI runs it.
func Example() {
	expr, err := cron.Parse("0 9 * * MON-FRI")
	if err != nil {
		panic(err)
	}

	now := time.Date(2026, 6, 12, 10, 0, 0, 0, time.UTC) // Friday 10:00 UTC
	next, err := expr.NextRunDate(now)
	if err != nil {
		panic(err)
	}

	fmt.Println(expr.IsDue(now), next.Format(time.RFC3339))
	// Output: false 2026-06-15T09:00:00Z
}
```

The same code is in [`example_test.go`](example_test.go); CI compiles it, and runs it when it has an `// Output:` line.

## PHP parity

<!-- kit:parity -->
Follows [dragonmantank/cron-expression](https://github.com/dragonmantank/cron-expression) 3.6.1 (commit `4189372ffeff`).

| Parity level | Abilities | Covered | Diverged | Planned | PHP fixtures | Last verified |
| --- | --- | --- | --- | --- | --- | --- |
| full | 23 | 21 | 2 | 0 | 183 | 2026-12-14 |

Every ability is listed in [`parity.toml`](https://github.com/bowerbird-si/laravel-go-cron/blob/main/parity.toml), with the tests that cover it or the reason it differs.
<!-- /kit:parity -->

## Differences from PHP

- **Day-of-month `LW` (`field.dom.last_weekday`):** PHP `dragonmantank/cron-expression` v3.6.1 casts `'L'` to `0` when evaluating `LW` and rolls into the previous month (`dragonmantank/cron-expression#168`). This port evaluates the actual last weekday (Monday through Friday) of the month.
- **Custom field factories and field classes (`field.custom_factory`):** PHP exposes `FieldFactoryInterface`, `FieldInterface`, and concrete `*Field` classes for runtime injection. This port uses a fixed, typed five-field parser/evaluator and `cron.ValidateField`.
- **DOM+DOW union ordering, deduplication, and iteration budget:** When both day-of-month and day-of-week are restricted, PHP's `getRunDate` merges both branches without deduplicating overlapping timestamps, sorts by wall-clock string (which can reorder DST fall-back folds across `nth`), and resets each branch to the default 1000-iteration budget. This port merges both branches chronologically by UTC instant, deduplicates overlapping matches so `WithNth` always selects the distinct `nth`-th run, and propagates the expression's configured `MaxIterations` budget to both branches.
- **Short-month `<day>W`, `SUN-2`, and signed steps:** In months shorter than `<day>` (for example `31W` in February), PHP rolls the date into the next month via `DateTime::createFromFormat` while this port skips months without that day. For `SUN-2`, PHP fails to match because literal conversion runs after splitting on `-`, whereas this port evaluates Sunday through Tuesday (`0-2`). Signed step tokens like `*/+2` are rejected; steps must be unsigned 32-bit positive integers (`1..2147483647`).
- **Immutability and concurrency-safe aliases:** `*cron.Expression` values are immutable (`WithPart` and `WithMaxIterations` return a new `*Expression`), and custom aliases live on a concurrency-safe `*cron.Registry` (or per-application `laravelcron.Package`) instead of mutable process-wide globals. Registering an alias pointing to another alias (for example `RegisterAlias("@close", "@daily")`) resolves and stores the canonical five-field expression so parsing always succeeds.
- **Hard parsing and iteration bounds:** Inputs are bounded (`MaxExpressionLength = 1024`, `MaxFieldLength = 256`, `MaxListItems = 128`, `MaxAllowedIterations = 100_000`, `MaxMultipleRunDates = 10_000`, `MaxAliasLength = 64`, `MaxAliases = 256`), and rejected oversized inputs are truncated in error values so rejection allocates O(1) memory.
- **32-bit target (`GOARCH=386`):** The dependency-free root `cron` package builds and passes all tests on `GOARCH=386`; `laravelcron` is excluded from `test-386` because `go.laravel.com@v0.7.0/pagination` overflows 32-bit `int`.

## Installation and configuration

Install the module with Go 1.27 or newer:

```sh
go get github.com/bowerbird-si/laravel-go-cron
```

- Use `github.com/bowerbird-si/laravel-go-cron` directly in any Go service or CLI with zero third-party dependencies.
- Register `github.com/bowerbird-si/laravel-go-cron/laravelcron` in `laravel.Options.Packages` for custom `@`-macro configuration, default timezone, Laravel's testable application clock (`date.Now`), and `laravelcron.Rule()` form validation.

See the [guide](https://github.com/bowerbird-si/laravel-go-cron/blob/main/docs/index.md) for syntax, DST transitions, bounds, cookbook recipes, and PHP migration notes.

## Compatibility

<!-- kit:compatibility -->
| Module | Framework | Lowest supported | Latest tested | Go |
| --- | --- | --- | --- | --- |
| `github.com/bowerbird-si/laravel-go-cron` | `go.laravel.com` v0.7.0 | v0.7.0 | v0.7.0 | 1.27 |
<!-- /kit:compatibility -->

<!-- kit:counts -->
39 tests · 183 PHP fixtures · 2 fuzz targets (counted by `kit readme`)
<!-- /kit:counts -->

<!-- kit:related -->
## Related packages

- [`laravel-rust-cron`](https://github.com/bowerbird-si/laravel-rust-cron): the Rust version of this package.
<!-- /kit:related -->

## Contributing

Issues and pull requests are welcome, of any size: bug reports, failing test cases, docs fixes, new
features. Contributions written with AI coding agents are welcome too; please say what you checked. Run
`scripts/kit ci` before opening a pull request, and see [CONTRIBUTING.md](CONTRIBUTING.md). If you aren't
sure, open an issue first.

## Credits

Based on [dragonmantank/cron-expression](https://github.com/dragonmantank/cron-expression). Its licence notice is in [NOTICE](NOTICE).

## Status and licence

Maintenance status: active.

<!-- kit:licence -->
Licence: [MIT](LICENSE).
<!-- /kit:licence -->

Community package, not affiliated with Laravel.
