package check

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// A ReportLevel is how kotlinc treats a Java nullability annotation: it
// ignores it, warns by it, or enhances types by it.
type ReportLevel uint8

const (
	levelUnset ReportLevel = iota
	LevelIgnore
	LevelWarn
	LevelStrict
)

// String returns the level's name in -Xjsr305, or "" if unset.
func (l ReportLevel) String() string {
	return [...]string{"", "ignore", "warn", "strict"}[l]
}

// reportLevel returns the level named s, as kotlinc's
// ReportLevel.findByDescription: levelUnset for another.
func reportLevel(s string) ReportLevel {
	switch s {
	case "ignore":
		return LevelIgnore
	case "warn":
		return LevelWarn
	case "strict":
		return LevelStrict
	}
	return levelUnset
}

// JSR305 is kotlinc's -Xjsr305 settings (Jsr305Settings): the report
// level of JSR-305's nicknames and defaults of its type qualifier, the
// level of those annotated @UnderMigration, and the levels of some, by
// fully qualified name. The zero value is kotlinc's default: warn, and
// for those annotated @UnderMigration, their own status.
type JSR305 struct {
	Global ReportLevel
	// Migration is unset for the annotations' own @UnderMigration
	// statuses.
	Migration ReportLevel
	// Special holds the levels of annotation classes by fully qualified
	// name, as @org.example.MyNullable:strict sets them.
	Special map[string]ReportLevel
}

// ParseJSR305 parses -Xjsr305's values, each a list separated by commas,
// as kotlinc's JavaTypeEnhancementStateParser.parseJsr305State: a global
// level (ignore, warn or strict, or the deprecated enable),
// under-migration:L and @fq.Name:L. It returns the settings, kotlinc's
// warnings, and its errors, which kotlinc reports and ignores the
// values of.
func ParseJSR305(values []string) (s JSR305, warnings, errs []string) {
	special := map[string]ReportLevel{}
	for _, v := range values {
		for item := range strings.SplitSeq(v, ",") {
			switch {
			case strings.HasPrefix(item, "@"):
				name, level, ok := strings.Cut(item[1:], ":")
				l := reportLevel(level)
				if !ok || strings.Contains(level, ":") || l == levelUnset {
					errs = append(errs, "Unrecognized -Xjsr305 value: "+item)
					continue
				}
				if cur, ok := special[name]; !ok {
					special[name] = l
				} else if cur != l {
					errs = append(errs, fmt.Sprintf("Conflict duplicating -Xjsr305 value: @%s:%s, %s", name, cur, item))
				}
			case strings.HasPrefix(item, "under-migration"):
				var l ReportLevel
				if parts := strings.Split(item, ":"); len(parts) == 2 {
					l = reportLevel(parts[1])
				}
				if l == levelUnset {
					errs = append(errs, "Unrecognized -Xjsr305 value: "+item)
				}
				if s.Migration == levelUnset {
					s.Migration = l
				} else if s.Migration != l {
					errs = append(errs, fmt.Sprintf("Conflict duplicating -Xjsr305 value: under-migration:%s, %s", s.Migration, item))
				}
			case item == "enable":
				warnings = append(warnings, "Option 'enable' for -Xjsr305 flag is deprecated. Please use 'strict' instead")
				if s.Global == levelUnset {
					s.Global = LevelStrict
				}
			default:
				// An unknown level is ignored, as kotlinc ignores it.
				if s.Global == levelUnset {
					s.Global = reportLevel(item)
				} else if s.Global.String() != item {
					errs = append(errs, fmt.Sprintf("Conflict duplicating -Xjsr305 value: %s, %s", s.Global, item))
				}
			}
		}
	}
	if s.Global == levelUnset {
		s.Global = LevelWarn
	}
	if s.Migration == levelUnset && s.Global != LevelWarn {
		// getDefaultMigrationJsr305ReportLevelForGivenGlobal.
		s.Migration = s.Global
	}
	if len(special) > 0 {
		s.Special = special
	}
	return s, warnings, errs
}

// global returns the global level, warn for the zero value.
func (s JSR305) global() ReportLevel {
	if s.Global == levelUnset {
		return LevelWarn
	}
	return s.Global
}

// Default reports whether the settings are kotlinc's default ones.
func (s JSR305) Default() bool {
	return s.global() == LevelWarn && s.Migration == levelUnset && len(s.Special) == 0
}

// disabled reports whether JSR-305 is off (Jsr305Settings.isDisabled):
// then neither its nicknames and defaults nor jSpecify's and Chromium's
// defaults are read.
func (s JSR305) disabled() bool {
	return s.global() == LevelIgnore && s.Migration == LevelIgnore && len(s.Special) == 0
}

// level returns the report level of the annotation class of fully
// qualified name fq, whose @UnderMigration status is status, or "":
// kotlinc's resolveJsr305AnnotationState.
func (s JSR305) level(fq, status string) ReportLevel {
	if l, ok := s.customLevel(fq, status); ok {
		return l
	}
	return s.global()
}

// customLevel returns the level that the settings give annotation class
// fq by its name, or by its @UnderMigration status, and whether they do:
// kotlinc's resolveJsr305CustomState.
func (s JSR305) customLevel(fq, status string) (ReportLevel, bool) {
	if l, ok := s.Special[fq]; ok {
		return l, true
	}
	if status == "" {
		return levelUnset, false
	}
	if s.Migration != levelUnset {
		return s.Migration, true
	}
	l := reportLevel(strings.ToLower(status))
	return l, l != levelUnset
}

// String returns the settings as kotlinc's Jsr305Settings.description
// joins them, for cache keys.
func (s JSR305) String() string {
	parts := []string{s.global().String()}
	if s.Migration != levelUnset {
		parts = append(parts, "under-migration:"+s.Migration.String())
	}
	for _, fq := range slices.Sorted(maps.Keys(s.Special)) {
		parts = append(parts, "@"+fq+":"+s.Special[fq].String())
	}
	return strings.Join(parts, ",")
}

// ParseJSpecify parses -Xjspecify-annotations's values, as kotlinc's
// JavaTypeEnhancementStateParser.parseJspecifyReportLevel: ignore, warn
// or strict, the last given winning, as kotlinc's single string option
// keeps the last. It returns the report level of jSpecify's annotations,
// strict (kotlinc 2.5's default) if no value is given, and kotlinc's
// error for a value it doesn't know, which leaves the default.
func ParseJSpecify(values []string) (ReportLevel, []string) {
	if len(values) == 0 {
		return LevelStrict, nil
	}
	v := values[len(values)-1]
	if l := reportLevel(v); l != levelUnset {
		return l, nil
	}
	return LevelStrict, []string{"Unrecognized -Xjspecify-annotations option: " + v + ". Possible values are 'ignore'/'warn'/'strict'"}
}
