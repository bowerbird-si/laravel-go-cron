// Package laravelcron integrates [github.com/bowerbird-si/laravel-go-cron] with
// Laravel for Go applications.
//
// Install [Package] in [laravel.Options.Packages] to register a per-application
// cron [*Service] with optional custom aliases, default timezone, and iteration
// limit. Context helpers such as [IsDue], [NextRunDate], and [PreviousRunDate]
// read the application's testable clock via [date.Now], and [Rule] validates
// cron expressions in form requests using the application's alias registry.
package laravelcron
