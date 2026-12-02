package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// A test is one test file of the Kotlin repository: its directives, and
// its sources split into modules and files by the // MODULE: and // FILE:
// markers.
type test struct {
	path       string // relative to the suite's directory
	directives map[string][]string
	// global are the directives before the first module's // MODULE:
	// line, which apply to all modules.
	global  map[string][]string
	modules []*module
}

type module struct {
	name      string
	deps      []string
	friends   []string
	dependsOn []string
	files     []*srcFile
	// directives are those after its // MODULE: line, which apply to it
	// alone.
	directives map[string][]string
}

type srcFile struct {
	name string // relative, as // FILE: names it
	text string
	// line is the line of the test file that the file's first line is,
	// counting from 1.
	line int
}

// directiveRE matches a directive line: // NAME or // NAME: value, also
// in the older // !NAME form.
var directiveRE = regexp.MustCompile(`^//\s*!?([A-Z][A-Z0-9_]+)(?:\s*:\s*(.*?))?\s*$`)

// moduleRE matches a module's specification: its name, then its
// dependencies, friends and dependsOn modules in parentheses.
var moduleRE = regexp.MustCompile(`^([\w.-]+)\s*((?:\([^)]*\))*)`)

// readTest reads and splits the test file abs.
func readTest(abs, rel string) (*test, error) {
	src, err := os.ReadFile(abs)
	if err != nil {
		return nil, err
	}
	t := &test{path: rel, directives: map[string][]string{}, global: map[string][]string{}}
	var mod *module
	var file *srcFile
	var sb strings.Builder
	defaultName := filepath.Base(abs)
	flush := func() {
		if file != nil {
			file.text = sb.String()
		}
		sb.Reset()
	}
	named := false // whether the module's files have a // FILE: name
	newModule := func(name string) {
		flush()
		named = false
		mod = &module{name: name, directives: map[string][]string{}}
		t.modules = append(t.modules, mod)
		file = &srcFile{name: defaultName}
		mod.files = append(mod.files, file)
	}
	lines := strings.SplitAfter(string(src), "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		m := directiveRE.FindStringSubmatch(trimmed)
		switch {
		case m != nil && m[1] == "MODULE":
			spec := moduleRE.FindStringSubmatch(m[2])
			if spec == nil {
				t.directives[m[1]] = append(t.directives[m[1]], m[2])
				continue
			}
			newModule(spec[1])
			groups := strings.Split(strings.TrimSuffix(strings.TrimPrefix(spec[2], "("), ")"), ")(")
			lists := []*[]string{&mod.deps, &mod.friends, &mod.dependsOn}
			for j, g := range groups {
				if j < len(lists) {
					*lists[j] = splitList(g)
				}
			}
			mod.files[0].line = i + 2
			t.directives["MODULE"] = append(t.directives["MODULE"], m[2])
			continue
		case m != nil && m[1] == "FILE":
			if mod == nil {
				newModule("main")
			}
			if len(mod.files) == 1 && file.name == defaultName && !named && !onlyComments(sb.String()) {
				// As in the test infrastructure, the code before a
				// module's first // FILE: is that file's start: the
				// import java.util.*; of a Java file's AbstractList.
				file.name = m[2]
				named = true
				sb.WriteString("\n")
				continue
			}
			named = true
			flush()
			file = &srcFile{name: m[2], line: i + 2}
			mod.files = append(mod.files, file)
			continue
		case m != nil:
			t.directives[m[1]] = append(t.directives[m[1]], m[2])
			if mod != nil && t.has("MODULE") {
				mod.directives[m[1]] = append(mod.directives[m[1]], m[2])
			} else {
				t.global[m[1]] = append(t.global[m[1]], m[2])
			}
		}
		if mod == nil {
			newModule("main")
			file.line = i + 1
		}
		sb.WriteString(line)
	}
	flush()
	// Drop the files that hold only directives and comments, as the text
	// before the first // FILE: usually does.
	var mods []*module
	for _, m := range t.modules {
		m.files = filterFiles(m.files, func(f *srcFile) bool { return !onlyComments(f.text) })
		if len(m.files) > 0 {
			mods = append(mods, m)
		}
	}
	t.modules = mods
	return t, nil
}

func filterFiles(fs []*srcFile, keep func(*srcFile) bool) []*srcFile {
	var out []*srcFile
	for _, f := range fs {
		if keep(f) {
			out = append(out, f)
		}
	}
	return out
}

// onlyComments reports whether src holds only blank lines and // comments.
func onlyComments(src string) bool {
	for _, line := range strings.Split(src, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "//") {
			return false
		}
	}
	return true
}

// splitList splits a directive's value, a list separated by commas or
// spaces.
func splitList(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })
}

// has reports whether the test has the directive name.
func (t *test) has(name string) bool {
	_, ok := t.directives[name]
	return ok
}

// values returns the values of all of the directive's occurrences.
func (t *test) values(name string) []string {
	var vs []string
	for _, v := range t.directives[name] {
		vs = append(vs, splitList(v)...)
	}
	return vs
}

