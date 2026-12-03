package ka

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/psi"
)

// TestExpect checks that an expect declaration without an actual one is a
// declaration of its file, where it is written and with its members
// expect, that the names of it resolve, and that one with an actual
// declaration is a declaration next to it.
func TestExpect(t *testing.T) {
	m := update(t, `package a

interface Maker<T> { fun make(): T }
annotation class By(val k: kotlin.reflect.KClass<*>)

@By(DbMaker::class)
abstract class Db

expect object DbMaker : Maker<Db> {
    override fun make(): Db
}

expect class Clock(val zone: String) {
    val now: Long
    fun tick()
    companion object { fun system(): Clock }
}
expect class Bare
expect fun clock(zone: String = "UTC"): Clock
val user: Clock get() = clock()
expect val defaultClock: Clock
expect val String.width: Int
expect fun both(): Int
`, `package a

actual fun both(): Int = 1
`)
	var sb strings.Builder
	var expects []string
	var walk func(ds []*Decl)
	walk = func(ds []*Decl) {
		for _, d := range ds {
			if d.Flags&FlagExpect != 0 {
				name := d.Name
				if d.Flags&FlagBackingField != 0 {
					name += "(field)"
				}
				expects = append(expects, name)
			}
			walk(d.Members)
		}
	}
	for _, f := range m.Files {
		dump(&sb, f.Snapshot, f.Decls, "")
		walk(f.Decls)
	}
	want := `interface Maker [a/Maker] CLASS
  <tparam T TYPE_PARAMETER
  fun make FUN
annotation By [a/By] CLASS
  ctor <init> PRIMARY_CONSTRUCTOR
    (param k VALUE_PARAMETER
  val k VALUE_PARAMETER
class Db [a/Db] CLASS @a/By
  ctor <init> -
object DbMaker [a/DbMaker] OBJECT_DECLARATION
  fun make FUN
class Clock [a/Clock] CLASS
  ctor <init> PRIMARY_CONSTRUCTOR
    (param zone VALUE_PARAMETER
  val zone VALUE_PARAMETER
  val now PROPERTY
  fun tick FUN
  object Companion [a/Clock.Companion] OBJECT_DECLARATION
    fun system FUN
class Bare [a/Bare] CLASS
fun clock FUN
  (param zone VALUE_PARAMETER
val user PROPERTY
val defaultClock PROPERTY
val width PROPERTY
fun both FUN
fun both FUN
`
	if got := sb.String(); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	wantExpects := "DbMaker make Clock <init> zone(field) now tick Companion system Bare clock defaultClock width both"
	if got := strings.Join(expects, " "); got != wantExpects {
		t.Errorf("expect declarations: %s, want %s", got, wantExpects)
	}
	if len(m.Diagnostics) != 0 {
		t.Errorf("diagnostics: %+v", m.Diagnostics)
	}
	args := m.Files[0].Decls[2].Annotations[0].Args
	if len(args) != 1 || args[0].Value.Type == nil || args[0].Value.Type.ClassID != "a/DbMaker" {
		t.Errorf("@By's argument: %+v", args)
	}
}

