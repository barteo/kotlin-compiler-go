@file:OptIn(ExperimentalSerializationApi::class)

package app

import kotlinx.serialization.ExperimentalSerializationApi
import kotlinx.serialization.InheritableSerialInfo
import kotlinx.serialization.KSerializer
import kotlinx.serialization.KeepGeneratedSerializer
import kotlinx.serialization.SerialInfo
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.builtins.serializer
import kotlinx.serialization.descriptors.PrimitiveKind
import kotlinx.serialization.descriptors.PrimitiveSerialDescriptor
import kotlinx.serialization.descriptors.SerialDescriptor
import kotlinx.serialization.encoding.Decoder
import kotlinx.serialization.encoding.Encoder
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonClassDiscriminator
import kotlinx.serialization.json.JsonIgnoreUnknownKeys
import kotlinx.serialization.json.JsonNames
import kotlin.reflect.KClass

// Properties in the class body that an init block or a constructor sets
// are required: the synthetic constructor sets them to what was read, and
// then runs the init blocks, which set them again, as kotlinc's plugin does.
@Serializable
class InitSet(val a: Int) {
    val b: Int
    var c: String
    lateinit var d: String

    init {
        b = a * 2
        c = "c$a"
    }

    override fun toString() = "InitSet($a, $b, $c, ${if (::d.isInitialized) d else "-"})"
}

// Properties with accessors of their own: write$Self reads them with
// their getters, and the synthetic constructor sets their fields.
@Serializable
class Accessors(val a: Int = 1) {
    var clamped: Int = 5
        set(v) {
            field = if (v < 0) 0 else v
        }
    val doubled: Int = 3
        get() = field * 2
    var priv: String = "p"
        private set
    val computed: Int get() = a + 100
    val lazyField: Int
        get() = field + 1

    init {
        lazyField = 7
    }

    override fun toString() = "Accessors($a, $clamped, $doubled, $priv, $computed, $lazyField)"
}

// Classes without a primary constructor: their properties are the body's,
// those that a constructor sets required.
@Serializable
class NoPrimary {
    val x: Int
    var y: String = "y"

    constructor(x: Int) {
        this.x = x
    }

    constructor(x: Int, y: String) {
        this.x = x
        this.y = y
    }

    override fun toString() = "NoPrimary($x, $y)"
}

open class PlainBase {
    val tag = "plain"
}

@Serializable
open class NoPrimarySub : PlainBase {
    var n: Int = 0

    constructor() : super()
    constructor(n: Int) : super() {
        this.n = n
    }

    override fun toString() = "NoPrimarySub($n, $tag)"
}

@Serializable
class NoPrimaryLeaf(val m: Int = 2) : NoPrimarySub(3) {
    override fun toString() = "NoPrimaryLeaf($m, ${super.toString()})"
}

// Annotations that formats read from descriptors, as JSON's and protobuf's:
// the plugin copies those of classes annotated @SerialInfo or
// @InheritableSerialInfo into the descriptors it writes.
const val TAG_BASE = 100

@SerialInfo
@Target(AnnotationTarget.PROPERTY, AnnotationTarget.CLASS)
annotation class FieldNo(val n: Int, val tags: Array<String> = [], val k: KClass<*> = Any::class)

@SerialInfo
@Target(AnnotationTarget.PROPERTY)
annotation class Packed(vararg val sizes: Long)

@SerialInfo
@Target(AnnotationTarget.PROPERTY)
annotation class Wraps(val inner: FieldNo)

@SerialInfo
@Target(AnnotationTarget.PROPERTY, AnnotationTarget.VALUE_PARAMETER)
annotation class OnBoth(val s: String)

@InheritableSerialInfo
@Target(AnnotationTarget.CLASS)
annotation class Family(val name: String)

@Serializable
@JsonIgnoreUnknownKeys
@FieldNo(7)
data class Account(
    @JsonNames("user_name", "login") val name: String,
    @FieldNo(1, ["x", "y"], String::class) val age: Int = 0,
    @property:OnBoth("prop") @param:OnBoth("param") val a: Int = 0,
    @OnBoth("both") val b: Int = 0,
    @Packed(1, 2) val c: Int = 0,
    @Packed(sizes = [3L]) val d: Int = 0,
    @Wraps(FieldNo(TAG_BASE + 1, tags = ["w"])) val e: Int = 0,
) {
    @FieldNo(3)
    var note: String = ""
}

@Serializable
@JsonClassDiscriminator("kind")
@Family("animals")
sealed class Creature {
    @Serializable
    @SerialName("dog")
    data class Dog(@FieldNo(2) val bark: Int) : Creature()

    @Serializable
    @SerialName("cat")
    @Family("cats")
    data object Cat : Creature()
}

