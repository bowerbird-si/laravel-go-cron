# laravel-go-cron

<!-- kit:badges -->
[![CI](https://img.shields.io/github/actions/workflow/status/bowerbird-si/laravel-go-cron/ci.yml?branch=main&style=flat&logo=githubactions&logoColor=white&label=CI)](https://github.com/bowerbird-si/laravel-go-cron/actions/workflows/ci.yml) [![status: pre-release](https://img.shields.io/badge/status-pre--release-orange?style=flat)](#status-and-licence) [![docs](https://img.shields.io/badge/docs-guide-blue?style=flat&logo=readthedocs)](https://github.com/bowerbird-si/laravel-go-cron/blob/main/docs/index.md) [![PHP parity: full](https://img.shields.io/badge/parity-full%20%C2%B7%20183%20fixtures-brightgreen?style=flat&logo=php)](#php-parity) [![Go 1.27](https://img.shields.io/badge/Go-1.27-blue?style=flat&logo=go)](#compatibility) [![Licence: MIT](https://img.shields.io/badge/licence-MIT-blue?style=flat)](LICENSE)
<!-- /kit:badges -->

Go port of [`dragonmantank/cron-expression`](https://github.com/dragonmantank/cron-expression): parse and validate cron expressions, check due times, and compute next and previous run dates with timezones and DST.

It aims to produce the same output as the PHP package on Laravel for Go, and is tested against fixtures
that PHP itself generates.

**Status:** in development, not released yet.

## Quick start

```sh
go get github.com/bowerbird-si/laravel-go-cron
```

```go
package cron_test

import (
	"fmt"

	"github.com/bowerbird-si/laravel-go-cron"
)

// The quick start: the README shows this example, and CI runs it.
func Example() {
	fmt.Println(cron.Version != "")
	// Output: true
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
- **Custom field factories (`field.custom_factory`):** PHP allows injecting a custom `FieldFactoryInterface` / `FieldInterface`. This port uses a fixed, typed five-field parser and evaluator.
- **Immutability and concurrency-safe aliases:** `*cron.Expression` values are immutable (`WithPart` and `WithMaxIterations` return a new `*Expression`), and custom aliases live on a concurrency-safe `*cron.Registry` (or per-application `laravelcron.Package`) instead of mutable process-wide globals.
- **Hard parsing and iteration bounds:** Inputs are bounded (`MaxExpressionLength = 1024`, `MaxFieldLength = 256`, `MaxListItems = 128`, `MaxAllowedIterations = 100_000`, `MaxMultipleRunDates = 10_000`, `MaxAliasLength = 64`, `MaxAliases = 256`) so untrusted inputs cannot cause unbounded memory or CPU use.

## Installation and configuration

See the [guide](https://github.com/bowerbird-si/laravel-go-cron/blob/main/docs/index.md).

## Compatibility

<!-- kit:compatibility -->
| Module | Framework | Lowest supported | Latest tested | Go |
| --- | --- | --- | --- | --- |
| `github.com/bowerbird-si/laravel-go-cron` | `go.laravel.com` v0.3.0 | v0.3.0 | v0.3.0 | 1.27 |
<!-- /kit:compatibility -->

<!-- kit:counts -->
30 tests · 183 PHP fixtures · 2 fuzz targets (counted by `kit readme`)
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
