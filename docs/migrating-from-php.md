# Migrating from PHP

Side-by-side mapping from `dragonmantank/cron-expression` v3.6.1 in PHP to `laravel-go-cron` in Go, including error sentinels and every deliberate difference.

## Before and after

PHP (`dragonmantank/cron-expression`):

```php
use Cron\CronExpression;

$cron = new CronExpression('0 9 * * MON-FRI');
$due  = $cron->isDue('now', 'Europe/London');
$next = $cron->getNextRunDate('now', 0, false, 'Europe/London');
$prev = $cron->getPreviousRunDate('now', 1, false, 'Europe/London');
$many = $cron->getMultipleRunDates(5, 'now', false, true, 'Europe/London');
```

Go (`github.com/bowerbird-si/laravel-go-cron`):

```go
expr, err := cron.Parse("0 9 * * MON-FRI")
if err != nil {
	return err
}

now := time.Now()
due, err := expr.IsDueIn(now, "Europe/London")
next, err := expr.NextRunDate(now, cron.WithTimezone("Europe/London"))
prev, err := expr.PreviousRunDate(now, cron.WithNth(1), cron.WithTimezone("Europe/London"))
many, err := expr.MultipleRunDates(5, now, cron.WithAllowCurrent(true), cron.WithTimezone("Europe/London"))
```

## API mapping

| PHP (`Cron\CronExpression`) | Go (`cron`) |
| --- | --- |
| `new CronExpression($expr)` / `CronExpression::factory($expr)` | `cron.Parse(expr, opts...)` |
| `CronExpression::isValidExpression($expr)` | `cron.IsValid(expr)` |
| `CronExpression::MAPPINGS` | `cron.DefaultAliases()` |
| `CronExpression::MINUTE .. WEEKDAY` | `cron.Minute .. cron.Weekday` |
| `$cron->getExpression()` / `(string) $cron` | `expr.Expression()` / `expr.String()` |
| `$cron->getExpression($part)` | `expr.Part(pos)` |
| `$cron->getParts()` | `expr.Parts()` |
| `$cron->setExpression($value)` | `cron.Parse(value)` (immutable) |
| `$cron->setPart($pos, $value)` | `expr.WithPart(pos, value)` (returns new `*Expression`) |
| `$cron->setMaxIterationCount($max)` | `cron.WithMaxIterations(max)` / `expr.WithMaxIterations(max)` |
| `$cron->isDue($current, $tz)` | `expr.IsDue(t)` / `expr.IsDueIn(t, tz)` |
| `$cron->getNextRunDate($current, $nth, $allow, $tz)` | `expr.NextRunDate(t, opts...)` |
| `$cron->getPreviousRunDate($current, $nth, $allow, $tz)` | `expr.PreviousRunDate(t, opts...)` |
| `$cron->getMultipleRunDates($n, $current, $invert, $allow, $tz)` | `expr.MultipleRunDates(n, t, opts...)` |
| `CronExpression::registerAlias($alias, $expr)` | `reg.RegisterAlias(alias, expr)` on `*cron.Registry` |
| `CronExpression::unregisterAlias($alias)` | `reg.UnregisterAlias(alias)` |
| `CronExpression::supportsAlias($alias)` | `reg.SupportsAlias(alias)` |
| `CronExpression::getAliases()` | `reg.Aliases()` |

## Error mapping

| PHP exception | Go sentinel (`errors.Is`) |
| --- | --- |
| `InvalidArgumentException` (wrong part count, `?` misuse) | `cron.ErrInvalidExpression` |
| `InvalidArgumentException` (invalid field token) | `cron.ErrInvalidField` |
| `InvalidArgumentException` (position outside 0..4) | `cron.ErrInvalidPosition` |
| `LogicException` (invalid alias syntax) | `cron.ErrInvalidAlias` |
| `LogicException` (duplicate alias) | `cron.ErrAliasExists` |
| `LogicException` (unregister built-in alias) | `cron.ErrBuiltinAlias` |
| `RuntimeException` (`Impossible CRON expression`) | `cron.ErrImpossibleExpression` |
| `DateInvalidTimeZoneException` / `Exception` | `cron.ErrInvalidTimezone` |

## Differences from PHP

1. **Day-of-month `LW` (`field.dom.last_weekday`):** PHP v3.6.1 casts `'L'` to `0` when evaluating `LW` and rolls into the prior month (`dragonmantank/cron-expression#168`), causing `0 10 LW * *` in February 2026 to return `2026-02-02` instead of `2026-02-27`. This port evaluates the actual last weekday (Monday-Friday) of the month.
2. **Custom field factories and field classes (`field.custom_factory`):** PHP exposes `FieldFactoryInterface`, `FieldInterface`, and concrete `*Field` classes for runtime injection. This port uses a fixed, typed five-field parser/evaluator and `cron.ValidateField`.
3. **DOM+DOW union ordering, deduplication, and budget propagation:** When both day-of-month and day-of-week are constrained, PHP merges both branches without deduplicating overlapping timestamps, sorts by wall-clock string (which can reorder DST fall-back folds across `nth`), and resets each branch to the default 1000-iteration budget. This port merges both branches chronologically by UTC instant, deduplicates overlapping matches so `WithNth` always counts distinct runs, and applies the expression's `MaxIterations` budget to both branches.
4. **Short-month `<day>W`, `SUN-2`, and step syntax:** In months shorter than `<day>` (for example `31W` in February), PHP rolls the date forward into the next month via `DateTime::createFromFormat`; this port skips months without that day. For `SUN-2`, PHP fails to match because literal conversion runs after splitting on `-`, whereas this port evaluates Sunday through Tuesday (`0-2`). Steps must be unsigned 32-bit positive integers (`1..2147483647`); signed tokens like `*/+2` are rejected.
5. **Immutable expressions and canonical scoped aliases:** PHP's `setExpression`, `setPart`, and `setMaxIterationCount` mutate the instance (and a failing `setExpression` leaves partial state in PHP). In Go, `*cron.Expression` is immutable: `WithPart` and `WithMaxIterations` return a new value and never alter the original on error. Custom aliases live on a concurrency-safe `*cron.Registry` (or `laravelcron.Package`) instead of mutable static globals, and registering an alias pointing to another alias (such as `RegisterAlias("@close", "@daily")`) stores the canonical five-field expression so parsing always succeeds.
6. **Explicit timestamps instead of PHP date strings:** PHP accepts `'now'` and arbitrary `strtotime` strings. Go accepts typed `time.Time` values directly (and `laravelcron` helpers default to `date.Now(ctx)`).
7. **Hard bounds:** parsing and iteration limits are capped (`MaxExpressionLength = 1024`, `MaxFieldLength = 256`, `MaxListItems = 128`, `MaxAllowedIterations = 100000`, `MaxMultipleRunDates = 10000`, `MaxAliasLength = 64`, `MaxAliases = 256`), and oversized rejected inputs are truncated in error values to keep error allocations O(1).
