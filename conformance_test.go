package cron_test

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	cron "github.com/bowerbird-si/laravel-go-cron"
)

const conformanceDir = "testdata/conformance"

type fixtureDate struct {
	RFC3339   string `json:"rfc3339"`
	Timestamp int64  `json:"timestamp"`
	Timezone  string `json:"timezone"`
}

type parseFixtureFile struct {
	Group string `json:"group"`
	Cases []struct {
		ID         string `json:"id"`
		Fn         string `json:"fn"`
		Expression string `json:"expression"`
		Initial    string `json:"initial"`
		Position   int    `json:"position"`
		Value      string `json:"value"`
		Out        struct {
			OK              bool      `json:"ok"`
			Valid           bool      `json:"valid"`
			Expression      string    `json:"expression"`
			ToString        string    `json:"to_string"`
			Parts           []string  `json:"parts"`
			PartLookup      []*string `json:"part_lookup"`
			ExpressionAfter string    `json:"expression_after"`
		} `json:"out"`
	} `json:"cases"`
}

type scheduleFixtureFile struct {
	Group string `json:"group"`
	Cases []struct {
		ID            string `json:"id"`
		Fn            string `json:"fn"`
		Expression    string `json:"expression"`
		CurrentTime   string `json:"current_time"`
		InputTimezone string `json:"input_timezone"`
		Timezone      string `json:"timezone"`
		Nth           int    `json:"nth"`
		Total         int    `json:"total"`
		Invert        bool   `json:"invert"`
		AllowCurrent  bool   `json:"allow_current"`
		MaxIterations int    `json:"max_iterations"`
		Out           struct {
			OK    bool          `json:"ok"`
			Due   bool          `json:"due"`
			Date  *fixtureDate  `json:"date"`
			Dates []fixtureDate `json:"dates"`
		} `json:"out"`
	} `json:"cases"`
}

type aliasesFixtureFile struct {
	Group string `json:"group"`
	Cases []struct {
		ID    string `json:"id"`
		Fn    string `json:"fn"`
		Steps []struct {
			Op         string `json:"op"`
			Alias      string `json:"alias"`
			Expression string `json:"expression"`
		} `json:"steps"`
		Out struct {
			Steps []struct {
				Op         string            `json:"op"`
				OK         bool              `json:"ok"`
				Supported  bool              `json:"supported"`
				Removed    bool              `json:"removed"`
				Expression string            `json:"expression"`
				Aliases    map[string]string `json:"aliases"`
			} `json:"steps"`
		} `json:"out"`
	} `json:"cases"`
}

func loadFixture[T any](t *testing.T, name string) T {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(conformanceDir, name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal fixture %s: %v", name, err)
	}
	return out
}

func assertFixtureDate(t *testing.T, caseID string, got time.Time, want fixtureDate) {
	t.Helper()
	if got.Unix() != want.Timestamp {
		t.Errorf("%s: timestamp = %d (%s), want %d (%s)", caseID, got.Unix(), got.Format(time.RFC3339), want.Timestamp, want.RFC3339)
	}
	if gotStr := got.Format("2006-01-02T15:04:05-07:00"); gotStr != want.RFC3339 {
		t.Errorf("%s: rfc3339 = %s, want %s", caseID, gotStr, want.RFC3339)
	}
	if want.Timezone != "" && got.Location().String() != want.Timezone {
		t.Errorf("%s: timezone = %q, want %q", caseID, got.Location().String(), want.Timezone)
	}
}

func TestConformanceManifest(t *testing.T) {
	t.Parallel()

	manifest := loadFixture[struct {
		FormatVersion int            `json:"format_version"`
		TotalCases    int            `json:"total_cases"`
		Files         map[string]int `json:"files"`
	}](t, "manifest.json")

	if manifest.FormatVersion != 1 {
		t.Fatalf("unexpected fixture format_version %d", manifest.FormatVersion)
	}
	sum := 0
	for _, n := range manifest.Files {
		sum += n
	}
	if sum != manifest.TotalCases || manifest.TotalCases != 183 {
		t.Fatalf("manifest total_cases = %d (sum=%d), want 183", manifest.TotalCases, sum)
	}
}

