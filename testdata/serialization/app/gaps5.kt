package app

import kotlinx.serialization.ExperimentalSerializationApi
import kotlinx.serialization.KSerializer
import kotlinx.serialization.KeepGeneratedSerializer
import kotlinx.serialization.Serializable
import kotlinx.serialization.builtins.serializer
import kotlinx.serialization.descriptors.PrimitiveKind
import kotlinx.serialization.descriptors.PrimitiveSerialDescriptor
import kotlinx.serialization.descriptors.SerialDescriptor
import kotlinx.serialization.encoding.Decoder
import kotlinx.serialization.encoding.Encoder
import kotlinx.serialization.json.Json
import kotlinx.serialization.modules.SerializersModule
import kotlinx.serialization.modules.polymorphic
import kotlinx.serialization.modules.subclass

// Subclasses of superclasses from another module whose properties name
// their serializers: @Contextual, @Serializable(with = ...) and
// @Polymorphic.
@Serializable
class FromLibContextual(val own: Int = 1) : lib.LibContextual(java.util.Date(5), "a", lib.LibImpl(2)) {
    override fun toString() = "FromLibContextual(${at?.time}, $up, $shape, $own)"
}

// And one whose synthetic constructor takes value classes.
@Serializable
class FromLibPriced(val own: Int = 2) : lib.LibPriced(lib.LibCents(7)) {
    override fun toString() = "FromLibPriced($price, $name, $label, $own)"
}

object DateMillis : KSerializer<java.util.Date> {
    override val descriptor: SerialDescriptor = PrimitiveSerialDescriptor("app.DateMillis", PrimitiveKind.LONG)
    override fun serialize(encoder: Encoder, value: java.util.Date) = encoder.encodeLong(value.time)
    override fun deserialize(decoder: Decoder): java.util.Date = java.util.Date(decoder.decodeLong())
}

// A generic class with a serializer of its own, and one that keeps the
// plugin's too: the companion's serializer(typeSerial0) passes the
// serializer's constructor its type argument's serializer, and
// generatedSerializer(typeSerial0) makes the plugin's.
class WrapSer<T>(private val t: KSerializer<T>) : KSerializer<Wrap<T>> {
    override val descriptor: SerialDescriptor = PrimitiveSerialDescriptor("app.WrapSer", PrimitiveKind.STRING)
    override fun serialize(encoder: Encoder, value: Wrap<T>) = encoder.encodeString("wrap:" + Json.encodeToString(t, value.v))
    override fun deserialize(decoder: Decoder): Wrap<T> = Wrap(Json.decodeFromString(t, decoder.decodeString().removePrefix("wrap:")), "read")
}

@OptIn(ExperimentalSerializationApi::class)
@Serializable(with = WrapSer::class)
@KeepGeneratedSerializer
data class Wrap<T>(val v: T, val tag: String = "")

@Serializable(with = PlainWrapSer::class)
data class PlainWrap<T>(val v: T)

class PlainWrapSer<T>(private val t: KSerializer<T>) : KSerializer<PlainWrap<T>> {
    override val descriptor: SerialDescriptor = PrimitiveSerialDescriptor("app.PlainWrapSer", PrimitiveKind.STRING)
    override fun serialize(encoder: Encoder, value: PlainWrap<T>) = encoder.encodeString("plain:" + Json.encodeToString(t, value.v))
    override fun deserialize(decoder: Decoder): PlainWrap<T> = PlainWrap(Json.decodeFromString(t, decoder.decodeString().removePrefix("plain:")))
}

@Serializable
data class WrapHolder(val w: Wrap<Int>, val p: PlainWrap<String>, val ws: List<Wrap<String>> = emptyList())

// A serializer of a supertype, which serializer() casts.
object AnyText : KSerializer<Any> {
    override val descriptor: SerialDescriptor = PrimitiveSerialDescriptor("app.AnyText", PrimitiveKind.STRING)
    override fun serialize(encoder: Encoder, value: Any) = encoder.encodeString("any:$value")
    override fun deserialize(decoder: Decoder): Any = decoder.decodeString()
}

@OptIn(ExperimentalSerializationApi::class)
fun keptLocal() {
    // Local classes with a serializer of their own, one that keeps the
    // plugin's.
    @Serializable(with = AnyText::class)
    @KeepGeneratedSerializer
    data class KeptLocal(val a: Int = 3, val b: String = "b")

    @Serializable(with = AnyText::class)
    class WithLocal(val a: Int = 3) {
        override fun toString() = "WithLocal($a)"
    }
    println(Json.encodeToString(KeptLocal.serializer(), KeptLocal(4)))
    checkJson("keptLocal", KeptLocal.generatedSerializer(), KeptLocal(4))
    println(Json.decodeFromString(KeptLocal.generatedSerializer(), """{"a":5}"""))
    println(KeptLocal.generatedSerializer().descriptor)
    println(Json.encodeToString(WithLocal.serializer(), WithLocal()))
}

fun gaps5() {
    println(Json.encodeToString(Wrap.serializer(Int.serializer()), Wrap(1, "x")))
    check("keptGeneric", Wrap.generatedSerializer(Int.serializer()), Wrap(1, "x"))
    println(Json.decodeFromString(Wrap.generatedSerializer(String.serializer()), """{"v":"q"}"""))
    println(Wrap.generatedSerializer(String.serializer()).descriptor)
    checkJson("wraps", WrapHolder.serializer(), WrapHolder(Wrap(2), PlainWrap("s"), listOf(Wrap("t"))))
    println(Json.encodeToString(PlainWrap.serializer(Int.serializer()), PlainWrap(3)))
    keptLocal()
    val json = Json {
        serializersModule = SerializersModule {
            contextual(java.util.Date::class, DateMillis)
            polymorphic(lib.LibIface::class) { subclass(lib.LibImpl::class) }
        }
    }
    val text = json.encodeToString(FromLibContextual.serializer(), FromLibContextual(3))
    println("fromLibContextual: $text")
    println("  back: ${json.decodeFromString(FromLibContextual.serializer(), text)}")
    println("  ${json.decodeFromString(FromLibContextual.serializer(), "{}")}")
    println(FromLibContextual.serializer().descriptor)
    checkJson("fromLibPriced", FromLibPriced.serializer(), FromLibPriced(4))
    println(Json.decodeFromString(FromLibPriced.serializer(), """{"price":9,"name":null,"label":"q","own":5}"""))
    println(Json.decodeFromString(FromLibPriced.serializer(), "{}"))
}
