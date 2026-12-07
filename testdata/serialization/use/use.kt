import app.Arrays
import app.Base
import app.Big
import app.ByVal
import app.HelloData
import app.MetaPlain
import app.Registry
import app.Color
import app.Event
import app.Framed
import app.GBase
import app.GBox
import app.GPage
import app.GRes
import app.Label
import app.KeptOpen
import app.Late
import app.Spot
import app.VBox
import app.Named
import app.Margin
import app.MidLib
import app.NoPrimarySub
import app.Outer
import app.Page
import app.Painted
import app.Rgb
import app.Pet
import app.Prims
import app.Route
import app.Shape
import app.GArrow
import app.Nel
import app.Opt
import app.Tallies
import app.Tally
import app.WithCompanion
import kotlinx.serialization.Serializable
import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.builtins.serializer
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json
import kotlinx.serialization.serializer

// Serializable classes that kotlinc compiles against kc's: their
// serializers use kc's $serializer objects and serializer() functions,
// and a subclass's its superclass's synthetic constructor and write$Self.
@Serializable
data class Holder(val p: Prims, val c: Color, val s: Shape, val e: Event, val w: WithCompanion, val inner: Outer.Inner, val r: Route)

@Serializable
class Sub(val more: Int) : Base(2) {
    override fun toString() = "Sub($id, $tag, $more)"
}

// kc's companion object, meta-annotated class and class that delegates.
@Serializable
data class Holder3(val r: Registry.Companion, val m: MetaPlain, val b: ByVal) {
    override fun toString() = "Holder3($r, $m, ${b.greet()})"
}

