package check

import (
	"slices"
	"strings"
	"testing"
)

// TestCompilerRequiredAnnotationErrors checks the errors of
// compiler-required annotations, of where @ConsistentCopyVisibility,
// @property:, @JvmName and @JvmSerializableLambda can be written, and of
// an annotation's unresolved type arguments, against kotlinc 2.5's, which
// reports them on the lines of the want lists (and, of valid, none).
func TestCompilerRequiredAnnotationErrors(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		{"aliased imports and literal arguments", `import kotlin.Deprecated as Dep
import kotlin.annotation.Target as Tgt

const val VERSION = "99.9"
const val NAME = "n"

@SinceKotlin(VERSION) fun sinceConst() {}
@SinceKotlin("99.9") fun sinceLiteral() {}
@JvmName(NAME) fun jvmNameConst() {}

fun use() {
    sinceConst()
    sinceLiteral()
    gone()
    @Dep("", level = DeprecationLevel.ERROR) class Local
    Local()
}

@Dep("", level = DeprecationLevel.ERROR) fun gone() {}

@Tgt(AnnotationTarget.CLASS) annotation class OnClass
@OnClass fun notAClass() {}

typealias Alias = kotlin.EqualityBound
`, []string{"7:COMPILER_REQUIRED_ANNOTATION_ARGUMENT_MUST_BE_LITERAL_ERROR", "9:COMPILER_REQUIRED_ANNOTATION_ARGUMENT_MUST_BE_LITERAL_ERROR",
			"13:UNRESOLVED_REFERENCE", "14:DEPRECATION_ERROR", "16:DEPRECATION_ERROR", "22:WRONG_ANNOTATION_TARGET",
			"24:TYPEALIAS_EXPANDS_TO_COMPILER_REQUIRED_ANNOTATION_ERROR"}},
		{"annotation targets", `@ConsistentCopyVisibility class NotData
@ExposedCopyVisibility object NotDataObject
@ConsistentCopyVisibility @ExposedCopyVisibility data class Both private constructor(val x: Int)

@Target(AnnotationTarget.PROPERTY) annotation class P
enum class E { @property:P Entry }

@JvmInline value class V(val x: Int) {
    @JvmName("other") fun simple() {}
    val p: Int @JvmName("getP2") get() = 1
}

class C {
    annotation class G<T>(val s: String)
    @G<Unresolved>("x") fun bar() = Unit
}

inline fun inlineArg(f: () -> Unit) = f()
inline fun crossArg(crossinline f: () -> Unit) = f()
val bad = @JvmSerializableLambda 1
val badRef = @JvmSerializableLambda ::inlineArg
fun lambdas() {
    inlineArg @JvmSerializableLambda { }
    crossArg(@JvmSerializableLambda fun() {})
}
`, []string{"1:DATA_CLASS_CONSISTENT_COPY_WRONG_ANNOTATION_TARGET", "15:INAPPLICABLE_CANDIDATE", "15:UNRESOLVED_REFERENCE",
			"20:WRONG_ANNOTATION_TARGET", "21:WRONG_ANNOTATION_TARGET",
			"23:JVM_SERIALIZABLE_LAMBDA_ON_INLINED_FUNCTION_LITERALS_ERROR", "24:JVM_SERIALIZABLE_LAMBDA_ON_INLINED_FUNCTION_LITERALS_ERROR",
			"2:DATA_CLASS_CONSISTENT_COPY_WRONG_ANNOTATION_TARGET", "3:DATA_CLASS_CONSISTENT_COPY_AND_EXPOSED_COPY_ARE_INCOMPATIBLE_ANNOTATIONS",
			"6:INAPPLICABLE_TARGET_ON_PROPERTY", "9:INAPPLICABLE_JVM_NAME", "10:INAPPLICABLE_JVM_NAME"}},
		{"program's @SinceKotlin of a later API version", `@SinceKotlin("99.9")
class C { fun m() {} }
@SinceKotlin("99.9")
val p: Int = 1
@SinceKotlin("99.9")
typealias TA = String
@SinceKotlin("99.9")
object O { val v = 1 }
class D { @SinceKotlin("99.9") val q = 1; @SinceKotlin("99.9") class N }
class E { @SinceKotlin("99.9") companion object { fun f() {} } }
@SinceKotlin("1.0")
class Old

fun use(c: C?, t: TA?) {
    C()
    p
    val y: TA = ""
    D().q
    D.N()
    O.v
    E.f()
    Old()
    C::class
}
`, []string{"14:API_NOT_AVAILABLE", "15:API_NOT_AVAILABLE", "16:UNRESOLVED_REFERENCE", "17:API_NOT_AVAILABLE",
			"18:UNRESOLVED_REFERENCE", "19:API_NOT_AVAILABLE", "20:API_NOT_AVAILABLE", "21:API_NOT_AVAILABLE", "23:API_NOT_AVAILABLE"}},
		{"valid", `import kotlin.Deprecated as Dep
import kotlin.jvm.JvmName as JN

@JvmInline value class V(val x: Int) { fun f() {} }
@JN("ok") fun top(v: V) {}
@ConsistentCopyVisibility data class D private constructor(val x: Int)
@SinceKotlin("1.0") fun old() {}
@SinceKotlin(("1.0")) fun old2() {}
inline fun noInline(noinline f: () -> Unit) = f()
val s = @JvmSerializableLambda {}
fun use() { old(); old2(); noInline(@JvmSerializableLambda {}); dep() }
@Dep("x") fun dep() {}
annotation class G<T>(val s: String)
@G<String>("x") fun g() {}
enum class E { @field:Suppress("x") A }
`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := slices.Compact(checkErrorNames(t, tc.src))
			want := slices.Clone(tc.want)
			slices.Sort(want)
			if strings.Join(got, " ") != strings.Join(want, " ") {
				t.Errorf("got  %v\nwant %v", got, want)
			}
		})
	}
}