// TestExpectActual checks the model of expect declarations whose actual
// ones are in the sources: both are declarations, in the places they are
// written, an expect function or property is matched to the actual one of
// its signature, an expect class is what its name resolves to where the
// actual declaration is a typealias, and an actual declaration's
// parameters have no default values of their own.
func TestExpectActual(t *testing.T) {
	srcs := []string{`package a

expect class Box(n: Int = 1) {
    val n: Int
    val String.width: Int
    fun get(i: Int = 0): Text
}
expect class Text
expect enum class Mode { ON, OFF }
expect fun over(a: Int): Text
expect fun over(a: String): Int
expect fun String.over(a: Int): Int
expect fun <T> over(a: T, b: List<T>): T
expect fun over(a: Long, b: Int): Int
expect val size: Int
expect val String.size: Int
expect val Int.size: Int
expect val lazily: Box
class Use(val box: Box, val text: Text)
fun count(): Int { return 1 }
`, `package a

actual class Box actual constructor(n: Int) {
    actual val n: Int = n
    actual val String.width: Int get() = length
    actual fun get(i: Int): Text = Text()
    fun more() {}
}
actual typealias Text = StringBuilder
actual enum class Mode { ON, OFF }
actual fun over(a: Int): Text = Text()
actual fun String.over(a: Int): Int = a
actual fun <U> over(a: U, b: List<U>): U = a
actual val size: Int = 1
actual val String.size: Int get() = length
actual val lazily: Box by lazy { Box(1) }
fun made() = Box(1).get()
`}
	want := []string{`Box f0x20 [a/Box]
  <init> f0x1000020
    (n f0x80000 : kotlin/Int
  n f0x20 : kotlin/Int
  width f0x20 recv=kotlin/String : kotlin/Int
  get f0x20 : a/Text
    (i f0x80000 : kotlin/Int
Text f0x20 [a/Text]
Mode f0x20 [a/Mode]
  ON : a/Mode
  OFF : a/Mode
  values f0x800020 : kotlin/Array<a/Mode>
  valueOf f0x800020 : a/Mode
    (value : kotlin/String
  entries f0x800020 : kotlin/enums/EnumEntries<a/Mode>
over f0x20 : a/Text
  (a : kotlin/Int
over f0x20 : kotlin/Int
  (a : kotlin/String
over f0x20 recv=kotlin/String : kotlin/Int
  (a : kotlin/Int
over f0x20 : T
  <T
  (a : T
  (b : kotlin/collections/List<T>
over f0x20 : kotlin/Int
  (a : kotlin/Long
  (b : kotlin/Int
size f0x20 : kotlin/Int
size f0x20 recv=kotlin/String : kotlin/Int
size f0x20 recv=kotlin/Int : kotlin/Int
lazily f0x20 : a/Box
Use [a/Use]
  <init> f0x1000000
    (box : a/Box
    (text : a/Text
  box f0x2000000 : a/Box
  text f0x2000000 : a/Text
count : kotlin/Int
`, `Box f0x40 [a/Box]
  <init> f0x1000040
    (n : kotlin/Int
  n f0x2000040 : kotlin/Int
  width f0x40 recv=kotlin/String : kotlin/Int
  get f0x40 : a/Text
    (i : kotlin/Int
  more : kotlin/Unit
Text f0x40 [a/Text] : java/lang/StringBuilder
Mode f0x40 [a/Mode]
  <init> f0x1000000
  ON : a/Mode
  OFF : a/Mode
  values f0x800000 : kotlin/Array<a/Mode>
  valueOf f0x800000 : a/Mode
    (value : kotlin/String
  entries f0x800000 : kotlin/enums/EnumEntries<a/Mode>
over f0x40 : a/Text
  (a : kotlin/Int
over f0x40 recv=kotlin/String : kotlin/Int
  (a : kotlin/Int
over f0x40 : U
  <U
  (a : U
  (b : kotlin/collections/List<U>
size f0x2000040 : kotlin/Int
size f0x40 recv=kotlin/String : kotlin/Int
lazily f0x40 : a/Box
made : a/Text
`}
	var outline func(sb *strings.Builder, f *File, ds []*Decl, indent string)
	outline = func(sb *strings.Builder, f *File, ds []*Decl, indent string) {
		for _, d := range ds {
			sb.WriteString(indent + d.Name)
			if d.Flags != 0 {
				fmt.Fprintf(sb, " f%#x", d.Flags)
			}
			if d.ClassID != "" && d.Kind != KindEnumEntry {
				fmt.Fprintf(sb, " [%s]", d.ClassID)
			}
			if d.Receiver != nil {
				fmt.Fprintf(sb, " recv=%s", typeString(f.Snapshot, d.Receiver))
			}
			if d.Type != nil {
				fmt.Fprintf(sb, " : %s", typeString(f.Snapshot, d.Type))
			}
			sb.WriteString("\n")
			outline(sb, f, d.TypeParams, indent+"  <")
			outline(sb, f, d.Params, indent+"  (")
			outline(sb, f, d.Members, indent+"  ")
		}
	}
	check := func(m *Model) {
		t.Helper()
		for i, f := range m.Files {
			var sb strings.Builder
			outline(&sb, f, f.Decls, "")
			if got := sb.String(); got != want[i] {
				t.Errorf("file %d: got\n%s\nwant\n%s", i, got, want[i])
			}
		}
		if len(m.Diagnostics) != 0 {
			t.Errorf("diagnostics: %+v", m.Diagnostics)
		}
	}
	s := Open(withStdlib(t))
	update := func() *Model {
		t.Helper()
		sources := make([]Source, len(srcs))
		for i := range srcs {
			sources[i] = Source{Path: fmt.Sprintf("f%d.kt", i), Text: &srcs[i]}
		}
		m, err := s.Update(context.Background(), sources)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	check(update())
	// An update that checks the changed file alone has its expect
	// declarations too.
	srcs[0] = strings.Replace(srcs[0], "return 1", "return 2", 1)
	incrementalUpdates.Store(0)
	check(update())
	if incrementalUpdates.Load() != 1 {
		t.Errorf("not checked incrementally")
	}
}

// TestEnumEntryInitializer checks that an enum entry has the declarations
// of its initializer, its body's and a constructor, where FIR gives it
// one: an entry with arguments, annotations or a body, and any entry of an
// enum class that can't be constructed without arguments.
func TestEnumEntryInitializer(t *testing.T) {
	m := update(t, `package a

annotation class Mark
enum class Level(val rank: Int) {
    LOW(1),
    HIGH(2) {
        override fun label() = "high"
        val extra = 1
    };
    open fun label() = "low"
}
enum class Step { ONE, TWO(), THREE {}, @Mark FOUR }
enum class Only { A; constructor(n: Int) }
enum class Either { A; constructor(n: Int); constructor() }
enum class Defaulted(val n: Int = 0) { A }
`)
	var got []string
	for _, d := range m.Files[0].Decls {
		for _, e := range d.Members {
			if e.Kind != KindEnumEntry {
				continue
			}
			s := d.Name + "." + e.Name
			for _, em := range e.Members {
				s += " " + em.Name
			}
			got = append(got, s)
		}
	}
	want := []string{"Level.LOW <init>", "Level.HIGH label extra <init>", "Step.ONE", "Step.TWO <init>", "Step.THREE <init>",
		"Step.FOUR <init>", "Only.A <init>", "Either.A", "Defaulted.A <init>"}
	if !slices.Equal(got, want) {
		t.Errorf("entries: %q, want %q", got, want)
	}
}

// TestExpectActualFacts checks that an OpenFacts session, which checks
// the bodies too, checks an actual declaration's body against the
// typealias that is its expect class's actual declaration: a
// java.lang.Runnable's run, which the expect class doesn't declare, as
// kotlinx-coroutines' Runnable is.
func TestExpectActualFacts(t *testing.T) {
	srcs := []string{`package a

expect interface Runnable
expect class Text()
fun common(r: Runnable, t: Text): Text = t
`, `package a

actual typealias Runnable = java.lang.Runnable
actual typealias Text = StringBuilder
fun jvm(r: Runnable, t: Text): Int {
    r.run()
    return t.append("x").length
}
`}
	sources := make([]Source, len(srcs))
	for i := range srcs {
		sources[i] = Source{Path: fmt.Sprintf("f%d.kt", i), Text: &srcs[i]}
	}
	s := OpenFacts(withJDK(t))
	defer s.Close()
	m, err := s.Update(context.Background(), sources)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if len(m.Diagnostics) != 0 {
		t.Errorf("diagnostics: %+v", m.Diagnostics)
	}
}

// TestFragmentFacts checks that, in a session of fragments, a call in
// common code of a member of an expect class whose actual one is a
// typealias of a Java class calls the expect class's member, as K2's
// check of the common fragment does, and that one in the jvm fragment
// calls the Java method; and that without fragments, as in FIR's single
// module of both (plainView), both call the expect class's member.
func TestFragmentFacts(t *testing.T) {
	srcs := []string{`package a

expect class Ref<V>(value: V) {
    fun get(): V
    fun compareAndSet(expect: V, update: V): Boolean
}
fun common(r: Ref<Int>) = r.compareAndSet(1, 2)
`, `package a

actual typealias Ref<V> = java.util.concurrent.atomic.AtomicReference<V>
fun jvm(r: Ref<Int>) = r.compareAndSet(1, 2)
`}
	paths := []string{"/m/common/a/C.kt", "/m/jvm/a/J.kt"}
	sources := make([]Source, len(srcs))
	for i := range srcs {
		sources[i] = Source{Path: paths[i], Text: &srcs[i]}
	}
	fragments := []Fragment{{Name: "common", Roots: []string{"/m/common"}}, {Name: "jvm", Roots: []string{"/m/jvm/"}, Refines: []string{"common"}}}
	for _, tc := range []struct {
		name      string
		s         *Session
		jvmExpect bool
	}{
		{"plain", OpenFacts(withJDK(t)), true},
		{"fragments", OpenFragments(withJDK(t), fragments), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer tc.s.Close()
			m, err := tc.s.Update(context.Background(), sources)
			if err != nil {
				t.Fatal(err)
			}
			defer m.Close()
			if len(m.Diagnostics) != 0 {
				t.Errorf("diagnostics: %+v", m.Diagnostics)
			}
			got := map[string]string{}
			for _, f := range m.Facts.Data().Facts {
				if f.Call == nil || !strings.HasSuffix(f.Call.Name, ".compareAndSet") {
					continue
				}
				file := "common"
				if f.Element.Snapshot == m.Files[1].Snapshot.ID() {
					file = "jvm"
				}
				got[file] = fmt.Sprintf("%s java=%v decl=%v", f.Call.Name, f.Call.FromJava, f.Call.Declaration != nil)
			}
			want := map[string]string{
				"common": "a.Ref.compareAndSet java=false decl=true",
				"jvm":    "java.util.concurrent.atomic.AtomicReference.compareAndSet java=true decl=false",
			}
			if tc.jvmExpect {
				want["jvm"] = want["common"]
			}
			if fmt.Sprint(got) != fmt.Sprint(want) {
				t.Errorf("calls:\n got %v\nwant %v", got, want)
			}
		})
	}
}