// anyOf reports whether a value of the directive name is one of vs.
func (t *test) anyOf(name string, vs ...string) bool {
	for _, v := range t.values(name) {
		for _, w := range vs {
			if v == w {
				return true
			}
		}
	}
	return false
}

// files returns all of the test's files.
func (t *test) files() []*srcFile {
	var fs []*srcFile
	for _, m := range t.modules {
		fs = append(fs, m.files...)
	}
	return fs
}

// commonSkip returns why the harnesses don't run a test, or "": it is for
// another platform, needs kotlinc's options or sources other than Kotlin
// and Java, or has multiplatform modules (dependsOn).
func commonSkip(t *test) string {
	if vs := t.values("TARGET_BACKEND"); len(vs) > 0 && !t.anyOf("TARGET_BACKEND", "JVM", "JVM_IR") {
		return "TARGET_BACKEND: " + strings.Join(vs, ", ")
	}
	if t.anyOf("DONT_TARGET_EXACT_BACKEND", "JVM", "JVM_IR") {
		return "DONT_TARGET_EXACT_BACKEND: JVM_IR"
	}
	if vs := t.values("TARGET_PLATFORM"); len(vs) > 0 && !slicesContainsFold(vs, "JVM") {
		return "TARGET_PLATFORM: " + strings.Join(vs, ", ")
	}
	for _, f := range t.values("LANGUAGE") {
		if !defaultFeatures[f] && !kotlin24Features[f] && !kotlin25Features[f] {
			return "LANGUAGE"
		}
	}
	for _, d := range []string{"API_VERSION", "LANGUAGE_VERSION", "FREE_COMPILER_ARGS", "ASSERTIONS_MODE", "ALLOW_KOTLIN_PACKAGE"} {
		if t.has(d) {
			return d
		}
	}
	if t.anyOf("LAMBDAS", "CLASS") {
		return "LAMBDAS: CLASS" // -Xlambdas=class, which kc doesn't have
	}
	for _, f := range t.files() {
		if !strings.HasSuffix(f.name, ".kt") && !isJava(f) {
			return "other sources (" + filepath.Ext(f.name) + ")"
		}
	}
	for _, m := range t.modules {
		if len(m.dependsOn) > 0 {
			return "modules with dependsOn"
		}
	}
	return ""
}

// isJava reports whether f is a Java source file.
func isJava(f *srcFile) bool { return strings.HasSuffix(f.name, ".java") }

// hasJava reports whether t has Java sources.
func hasJava(t *test) bool { return slices.ContainsFunc(t.files(), isJava) }

// defaultFeatures are the LANGUAGE directive's values that change nothing:
// features as they are by default in the Kotlin kc compiles, as in
// kotlinc's, or as kc follows them, -ForbidParenthesizedLhsInAssignments
// among them.
var defaultFeatures = map[string]bool{
	"+AllowAccessToProtectedFieldFromSuperCompanion":       true,
	"+AllowReturnInExpressionBodyWithExplicitType":         true,
	"+AvoidWrongOptimizationOfTypeOperatorsOnValueClasses": true,
	"+BreakContinueInInlineLambdas":                        true,
	"+DataFlowBasedExhaustiveness":                         true,
	"-ForbidParenthesizedLhsInAssignments":                 true,
	"+JvmNullOutSpilledCoroutineLocals":                    true,
	"+MultiDollarInterpolation":                            true,
	"+NestedTypeAliases":                                   true,
	"+NullableNothingInReifiedPosition":                    true,
	"+PCLAEnhancementsIn21":                                true,
	"+PrioritizedEnumEntries":                              true,
	"+ProperIeee754Comparisons":                            true,
	"+RefinedVarargConversionRulesForCallableReferences":   true,
	"+ResolveTopLevelLambdasAsSyntheticCallArgument":       true,
	"+WhenGuards": true,
}