fun main() {
    val h = Holder(Prims(1, 2L, 3, 4, 'c', 1.5f, 2.5, true, "s"), Color.GREEN, Shape.Rect(2, 3), Event.Key("k"), WithCompanion(1), Outer.Inner(2), Page(3))
    val text = Json.encodeToString(Holder.serializer(), h)
    println("use: $text")
    println("usesWrap: ${Json.encodeToString(UsesWrap.serializer(), UsesWrap(app.Wrap(1), app.PlainWrap("p")))}")
    println("  back: ${Json.decodeFromString(Holder.serializer(), text) == h}")
    val sub = Json.encodeToString(Sub.serializer(), Sub(3))
    println("sub: $sub -> ${Json.decodeFromString(Sub.serializer(), sub)}")
    println("sub: ${Json.decodeFromString(Sub.serializer(), """{"id":4,"more":5}""")}")
    val m = Json.encodeToString(Measured.serializer(), Measured(Margin(4), Label("m")))
    println("measured: $m -> ${Json.decodeFromString(Measured.serializer(), m)}")
    val mat = Json.encodeToString(Matted.serializer(), Matted(6))
    println("matted: $mat -> ${Json.decodeFromString(Matted.serializer(), mat)}")
    println("matted: ${Json.decodeFromString(Matted.serializer(), """{"w":7}""")}")
    val midLib = Json.encodeToString(UseMidLib.serializer(), UseMidLib().apply { late = "u" })
    println("useMidLib: $midLib -> ${Json.decodeFromString(UseMidLib.serializer(), midLib)}")
    val kept = Json.encodeToString(UseKept.serializer(), UseKept(1))
    println("useKept: $kept -> ${Json.decodeFromString(UseKept.serializer(), kept)} ${Json.encodeToString(Spot.serializer(), Spot(2))}")
    val leaf = Json.encodeToString(UseLeaf.serializer(), UseLeaf(8))
    println("useLeaf: $leaf -> ${Json.decodeFromString(UseLeaf.serializer(), leaf)}")
    val g = Json.encodeToString(Gallery.serializer(), Gallery(listOf(Painted(Rgb(7uL), name = "g"))))
    println("gallery: $g -> ${Json.decodeFromString(Gallery.serializer(), g)}")
    val pets = Json.encodeToString(ListSerializer(Pet.serializer()), listOf(Pet.Cat(1), Pet.Wild.Fox(2)))
    println("pets: $pets -> ${Json.decodeFromString(ListSerializer(Pet.serializer()), pets)}")
    println(serializer<Prims>().descriptor.serialName)
    // kc's generic classes: their companions' serializer functions, their
    // $serializer classes, which kotlinc's intrinsics construct, and a
    // generic superclass's write$Self and synthetic constructor.
    println("gbox: ${Json.encodeToString(GBox.serializer(Int.serializer()), GBox(1))}")
    println("gpage: ${Json.encodeToString(GPage(listOf(1), 2))} ${Json.decodeFromString<GPage<Int>>("""{"items":[3]}""")}")
    val gh = GHold(GBox("s"), GPage(listOf(GBox(1L))), GRes.Ok(2))
    val ght = Json.encodeToString(GHold.serializer(), gh)
    println("ghold: $ght -> ${Json.decodeFromString(GHold.serializer(), ght) == gh}")
    val gs = Json.encodeToString(GUseSub.serializer(), GUseSub(4))
    println("gusesub: $gs -> ${Json.decodeFromString(GUseSub.serializer(), gs)}")
    val gu = Json.encodeToString(GUseSub2.serializer(Long.serializer()), GUseSub2(5L))
    println("gusesub2: $gu -> ${Json.decodeFromString(GUseSub2.serializer(Long.serializer()), gu)}")
    println(serializer<GBox<String>>().descriptor)
    // kc's synthetic constructor of a class of more than 32 properties,
    // which takes two masks, from kotlinc's subclass.
    val bs = Json.encodeToString(BigSub.serializer(), BigSub(8))
    println("bigsub: $bs -> ${Json.decodeFromString(BigSub.serializer(), bs)}")
    println("bigsub: ${Json.decodeFromString(BigSub.serializer(), """{"p0":1,"p31":"a","p34":2,"z":3}""")}")
    val ar = Json.encodeToString(Arrays.serializer(), Arrays())
    println("arrays: ${Json.encodeToString(Arrays.serializer(), Json.decodeFromString(Arrays.serializer(), ar)) == ar}")
    println("late: ${Json.decodeFromString(Late.serializer(), """{"s":"u","list":[2]}""")}")
    // kc's generic value classes: their companions' serializer functions
    // and $serializer classes, which kotlinc's intrinsics construct.
    val vb = Json.encodeToString(VBoxed.serializer(), VBoxed(VBox(1), VBox(listOf("v")), Named("n")))
    println("vboxed: $vb -> ${Json.decodeFromString(VBoxed.serializer(), vb)}")
    println("vbox: ${Json.encodeToString(VBox.serializer(Int.serializer()), VBox(2))} ${Json.decodeFromString<VBox<String>>("\"w\"")}")
    val h3 = Json.encodeToString(Holder3.serializer(), Holder3(Registry, MetaPlain(3), ByVal(HelloData("u"))))
    println("holder3: $h3 -> ${Json.decodeFromString(Holder3.serializer(), h3)}")
    println("  ${Registry.serializer().descriptor.serialName} ${MetaPlain.serializer().descriptor.annotations}")
    val ua = Json.encodeToString(UsesArrow.serializer(), UsesArrow(GArrow(Opt.Some(1), Nel(listOf(2))), Tallies(Tally(3))))
    println("usesArrow: $ua -> ${Json.decodeFromString(UsesArrow.serializer(), ua)}")
}

@Serializable
data class VBoxed(val i: VBox<Int>, val l: VBox<List<String>>?, val n: Named<String>)

@Serializable
class BigSub(val z: Int) : Big(2, p31 = "t", p34 = 3L) {
    override fun toString() = "BigSub(${super.toString()}, $z)"
}

@Serializable
data class GHold(val b: GBox<String>, val p: GPage<GBox<Long>>, val r: GRes<Int>)

@Serializable
class GUseSub(val more: Int) : GBase<String>("s") {
    override fun toString() = "GUseSub($t, $more)"
}

@Serializable
class GUseSub2<V>(val v: V) : GBase<V>(v) {
    override fun toString() = "GUseSub2($t, $v)"
}

@Serializable
data class Gallery(val items: List<Painted>)

// kc's value classes' serializers, and the synthetic constructor of a
// class with a property of a value class type, through its marker.
@Serializable
data class Measured(val m: Margin, val l: Label?)

@Serializable
class Matted(val w: Int) : Framed() {
    override fun toString() = "Matted($frame, $w)"
}

// A subclass of kc's subclass of a superclass from another module.
@Serializable
class UseMidLib(val u: Int = 4) : MidLib() {
    override fun toString() = "UseMidLib($u, ${super.toString()})"
}

// A subclass of kc's class annotated @KeepGeneratedSerializer.
@Serializable
class UseKept(val u: Int) : KeptOpen(9) {
    override fun toString() = "UseKept($o, $u)"
}

// A subclass of kc's class without a primary constructor.
@Serializable
class UseLeaf(val k: Int) : NoPrimarySub(1) {
    override fun toString() = "UseLeaf($k, ${super.toString()})"
}

// kc's classes that a file's @UseSerializers names generic serializers
// for, with their serializers' type parameters.
@Serializable
data class UsesWrap(val w: app.Wrap<Int>, val p: app.PlainWrap<String>)

@Serializable
data class UsesArrow(val g: GArrow<Int>, val t: Tallies<String>)
