package app

import kotlinx.serialization.Contextual
import kotlinx.serialization.Polymorphic
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.SerializationException
import kotlinx.serialization.builtins.serializer
import kotlinx.serialization.json.Json
import kotlinx.serialization.modules.SerializersModule
import kotlinx.serialization.modules.polymorphic
import kotlinx.serialization.modules.subclass

// Properties of the JDK's and the standard library's interfaces, which the
// plugin writes polymorphically, as the program's own: MutableCollection
// and MutableMap.MutableEntry too, which have no serializers of their own.
@Serializable
class JdkIfaces(
    val cs: CharSequence? = null,
    val r: Runnable? = null,
    val cmp: Comparable<String>? = null,
    val sup: java.util.function.Supplier<String>? = null,
    val mc: MutableCollection<Int>? = null,
    val me: MutableMap.MutableEntry<String, Int>? = null,
    val n: Int = 1,
)

// Properties of function types, whose interfaces, FunctionN, are written
// polymorphically too: a suspend function's is FunctionN+1, and with
// context parameters and a receiver they take those first. The plugin
// checks no serializer of their parameters' and results' types, Any too.
// And of a generic interface, whose type arguments' serializers it checks
// but doesn't use.
@Serializable
class FunProps(
    val f: (() -> Unit)? = null,
    val g: ((Int) -> Int)? = null,
    val e: (Int.(String) -> Unit)? = null,
    val s: (suspend () -> Unit)? = null,
    val c: (context(String) Int.(Long) -> Unit)? = null,
    val any: ((Any) -> java.util.Date)? = null,
    val fs: List<(Int) -> Int> = emptyList(),
    val arr: Array<(() -> Unit)?> = arrayOf(),
    val crate: Crate<Int>? = null,
    val crates: List<Crate<Int>> = emptyList(),
    val crateArr: Array<Crate<Int>> = arrayOf(),
    @Contextual val cj: Runnable? = null,
    @Contextual val cf: ((Int) -> Int)? = null,
    @Polymorphic val pf: (() -> Unit)? = null,
)

// And of a generic class's: of its type parameter.
@Serializable
class FunBox<T>(val t: T, val crate: Crate<T>? = null, val f: ((T) -> T)? = null)

@Serializable
class FromLibCallbacks(val own: Int = 3) : lib.LibCallbacks(CallJob("lib"), CallInc(1)) {
    override fun toString() = "FromLibCallbacks($task, $map, $own)"
}

@Serializable
@SerialName("CallJob")
class CallJob(val name: String) : Runnable {
    override fun run() = println("run $name")
    override fun toString() = "CallJob($name)"
}

@Serializable
@SerialName("CallInc")
class CallInc(val by: Int) : (Int) -> Int {
    override fun invoke(x: Int) = x + by
    override fun toString() = "CallInc($by)"
}

@Serializable
@SerialName("CallHello")
class CallHello(val who: String) : () -> Unit {
    override fun invoke() = println("hello $who")
    override fun toString() = "CallHello($who)"
}

@Serializable
@SerialName("CallTxt")
class CallTxt(val s: String) : CharSequence by s {
    override fun toString() = "CallTxt($s)"
}

@Serializable
@SerialName("CallCrate")
class CallCrate(override val v: Int) : Crate<Int> {
    override fun toString() = "CallCrate($v)"
}

fun gaps6() {
    val json = Json {
        serializersModule = SerializersModule {
            polymorphic(Runnable::class) { subclass(CallJob::class) }
            polymorphic(Function1::class) { subclass(CallInc::class) }
            polymorphic(Function0::class) { subclass(CallHello::class) }
            polymorphic(Crate::class) { subclass(CallCrate::class) }
            polymorphic(CharSequence::class) { subclass(CallTxt::class) }
        }
    }
    println(JdkIfaces.serializer().descriptor)
    println(FunProps.serializer().descriptor)
    val j = JdkIfaces(CallTxt("a"), CallJob("j"))
    val jt = json.encodeToString(JdkIfaces.serializer(), j)
    println("jdkIfaces: $jt")
    val jb = json.decodeFromString(JdkIfaces.serializer(), jt)
    println("  back: ${jb.cs} ${jb.r} ${jb.n}")
    jb.r?.run()
    println("  ${json.decodeFromString(JdkIfaces.serializer(), "{}").r}")
    val f = FunProps(
        CallHello("w"), CallInc(2), fs = listOf(CallInc(3)), arr = arrayOf(CallHello("x"), null), crate = CallCrate(4),
        crates = listOf(CallCrate(5)), crateArr = arrayOf(CallCrate(6)), cj = CallJob("c"), cf = CallInc(7), pf = CallHello("p"),
    )
    val ft = json.encodeToString(FunProps.serializer(), f)
    println("funProps: $ft")
    val fb = json.decodeFromString(FunProps.serializer(), ft)
    println("  back: ${fb.f} ${fb.g?.invoke(1)} ${fb.fs} ${fb.arr.toList()} ${fb.crate} ${fb.crates} ${fb.crateArr.toList()} ${fb.cj} ${fb.cf} ${fb.pf}")
    fb.f?.invoke()
    println("  ${json.decodeFromString(FunProps.serializer(), "{}").g}")
    try {
        Json.encodeToString(JdkIfaces.serializer(), j)
    } catch (e: SerializationException) {
        println("no module: ${e.message}")
    }
    try {
        Json.encodeToString(FunProps.serializer(), FunProps(cj = CallJob("q")))
    } catch (e: SerializationException) {
        println("no module: ${e.message}")
    }
    val box = FunBox.serializer(Int.serializer())
    println(box.descriptor)
    println(json.encodeToString(box, FunBox(1, CallCrate(2), CallInc(3))))
    val lt = json.encodeToString(FromLibCallbacks.serializer(), FromLibCallbacks(4))
    println("fromLibCallbacks: $lt")
    println("  back: ${json.decodeFromString(FromLibCallbacks.serializer(), lt)}")
    println(FromLibCallbacks.serializer().descriptor)
}