// TestPlainViewFacts checks that, without fragments, the members of an
// actual class that aren't actual ones don't resolve in its body, as in
// FIR's single module of a multiplatform module's fragments, where the
// implicit receiver there is the expect class; that its actual members
// and its companion object's still do; and that the facts name the hidden
// members' declarations by their names.
func TestPlainViewFacts(t *testing.T) {
	srcs := []string{`package a

expect object Executor {
    fun enqueue(task: Int)
}
`, `package a

actual object Executor {
    private const val KEEP = 1
    private var status = 0
    actual fun enqueue(task: Int) {
        status = task + KEEP
        scale(FACTOR)
    }
    private fun scale(x: Int) = x
    object Nested { const val FACTOR = 2 }
}
private const val FACTOR = 3
`}
	sources := make([]Source, len(srcs))
	for i := range srcs {
		sources[i] = Source{Path: fmt.Sprintf("/m/f%d.kt", i), Text: &srcs[i]}
	}
	s := OpenFacts(withJDK(t))
	defer s.Close()
	m, err := s.Update(context.Background(), sources)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if len(m.Diagnostics) != 0 {
		t.Errorf("diagnostics: %+v", m.Diagnostics)
	}
	snap := m.Files[1].Snapshot
	var unresolved, resolved, names []string
	for _, f := range m.Facts.Data().Facts {
		if f.Element.Snapshot != snap.ID() {
			continue
		}
		n := snap.Node(f.Element.Node)
		if n.NumericKind() != psi.KindREFERENCE_EXPRESSION {
			if f.Role == "declaration" && f.Symbol != 0 {
				if sym, ok := m.Facts.Symbol(f.Symbol); ok {
					names = append(names, sym.Name)
				}
			}
			continue
		}
		switch {
		case f.Unresolved:
			unresolved = append(unresolved, n.Text())
		case f.Symbol != 0 || f.Call != nil:
			resolved = append(resolved, n.Text())
		}
	}
	slices.Sort(unresolved)
	if g, w := fmt.Sprint(unresolved), "[KEEP scale status]"; g != w {
		t.Errorf("unresolved %s, want %s", g, w)
	}
	if !slices.Contains(resolved, "task") || !slices.Contains(resolved, "FACTOR") {
		t.Errorf("resolved %v, want task and FACTOR among them", resolved)
	}
	for _, n := range names {
		if strings.Contains(n, "$kc") {
			t.Errorf("declaration named %q", n)
		}
	}
	if !slices.Contains(names, "KEEP") || !slices.Contains(names, "scale") {
		t.Errorf("declarations %v, want KEEP and scale among them", names)
	}
}

