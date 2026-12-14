// Package cron is a Go port of dragonmantank/cron-expression: parse and validate
// five-field cron expressions and @-macros, check whether a schedule is due, and
// compute next and previous run dates with IANA timezones and DST handling.
//
// Core package semantics follow dragonmantank/cron-expression v3.6.1 (MIT) while
// staying dependency-free (Go standard library only) and safe for concurrent use:
// [*Expression] values are immutable and [*Registry] synchronizes custom alias
// lookups and mutations.
//
// For Laravel for Go applications, install the adapter in subpackage
// [github.com/bowerbird-si/laravel-go-cron/laravelcron], which registers an
// application service backed by Laravel's testable clock and a validation rule.
package cron
