@file:OptIn(ExperimentalSerializationApi::class)

package lib

import kotlinx.serialization.Contextual
import kotlinx.serialization.ExperimentalSerializationApi
import kotlinx.serialization.KSerializer
import kotlinx.serialization.MetaSerializable
import kotlinx.serialization.Required
import kotlinx.serialization.SerialInfo
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.Transient
import kotlinx.serialization.descriptors.PrimitiveKind
import kotlinx.serialization.descriptors.PrimitiveSerialDescriptor
import kotlinx.serialization.descriptors.SerialDescriptor
import kotlinx.serialization.encoding.AbstractDecoder
import kotlinx.serialization.encoding.AbstractEncoder
import kotlinx.serialization.encoding.CompositeDecoder
import kotlinx.serialization.encoding.CompositeEncoder
import kotlinx.serialization.encoding.Decoder
import kotlinx.serialization.encoding.Encoder
import kotlinx.serialization.modules.EmptySerializersModule
import kotlinx.serialization.modules.SerializersModule

// Serializable classes of another module, compiled by kotlinc, which the
// program's classes have properties of.
@Serializable
data class LibPoint(val x: Int, val y: Int = 0)

@Serializable
enum class LibColor { RED, @SerialName("verde") GREEN }

enum class LibPlain { A, B }

@Serializable
sealed class LibShape {
    @Serializable
    @SerialName("dot")
    data object Dot : LibShape()

    @Serializable
    data class Sq(val side: Int) : LibShape()
}

@Serializable
data object LibObj

// A generic class of another module, whose $serializer class kc's code
// constructs with its type argument's serializer.
@Serializable
data class LibBox<T>(val v: T, val tag: String = "")

// An annotation that stands for @Serializable on the program's classes,
// and which their descriptors keep.
@MetaSerializable
@Target(AnnotationTarget.CLASS, AnnotationTarget.PROPERTY)
annotation class LibSer(val v: Int = 0)

// Superclasses from another module, whose properties the program's
// subclasses serialize before their own, in the order of the plugin's
// metadata extension, and whose write$Self and synthetic constructor they
// call. A body property without a custom getter is optional, as kotlinc's
// plugin reads it from the metadata, even lateinit.
@Target(AnnotationTarget.PROPERTY)
@SerialInfo
annotation class LibTag(val name: String, val n: Int = 1, val color: LibColor = LibColor.RED, val keys: Array<String> = [], val ratio: Double = 0.5, val ch: Char = 'c', val big: Long = 0L)

@Serializable
open class LibBase(
    val b: Int = 0,
    @SerialName("lib_name") val name: String,
    private val secret: Long = 7,
    @LibTag("t", n = 3, color = LibColor.GREEN, keys = ["a", "b"], ratio = 2.0, ch = 'q', big = -1L) val tagged: Int = 1,
    val point: LibPoint? = null,
) {
    var body: String = "body"
    lateinit var late: String
    @Required var req: Int = 2
    @Transient val skipped: Int = 3
    val computed: Int get() = b + 1
    override fun toString() = "LibBase($b, $name, $secret, $tagged, $point, $body, ${if (::late.isInitialized) late else "-"}, $req)"
}

@Serializable
abstract class LibAbstract(val id: Long = 1) {
    abstract val q: Int
}

@Serializable
open class LibGenBase<T>(val v: T, val vs: List<T> = emptyList()) {
    override fun toString() = "LibGenBase($v, $vs)"
}

// A superclass whose properties name their serializers, which its
// subclasses' serializers use too.
@Serializable
open class LibContextual(
    @Contextual val at: java.util.Date? = null,
    @Serializable(with = LibUpper::class) val up: String = "up",
    @kotlinx.serialization.Polymorphic val shape: LibIface? = null,
)

interface LibIface

@Serializable
data class LibImpl(val n: Int) : LibIface

// A superclass whose synthetic constructor takes value classes, which
// kotlinc makes private, and callers call through one that takes an unused
// marker last.
@JvmInline
@Serializable
value class LibCents(val v: Int)

@JvmInline
@Serializable
value class LibName(val s: String)

@Serializable
open class LibPriced(val price: LibCents = LibCents(1), val name: LibName? = LibName("n"), val label: String = "l")

// A format that writes values to a list, and reads them back in order:
// unlike JSON's, its decoders decode sequentially.
class ListEncoder : AbstractEncoder() {
    val list = mutableListOf<Any?>()
    override val serializersModule: SerializersModule = EmptySerializersModule()
    override fun encodeValue(value: Any) {
        list.add(value)
    }

    override fun encodeNull() {
        list.add(null)
    }

    override fun encodeNotNullMark() {
        list.add("!")
    }

    override fun beginCollection(descriptor: SerialDescriptor, collectionSize: Int): CompositeEncoder {
        encodeInt(collectionSize)
        return this
    }
}

class ListDecoder(private val list: ArrayDeque<Any?>, private var count: Int = 0) : AbstractDecoder() {
    private var index = 0
    override val serializersModule: SerializersModule = EmptySerializersModule()
    override fun decodeValue(): Any = list.removeFirst()!!
    override fun decodeElementIndex(descriptor: SerialDescriptor): Int =
        if (index == count) CompositeDecoder.DECODE_DONE else index++

    override fun beginStructure(descriptor: SerialDescriptor): CompositeDecoder = ListDecoder(list, descriptor.elementsCount)
    override fun decodeSequentially(): Boolean = true
    override fun decodeCollectionSize(descriptor: SerialDescriptor): Int = decodeInt().also { count = it }
    override fun decodeNotNullMark(): Boolean = list.removeFirst() != null
}

// listRoundTrip writes v to a list, and reads it back.
fun <T> listRoundTrip(s: KSerializer<T>, v: T): String {
    val e = ListEncoder()
    e.encodeSerializableValue(s, v)
    val back = ListDecoder(ArrayDeque(e.list)).decodeSerializableValue(s)
    return "${e.list} -> $back"
}

// A serializer of another module, which properties of the program name.
object LibUpper : KSerializer<String> {
    override val descriptor: SerialDescriptor = PrimitiveSerialDescriptor("lib.Upper", PrimitiveKind.STRING)
    override fun serialize(encoder: Encoder, value: String) = encoder.encodeString(value.uppercase())
    override fun deserialize(decoder: Decoder): String = decoder.decodeString().lowercase()
}

// A superclass whose properties are of a JDK interface and of a function
// type, which the plugin writes polymorphically.
@Serializable
open class LibCallbacks(val task: Runnable? = null, val map: ((Int) -> Int)? = null)