// TestPlainViewAmbiguity checks that, without fragments, a call of a
// top-level expect function with an actual one is ambiguous, as in FIR's
// single module of both, and has an error type; and that a call with an
// argument of that type calls nothing where more than one candidate
// takes it, as println's, but calls the one that does.
func TestPlainViewAmbiguity(t *testing.T) {
	srcs := []string{`package a

expect fun identity(value: Int): Int
fun one(x: Int) = x
fun use() {
    val v = identity(3)
    println(v)
    one(v)
}
`, `package a

actual fun identity(value: Int): Int = value
`}
	sources := make([]Source, len(srcs))
	for i := range srcs {
		sources[i] = Source{Path: fmt.Sprintf("/m/f%d.kt", i), Text: &srcs[i]}
	}
	s := OpenFacts(withJDK(t))
	defer s.Close()
	m, err := s.Update(context.Background(), sources)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if len(m.Diagnostics) != 0 {
		t.Errorf("diagnostics: %+v", m.Diagnostics)
	}
	snap := m.Files[0].Snapshot
	calls := map[string]string{}
	for _, f := range m.Facts.Data().Facts {
		if f.Element.Snapshot != snap.ID() {
			continue
		}
		n := snap.Node(f.Element.Node)
		if n.NumericKind() != psi.KindCALL_EXPRESSION {
			continue
		}
		name, _, _ := strings.Cut(n.Text(), "(")
		name, _, _ = strings.Cut(name, "{")
		name = strings.TrimSpace(name)
		switch {
		case f.Call != nil:
			calls[name] = "resolved"
		case f.Unresolved:
			calls[name] = "unresolved"
		default:
			calls[name] = "none"
		}
	}
	if g, w := fmt.Sprint(calls), "map[identity:unresolved one:resolved println:none]"; g != w {
		t.Errorf("calls %s, want %s", g, w)
	}
}

