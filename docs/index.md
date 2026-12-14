# laravel-go-cron

Go port of [`dragonmantank/cron-expression`](https://github.com/dragonmantank/cron-expression): parse five-field cron expressions, check due times, and compute run dates with DST.

The module splits into a dependency-free core (`cron`) that imports only the Go standard library and a Laravel for Go adapter (`laravelcron`) with a validation rule, custom alias configuration, and integration with Laravel's testable application clock.

| If you want to… | Read |
| --- | --- |
| Install the package and compute your first run dates | [Getting started](getting-started.md) |
| Understand cron syntax, macros, DST transitions, and bounds | [Syntax, timezones, and bounds](syntax-and-dst.md) |
| Register the Laravel service, clock helpers, and validation rule | [Laravel integration](laravel.md) |
| Follow complete recipes for APIs, custom aliases, and tests | [Cookbook](cookbook.md) |
| Map PHP `CronExpression` calls and exceptions to Go | [Migrating from PHP](migrating-from-php.md) |
| Diagnose parsing, timezone, iteration-limit, or DST errors | [Troubleshooting](troubleshooting.md) |

See the [README](../README.md#differences-from-php) for every deliberate difference from PHP, and [SECURITY.md](../SECURITY.md) for reporting vulnerabilities.

Community package, not affiliated with Laravel.
