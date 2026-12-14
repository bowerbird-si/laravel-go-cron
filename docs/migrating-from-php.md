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
2. **Custom field factories (`field.custom_factory`):** PHP accepts a `FieldFactoryInterface` in the constructor. This port uses a fixed, typed five-field parser and evaluator instead of runtime field injection.
3. **Immutable expressions and scoped aliases:** PHP's `setExpression`, `setPart`, and `setMaxIterationCount` mutate the instance (and a failing `setExpression` leaves partial state in PHP). In Go, `*cron.Expression` is immutable: `WithPart` and `WithMaxIterations` return a new value and never alter the original on error. Custom aliases live on a concurrency-safe `*cron.Registry` (or `laravelcron.Package`) instead of mutable static globals.
4. **Explicit timestamps instead of PHP date strings:** PHP accepts `'now'` and arbitrary `strtotime` strings. Go accepts typed `time.Time` values directly (and `laravelcron` helpers default to `date.Now(ctx)`).
5. **Hard bounds:** parsing and iteration limits are capped (`MaxExpressionLength = 1024`, `MaxFieldLength = 256`, `MaxListItems = 128`, `MaxAllowedIterations = 100000`, `MaxMultipleRunDates = 10000`, `MaxAliasLength = 64`, `MaxAliases = 256`).
