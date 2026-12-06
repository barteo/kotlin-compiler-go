package check

import (
	"strings"
	"testing"
)

// TestParenthesizedPackage checks kotlinc 2.5.0's errors of package
// qualifiers written in parentheses or annotated
// (ForbidAnnotationsTypeArgumentsAndParenthesesForPackageQualifier), as
// its tests parenthesizedPackageQualifier.kt and
// annotatedPackageQualifiers.kt have them (each line's comment is
// kotlinc's output).
func TestParenthesizedPackage(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		{"calls", `package p1.p2.p3
fun foo() { }
fun test() {
    p1.p2.p3.foo()
    (p1).p2.p3.foo()          // PARENTHESIZED_PACKAGE_QUALIFIER_ERROR
    (p1.p2).p3.foo()          // PARENTHESIZED_PACKAGE_QUALIFIER_ERROR
    (p1.p2.p3).foo()          // PARENTHESIZED_PACKAGE_QUALIFIER_ERROR
    (lbl@p1.p2).p3.foo()      // PARENTHESIZED_PACKAGE_QUALIFIER_ERROR
    lbl@(p1.p2.p3).foo()      // PARENTHESIZED_PACKAGE_QUALIFIER_ERROR
    (lbl3@(lbl2@(lbl1@p1.p2).p3)).foo() // PARENTHESIZED_PACKAGE_QUALIFIER_ERROR
    ((p1.p2.p3).foo())        // PARENTHESIZED_PACKAGE_QUALIFIER_ERROR
    lbl@p1.p2.p3.foo()
}
`, []string{"10:PARENTHESIZED_PACKAGE_QUALIFIER_ERROR", "11:PARENTHESIZED_PACKAGE_QUALIFIER_ERROR",
			"5:PARENTHESIZED_PACKAGE_QUALIFIER_ERROR", "6:PARENTHESIZED_PACKAGE_QUALIFIER_ERROR",
			"7:PARENTHESIZED_PACKAGE_QUALIFIER_ERROR", "8:PARENTHESIZED_PACKAGE_QUALIFIER_ERROR",
			"9:PARENTHESIZED_PACKAGE_QUALIFIER_ERROR"}},
		{"nested groups", `package p1.p2.p3
class Outer {
    object Nested
}
fun test() {
    ((p1).p2.p3).Outer.Nested         // PARENTHESIZED_PACKAGE_QUALIFIER_ERROR
    ((p1.p2.p3).Outer).Nested         // PARENTHESIZED_PACKAGE_QUALIFIER_ERROR
    ((p1).p2.p3.Outer).Nested         // PARENTHESIZED_PACKAGE_QUALIFIER_ERROR
    (lbl@(p1).p2.p3.Outer).Nested     // PARENTHESIZED_PACKAGE_QUALIFIER_ERROR
    (p1.p2.p3.Outer).Nested
    (p1.p2.p3.Outer)::toString
    (p1.p2.p3.Outer)::class
}
`, []string{"6:PARENTHESIZED_PACKAGE_QUALIFIER_ERROR", "7:PARENTHESIZED_PACKAGE_QUALIFIER_ERROR",
			"8:PARENTHESIZED_PACKAGE_QUALIFIER_ERROR", "9:PARENTHESIZED_PACKAGE_QUALIFIER_ERROR"}},
		{"annotated qualifiers", `package p1.p2.p3
@Retention(AnnotationRetention.SOURCE)
@Target(AnnotationTarget.EXPRESSION)
annotation class Resolved(val int: Int)
fun foo() { }
class Foo {
    object Bar
}
fun test() {
    (@Resolved(42) p1).p2.p3.foo()    // UNRESOLVED_REFERENCE p1
    (@Resolved(42) p1.p2.p3.Foo).Bar
    (@Unresolved p1).p2.p3.foo()      // UNRESOLVED_REFERENCE Unresolved, p1
    (@Unresolved p1.p2.p3.Foo).Bar    // UNRESOLVED_REFERENCE Unresolved
    (@Resolved(42) p1.p2).p3.Foo.Bar  // UNRESOLVED_REFERENCE p2
    @Resolved(42) p1.p2.p3            // UNRESOLVED_REFERENCE p3
    @Resolved(42) p1.p2.p3.Foo.Bar
}
`, []string{"10:UNRESOLVED_REFERENCE", "12:UNRESOLVED_REFERENCE", "12:UNRESOLVED_REFERENCE",
			"13:UNRESOLVED_REFERENCE", "14:UNRESOLVED_REFERENCE", "15:UNRESOLVED_REFERENCE"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := checkErrorNames(t, tc.src); strings.Join(got, " ") != strings.Join(tc.want, " ") {
				t.Errorf("got  %v\nwant %v", got, tc.want)
			}
		})
	}
}