func TestPlainViewAmbiguousTry(t *testing.T) {
	srcs := []string{`package a

expect fun platform(tag: String): Int
fun jumping(): Int {
    val value = try {
        platform("a")
    } catch (e: IllegalStateException) {
        return 0
    }
    println(value)
    return value
}
fun yielding(): Int {
    val value = try {
        platform("b")
    } catch (e: IllegalStateException) {
        0
    }
    println(value)
    return value
}
fun withFinally(): Int {
    val value = try {
        platform("c")
    } catch (e: IllegalStateException) {
        return 0
    } finally {
        println("f")
    }
    println(value)
    return value
}
fun statement() {
    try {
        platform("d")
    } catch (e: IllegalStateException) {
        return
    }
    println("after")
}
`, `package a

actual fun platform(tag: String): Int = tag.length
`}
	sources := make([]Source, len(srcs))
	for i := range srcs {
		sources[i] = Source{Path: fmt.Sprintf("/m/f%d.kt", i), Text: &srcs[i]}
	}
	s := OpenFacts(withJDK(t))
	defer s.Close()
	m, err := s.Update(context.Background(), sources)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	snap := m.Files[0].Snapshot
	var got []string
	for _, f := range m.Facts.Data().Facts {
		if f.Element.Snapshot != snap.ID() {
			continue
		}
		n := snap.Node(f.Element.Node)
		if f.Unreachable && strings.HasPrefix(n.Text(), "val value") {
			t.Errorf("unreachable: %s", n.Text())
		}
		if n.NumericKind() != psi.KindCALL_EXPRESSION || !strings.HasPrefix(n.Text(), "println") {
			continue
		}
		state := "none"
		if f.Call != nil {
			state = "resolved"
		}
		if f.Unreachable {
			state += ",unreachable"
		}
		got = append(got, n.Text()+":"+state)
	}
	want := "[println(value):none,unreachable println(value):resolved println(\"f\"):resolved println(value):none,unreachable println(\"after\"):resolved]"
	if g := fmt.Sprint(got); g != want {
		t.Errorf("println calls\n%s, want\n%s", g, want)
	}
}

