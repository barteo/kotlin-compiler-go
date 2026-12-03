package driver

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestJavaInteropResolution compiles small modules of Kotlin and Java
// sources, with each frontend, each from a case of Kotlin's diagnostics tests, and checks
// the error kc reports of them, or that valid code compiles with the
// warnings expected.
func TestJavaInteropResolution(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	for _, tc := range []struct {
		name  string
		files map[string]string
		err   string   // a part of the error kc must report, or "" for none
		warns []string // the warnings of these names expected, in order
	}{{
		// j+k/inheritedInnerQualifiedRawType: Sub.Inner, in a subclass of
		// Outer<String>, is Outer<String>.Inner, not raw.
		name: "inheritedInnerQualifiedRawType",
		files: map[string]string{
			"Outer.java": "public class Outer<T> {\n    public class Inner {\n        public T get() { return null; }\n        public void put(T t) {}\n    }\n}\n",
			"Sub.java":   "public class Sub extends Outer<String> {\n    public Sub.Inner viaSubclass() { return null; }\n    public Outer.Inner viaDeclaringOuter() { return null; }\n}\n",
			"test.kt":    "fun consumeString(s: String) {}\n\nfun test(s: Sub) {\n    consumeString(s.viaSubclass().get())\n    s.viaSubclass().put(\"\")\n    s.viaDeclaringOuter().put(1)\n}\n",
		},
	}, {
		name: "innerQualifiedNotRaw",
		files: map[string]string{
			"Outer.java": "public class Outer<T> {\n    public class Inner {\n        public void put(T t) {}\n    }\n}\n",
			"Sub.java":   "public class Sub extends Outer<String> {\n    public Sub.Inner viaSubclass() { return null; }\n}\n",
			"test.kt":    "fun test(s: Sub) {\n    s.viaSubclass().put(1)\n}\n",
		},
		err: "inferred type is Int but String! was expected",
	}, {
		// javac/typeParameters/OwnNestedClassAndTypeParameterWithSameNames
		// (KT-88935): a bare T in class x<T> with a nested class T is the
		// type parameter, as in kotlinc's Java resolution.
		name: "OwnNestedClassAndTypeParameterWithSameNames",
		files: map[string]string{
			"a/x.java": "package a;\n\npublic class x<T extends CharSequence> {\n    public static class T {}\n    public T getT() { return null; }\n}\n",
			"test.kt":  "package test\n\nimport a.*\n\nfun test() = x<String>().getT().length\n",
		},
	}, {
		// testsWithStdLib/inference/nullabilityForFlexibleArgumentsIncorporation:
		// T's upper bound Comparable<in T!>! of a flexible T, which
		// incorporation doesn't make flexible again.
		name: "nullabilityForFlexibleArgumentsIncorporation",
		files: map[string]string{
			"AbstractComparableAssert.java": "public abstract class AbstractComparableAssert<S extends AbstractComparableAssert<S, A>, A extends Comparable<? super A>> {\n    public S isGreaterThan(A other) { return null; }\n}\n",
			"ObjectAssert.java":             "public class ObjectAssert {\n    public void inObject() {}\n}\n",
			"Assertions.java":               "public class Assertions {\n    public static ObjectAssert assertThat(Object actual) { return null; }\n    public static <T extends Comparable<? super T>> AbstractComparableAssert<?,T> assertThat(T actual) { return null; }\n}\n",
			"test.kt":                       "abstract class MyComparableClass : Comparable<MyComparableClass>\n\nfun test(a: MyComparableClass?) {\n    Assertions.assertThat(a).inObject()\n}\n",
		},
	}, {
		// when/TypeParameterWarning: T of set, used as a statement in an
		// if or a when, takes its declared upper bound. kotlinc warns of
		// none here, with JsonNode a well-formed class.
		name: "TypeParameterWarning",
		files: map[string]string{
			"ObjectNode.java": "public interface ObjectNode {\n    <T extends JsonNode> T set(String fieldName, JsonNode value);\n}\n",
			"JsonNode.java":   "public class JsonNode {}\n",
			"test.kt":         "interface JsonObject\nclass SomeJsonObject() : JsonObject\n\nfun String.put(value: JsonObject?, node: ObjectNode) {\n    select(node.set(this, null), Unit)\n    if (value == null) node.set(this, null)\n    else if (value is SomeJsonObject) Unit\n    when (value) {\n        null -> node.set(this, null)\n        is SomeJsonObject -> Unit\n        else -> TODO()\n    }\n}\n\nfun <K> select(vararg values: K): K = values[0]\n",
		},
	}, {
		// generics/tpAsReified/DeprecationWarnings (KTLC-399): an
		// intersection with a flexible type is only a deprecation warning
		// as a reified type argument in 2.5.
		name: "tpAsReifiedDeprecationWarnings",
		files: map[string]string{
			"J.java":  "public class J {\n    public static String str = \"J\";\n}\n",
			"test.kt": "fun getArray() = arrayOf(1, J.str)\n",
		},
		warns: []string{"TYPE_INTERSECTION_AS_REIFIED_DEPRECATION_WARNING"},
	}, {
		// override/overridesWithFlexibleBase2 (KT-74049): a Java method
		// overrides a Kotlin extension function by its JVM signature, and
		// E & Any matches the flexible E!.
		name: "overridesWithFlexibleBase2",
		files: map[string]string{
			"Base.kt":  "interface Base<B> {\n    fun B.foo()\n    fun (B & Any).bar()\n}\n",
			"Foo.java": "public interface Foo<T> extends Base<T> {\n    void foo(T t);\n    void bar(T t);\n}\n",
			"main.kt":  "class FooImpl<E> : Foo<E> {\n    override fun E.foo() {}\n    override fun (E & Any).bar() {}\n}\n\nclass FooImpl2<E> : Foo<E> {\n    override fun (E & Any).foo() {}\n    override fun (E & Any).bar() {}\n}\n",
		},
	}, {
		// override/overrideWithFlexibleBaseBox (KT-74823): E & Any doesn't
		// match a flexible E! in a projected type argument.
		name: "overrideWithFlexibleBaseBox",
		files: map[string]string{
			"KotlinBox.kt": "class KotlinBox<T>\n",
			"Foo.java":     "public interface Foo<T> {\n    void foo(KotlinBox<? extends T> t);\n}\n",
			"main.kt":      "class FooImpl1<E1> : Foo<E1> {\n    override fun foo(t: KotlinBox<out E1?>) {}\n}\n\nclass FooImpl3<E1> : Foo<E1> {\n    override fun foo(t: KotlinBox<out E1 & Any>) {}\n}\n",
		},
		err: "overrides nothing",
	}, {
		name: "overrideWithFlexibleBaseBox2",
		files: map[string]string{
			"KotlinBox.kt":  "class KotlinBox<T>\n",
			"KotlinBase.kt": "interface KotlinBase<T> {\n    fun test2(a: KotlinBox<in T>)\n}\n",
			"Foo.java":      "public interface Foo<T> extends KotlinBase<T> {}\n",
			"main.kt":       "class FooImpl1<E1> : Foo<E1> {\n    override fun test2(a: KotlinBox<in E1 & Any>) {}\n}\n",
		},
		err: "overrides nothing",
	}, {
		// annotations/compilerRequiredArguments/enumEntryAliasedToAnotherEntry
		// (KT-87025): ERROR, an alias of the entry WARNING, is WARNING.
		name: "enumEntryAliasedToAnotherEntry",
		files: map[string]string{
			"test.kt": "import kotlin.DeprecationLevel.WARNING as ERROR\n\n@Deprecated(\"\", level = ERROR)\nfun aliasedLevel() {}\n\nfun use() {\n    aliasedLevel()\n}\n",
		},
		warns: []string{"DEPRECATION"},
	}} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			var srcs []string
			for name, src := range tc.files {
				p := filepath.Join(dir, "src", name)
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
					t.Fatal(err)
				}
				srcs = append(srcs, p)
			}
			slices.Sort(srcs)
			for _, fe := range []string{"syntax", "psi"} {
				t.Run(fe, func(t *testing.T) {
					ws, err := CompileWarnings(srcs, Options{Frontend: fe, OutDir: filepath.Join(dir, "out-"+fe), Jobs: 1, JavaTypes: true, ClassPath: []string{lib}})
					switch {
					case tc.err == "" && err != nil:
						t.Fatalf("compile: %v", err)
					case tc.err != "" && err == nil:
						t.Fatalf("no error, want one with %q", tc.err)
					case tc.err != "" && !strings.Contains(err.Error(), tc.err):
						t.Fatalf("got %v, want an error with %q", err, tc.err)
					}
					var got []string
					for _, w := range ws {
						if slices.Contains(tc.warns, w.Name) {
							got = append(got, w.Name)
						}
					}
					if !slices.Equal(got, tc.warns) {
						t.Errorf("warnings %v, want %v", got, tc.warns)
					}
				})
			}
		})
	}
}
