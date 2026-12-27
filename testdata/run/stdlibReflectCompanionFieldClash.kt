// A companion's property named as one of its class's: the class holds the
// companion's field and renames its own with $1, as kotlinc does, which
// kotlin-reflect reads from the metadata, and Java reflection sees.
import kotlin.reflect.full.companionObject
import kotlin.reflect.full.declaredMemberProperties
import kotlin.reflect.jvm.javaField

class Clash(val a: Int) {
    var b = "x"
    lateinit var late: String
    val lazyOne by lazy { "o" }
    @JvmField val pub = 10

    companion object {
        val a = "ca"
        var b = 5
        private var late = 1
        val lazyOne by lazy { 2 }
        private val pub = 11
        fun bump() { late++; b++ }
        fun readPub() = pub
    }

    fun all() = "$a $b $late $lazyOne $pub ${Companion.a} ${Companion.b} ${Companion.lazyOne} ${readPub()}"
}

fun main() {
    val c = Clash(1)
    c.late = "l"
    Clash.bump()
    c.b = "y"
    println(c.all())
    for (p in Clash::class.declaredMemberProperties.sortedBy { it.name }) {
        val f = p.javaField
        println("${p.name}: ${f?.name} in ${f?.declaringClass?.simpleName}")
    }
    for (p in Clash::class.companionObject!!.declaredMemberProperties.sortedBy { it.name }) {
        val f = p.javaField
        println("companion ${p.name}: ${f?.name} in ${f?.declaringClass?.simpleName}")
    }
    println(Clash::class.java.declaredFields.map { it.name }.sorted())
    println(Clash.Companion::class.java.declaredFields.map { it.name }.sorted())
}