func TestPlainViewHiddenActualProperty(t *testing.T) {
	srcs := []string{`package a

abstract class CoroutineDispatcher { abstract fun dispatch(block: Runnable) }
expect object Dispatchers { val Default: CoroutineDispatcher }
expect val Dispatchers.IO: CoroutineDispatcher
fun common() { Dispatchers.IO.dispatch {} }
`, `package a

actual object Dispatchers {
    actual val Default: CoroutineDispatcher get() = Pool
    val IO: CoroutineDispatcher get() = Pool
}
@Suppress("EXTENSION_SHADOWED_BY_MEMBER")
@Deprecated(message = "x", level = DeprecationLevel.HIDDEN)
actual val Dispatchers.IO: CoroutineDispatcher get() = Dispatchers.IO
internal object Pool : CoroutineDispatcher() { override fun dispatch(block: Runnable) { block.run() } }
fun jvm() { Dispatchers.IO.dispatch {} }
`}
	sources := make([]Source, len(srcs))
	for i := range srcs {
		sources[i] = Source{Path: fmt.Sprintf("/m/f%d.kt", i), Text: &srcs[i]}
	}
	s := OpenFacts(withJDK(t))
	defer s.Close()
	m, err := s.Update(context.Background(), sources)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if len(m.Diagnostics) != 0 {
		t.Errorf("diagnostics: %+v", m.Diagnostics)
	}
	var syms []string
	for _, file := range m.Files {
		snap := file.Snapshot
		for _, f := range m.Facts.Data().Facts {
			if f.Element.Snapshot != snap.ID() {
				continue
			}
			n := snap.Node(f.Element.Node)
			if n.NumericKind() != psi.KindREFERENCE_EXPRESSION || n.Text() != "IO" {
				continue
			}
			if f.Unresolved || f.Symbol == 0 || f.Type == nil || f.Type.Name != "a.CoroutineDispatcher" {
				t.Errorf("IO in %s: unresolved %v, symbol %d, type %+v", file.Path, f.Unresolved, f.Symbol, f.Type)
			}
			syms = append(syms, fmt.Sprint(f.Symbol))
		}
	}
	if len(syms) != 3 || syms[0] != syms[1] || syms[1] != syms[2] {
		t.Errorf("IO symbols %v, want the expect property's three times", syms)
	}
}

func TestPlainViewErrorArgMostSpecific(t *testing.T) {
	srcs := []string{`package a

expect object Keeper {
    fun keepAlive(): Long
}
`, `package a

actual object Keeper {
    private const val DEFAULT_MS = 1000L
    actual fun keepAlive(): Long = java.lang.Long.getLong("a", DEFAULT_MS)
    fun show() = println(DEFAULT_MS)
}
`}
	sources := make([]Source, len(srcs))
	for i := range srcs {
		sources[i] = Source{Path: fmt.Sprintf("/m/f%d.kt", i), Text: &srcs[i]}
	}
	s := OpenFacts(withJDK(t))
	defer s.Close()
	m, err := s.Update(context.Background(), sources)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	snap := m.Files[1].Snapshot
	calls := map[string]string{}
	for _, f := range m.Facts.Data().Facts {
		if f.Element.Snapshot != snap.ID() {
			continue
		}
		n := snap.Node(f.Element.Node)
		if n.NumericKind() != psi.KindCALL_EXPRESSION {
			continue
		}
		name, _, _ := strings.Cut(n.Text(), "(")
		switch {
		case f.Call != nil:
			calls[name] = f.Call.Name
		case f.Unresolved:
			calls[name] = "unresolved"
		default:
			calls[name] = "none"
		}
	}
	if g := calls["getLong"]; !strings.Contains(g, "getLong") {
		t.Errorf("getLong: %s, want resolved", g)
	}
	if g := calls["println"]; g != "unresolved" && g != "none" {
		t.Errorf("println: %s, want ambiguous", g)
	}
}

