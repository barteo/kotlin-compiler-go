package check

import (
	"slices"
	"testing"
)

// TestKotlinPackageErrorNames checks the errors of declarations that
// kotlinc's conformance tests make in the kotlin package
// (-Xallow-kotlin-package), as kotlinc 2.5 reports them.
func TestKotlinPackageErrorNames(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		// FirSuspendLimitationsChecker: a suspend function annotated
		// with kotlin.test.Test, at its suspend modifier.
		{"suspend test", `package kotlin.test
annotation class Test
class A {
    @Test suspend fun a() {}
    @Test fun b() {}
}
@Test suspend fun c() {}
suspend fun d() {}
`, []string{"4:UNSUPPORTED_SUSPEND_TEST", "7:UNSUPPORTED_SUSPEND_TEST"}},
		// kotlin.NumericClass's class literals, which kotlinc takes from
		// the file's scopes before it resolves types: a nested class of
		// a supertype isn't one of them.
		{"numeric class", `package kotlin
import kotlin.reflect.KClass
annotation class NumericClass(vararg val actualizations: KClass<*>)
annotation class Other(vararg val actualizations: KClass<*>)
open class Base { class Int; class N }
class Top { class In }
class Derived : Base() {
    @NumericClass(Int::class) class A
    @Other(Int::class) class B
    @NumericClass(N::class) class C
    @NumericClass(kotlin.Int::class, String::class, Top::class, kotlin.Top::class) class D
    @NumericClass(Top.In::class) class E
}
`, []string{"10:AMBIGUOUS_ANNOTATION_ARGUMENT", "12:AMBIGUOUS_ANNOTATION_ARGUMENT", "8:AMBIGUOUS_ANNOTATION_ARGUMENT"}},
		// Without the feature, kotlin.RichError needs RichErrors where
		// it is used, as an opt-in marker would.
		{"rich error without the feature", `package kotlin
abstract class RichError
fun f(e: RichError) {}
fun <T : RichError> g() {}
fun h() = RichError::class
`, []string{"3:UNSUPPORTED_FEATURE", "4:UNSUPPORTED_FEATURE", "5:UNSUPPORTED_FEATURE"}},
		{"DeprecatedSinceKotlin", `package kotlin
@DeprecatedSinceKotlin(warningSince = "1.0") fun a() {}
@Deprecated("") @DeprecatedSinceKotlin fun b() {}
@Deprecated("") @DeprecatedSinceKotlin(warningSince = "1.2", errorSince = "1.1") fun c() {}
@Deprecated("", level = DeprecationLevel.ERROR) @DeprecatedSinceKotlin(warningSince = "1.0") fun d() {}
@Deprecated("") @DeprecatedSinceKotlin(warningSince = "1.0", errorSince = "1.1") fun e() {}
fun use() { e() }
`, []string{
			"2:DEPRECATED_SINCE_KOTLIN_WITHOUT_DEPRECATED",
			"3:DEPRECATED_SINCE_KOTLIN_WITHOUT_ARGUMENTS",
			"4:DEPRECATED_SINCE_KOTLIN_WITH_UNORDERED_VERSIONS",
			"5:DEPRECATED_SINCE_KOTLIN_WITH_DEPRECATED_LEVEL",
			"7:DEPRECATION_ERROR",
		}},
		{"JvmInline without value", `package kotlin
@JvmInline class C(val x: Int)
@JvmInline value class V(val x: Int)
`, []string{"2:JVM_INLINE_WITHOUT_VALUE_CLASS"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := checkErrorNamesWith(t, tc.src, Options{}) // as with -Xallow-kotlin-package
			if !slices.Equal(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