// kotlin24Features are the LANGUAGE directive's values that turn on the
// features new in Kotlin 2.4 (sinceVersion KOTLIN_2_4 in kotlinc's
// LanguageVersionSettings.kt), which are on by default and so change
// nothing either.
var kotlin24Features = map[string]bool{
	"+AllowReifiedTypeInCatchClause":                                true,
	"+AnnotationAllUseSiteTarget":                                   true,
	"+AnnotationsInMetadata":                                        true,
	"+ApproximateLocalTypesInPublicDeclarations":                    true,
	"+CacheLocalVariableScopes":                                     true,
	"+ChangedIntersectionWithRecursiveCapturedType":                 true,
	"+CheckOptInOnPureEnumEntries":                                  true,
	"+CheckPackageInfoNullnessAnnotations":                          true,
	"+ContextParameters":                                            true,
	"+DisableMaxTypeDepthFromInitialConstraints":                    true,
	"+DiscriminateNothingAsNullabilityConstraintInInference":        true,
	"+DontCreateSyntheticPropertiesWithoutBaseJavaGetter":           true,
	"+ExplicitBackingFields":                                        true,
	"+ForbidClassLiteralWithPotentiallyNullableReifiedLhs":          true,
	"+ForbidExposingLessVisibleTypesInInline":                       true,
	"+ForbidGetSetValueWithTooManyParameters":                       true,
	"+ForbidImplicitTypeAnnotationWithMissingDependency":            true,
	"+ForbidInitializationBeforeDeclarationInAnonymous":             true,
	"+ForbidOverriddenDefaultParametersInInline":                    true,
	"+ForbidPrivateToThisUnboundCallableReferences":                 true,
	"+ForbidRootIdePackageInCli":                                    true,
	"+ForbidTypeAliasWithMissingDependencyType":                     true,
	"+ImprovedExhaustivenessCheckForSubjectVariable24":              true,
	"+ImprovedResolutionInSecondaryConstructors":                    true,
	"+IrIntraModuleInlinerBeforeKlibSerialization":                  true,
	"+JsAllowExportingSuspendFunctions":                             true,
	"+LexicographicVariableReadinessCalculation":                    true,
	"+LocalVariableTargetedAnnotationOnDestructuring":               true,
	"+OverloadResolutionSpecificityForEnhancedJvmPrimitiveWrappers": true,
	"+ProhibitExtendingAnnotationClasses":                           true,
	"+ProperExhaustivenessCheckForJavaOpenSealedClass":              true,
	"+ProperlyCheckUpperBoundsViolationsWhenCreatingFreshVariables": true,
	"+PropertyParamAnnotationDefaultTargetMode":                     true,
	"+ResolveEqualsRhsInDependentContextWithCompletion":             true,
	"+TurnTypeCheckWarningsIntoErrors":                              true,
}

// kotlin25Features are the LANGUAGE directive's values that turn on the
// features new in Kotlin 2.5 (sinceVersion KOTLIN_2_5 in kotlinc's
// LanguageVersionSettings.kt at tag v2.5.0-RC2), which are on by default
// and so change nothing either.
var kotlin25Features = map[string]bool{
	"+AllowAnnotationsOnArgumentsOfAnnotations":                               true,
	"+AllowEagerSupertypeAccessibilityChecks":                                 true,
	"+AllowReturnsResultOfContract":                                           true,
	"+CallCompletionRefinementsFor25":                                         true,
	"+ConsiderLambdaArrayConstructorsInlinableInBodiesOfInlineFunctions":      true,
	"+DnnTypeForUnboundedReifiedTypeParameters":                               true,
	"+DontIgnoreUpperBoundViolatedOnImplicitArguments":                        true,
	"+EliminateSecondKindIncorporation":                                       true,
	"+EnhancementsOfSecondIncorporationKind25":                                true,
	"+ExplicitInlineValueClassesSyntax":                                       true,
	"+FixApplicabilityOfEmptyIntersection":                                    true,
	"+FixesForIntersectionTypesIn25":                                          true,
	"+ForbidAliasedRepeatedAnnotationsOnExpressionsInMultiplatform":           true,
	"+ForbidAnnotationsTypeArgumentsAndParenthesesForPackageQualifier":        true,
	"+ForbidArrayOfNothingInLhsOfClassLiteral":                                true,
	"+ForbidExternalEnumEntriesAndPrimaryConstructorProperties":               true,
	"+ForbidNonLiteralStringArgumentsForCompilerRequiredAnnotationParameters": true,
	"+ForbidOperatorEqualsInEnumEntriesAndAnonymousObjects":                   true,
	"+ForbidReturnInExpressionBodyWithoutExplicitTypeEdgeCases":               true,
	"+ForbidUpperBoundsViolationOnTypeOperatorAndParameterBounds":             true,
	"+ForbidValueClassRecursionViaTypeParameters":                             true,
	"+IntrinsicConstEvaluation":                                               true,
	"+IrCrossModuleInlinerBeforeKlibSerialization":                            true,
	"+JsAllowExportTypealiases":                                               true,
	"+JsAllowExportingAnnotationClasses":                                      true,
	"+JsAllowExportingStarProjection":                                         true,
	"+JvmSupportRecursiveTypeOf":                                              true,
	"+KlibAnnotationsInMetadata":                                              true,
	"+NameBasedDestructuring":                                                 true,
	"+NoWhenBranchMatchedExceptionWithMessage":                                true,
	"+NormalizeNaNValuesInConstContext":                                       true,
	"+ProhibitIllegalNotNullSmartCastsInEqualities":                           true,
	"+ProhibitNotNullSmartCastsBasedOnFlexibleComponentsInEqualities":         true,
	"+ProhibitScriptTopLevelInnerClasses":                                     true,
	"+ProperSupportOfInnerClassesInCallableReferenceLHS":                      true,
	"+ReportDeprecatedCompanionInDelegation":                                  true,
	"+ReportDeprecationsOfClassifiersInImplicitInvokes":                       true,
	"+ReportDeprecationsOfOuterImportedClasses":                               true,
	"+ReportTypeVarianceConflictsInDnnAndFlexible":                            true,
	"+ReturnValueCheckerIsStable":                                             true,
	"+UnnamedLocalVariables":                                                  true,
	"+WrapContinuationForTailCallFunctions":                                   true,
}

func slicesContainsFold(vs []string, s string) bool {
	for _, v := range vs {
		if strings.EqualFold(v, s) {
			return true
		}
	}
	return false
}