func TestPlainViewErrorReceiverToString(t *testing.T) {
	srcs := []string{`package a

expect class Diagnostic(context: Any) : RuntimeException
`, `package a

actual class Diagnostic actual constructor(context: Any) : RuntimeException() {
    private val context: Any? = context
    override fun getLocalizedMessage(): String = context.toString()
    fun safe(): String? = context?.toString()
}
`}
	sources := make([]Source, len(srcs))
	for i := range srcs {
		sources[i] = Source{Path: fmt.Sprintf("/m/f%d.kt", i), Text: &srcs[i]}
	}
	s := OpenFacts(withJDK(t))
	defer s.Close()
	m, err := s.Update(context.Background(), sources)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	snap := m.Files[1].Snapshot
	var got []string
	for _, f := range m.Facts.Data().Facts {
		if f.Element.Snapshot != snap.ID() {
			continue
		}
		n := snap.Node(f.Element.Node)
		if n.NumericKind() != psi.KindCALL_EXPRESSION || n.Text() != "toString()" {
			continue
		}
		name := "none"
		if f.Call != nil {
			name = f.Call.Name
		}
		got = append(got, name)
	}
	if g, w := fmt.Sprint(got), "[kotlin.toString none]"; g != w {
		t.Errorf("toString() calls %s, want %s", g, w)
	}
}

func TestPlainViewErrorOperandCast(t *testing.T) {
	srcs := []string{`package a

expect class Collector(tag: String)
`, `package a

actual class Collector actual constructor(tag: String) {
    private var completion: Any? = tag
    val frame: Runnable? get() = completion as? Runnable
    val forced: Runnable get() = completion as Runnable
}
`}
	sources := make([]Source, len(srcs))
	for i := range srcs {
		sources[i] = Source{Path: fmt.Sprintf("/m/f%d.kt", i), Text: &srcs[i]}
	}
	s := OpenFacts(withJDK(t))
	defer s.Close()
	m, err := s.Update(context.Background(), sources)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	snap := m.Files[1].Snapshot
	got := map[string]string{}
	for _, f := range m.Facts.Data().Facts {
		if f.Element.Snapshot != snap.ID() {
			continue
		}
		n := snap.Node(f.Element.Node)
		if n.NumericKind() != psi.KindBINARY_WITH_TYPE {
			continue
		}
		ty := "none"
		if f.Type != nil {
			ty = f.Type.Name
			if f.Type.Nullable {
				ty += "?"
			}
		}
		got[n.Text()] = ty
	}
	if g, w := fmt.Sprint(got), "map[completion as Runnable:java.lang.Runnable completion as? Runnable:java.lang.Runnable?]"; g != w {
		t.Errorf("casts %s, want %s", g, w)
	}
}

func TestPlainViewLambdaArgNotError(t *testing.T) {
	srcs := []string{`package a

expect fun platform(): Int
`, `package a

import java.io.BufferedReader
import java.io.StringReader
import java.util.jar.JarFile

actual fun platform(): Int = 1

internal object Loader {
    fun parse(path: String): List<String> {
        JarFile(path, false).use { file ->
            BufferedReader(StringReader(file.name)).use { r ->
                return parseFile(r)
            }
        }
    }

    private inline fun <R> JarFile.use(block: (JarFile) -> R): R {
        try {
            return block(this)
        } finally {
            close()
        }
    }

    private fun parseFile(r: BufferedReader): List<String> = r.readLines()
}
`}
	sources := make([]Source, len(srcs))
	for i := range srcs {
		sources[i] = Source{Path: fmt.Sprintf("/m/f%d.kt", i), Text: &srcs[i]}
	}
	s := OpenFacts(withJDK(t))
	defer s.Close()
	m, err := s.Update(context.Background(), sources)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	snap := m.Files[1].Snapshot
	var got []string
	for _, f := range m.Facts.Data().Facts {
		if f.Element.Snapshot != snap.ID() {
			continue
		}
		n := snap.Node(f.Element.Node)
		if n.NumericKind() != psi.KindCALL_EXPRESSION || !strings.HasPrefix(n.Text(), "use") {
			continue
		}
		name := "none"
		if f.Call != nil {
			name = f.Call.Name
		}
		got = append(got, name)
	}
	if g, w := fmt.Sprint(got), "[a.Loader.use kotlin.io.use]"; g != w {
		t.Errorf("use calls %s, want %s", g, w)
	}
}

