package driver

import (
	"os/exec"
	"testing"
)

// TestMetroFactoryShapes compiles libraries with kc and generate-factories
// whose factories take what Metro's do beyond TestMetroFactories' shapes,
// and programs against them with kotlinc and Metro's plugin, if found,
// and with kc, and runs both: other frameworks' Provider and Lazy
// parameters, members injected through superclasses of the module and of
// the class path, generic ones too, extension providers, the providers of a generic binding
// container, generic providers with enable-derived-bindings, and
// assisted factories that are abstract classes or create a class of the
// class path. Where a library's superclass or assisted class is of
// another module, that module is compiled by either compiler.
func TestMetroFactoryShapes(t *testing.T) {
	java, err := exec.LookPath("java")
	if err != nil {
		t.Skip("java not found on PATH")
	}
	lib := stdlib()
	rt, _ := metroJars()
	if lib == "" || rt == "" {
		t.Skip("kotlin-stdlib.jar or Metro 1.6.0's runtime not found")
	}
	const header = "import dev.zacsweers.metro.*\n"
	factories := map[string]string{"generate-factories": "true"}
	// baseOptions are those of a module that either compiler compiles:
	// generate-factories is kc's, which Metro writes them without.
	baseOptions := func(compiler string) map[string]string {
		if compiler == "kc" {
			return factories
		}
		return nil
	}
	with := func(options map[string]string, kv ...string) map[string]string {
		out := map[string]string{}
		for k, v := range options {
			out[k] = v
		}
		for i := 0; i < len(kv); i += 2 {
			out[kv[i]] = kv[i+1]
		}
		return out
	}
	// run compiles app against libs, the outputs of the modules before
	// it, with each compiler, and runs it.
	run := func(t *testing.T, app string, options map[string]string, cp []string, want string) {
		t.Helper()
		for _, compiler := range []string{"kotlinc", "kc"} {
			t.Run("app by "+compiler, func(t *testing.T) {
				appOut := metroCompile(t, compiler, "app", "package app\n"+header+app, options, cp)
				runMetroMain(t, java, "app.AppKt", append([]string{appOut}, cp...), want)
			})
		}
	}

	t.Run("other frameworks' Provider and Lazy", func(t *testing.T) {
		all, api := metroInteropJars()
		if all == nil {
			t.Skip("javax.inject, jakarta.inject-api, Dagger or Metro's interop jars not found")
		}
		// Metro's factories keep another framework's Provider, which a
		// graph passes as it is, and convert to another framework's Lazy.
		options := with(nil, "interop-include-javax-annotations", "true", "interop-include-jakarta-annotations", "true", daggerInterop, "true")
		cp := append([]string{lib, rt}, api...)
		libOut := metroCompile(t, "kc", "lib", "package lib1\n"+header+`@Inject class JX(val p: javax.inject.Provider<String>, val l: dagger.Lazy<Int>, val jk: jakarta.inject.Provider<Long>, val s: String)
@Inject class DP(val p: dagger.internal.Provider<String>)
class M1 { @Inject lateinit var jp: javax.inject.Provider<String> }
@BindingContainer object Mod { @Provides fun x(p: javax.inject.Provider<String>, l: dagger.Lazy<Int>): Double = p.get().length + l.get() * 0.5 }
`, with(options, "generate-factories", "true"), cp)
		run(t, `import lib1.*
@DependencyGraph(bindingContainers = [Mod::class]) interface G {
  val jx: JX
  val dp: DP
  val m1: MembersInjector<M1>
  val d: Double
  @Provides fun s(): String = "str"
  @Provides fun i(): Int = 3
  @Provides fun l(): Long = 9L
}
fun main() {
  val g = createGraph<G>()
  val jx = g.jx
  val m = M1(); g.m1.injectMembers(m)
  println("${jx.p.get()} ${jx.l.get()} ${jx.jk.get()} ${jx.s} ${g.dp.p.get()} ${m.jp.get()} ${g.d}")
}
`, options, append([]string{libOut}, append(cp, all...)...), "str 3 9 str str str 4.5\n")
	})

	t.Run("members injected through superclasses", func(t *testing.T) {
		// S0's members are injected by its members injector's static
		// functions, of the class path, in their names' order, as Metro's
		// injectors and factories take them; S1's, of the module, in
		// their declaration's.
		for _, baseCompiler := range []string{"kotlinc", "kc"} {
			t.Run("base by "+baseCompiler, func(t *testing.T) {
				cp := []string{lib, rt}
				baseOut := metroCompile(t, baseCompiler, "base", "package base\n"+header+`@HasMemberInjections abstract class S0 { @Inject lateinit var z: String; var a = 0; @Inject fun setAa(a: Int) { this.a = a } }
`, baseOptions(baseCompiler), cp)
				cp = append([]string{baseOut}, cp...)
				libOut := metroCompile(t, "kc", "lib", "package lib2\n"+header+`import base.*
@HasMemberInjections open class S1 : S0() { @Inject lateinit var m: CharSequence; @Inject @Named("b") lateinit var b: String }
@Inject class K1(val c: Char) : S1() { @Inject lateinit var q: Any }
class K2 : S0() { @Inject lateinit var w: Number }
@Inject class K3 : S1()
@Inject class K4(val s: String) : S0()
`, factories, cp)
				run(t, `import lib2.*
@DependencyGraph interface G {
  val k1: K1
  val k2: MembersInjector<K2>
  val k3: K3
  val k4: K4
  val s1: MembersInjector<S1>
  @Provides fun s(): String = "s"
  @Provides @Named("b") fun b(): String = "b"
  @Provides fun i(): Int = 3
  @Provides fun cs(): CharSequence = "cs"
  @Provides fun c(): Char = 'c'
  @Provides fun any(): Any = "any"
  @Provides fun n(): Number = 7
}
fun main() {
  val g = createGraph<G>()
  val k1 = g.k1; val k2 = K2(); g.k2.injectMembers(k2); val k3 = g.k3; val k4 = g.k4; val s1 = S1(); g.s1.injectMembers(s1)
  println("${k1.z} ${k1.a} ${k1.m} ${k1.b} ${k1.c} ${k1.q} | ${k2.z} ${k2.a} ${k2.w} | ${k3.z} ${k3.a} ${k3.m} ${k3.b} | ${k4.s} ${k4.z} ${k4.a} | ${s1.m} ${s1.b} ${s1.z}")
}
`, nil, append([]string{libOut}, cp...), "s 3 cs b c any | s 3 7 | s 3 cs b | s s 3 | cs b s\n")
			})
		}
	})

	t.Run("members injected through generic superclasses", func(t *testing.T) {
		// The members of GS0 and GS1 have the types that their
		// subclasses' supertypes give them, as in Metro's factories and
		// injectors.
		for _, baseCompiler := range []string{"kotlinc", "kc"} {
			t.Run("base by "+baseCompiler, func(t *testing.T) {
				cp := []string{lib, rt}
				baseOut := metroCompile(t, baseCompiler, "base", "package gbase\n"+header+`@HasMemberInjections abstract class GS0<T> { @Inject lateinit var z: String; var t: T? = null; @Inject fun takeT(v: T) { t = v } }
`, baseOptions(baseCompiler), cp)
				cp = append([]string{baseOut}, cp...)
				libOut := metroCompile(t, "kc", "lib", "package glib\n"+header+`import gbase.*
@HasMemberInjections open class GS1<U> : GS0<List<U>>() { var u: U? = null; @Inject fun takeU(u: U) { this.u = u } }
class GK1 : GS1<Int>() { @Inject lateinit var q: CharSequence }
@Inject class GK2(val c: Char) : GS0<Long>()
@Inject class GK3 : GS1<Char>()
`, factories, cp)
				run(t, `import glib.*
@DependencyGraph interface G {
  val k1: MembersInjector<GK1>
  val k2: GK2
  val k3: GK3
  @Provides fun s(): String = "s"
  @Provides fun i(): Int = 3
  @Provides fun li(): List<Int> = listOf(1, 2)
  @Provides fun lc(): List<Char> = listOf('x')
  @Provides fun l(): Long = 9L
  @Provides fun cs(): CharSequence = "cs"
  @Provides fun c(): Char = 'c'
}
fun main() {
  val g = createGraph<G>()
  val k1 = GK1(); g.k1.injectMembers(k1); val k2 = g.k2; val k3 = g.k3
  println("${k1.z} ${k1.t} ${k1.u} ${k1.q} | ${k2.z} ${k2.t} ${k2.c} | ${k3.z} ${k3.t} ${k3.u}")
}
`, nil, append([]string{libOut}, cp...), "s [1, 2] 3 cs | s 9 c | s [x] c\n")
			})
		}
	})

	t.Run("extension and generic providers", func(t *testing.T) {
		// An extension's factory takes its receiver as a dependency.
		options := map[string]string{"enable-derived-bindings": "true"}
		cp := []string{lib, rt}
		libOut := metroCompile(t, "kc", "lib", "package lib3\n"+header+`@BindingContainer object M { @Provides fun String.x(): Int = length
  @Provides private fun Int.pe(): Byte = (this * 2).toByte() }
@BindingContainer class C(val k: Int) { @Provides fun String.lx(@Named("n") n: Int): Long = length + n + k.toLong()
  @Provides val @receiver:Named("r") String.y: Char get() = first() }
@BindingContainer class Gc<T>(val t: T) { @Provides fun gx(): Short = t.toString().length.toShort() }
@BindingContainer object D { @Provides fun <T> lst(): List<T> = emptyList() }
`, with(options, "generate-factories", "true"), cp)
		run(t, `import lib3.*
@DependencyGraph(bindingContainers = [M::class, D::class]) interface G {
  val i: Int
  val l: Long
  val c: Char
  val sh: Short
  val ls: List<String>
  val b: Byte
  @Provides fun s(): String = "hello"
  @Provides @Named("n") fun n(): Int = 10
  @Provides @Named("r") fun r(): String = "rr"
  @DependencyGraph.Factory interface F { fun create(@Includes c: C, @Includes g: Gc<Double>): G }
}
fun main() {
  val g = createGraphFactory<G.F>().create(C(100), Gc(2.5))
  println("${g.i} ${g.l} ${g.c} ${g.sh} ${g.ls} ${g.b}")
}
`, options, append([]string{libOut}, cp...), "5 115 r 3 [] 10\n")
	})

	t.Run("assisted factories", func(t *testing.T) {
		// FF creates a class of another module, whose factory either
		// compiler wrote; AF is an abstract class, which Impl extends.
		for _, baseCompiler := range []string{"kotlinc", "kc"} {
			t.Run("base by "+baseCompiler, func(t *testing.T) {
				cp := []string{lib, rt}
				baseOut := metroCompile(t, baseCompiler, "base", "package base4\n"+header+`@AssistedInject class Foo(@Assisted val x: Int, val s: String)
`, baseOptions(baseCompiler), cp)
				cp = append([]string{baseOut}, cp...)
				libOut := metroCompile(t, "kc", "lib", "package lib4\n"+header+`import base4.*
@AssistedFactory interface FF { fun create(x: Int): Foo }
@AssistedInject class Bar(val s: String, @Assisted val y: Long)
@AssistedFactory abstract class AF { abstract fun make(y: Long): Bar }
`, factories, cp)
				run(t, `import base4.*
import lib4.*
@DependencyGraph interface G {
  val ff: FF
  val af: AF
  @Provides fun s(): String = "s"
}
fun main() { val g = createGraph<G>(); val f = g.ff.create(3); val b = g.af.make(4L); println("${f.x} ${f.s} ${b.y} ${b.s}") }
`, nil, append([]string{libOut}, cp...), "3 s 4 s\n")
			})
		}
	})
}
