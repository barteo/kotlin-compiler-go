@file:UseContextualSerialization(Any::class)
@file:OptIn(ExperimentalSerializationApi::class)

package app

import kotlinx.serialization.ExperimentalSerializationApi
import kotlinx.serialization.KSerializer
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.UseContextualSerialization
import kotlinx.serialization.builtins.serializer
import kotlinx.serialization.descriptors.PrimitiveKind
import kotlinx.serialization.descriptors.PrimitiveSerialDescriptor
import kotlinx.serialization.encodeToString
import kotlinx.serialization.encoding.Decoder
import kotlinx.serialization.encoding.Encoder
import kotlinx.serialization.json.Json
import kotlinx.serialization.modules.SerializersModule
import kotlinx.serialization.serializer

// A generic value class: its $serializer takes its type argument's
// serializer, as a generic class's does.
@JvmInline
@Serializable
value class VBox<T>(val v: T)

@JvmInline
@Serializable
value class Named<T : CharSequence>(val name: T)

@Serializable
data class VHolder(
    val a: VBox<Int>,
    val b: VBox<String?>,
    val c: VBox<Int>? = null,
    val d: List<VBox<Long>> = emptyList(),
    val n: Named<String> = Named("n"),
)

@Serializable
data class GVHolder<T>(val t: VBox<T>, val ts: List<VBox<T>>, val nested: VBox<VBox<T>>? = null)

// Any, and the Any? of a star projection, are contextual in this file.
@Serializable
class Anys(val a: Any, val list: List<*>, val arr: Array<*>, val inArr: Array<in String>, val map: Map<String, List<*>?> = emptyMap()) {
    override fun toString() = "Anys($a, $list, ${arr.toList()}, ${inArr.toList()}, $map)"
}

object AnyAsString : KSerializer<Any> {
    override val descriptor = PrimitiveSerialDescriptor("app.AnyAsString", PrimitiveKind.STRING)
    override fun serialize(encoder: Encoder, value: Any) = encoder.encodeString(value.toString())
    override fun deserialize(decoder: Decoder): Any = decoder.decodeString()
}

val anyJson = Json { serializersModule = SerializersModule { contextual(Any::class, AnyAsString) } }

// Local classes: their serial name is the class's name, with the names of
// the functions and classes around it.
class LocalHost(val k: Int) {
    fun make(): String {
        @Serializable
        data class InMember(val a: Int, val b: String = "b")
        return Json.Default.encodeToString(InMember(k)) + " " + InMember.serializer().descriptor.serialName
    }
}

fun locals() {
    @Serializable
    data class LPoint(val x: Int, val y: Int = 0)

    @Serializable
    data class LLine(val a: LPoint, val b: LPoint? = null, val tag: String = "t", val more: List<LPoint> = emptyList())

    @Serializable
    @SerialName("LNamed")
    class LNamed(val n: Int)

    @Serializable
    data class LGen<T>(val t: T, val p: LPoint? = null)

    check("lpoint", LPoint.serializer(), LPoint(1))
    check("lline", serializer<LLine>(), LLine(LPoint(1, 2), more = listOf(LPoint(3))))
    check("lgen", LGen.serializer(String.serializer()), LGen("g", LPoint(4)))
    println(LLine.serializer().descriptor)
    println(Json.Default.encodeToString(LLine(LPoint(5))))
    println(Json.Default.decodeFromString<LLine>("""{"a":{"x":6},"tag":"u"}"""))
    println(serializer<LNamed>().descriptor.serialName + " " + serializer<LGen<Int>>().descriptor.serialName)
    val inLambda = {
        @Serializable
        data class InLambda(val s: String)
        check("inLambda", InLambda.serializer(), InLambda("q"))
    }
    inLambda()
    fun inner() {
        @Serializable
        data class InLocalFun(val d: Double)
        check("inLocalFun", InLocalFun.serializer(), InLocalFun(1.5))
    }
    inner()
    println(LocalHost(7).make())
}

fun gaps2() {
    check("vbox", VBox.serializer(Int.serializer()), VBox(1))
    check("vholder", VHolder.serializer(), VHolder(VBox(1), VBox(null)))
    check("vholder2", VHolder.serializer(), VHolder(VBox(1), VBox("s"), VBox(2), listOf(VBox(3L)), Named("m")))
    check("gvholder", GVHolder.serializer(String.serializer()), GVHolder(VBox("x"), listOf(VBox("y")), VBox(VBox("z"))))
    check("named", Named.serializer(String.serializer()), Named("q"))
    println(VBox.serializer(Int.serializer()).descriptor)
    println(VBox.serializer(Int.serializer()).descriptor.isInline)
    println(VHolder.serializer().descriptor)
    println(Json.Default.encodeToString(VBox("s")) + " " + Json.Default.decodeFromString<VBox<Int>>("5"))
    println(Json.Default.encodeToString(listOf(VBox(1), VBox(2))))

    val anys = Anys(1, listOf("a", null), arrayOf<Any?>("b", 2), arrayOf<Any?>("c"), mapOf("k" to listOf(3), "n" to null))
    val text = anyJson.encodeToString(Anys.serializer(), anys)
    println(text)
    println(anyJson.decodeFromString(Anys.serializer(), text))
    println(Anys.serializer().descriptor)

    locals()
}
