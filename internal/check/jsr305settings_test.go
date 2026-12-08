package check

import (
	"slices"
	"strings"
	"testing"
)

// TestParseJSR305 checks -Xjsr305's values as kotlinc's
// JavaTypeEnhancementStateParser reads them.
func TestParseJSR305(t *testing.T) {
	for _, tc := range []struct {
		values         []string
		want           string // JSR305.String
		warnings, errs []string
	}{
		{nil, "warn", nil, nil},
		{[]string{"warn"}, "warn", nil, nil},
		{[]string{"strict"}, "strict,under-migration:strict", nil, nil},
		{[]string{"ignore"}, "ignore,under-migration:ignore", nil, nil},
		{[]string{"strict", "under-migration:warn"}, "strict,under-migration:warn", nil, nil},
		{[]string{"under-migration:strict"}, "warn,under-migration:strict", nil, nil},
		{[]string{"ignore,@org.example.Nullable:strict"}, "ignore,under-migration:ignore,@org.example.Nullable:strict", nil, nil},
		{[]string{"enable"}, "strict,under-migration:strict", []string{"Option 'enable' for -Xjsr305 flag is deprecated. Please use 'strict' instead"}, nil},
		{[]string{"strict", "strict"}, "strict,under-migration:strict", nil, nil},
		// An unknown global level is ignored, as kotlinc ignores it.
		{[]string{"bogus"}, "warn", nil, nil},
		{[]string{"strict", "ignore"}, "strict,under-migration:strict", nil, []string{"Conflict duplicating -Xjsr305 value: strict, ignore"}},
		{[]string{"under-migration"}, "warn", nil, []string{"Unrecognized -Xjsr305 value: under-migration"}},
		{[]string{"under-migration:strict", "under-migration:warn"}, "warn,under-migration:strict", nil, []string{"Conflict duplicating -Xjsr305 value: under-migration:strict, under-migration:warn"}},
		{[]string{"@A:strict", "@A:warn"}, "warn,@A:strict", nil, []string{"Conflict duplicating -Xjsr305 value: @A:strict, @A:warn"}},
		{[]string{"@A"}, "warn", nil, []string{"Unrecognized -Xjsr305 value: @A"}},
		{[]string{"@A:loud"}, "warn", nil, []string{"Unrecognized -Xjsr305 value: @A:loud"}},
	} {
		s, warnings, errs := ParseJSR305(tc.values)
		if got := s.String(); got != tc.want {
			t.Errorf("%q: %s, want %s", tc.values, got, tc.want)
		}
		if !slices.Equal(warnings, tc.warnings) || !slices.Equal(errs, tc.errs) {
			t.Errorf("%q: warnings %q, errors %q; want %q, %q", tc.values, warnings, errs, tc.warnings, tc.errs)
		}
	}
}

// TestJSR305Level checks the level of an annotation class: its own by
// name, then its @UnderMigration status (or the under-migration level),
// then the global one.
func TestJSR305Level(t *testing.T) {
	parse := func(vs ...string) JSR305 {
		s, _, _ := ParseJSR305(vs)
		return s
	}
	for _, tc := range []struct {
		s          JSR305
		fq, status string
		want       ReportLevel
	}{
		{JSR305{}, "a.N", "", LevelWarn},
		{JSR305{}, "a.N", "STRICT", LevelStrict},
		{JSR305{}, "a.N", "IGNORE", LevelIgnore},
		{parse("strict"), "a.N", "", LevelStrict},
		{parse("strict"), "a.N", "WARN", LevelStrict},
		{parse("strict", "under-migration:warn"), "a.N", "STRICT", LevelWarn},
		{parse("ignore", "@a.N:strict"), "a.N", "WARN", LevelStrict},
		{parse("ignore", "@a.N:strict"), "a.M", "", LevelIgnore},
	} {
		if got := tc.s.level(tc.fq, tc.status); got != tc.want {
			t.Errorf("%s: level(%s, %q) = %s, want %s", tc.s, tc.fq, tc.status, got, tc.want)
		}
	}
	if !parse("ignore").disabled() || parse("ignore", "under-migration:warn").disabled() || parse("ignore", "@a.N:warn").disabled() {
		t.Error("disabled: want only for ignore with no under-migration or annotation level")
	}
	if !parse("warn").Default() || parse("strict").Default() {
		t.Error("Default: want only for warn")
	}
}

func TestParseJSpecify(t *testing.T) {
	for _, tc := range []struct {
		values []string
		want   ReportLevel
		err    string
	}{
		{nil, LevelStrict, ""},
		{[]string{"warn"}, LevelWarn, ""},
		{[]string{"ignore"}, LevelIgnore, ""},
		{[]string{"warn", "strict"}, LevelStrict, ""},
		{[]string{"enable"}, LevelStrict, "Unrecognized -Xjspecify-annotations option: enable. Possible values are 'ignore'/'warn'/'strict'"},
	} {
		got, errs := ParseJSpecify(tc.values)
		if got != tc.want || strings.Join(errs, "\n") != tc.err {
			t.Errorf("ParseJSpecify(%q) = %s, %q; want %s, %q", tc.values, got, errs, tc.want, tc.err)
		}
	}
	tt := newClassTable(nil)
	tt.jspecify = LevelIgnore
	if !tt.defaultsDisabled() || tt.jspecifyStrict() {
		t.Error("jSpecify ignore: want defaults disabled, not strict")
	}
	tt.jspecify = levelUnset
	if tt.defaultsDisabled() || !tt.jspecifyStrict() {
		t.Error("jSpecify default: want defaults enabled, strict")
	}
}
