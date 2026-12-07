@file:OptIn(ExperimentalSerializationApi::class)

package app

import kotlinx.serialization.ExperimentalSerializationApi
import kotlinx.serialization.MetaSerializable
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.Transient
import kotlinx.serialization.builtins.serializer
import kotlinx.serialization.json.Json
import kotlinx.serialization.serializer
import lib.LibSer

// Classes that delegate an interface. A delegate that is a val property
// is the property's field; others have a field of their own, which the
// synthetic constructor sets last, from the properties it set.
interface Greeter {
    fun greet(): String
}

@Serializable
data class Hello(val who: String) : Greeter {
    override fun greet() = "hello $who"
}

class Fn(val f: () -> String) : Greeter {
    override fun greet() = f()
}

@Serializable
data class ByProp(val name: String, val g: Hello) : Greeter by g

@Serializable
class ByVar(var g: Hello, val n: Int = 1) : Greeter by g

@Serializable
class ByCall(val who: String, val times: Int = 2) : Greeter by Hello(who.repeat(times)) {
    @Transient
    val init = "t"
    val body = "b$times"
}

@Serializable
class ByLambda(val who: String) : Greeter by Fn({ "lambda $who" }), CharSequence by who.uppercase()

@Serializable
data class HelloData(val who: String) : Greeter {
    override fun greet() = "data $who"
}

@Serializable
class ByVal(val h: HelloData) : Greeter by h

// Companion objects annotated @Serializable, serialized as objects.
class Registry {
    @Serializable
    companion object {
        const val VERSION = 3
        val names = listOf("a")
        override fun toString() = "Registry"
    }
}

class Factory {
    @Serializable
    @SerialName("factory")
    companion object Maker {
        fun make() = Factory()
        override fun toString() = "Maker"
    }
}

@Serializable
data class UsesCompanion(val r: Registry.Companion, val m: Factory.Maker? = null)

// Annotations that stand for @Serializable: the program's, and the
// library's (LibSer). Their descriptors keep them.
@MetaSerializable
@Target(AnnotationTarget.CLASS, AnnotationTarget.PROPERTY)
annotation class MySer(val tag: String = "")

@MySer("plain")
data class MetaPlain(@MySer("p") val a: Int, val b: String = "b")

@MySer
data object MetaObject

@MySer
enum class MetaEnum { ONE, TWO }

@MySer
sealed class MetaSealed {
    @MySer
    data class A(val x: Int) : MetaSealed()

    @MySer("b")
    data object B : MetaSealed()
}

@LibSer(5)
data class MetaLib(val l: Long, val inner: MetaPlain = MetaPlain(1))

@MySer
data class MetaGeneric<T>(val v: T)

@MySer
data class MetaUses(val e: MetaEnum, val s: MetaSealed, val o: MetaObject, val g: MetaGeneric<String>)

fun gaps3() {
    check("byProp", ByProp.serializer(), ByProp("p", Hello("w")))
    val bp = Json.decodeFromString(ByProp.serializer(), """{"name":"n","g":{"who":"x"}}""")
    println("  ${bp.greet()}")
    val bv = Json.decodeFromString(ByVar.serializer(), """{"g":{"who":"v"}}""")
    println("byVar: ${bv.greet()} ${bv.n}")
    bv.g = Hello("changed")
    println("  ${bv.greet()} ${Json.encodeToString(ByVar.serializer(), bv)}")
    val bc = Json.decodeFromString(ByCall.serializer(), """{"who":"c"}""")
    println("byCall: ${bc.greet()} ${bc.init} ${bc.body} ${Json.encodeToString(ByCall.serializer(), bc)}")
    val bc3 = Json.decodeFromString(ByCall.serializer(), """{"who":"d","times":3}""")
    println("  ${bc3.greet()} ${bc3.body}")
    println("  ${ByCall("e", 1).greet()}")
    val bl = Json.decodeFromString(ByLambda.serializer(), """{"who":"l"}""")
    println("byLambda: ${bl.greet()} ${bl.length} ${bl[0]}")
    val bval = Json.decodeFromString(ByVal.serializer(), """{"h":{"who":"h"}}""")
    println("byVal: ${bval.greet()}")

    println("registry: ${Json.encodeToString(Registry.serializer(), Registry)} ${Registry.serializer().descriptor}")
    println("  ${Json.decodeFromString(Registry.serializer(), "{}") === Registry} ${Registry.VERSION} ${Registry.names}")
    println("  ${serializer<Registry.Companion>().descriptor.serialName}")
    println("factory: ${Json.encodeToString(Factory.Maker.serializer(), Factory)} ${Factory.serializer().descriptor.serialName}")
    checkJson("usesCompanion", UsesCompanion.serializer(), UsesCompanion(Registry, Factory))
    println("  ${Json.decodeFromString(UsesCompanion.serializer(), """{"r":{}}""")}")

    check("metaPlain", MetaPlain.serializer(), MetaPlain(2))
    println("  ${MetaPlain.serializer().descriptor.annotations} ${MetaPlain.serializer().descriptor.getElementAnnotations(0)}")
    println("metaObject: ${Json.encodeToString(MetaObject.serializer(), MetaObject)} ${MetaObject.serializer().descriptor.annotations}")
    println("metaEnum: ${Json.encodeToString(MetaEnum.serializer(), MetaEnum.TWO)} ${MetaEnum.serializer().descriptor.annotations}")
    val sealed = Json.encodeToString(MetaSealed.serializer(), MetaSealed.A(4))
    println("metaSealed: $sealed ${Json.decodeFromString(MetaSealed.serializer(), sealed)} ${Json.encodeToString(MetaSealed.serializer(), MetaSealed.B)}")
    check("metaLib", MetaLib.serializer(), MetaLib(7L))
    println("  ${MetaLib.serializer().descriptor.annotations}")
    checkJson("metaGeneric", MetaGeneric.serializer(Int.serializer()), MetaGeneric(1))
    checkJson("metaUses", serializer<MetaUses>(), MetaUses(MetaEnum.ONE, MetaSealed.B, MetaObject, MetaGeneric("g")))
}