@Serializable
@JsonClassDiscriminator("t")
sealed interface Signal {
    @Serializable
    data class Ping(val n: Int) : Signal
}

@Serializable
@FieldNo(9)
enum class Level { @FieldNo(10) LOW, HIGH, @JsonNames("max") @SerialName("top") TOP }

@Serializable
enum class EntryOnly { @FieldNo(11) A, B }

@Serializable
@FieldNo(12)
object Lone

@Serializable
@JvmInline
@FieldNo(13)
value class Labeled(@FieldNo(14) val v: Int)

@Serializable
@FieldNo(15)
abstract class Shapeless {
    @FieldNo(16)
    val z: Int = 1
}

@Serializable
@FieldNo(17)
data class Generic<T>(@FieldNo(18) val t: T)

fun annotations(d: SerialDescriptor) {
    println("${d.serialName} ${d.annotations}")
    for (i in 0 until d.elementsCount) {
        println("  ${d.getElementName(i)} ${d.getElementAnnotations(i)}")
    }
}

// Classes annotated @KeepGeneratedSerializer with a serializer of their
// own: serializer() returns it, and generatedSerializer() the plugin's.
object SpotAsString : KSerializer<Spot> {
    override val descriptor = PrimitiveSerialDescriptor("SpotAsString", PrimitiveKind.STRING)
    override fun serialize(encoder: Encoder, value: Spot) = encoder.encodeString("${value.x},${value.y}")
    override fun deserialize(decoder: Decoder): Spot = decoder.decodeString().split(",").let { Spot(it[0].toInt(), it[1].toInt()) }
}

@Serializable(with = SpotAsString::class)
@KeepGeneratedSerializer
data class Spot(val x: Int, val y: Int = 0)

object ToneAsInt : KSerializer<Tone> {
    override val descriptor = PrimitiveSerialDescriptor("ToneAsInt", PrimitiveKind.INT)
    override fun serialize(encoder: Encoder, value: Tone) = encoder.encodeInt(value.ordinal)
    override fun deserialize(decoder: Decoder) = Tone.entries[decoder.decodeInt()]
}

@Serializable(with = ToneAsInt::class)
@KeepGeneratedSerializer
enum class Tone { LOW, @SerialName("hi") HIGH }

object OnlyAsString : KSerializer<Only> {
    override val descriptor = PrimitiveSerialDescriptor("OnlyAsString", PrimitiveKind.STRING)
    override fun serialize(encoder: Encoder, value: Only) = encoder.encodeString("only")
    override fun deserialize(decoder: Decoder) = Only.also { decoder.decodeString() }
}

@Serializable(with = OnlyAsString::class)
@KeepGeneratedSerializer
data object Only

object KeptOpenAsInt : KSerializer<KeptOpen> {
    override val descriptor = PrimitiveSerialDescriptor("KeptOpenAsInt", PrimitiveKind.INT)
    override fun serialize(encoder: Encoder, value: KeptOpen) = encoder.encodeInt(value.o)
    override fun deserialize(decoder: Decoder) = KeptOpen(decoder.decodeInt())
}

// A subclass of a kept class has its properties, as of a superclass
// annotated @Serializable.
@Serializable(with = KeptOpenAsInt::class)
@KeepGeneratedSerializer
open class KeptOpen(val o: Int = 1) {
    override fun toString() = "KeptOpen($o)"
}

@Serializable
class KeptSub(val q: Int = 2) : KeptOpen(5) {
    override fun toString() = "KeptSub($o, $q)"
}

@Serializable
data class KeptHolder(val s: Spot, val t: Tone, val o: Only, val ss: List<Spot>, val k: KeptOpen)

// Subclasses of superclasses from another module, compiled by kotlinc.
@Serializable
class FromLib(val own: Int = 5) : lib.LibBase(name = "n") {
    override fun toString() = "FromLib($own, ${super.toString()})"
}

@Serializable
open class MidLib(val mid: Int = 1) : lib.LibBase(2, "m") {
    override fun toString() = "MidLib($mid, ${super.toString()})"
}

@Serializable
class LeafLib(val leaf: String = "l") : MidLib() {
    override fun toString() = "LeafLib($leaf, ${super.toString()})"
}

@Serializable
class FromLibAbstract(override val q: Int) : lib.LibAbstract() {
    override fun toString() = "FromLibAbstract($id, $q)"
}

@Serializable
class FromLibGen(val w: Int = 0) : lib.LibGenBase<String>("x") {
    override fun toString() = "FromLibGen($w, ${super.toString()})"
}

@Serializable
class FromLibGenT<T>(val w: T) : lib.LibGenBase<T>(w, listOf(w)) {
    override fun toString() = "FromLibGenT($w, ${super.toString()})"
}