func TestConformanceParse(t *testing.T) {
	t.Parallel()

	doc := loadFixture[parseFixtureFile](t, "parse.json")
	if len(doc.Cases) == 0 {
		t.Fatal("parse.json has no cases")
	}

	for _, tc := range doc.Cases {
		t.Run(tc.ID, func(t *testing.T) {
			t.Parallel()
			switch tc.Fn {
			case "parse":
				expr, err := cron.Parse(tc.Expression)
				if tc.Out.OK {
					if err != nil {
						t.Fatalf("%s: Parse(%q) failed: %v", tc.ID, tc.Expression, err)
					}
					if expr.Expression() != tc.Out.Expression {
						t.Errorf("%s: Expression() = %q, want %q", tc.ID, expr.Expression(), tc.Out.Expression)
					}
					if expr.String() != tc.Out.ToString {
						t.Errorf("%s: String() = %q, want %q", tc.ID, expr.String(), tc.Out.ToString)
					}
					if !slices.Equal(expr.Parts(), tc.Out.Parts) {
						t.Errorf("%s: Parts() = %v, want %v", tc.ID, expr.Parts(), tc.Out.Parts)
					}
					for i, wantPtr := range tc.Out.PartLookup {
						got, ok := expr.Part(cron.FieldPosition(i))
						if wantPtr == nil {
							if ok {
								t.Errorf("%s: Part(%d) = (%q, true), want (\"\", false)", tc.ID, i, got)
							}
						} else if !ok || got != *wantPtr {
							t.Errorf("%s: Part(%d) = (%q, %v), want (%q, true)", tc.ID, i, got, ok, *wantPtr)
						}
					}
				} else if err == nil {
					t.Errorf("%s: Parse(%q) succeeded (%q), want error", tc.ID, tc.Expression, expr.Expression())
				}

			case "is_valid":
				if got := cron.IsValid(tc.Expression); got != tc.Out.Valid {
					t.Errorf("%s: IsValid(%q) = %v, want %v", tc.ID, tc.Expression, got, tc.Out.Valid)
				}

			case "set_expression":
				initial, err := cron.Parse(tc.Initial)
				if err != nil {
					t.Fatalf("%s: Parse initial %q failed: %v", tc.ID, tc.Initial, err)
				}
				next, err := cron.Parse(tc.Value)
				if tc.Out.OK {
					if err != nil {
						t.Fatalf("%s: Parse replacement %q failed: %v", tc.ID, tc.Value, err)
					}
					if next.Expression() != tc.Out.Expression {
						t.Errorf("%s: Expression() = %q, want %q", tc.ID, next.Expression(), tc.Out.Expression)
					}
					if !slices.Equal(next.Parts(), tc.Out.Parts) {
						t.Errorf("%s: Parts() = %v, want %v", tc.ID, next.Parts(), tc.Out.Parts)
					}
				} else {
					if err == nil {
						t.Errorf("%s: Parse replacement %q succeeded, want error", tc.ID, tc.Value)
					}
					// Expression is immutable in Go: initial stays intact on failed replacement.
					if initial.Expression() != tc.Initial {
						t.Errorf("%s: initial expression mutated to %q", tc.ID, initial.Expression())
					}
				}

			case "set_part":
				initial, err := cron.Parse(tc.Initial)
				if err != nil {
					t.Fatalf("%s: Parse initial %q failed: %v", tc.ID, tc.Initial, err)
				}
				updated, err := initial.WithPart(cron.FieldPosition(tc.Position), tc.Value)
				if tc.Out.OK {
					if err != nil {
						t.Fatalf("%s: WithPart(%d, %q) failed: %v", tc.ID, tc.Position, tc.Value, err)
					}
					if updated.Expression() != tc.Out.Expression {
						t.Errorf("%s: Expression() = %q, want %q", tc.ID, updated.Expression(), tc.Out.Expression)
					}
					if !slices.Equal(updated.Parts(), tc.Out.Parts) {
						t.Errorf("%s: Parts() = %v, want %v", tc.ID, updated.Parts(), tc.Out.Parts)
					}
				} else {
					if err == nil {
						t.Errorf("%s: WithPart(%d, %q) succeeded, want error", tc.ID, tc.Position, tc.Value)
					}
					if initial.Expression() != tc.Out.ExpressionAfter {
						t.Errorf("%s: initial expression = %q, want %q", tc.ID, initial.Expression(), tc.Out.ExpressionAfter)
					}
				}

			default:
				t.Fatalf("%s: unsupported fn %q", tc.ID, tc.Fn)
			}
		})
	}
}

