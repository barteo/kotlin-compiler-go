package check

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// -Xnullability-annotations (Library.SetNullabilityAnnotations) sets the
// report levels of Java's nullability and mutability annotations, by
// annotation class or package, as kotlinc's does: kotlinc's own levels
// of them (nullabilitySettings), at Kotlin 2.5, are their default.
// JSR-305's nicknames and defaults have levels of their own (-Xjsr305),
// and jSpecify's annotations that of -Xjspecify-annotations where it is
// given.
//
// The checker reads an annotation at a level other than its default from
// a view of a Java class's classfile.Info (see annotationView), in which
// it is one that stands for it at that level: no other reader of
// nullability has to know of the levels.

// NullabilityAnnotations holds -Xnullability-annotations's report levels
// by the fully qualified name of an annotation class or a package. The
// most specific name that holds an annotation class gives its level.
type NullabilityAnnotations map[string]ReportLevel

// ParseNullabilityAnnotations parses -Xnullability-annotations's values,
// each a list separated by commas of @fq.name:level, as kotlinc's
// JavaTypeEnhancementStateParser.parseNullabilityAnnotationReportLevels.
// It returns the levels and kotlinc's errors, which kotlinc reports and
// ignores the values of.
func ParseNullabilityAnnotations(values []string) (n NullabilityAnnotations, errs []string) {
	for _, v := range values {
		for item := range strings.SplitSeq(v, ",") {
			item = strings.TrimSpace(item)
			if item == "" {
				continue
			}
			name, level, ok := strings.Cut(strings.TrimPrefix(item, "@"), ":")
			l := reportLevel(level)
			if !strings.HasPrefix(item, "@") || !ok || strings.Contains(level, ":") || l == levelUnset {
				errs = append(errs, "Unrecognized -Xnullability-annotations value: "+item)
				continue
			}
			if n == nil {
				n = NullabilityAnnotations{}
			}
			if cur, ok := n[name]; !ok {
				n[name] = l
			} else if cur != l {
				errs = append(errs, fmt.Sprintf("Conflict duplicating -Xnullability-annotations value: @%s:%s, %s", name, cur, item))
			}
		}
	}
	return n, errs
}

// String returns the levels as a list separated by commas, for cache
// keys.
func (n NullabilityAnnotations) String() string {
	var parts []string
	for _, fq := range slices.Sorted(maps.Keys(n)) {
		parts = append(parts, "@"+fq+":"+n[fq].String())
	}
	return strings.Join(parts, ",")
}

// nullabilitySettings are kotlinc's default report levels of Java's
// nullability and mutability annotations at Kotlin 2.5, by annotation
// class or package (JavaNullabilityAnnotationSettings.kt's
// NULLABILITY_ANNOTATION_SETTINGS, with the level its sinceVersion gives
// at 2.5). An annotation of none of them is ignored.
var nullabilitySettings = map[string]ReportLevel{
	"org.jetbrains.annotations":                        LevelStrict,
	"kotlin.annotations.jvm":                           LevelStrict,
	"androidx.annotation":                              LevelStrict,
	"android.support.annotation":                       LevelStrict,
	"android.annotation":                               LevelStrict,
	"com.android.annotations":                          LevelStrict,
	"org.eclipse.jdt.annotation":                       LevelStrict,
	"org.checkerframework.checker.nullness.qual":       LevelStrict,
	"org.checkerframework.checker.nullness.compatqual": LevelStrict,
	"javax.annotation":                                 LevelStrict,
	"edu.umd.cs.findbugs.annotations":                  LevelStrict,
	"io.reactivex.annotations":                         LevelStrict,
	"androidx.annotation.RecentlyNullable":             LevelWarn,
	"androidx.annotation.RecentlyNonNull":              LevelWarn,
	"lombok":                                           LevelStrict,
	"org.jspecify.nullness":                            LevelStrict,
	"org.jspecify.annotations":                         LevelStrict,
	"io.reactivex.rxjava3.annotations":                 LevelStrict,
	"jakarta.annotation":                               LevelStrict,
	"org.jetbrains.annotations.Unmodifiable":           LevelStrict,
	"org.jetbrains.annotations.UnmodifiableView":       LevelStrict,
	"io.vertx.codegen.annotations":                     LevelStrict,
	"org.chromium.build.annotations":                   LevelWarn,
}

// mostSpecific returns the level that levels give the annotation class
// of fully qualified name fq, by the longest name of it or a package
// that holds it, and whether one does (NullabilityAnnotationStatesImpl's
// findValueForMostSpecificFqname).
func mostSpecific(levels map[string]ReportLevel, fq string) (ReportLevel, bool) {
	for name := fq; ; {
		if l, ok := levels[name]; ok {
			return l, true
		}
		i := strings.LastIndexByte(name, '.')
		if i < 0 {
			return levelUnset, false
		}
		name = name[:i]
	}
}

