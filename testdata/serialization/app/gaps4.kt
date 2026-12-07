@file:UseSerializers(OptSer::class, NelSer::class, EithSer::class, PinSer::class)

package app

import kotlinx.serialization.KSerializer
import kotlinx.serialization.Serializable
import kotlinx.serialization.UseSerializers
import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.builtins.PairSerializer
import kotlinx.serialization.builtins.serializer
import kotlinx.serialization.descriptors.PrimitiveKind
import kotlinx.serialization.descriptors.PrimitiveSerialDescriptor
import kotlinx.serialization.descriptors.SerialDescriptor
import kotlinx.serialization.encoding.Decoder
import kotlinx.serialization.encoding.Encoder

// Generic serializers that a file's @UseSerializers names, as Arrow's
// OptionSerializer and NonEmptyListSerializer are: the plugin passes
// their constructors the serializers of the property's type arguments.
sealed class Opt<out A> {
    data class Some<A>(val v: A) : Opt<A>()
    object None : Opt<Nothing>() {
        override fun toString() = "None"
    }
}

class OptSer<A>(s: KSerializer<A>) : KSerializer<Opt<A>> {
    private val list = ListSerializer(s)
    override val descriptor: SerialDescriptor = list.descriptor
    override fun serialize(encoder: Encoder, value: Opt<A>) =
        list.serialize(encoder, if (value is Opt.Some) listOf(value.v) else emptyList())
    override fun deserialize(decoder: Decoder): Opt<A> =
        list.deserialize(decoder).let { if (it.isEmpty()) Opt.None else Opt.Some(it[0]) }
}

// A generic value class.
@JvmInline
value class Nel<out E>(val all: List<E>)

class NelSer<E>(e: KSerializer<E>) : KSerializer<Nel<E>> {
    private val list = ListSerializer(e)
    override val descriptor: SerialDescriptor = list.descriptor
    override fun serialize(encoder: Encoder, value: Nel<E>) = list.serialize(encoder, value.all)
    override fun deserialize(decoder: Decoder) = Nel(list.deserialize(decoder))
}

// Of two type parameters.
data class Eith<A, B>(val l: A, val r: B)

class EithSer<A, B>(a: KSerializer<A>, b: KSerializer<B>) : KSerializer<Eith<A, B>> {
    private val pair = PairSerializer(a, b)
    override val descriptor = pair.descriptor
    override fun serialize(encoder: Encoder, value: Eith<A, B>) = pair.serialize(encoder, value.l to value.r)
    override fun deserialize(decoder: Decoder) = pair.deserialize(decoder).let { Eith(it.first, it.second) }
}

// And an object, among them.
data class Pin(val s: String)

object PinSer : KSerializer<Pin> {
    override val descriptor = PrimitiveSerialDescriptor("Pin", PrimitiveKind.STRING)
    override fun serialize(encoder: Encoder, value: Pin) = encoder.encodeString(value.s)
    override fun deserialize(decoder: Decoder) = Pin(decoder.decodeString())
}

@Serializable
data class Arrowish(
    val o: Opt<Int>,
    val n: Nel<String>,
    val e: Eith<Int, String>,
    val en: Eith<Int?, Pin> = Eith(null, Pin("w")),
    val nest: Opt<Nel<Int>>,
    val nn: Opt<String?>,
    val on: Opt<Int>? = null,
    val lo: List<Opt<Pin>> = emptyList(),
)

// The class's type parameters' serializers, typeSerial0 and on.
@Serializable
data class GArrow<T>(val o: Opt<T>, val n: Nel<T>, val m: Map<String, Opt<T>> = emptyMap())

// A generic serializer whose constructor takes no parameters, given the
// type arguments that make it a serializer of the property's type.
data class Tally<T>(val n: Int)

class TallySer<T> : KSerializer<Tally<T>> {
    override val descriptor = PrimitiveSerialDescriptor("Tally", PrimitiveKind.STRING)
    override fun serialize(encoder: Encoder, value: Tally<T>) = encoder.encodeString("#" + value.n)
    override fun deserialize(decoder: Decoder) = Tally<T>(decoder.decodeString().drop(1).toInt())
}

@Serializable
data class Tallies<T>(
    @Serializable(with = TallySer::class) val a: Tally<String>,
    @Serializable(with = TallySer::class) val b: Tally<T>? = null,
    @Serializable(with = EithSer::class) val c: Eith<T, Opt<T>>? = null,
)

fun gaps4() {
    checkJson(
        "arrowish", Arrowish.serializer(),
        Arrowish(
            Opt.Some(1), Nel(listOf("x")), Eith(1, "r"), Eith(null, Pin("q")), Opt.Some(Nel(listOf(2, 3))),
            Opt.Some(null), Opt.None, listOf(Opt.None, Opt.Some(Pin("z"))),
        ),
    )
    checkJson("arrowishDefaults", Arrowish.serializer(), Arrowish(Opt.None, Nel(emptyList()), Eith(0, ""), nest = Opt.None, nn = Opt.None))
    checkJson("garrow", GArrow.serializer(Boolean.serializer()), GArrow(Opt.Some(true), Nel(listOf(false)), mapOf("k" to Opt.None)))
    checkJson("tallies", Tallies.serializer(Int.serializer()), Tallies(Tally(2), Tally(3), Eith(4, Opt.Some(5))))
    checkJson("talliesNull", Tallies.serializer(Int.serializer()), Tallies<Int>(Tally(0)))
}