func runScheduleGroup(t *testing.T, filename string) {
	t.Helper()
	doc := loadFixture[scheduleFixtureFile](t, filename)
	if len(doc.Cases) == 0 {
		t.Fatalf("%s has no cases", filename)
	}

	for _, tc := range doc.Cases {
		t.Run(tc.ID, func(t *testing.T) {
			t.Parallel()

			var parseOpts []cron.ParseOption
			if tc.MaxIterations > 0 {
				parseOpts = append(parseOpts, cron.WithMaxIterations(tc.MaxIterations))
			}
			expr, err := cron.Parse(tc.Expression, parseOpts...)
			if err != nil {
				t.Fatalf("%s: Parse(%q) failed: %v", tc.ID, tc.Expression, err)
			}

			cur, err := time.Parse(time.RFC3339, tc.CurrentTime)
			if err != nil {
				t.Fatalf("%s: parse current_time %q: %v", tc.ID, tc.CurrentTime, err)
			}
			if tc.InputTimezone != "" {
				inLoc := mustLoadLocation(t, tc.InputTimezone)
				cur = cur.In(inLoc)
			}

			// Documented divergence (field.dom.last_weekday): PHP v3.6.1 casts 'L' to 0
			// in LW (dragonmantank/cron-expression#168) and rolls into the previous month.
			// We verify our port returns the actual last weekday of February 2026 (Feb 27).
			if tc.ID == "next-dom-lw-february-2026-php-oracle" {
				got, err := expr.NextRunDate(cur, cron.WithTimezone(tc.Timezone))
				if err != nil {
					t.Fatalf("%s: NextRunDate failed: %v", tc.ID, err)
				}
				assertFixtureDate(t, tc.ID, got, fixtureDate{
					RFC3339:   "2026-02-27T10:00:00+00:00",
					Timestamp: 1772186400,
					Timezone:  "UTC",
				})
				return
			}

			var runOpts []cron.RunOption
			if tc.Nth != 0 {
				runOpts = append(runOpts, cron.WithNth(tc.Nth))
			}
			if tc.AllowCurrent {
				runOpts = append(runOpts, cron.WithAllowCurrent(true))
			}
			if tc.Timezone != "" {
				runOpts = append(runOpts, cron.WithTimezone(tc.Timezone))
			}

			switch tc.Fn {
			case "is_due":
				var got bool
				if tc.Timezone != "" {
					got, err = expr.IsDueIn(cur, tc.Timezone)
					if err != nil {
						t.Fatalf("%s: IsDueIn failed: %v", tc.ID, err)
					}
				} else {
					got = expr.IsDue(cur)
				}
				if got != tc.Out.Due {
					t.Errorf("%s: IsDue = %v, want %v", tc.ID, got, tc.Out.Due)
				}

			case "next_run_date":
				got, err := expr.NextRunDate(cur, runOpts...)
				if tc.Out.OK {
					if err != nil {
						t.Fatalf("%s: NextRunDate failed: %v", tc.ID, err)
					}
					if tc.Out.Date == nil {
						t.Fatalf("%s: fixture missing out.date", tc.ID)
					}
					assertFixtureDate(t, tc.ID, got, *tc.Out.Date)
				} else if err == nil {
					t.Errorf("%s: NextRunDate succeeded (%s), want error", tc.ID, got.Format(time.RFC3339))
				}

			case "previous_run_date":
				got, err := expr.PreviousRunDate(cur, runOpts...)
				if tc.Out.OK {
					if err != nil {
						t.Fatalf("%s: PreviousRunDate failed: %v", tc.ID, err)
					}
					if tc.Out.Date == nil {
						t.Fatalf("%s: fixture missing out.date", tc.ID)
					}
					assertFixtureDate(t, tc.ID, got, *tc.Out.Date)
				} else if err == nil {
					t.Errorf("%s: PreviousRunDate succeeded (%s), want error", tc.ID, got.Format(time.RFC3339))
				}

			case "multiple_run_dates":
				if tc.Invert {
					runOpts = append(runOpts, cron.WithInvert(true))
				}
				got, err := expr.MultipleRunDates(tc.Total, cur, runOpts...)
				if err != nil {
					t.Fatalf("%s: MultipleRunDates failed: %v", tc.ID, err)
				}
				if len(got) != len(tc.Out.Dates) {
					t.Fatalf("%s: MultipleRunDates len = %d, want %d", tc.ID, len(got), len(tc.Out.Dates))
				}
				for i, want := range tc.Out.Dates {
					assertFixtureDate(t, tc.ID, got[i], want)
				}

			default:
				t.Fatalf("%s: unsupported fn %q", tc.ID, tc.Fn)
			}
		})
	}
}