// defaultLevel returns kotlinc's default report level of the annotation
// class of fully qualified name fq.
func defaultLevel(fq string) ReportLevel {
	if l, ok := mostSpecific(nullabilitySettings, fq); ok {
		return l
	}
	return LevelIgnore
}

// level returns the report level of the annotation class of fully
// qualified name fq: the one the settings give it, or else its default
// (kotlinc's getReportLevelForAnnotation).
func (n NullabilityAnnotations) level(fq string) ReportLevel {
	if l, ok := mostSpecific(n, fq); ok {
		return l
	}
	return defaultLevel(fq)
}

// JSpecifyLevel returns the report level of jSpecify's annotations that
// the settings give them where -Xjspecify-annotations isn't given, as
// kotlinc's parseJspecifyReportLevel.
func (n NullabilityAnnotations) JSpecifyLevel() ReportLevel {
	return n.level("org.jspecify.annotations")
}

// fqOfDesc returns the fully qualified name of the class of descriptor
// d, Lorg/example/Outer$Inner; as org.example.Outer.Inner.
func fqOfDesc(d string) string {
	if len(d) < 3 || d[0] != 'L' {
		return ""
	}
	return strings.NewReplacer("/", ".", "$", ".").Replace(d[1 : len(d)-1])
}

// viewRepl is what stands for an annotation in the view of a Java class
// (see classTable.viewDesc): decl among declaration annotations, typeUse
// among type annotations; "" where it is absent.
type viewRepl struct{ decl, typeUse string }

// The descriptors of the annotations that stand for the others at a
// report level other than their own: at warn, androidx's RecentlyNonNull
// and RecentlyNullable, which kotlinc warns by, for declaration
// annotations, and Chromium's for type annotations, as jspecifyWarn has
// them; at strict, the JetBrains annotations and jSpecify's.
const (
	jetbrainsNotNullDesc = "Lorg/jetbrains/annotations/NotNull;"
	jspecifyNullable     = "Lorg/jspecify/annotations/Nullable;"
	jspecifyNonNull      = "Lorg/jspecify/annotations/NonNull;"
	jspecifyNullMarked   = "Lorg/jspecify/annotations/NullMarked;"
	jspecifyNullUnmarked = "Lorg/jspecify/annotations/NullUnmarked;"
)

// annotationView returns what stands for the annotations whose report
// levels n changes, by descriptor, nil for none: at ignore, nothing; at
// warn, one kotlinc only warns by of the same nullability, or mutability;
// at strict, one it always reads. jSpecify's are left to
// Library.SetJSpecify.
func annotationView(n NullabilityAnnotations) map[string]viewRepl {
	if len(n) == 0 {
		return nil
	}
	view := map[string]viewRepl{}
	set := func(d string, repl func(ReportLevel) viewRepl) {
		if _, ok := jspecifyWarn[d]; ok {
			return
		}
		fq := fqOfDesc(d)
		if l := n.level(fq); l != defaultLevel(fq) {
			view[d] = repl(l)
		}
	}
	for d, notNull := range javaNullability {
		if d == jsr305StrictNotNull || d == jsr305StrictNullable {
			continue
		}
		set(d, func(l ReportLevel) viewRepl {
			switch {
			case l != LevelWarn:
				return viewRepl{d, d} // ignore drops it below
			case notNull:
				return viewRepl{androidxRecentlyNonNull, chromiumNonNull}
			}
			return viewRepl{androidxRecentlyNullable, chromiumNullable}
		})
	}
	for d, readOnly := range javaMutability {
		// A mutability annotation of level warn stands as one that only
		// gives types for warnings (types.WarnMut).
		set(d, func(l ReportLevel) viewRepl {
			switch {
			case l != LevelWarn:
				return viewRepl{d, d}
			case readOnly:
				return viewRepl{warnReadOnlyDesc, warnReadOnlyDesc}
			}
			return viewRepl{warnMutableDesc, warnMutableDesc}
		})
	}
	strict := map[string]string{
		androidxRecentlyNonNull:  jetbrainsNotNullDesc,
		androidxRecentlyNullable: javaNullableDesc,
		chromiumNonNull:          jspecifyNonNull,
		chromiumNullable:         jspecifyNullable,
		chromiumNullMarked:       jspecifyNullMarked,
		chromiumNullUnmarked:     jspecifyNullUnmarked,
	}
	for d, s := range strict {
		set(d, func(l ReportLevel) viewRepl {
			if l == LevelStrict {
				return viewRepl{s, s}
			}
			return viewRepl{d, d}
		})
	}
	for d, r := range view {
		if n.level(fqOfDesc(d)) == LevelIgnore {
			r = viewRepl{}
		}
		if r.decl == d && r.typeUse == d {
			delete(view, d) // the same at its level
			continue
		}
		view[d] = r
	}
	if len(view) == 0 {
		return nil
	}
	return view
}