func TestPlainViewAmbiguousCallType(t *testing.T) {
	srcs := []string{`package a

expect fun nanoTime(): Long
fun later(t: Long) = t
fun use(d: Long) = later(nanoTime() + d)
`, `package a

actual fun nanoTime(): Long = System.nanoTime()
`}
	sources := make([]Source, len(srcs))
	for i := range srcs {
		sources[i] = Source{Path: fmt.Sprintf("/m/f%d.kt", i), Text: &srcs[i]}
	}
	s := OpenFacts(withJDK(t))
	defer s.Close()
	m, err := s.Update(context.Background(), sources)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	snap := m.Files[0].Snapshot
	got := map[string]string{}
	for _, f := range m.Facts.Data().Facts {
		if f.Element.Snapshot != snap.ID() {
			continue
		}
		n := snap.Node(f.Element.Node)
		if txt := n.Text(); txt == "nanoTime()" || txt == "nanoTime() + d" {
			switch {
			case f.Type == nil:
				got[txt] = "none"
			case f.Type.Error && f.Type.Nullable && !f.Type.MarkedNullable && f.Type.Name == "":
				got[txt] = "error"
			default:
				got[txt] = fmt.Sprintf("%+v", *f.Type)
			}
		}
	}
	if g, w := fmt.Sprint(got), "map[nanoTime():error nanoTime() + d:error]"; g != w {
		t.Errorf("types %s, want %s", g, w)
	}
}

// An extension called on an ambiguous call's value: FIR resolves let to an
// error call whose one candidate is kotlin.let, not to a successful call,
// so detekt's UnnecessaryLet doesn't read it (kotlinx.coroutines' Debug.kt
// actual val DEBUG = systemProp(...).let { ... }).
func TestPlainViewErrorReceiverExtensionCall(t *testing.T) {
	srcs := []string{`package a

expect fun sysProp(name: String): String?
fun sysProp(name: String, def: Boolean): Boolean = def
expect val DEBUG: Boolean
`, `package a

actual fun sysProp(name: String): String? = System.getProperty(name)
actual val DEBUG = sysProp("debug").let { it == "on" }
val TRACE = "trace".let { it == "on" }
val NEXT: Any get() = sysProp("next").let { (it as? String)?.length ?: it as Int }
`}
	sources := make([]Source, len(srcs))
	for i := range srcs {
		sources[i] = Source{Path: fmt.Sprintf("/m/f%d.kt", i), Text: &srcs[i]}
	}
	s := OpenFacts(withJDK(t))
	defer s.Close()
	m, err := s.Update(context.Background(), sources)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	snap := m.Files[1].Snapshot
	var got []string
	for _, f := range m.Facts.Data().Facts {
		if f.Element.Snapshot != snap.ID() {
			continue
		}
		n := snap.Node(f.Element.Node)
		if n.NumericKind() != psi.KindCALL_EXPRESSION || n.Text() != `let { it == "on" }` {
			continue
		}
		call := "none"
		if f.Call != nil {
			call = fmt.Sprintf("%s:%v", f.Call.Name, f.Call.ErrorCall)
		}
		got = append(got, call)
	}
	if g, w := fmt.Sprint(got), "[kotlin.let:true kotlin.let:false]"; g != w {
		t.Errorf("let calls %s, want %s", g, w)
	}
	// Its lambda has its it, as FIR's of the candidate, which detekt's
	// UnnecessaryLet counts: let { (it as? String)?.length ?: it as Int }
	// uses it twice, so let is necessary.
	var its []string
	for _, f := range m.Facts.Data().Facts {
		if f.Element.Snapshot != snap.ID() {
			continue
		}
		n := snap.Node(f.Element.Node)
		if n.NumericKind() != psi.KindREFERENCE_EXPRESSION || n.Text() != "it" || n.Range().Start < strings.Index(srcs[1], "val NEXT") {
			continue
		}
		its = append(its, fmt.Sprintf("%v:%v", f.Unresolved, f.Symbol != 0))
	}
	if g, w := fmt.Sprint(its), "[false:true false:true]"; g != w {
		t.Errorf("it in NEXT's let: unresolved:symbol %s, want %s", g, w)
	}
}