func TestConformanceSchedule(t *testing.T) {
	t.Parallel()
	runScheduleGroup(t, "schedule.json")
}

func TestConformanceDST(t *testing.T) {
	t.Parallel()
	runScheduleGroup(t, "dst.json")
}

func TestConformanceAliases(t *testing.T) {
	t.Parallel()

	doc := loadFixture[aliasesFixtureFile](t, "aliases.json")
	if len(doc.Cases) == 0 {
		t.Fatal("aliases.json has no cases")
	}

	for _, tc := range doc.Cases {
		t.Run(tc.ID, func(t *testing.T) {
			t.Parallel()
			reg := cron.NewRegistry()
			if len(tc.Steps) != len(tc.Out.Steps) {
				t.Fatalf("%s: steps len %d != out.steps len %d", tc.ID, len(tc.Steps), len(tc.Out.Steps))
			}
			for i, step := range tc.Steps {
				want := tc.Out.Steps[i]
				switch step.Op {
				case "get_aliases":
					got := reg.Aliases()
					if !maps.Equal(got, want.Aliases) {
						t.Errorf("%s step %d: Aliases() = %v, want %v", tc.ID, i, got, want.Aliases)
					}
				case "supports":
					if got := reg.SupportsAlias(step.Alias); got != want.Supported {
						t.Errorf("%s step %d: SupportsAlias(%q) = %v, want %v", tc.ID, i, step.Alias, got, want.Supported)
					}
				case "register":
					err := reg.RegisterAlias(step.Alias, step.Expression)
					if want.OK && err != nil {
						t.Errorf("%s step %d: RegisterAlias(%q, %q) failed: %v", tc.ID, i, step.Alias, step.Expression, err)
					} else if !want.OK && err == nil {
						t.Errorf("%s step %d: RegisterAlias(%q, %q) succeeded, want error", tc.ID, i, step.Alias, step.Expression)
					}
				case "unregister":
					removed, err := reg.UnregisterAlias(step.Alias)
					if want.OK {
						if err != nil || removed != want.Removed {
							t.Errorf("%s step %d: UnregisterAlias(%q) = (%v, %v), want (%v, nil)", tc.ID, i, step.Alias, removed, err, want.Removed)
						}
					} else if err == nil {
						t.Errorf("%s step %d: UnregisterAlias(%q) succeeded, want error", tc.ID, i, step.Alias)
					}
				case "parse":
					expr, err := reg.Parse(step.Expression)
					if want.OK {
						if err != nil {
							t.Errorf("%s step %d: Parse(%q) failed: %v", tc.ID, i, step.Expression, err)
						} else if expr.Expression() != want.Expression {
							t.Errorf("%s step %d: Expression() = %q, want %q", tc.ID, i, expr.Expression(), want.Expression)
						}
					} else if err == nil {
						t.Errorf("%s step %d: Parse(%q) succeeded, want error", tc.ID, i, step.Expression)
					}
				default:
					t.Fatalf("%s step %d: unsupported op %q", tc.ID, i, step.Op)
				}
			}
		})
	}
}
