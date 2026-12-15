package laravelcron

import (
	"context"
	"reflect"
	"strings"

	cron "github.com/bowerbird-si/laravel-go-cron"
	"go.laravel.com/validation"
)

// ValidationRule validates that a string (or defined string type) field
// contains a valid five-field cron expression or registered @-macro alias.
//
// Attach it to form fields in your form's Rules method:
//
//	type ScheduleForm struct {
//		Cron string `json:"cron"`
//	}
//
//	func (f *ScheduleForm) Rules() validation.Rules {
//		return validation.For(f,
//			rule.Field(&f.Cron, rule.Required, laravelcron.Rule()),
//		)
//	}
type ValidationRule struct {
	message  string
	registry *cron.Registry
}

// Rule returns a [ValidationRule] that validates cron expressions against the
// application's registered [Package] service (including its custom aliases).
// Use [ValidationRule.WithRegistry] to validate against an explicit registry
// outside a registered [Package].
func Rule() ValidationRule {
	return ValidationRule{}
}

// Message overrides the validation failure message template for this field.
// Supports :attribute (for example ":attribute is not a valid schedule.").
func (r ValidationRule) Message(message string) ValidationRule {
	r.message = message
	return r
}

// WithRegistry validates expressions against reg instead of resolving the
// application's [*Service] from ctx.
func (r ValidationRule) WithRegistry(reg *cron.Registry) ValidationRule {
	r.registry = reg
	return r
}

// Validate checks that field carries a valid cron expression string (or defined
// string type). Missing, nil, or blank string values are skipped unless paired
// with rule.Required; non-string values (including empty slices or maps) fail
// validation.
func (r ValidationRule) Validate(ctx context.Context, field validation.Field) error {
	if !field.Present || field.Value == nil {
		return nil
	}

	msg := r.message
	var reg *cron.Registry
	if r.registry != nil {
		reg = r.registry
		if msg == "" {
			msg = DefaultValidationMessage
		}
	} else {
		svc := From(ctx)
		reg = svc.registry
		if msg == "" {
			msg = svc.message
		}
	}

	text, isNil, ok := extractStringValue(field.Value)
	if isNil {
		return nil
	}
	if !ok {
		return field.Fail(msg)
	}
	if strings.TrimSpace(text) == "" {
		return nil
	}
	if !reg.IsValid(text) {
		return field.Fail(msg)
	}
	return nil
}

func extractStringValue(v any) (text string, isNil bool, ok bool) {
	if v == nil {
		return "", true, false
	}
	if s, isStr := v.(string); isStr {
		return s, false, true
	}
	rv := reflect.ValueOf(v)
	for rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return "", true, false
		}
		rv = rv.Elem()
	}
	if rv.Kind() == reflect.String {
		return rv.String(), false, true
	}
	return "", false, false
}
