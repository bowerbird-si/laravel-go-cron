# Syntax, timezones, and bounds

Reference for five-field cron syntax, built-in and custom `@`-macros, day-of-month and day-of-week modifiers, DST transition semantics, and parsing and iteration limits.

## Five-field format

A cron expression has five whitespace-separated fields:

```text
*   *   *   *   *
-   -   -   -   -
|   |   |   |   +----- day of week  (0-7, Sun = 0 or 7, or MON-SUN; supports ?, L, #)
|   |   |   +--------- month        (1-12 or JAN-DEC)
|   |   +------------- day of month (1-31; supports ?, L, W, LW)
|   +----------------- hour         (0-23)
+--------------------- minute       (0-59)
```

Fields accept wildcards (`*`), comma lists (`1,15,30`), ranges (`8-17`, `MON-FRI`), stepped wildcards (`*/5`), and stepped ranges (`4-59/2`). Leading zeros (`00`, `01`) are accepted on numeric values; plain numeric step bases (`0/5`, `1/10`) and zero steps (`*/0`) are rejected to match PHP.

Month names (`JAN`-`DEC`) and weekday names (`MON`-`SUN`) are matched ASCII case-insensitively.

### Built-in `@`-macros

| Macro | Equivalent five-field expression |
| --- | --- |
| `@yearly`, `@annually` | `0 0 1 1 *` |
| `@monthly` | `0 0 1 * *` |
| `@weekly` | `0 0 * * 0` |
| `@daily`, `@midnight` | `0 0 * * *` |
| `@hourly` | `0 * * * *` |

Macro names are matched ASCII case-insensitively (`@WEEKLY` resolves to `0 0 * * 0`).

### Special modifiers

- **`?` (day of month or day of week):** acts as an unspecified wildcard on either the day-of-month or day-of-week field, never both in the same expression (`0 8 ? * ?` fails with `cron.ErrInvalidExpression`), and never on minute, hour, or month.
- **`L` (day of month):** matches the last calendar day of the month (28, 29 in leap years, 30, or 31). Cannot be combined in a comma list.
- **`<day>W` (day of month):** matches the nearest weekday (Monday-Friday) to `<day>` without crossing the month boundary. For example, if the 1st is Saturday, `1W` matches Monday the 3rd; if the 31st is Sunday, `31W` matches Friday the 29th.
- **`LW` (day of month):** matches the last weekday (Monday-Friday) of the month. See [Migrating from PHP](migrating-from-php.md#differences-from-php) for how this differs from PHP v3.6.1.
- **`<dow>L` (day of week):** matches the last occurrence of that weekday in the month (for example `5L` or `FRIL` for the last Friday, `0L` or `7L` for the last Sunday).
- **`<dow>#<nth>` (day of week):** matches the `nth` (1-5) occurrence of that weekday in the month (for example `MON#1`, `5#2`, `SUN#3`). Lists of `#` expressions such as `MON#1,MON#3` are supported.
- **Day-of-month + day-of-week union:** when both day-of-month and day-of-week are constrained (neither is `*` or `?`), a date matches if **either** field matches (standard Vixie cron OR semantics).

### Large step wrap-around

Steps larger than a field's upper bound wrap around using `fullRange[step % len(fullRange)]`, matching PHP `dragonmantank/cron-expression` v3.6.1 (for example, `*/123` in the month field matches month 4, and `0-59/65` in the minute field matches minute 5).

## Timezones and DST transitions

Run-date evaluations drop seconds and subseconds while preserving the exact UTC offset of the input timestamp. Pass `cron.WithTimezone("Europe/London")` or `cron.WithLocation(loc)` to evaluate in a specific IANA timezone instead of the input time's location.

- **Spring-forward gaps (1 hour):** schedules targeting a skipped hour fire at the first valid minute after the gap. For example, `0 1 * * 0` in `Europe/London` on 2021-03-28 (when clocks jump `00:59+00:00` to `02:00+01:00`) fires at `2021-03-28T02:00:00+01:00`.
- **Fall-back overlaps (1 hour):** schedules targeting a repeated hour preserve the fold of the reference timestamp and match both occurrences as time moves through the overlap (for example `30 */1 * * *` in `America/Chicago` on 2025-11-02 fires at `01:30-05:00` and `01:30-06:00`).
- **Midnight and sub-hour transitions:** midnight transitions (such as `America/Asuncion`) and 30-minute or 45-minute offset zones (such as `Australia/Lord_Howe`, `America/St_Johns`, `Asia/Kathmandu`, and `Pacific/Chatham`) are handled directly without losing wall-clock alignment.

## Custom aliases

Use `*cron.Registry` to register application-scoped aliases safely across goroutines:

```go
reg := cron.NewRegistry()
if err := reg.RegisterAlias("@workday", "0 9 * * MON-FRI"); err != nil {
	return err
}
expr, err := reg.Parse("@workday")
```

Alias names must match `^@[A-Za-z0-9_]+$` (ASCII only, up to `MaxAliasLength` bytes). Built-in aliases cannot be overwritten (`cron.ErrAliasExists`) or unregistered (`cron.ErrBuiltinAlias`).

## Parsing and iteration bounds

Every parser and evaluator entry point enforces hard limits so untrusted expressions or options cannot exhaust memory or CPU:

| Constant | Value | Purpose |
| --- | --- | --- |
| `DefaultMaxIterations` | `1000` | Default search iteration cap (matches PHP) |
| `MaxAllowedIterations` | `100000` | Maximum allowed value for `WithMaxIterations` |
| `MaxExpressionLength` | `1024` | Maximum byte length of a raw expression string |
| `MaxFieldLength` | `256` | Maximum byte length of a single field token |
| `MaxListItems` | `128` | Maximum comma-separated entries in one field |
| `MaxAliasLength` | `64` | Maximum byte length of a custom alias name |
| `MaxTimezoneLength` | `128` | Maximum byte length of an IANA timezone name |
| `MaxAliases` | `256` | Maximum custom aliases in a single `*Registry` |
| `MaxMultipleRunDates` | `10000` | Maximum `total` count or `WithNth` skip offset |

When a valid expression has no matching date within its iteration cap (such as `0 0 30 2 *`), `NextRunDate` and `PreviousRunDate` return `cron.ErrImpossibleExpression`, `IsDue` returns `false`, and `MultipleRunDates` returns the matches collected before the cap was reached.