fun gaps() {
    check("initSet", InitSet.serializer(), InitSet(3).apply { d = "dd" })
    println(kotlinx.serialization.json.Json.Default.decodeFromString(InitSet.serializer(), """{"a":1,"b":9,"c":"z","d":"q"}"""))
    fails("initSetMissing", InitSet.serializer(), """{"a":1}""")
    check("accessors", Accessors.serializer(), Accessors(2).also { it.clamped = -4 })
    println(kotlinx.serialization.json.Json.Default.decodeFromString(Accessors.serializer(), """{"doubled":10,"clamped":7,"lazyField":1}"""))
    println(Accessors.serializer().descriptor)
    check("noPrimary", NoPrimary.serializer(), NoPrimary(1))
    check("noPrimary2", NoPrimary.serializer(), NoPrimary(2, "q"))
    fails("noPrimaryMissing", NoPrimary.serializer(), "{}")
    check("noPrimarySub", NoPrimarySub.serializer(), NoPrimarySub(4))
    check("noPrimaryLeaf", NoPrimaryLeaf.serializer(), NoPrimaryLeaf(5))
    annotations(Account.serializer().descriptor)
    annotations(Creature.serializer().descriptor)
    annotations(Creature.Dog.serializer().descriptor)
    annotations(Creature.Cat.serializer().descriptor)
    annotations(Signal.serializer().descriptor)
    annotations(Signal.Ping.serializer().descriptor)
    annotations(Level.serializer().descriptor)
    annotations(EntryOnly.serializer().descriptor)
    annotations(Lone.serializer().descriptor)
    annotations(Labeled.serializer().descriptor)
    annotations(Shapeless.serializer().descriptor)
    annotations(Generic.serializer(Int.serializer()).descriptor)
    println(Json.Default.decodeFromString(Account.serializer(), """{"login":"bob","extra":1,"age":3}"""))
    checkJson("creature", Creature.serializer(), Creature.Dog(1))
    checkJson("creatureCat", Creature.serializer(), Creature.Cat)
    checkJson("signal", Signal.serializer(), Signal.Ping(2))
    println(Json.Default.decodeFromString(Level.serializer(), "\"max\""))
    val a = Account.serializer().descriptor.getElementAnnotations(1)[0]
    println("${a == Account.serializer().descriptor.getElementAnnotations(1)[0]} ${a.annotationClass.simpleName}")
    println(Json.encodeToString(Spot.serializer(), Spot(1, 2)))
    checkJson("spot", Spot.generatedSerializer(), Spot(1, 2))
    println(Json.decodeFromString(Spot.generatedSerializer(), """{"x":3}"""))
    println(Spot.generatedSerializer().descriptor)
    println("${Json.encodeToString(Tone.serializer(), Tone.HIGH)} ${Json.encodeToString(Tone.generatedSerializer(), Tone.HIGH)}")
    println("${Tone.generatedSerializer() === Tone.generatedSerializer()} ${Tone.generatedSerializer().descriptor}")
    println("${Json.encodeToString(Only.serializer(), Only)} ${Json.encodeToString(Only.generatedSerializer(), Only)}")
    checkJson("keptHolder", KeptHolder.serializer(), KeptHolder(Spot(1), Tone.LOW, Only, listOf(Spot(2)), KeptOpen(3)))
    println(Json.encodeToString(Spot(6)))
    checkJson("keptOpen", KeptOpen.generatedSerializer(), KeptOpen(4))
    checkJson("keptSub", KeptSub.serializer(), KeptSub())
    println(Json.decodeFromString(KeptSub.serializer(), """{"o":7}"""))
    val fromLib = FromLib.serializer().descriptor
    println(fromLib)
    annotations(fromLib)
    check("fromLib", FromLib.serializer(), FromLib().apply { late = "z" })
    println(Json.decodeFromString(FromLib.serializer(), """{"lib_name":"q","secret":9,"tagged":4,"point":{"x":1},"body":"bb","late":"lt","req":8,"own":6}"""))
    fails("fromLibMissing", FromLib.serializer(), """{"lib_name":"q"}""")
    check("leafLib", LeafLib.serializer(), LeafLib().apply { late = "y" })
    println(LeafLib.serializer().descriptor)
    check("fromLibAbstract", FromLibAbstract.serializer(), FromLibAbstract(3))
    println(Json.decodeFromString(FromLibAbstract.serializer(), """{"q":4,"id":5}"""))
    check("fromLibGen", FromLibGen.serializer(), FromLibGen(1))
    println(FromLibGen.serializer().descriptor)
    check("fromLibGenT", FromLibGenT.serializer(Long.serializer()), FromLibGenT(2L))
}
