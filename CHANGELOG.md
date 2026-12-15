# Changelog

All notable changes to this package. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow the package standards'
versioning rules: while the version is `0.x`, a minor release may break, a patch never does.

## [Unreleased]

## [0.1.0] - 2026-12-15

Requires Go 1.27 or newer. The optional `laravelcron` adapter requires `go.laravel.com` v0.3.0.

### Added

- Dependency-free root package `cron` porting `dragonmantank/cron-expression` v3.6.1:
  - Five-field cron parser and validator (`*`, lists, ranges, steps, large-step wrap-around, `JAN`-`DEC` and `MON`-`SUN` literals, `0`/`7` Sunday, `?`, `L`, `<day>W`, `LW`, `<dow>L`, `<dow>#<nth>`) and the seven built-in `@`-macros (`@yearly`, `@annually`, `@monthly`, `@weekly`, `@daily`, `@midnight`, `@hourly`).
  - Immutable `*Expression` with O(1) `IsDue`/`IsDueIn`, `NextRunDate`, `PreviousRunDate`, `MultipleRunDates`, `NextRunDates`, `PreviousRunDates`, `WithPart`, `WithMaxIterations`, and chronologically deduplicated day-of-month/day-of-week union evaluation.
  - IANA timezone and DST handling across spring-forward gaps, fall-back overlaps, midnight transitions, and sub-hour offsets.
  - Concurrency-safe `*Registry` for custom `@`-macro aliases with canonical expression resolution.
  - Hard parsing, allocation, and iteration bounds (`MaxExpressionLength`, `MaxFieldLength`, `MaxListItems`, `MaxAllowedIterations`, `MaxMultipleRunDates`, `MaxAliasLength`, `MaxAliases`) plus Go fuzz targets.
- Laravel for Go adapter package `laravelcron` with `Package`, `Config`, `Service`, testable-clock (`date.Now`) context helpers, and `laravelcron.Rule()` form validation rule.
- 183 shared PHP 8.5 parity fixture tests (`parity.toml` at `level = "full"`: 21 covered, 2 diverged) and user documentation under `docs/`.
