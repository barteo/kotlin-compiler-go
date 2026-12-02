// The DEPRECATION warnings below, as TestWarningsDeprecation reads them:
// each line ends with a comment naming the warnings it reports, if any.
// They follow kotlinc 2.5.0's FirDeprecationChecker and the tests
// propertyUsage.kt, deprecatedAll.kt, propertyUseSiteTargetedAnnotations.kt,
// typealiasCompanionObject.kt, annotationUsage.kt and
// staticImportDeprecatedReceiver.kt of its diagnostics tests.
@file:Suppress("UNUSED_PARAMETER", "UNUSED_VARIABLE")

package dep

import dep.Old.Companion.a // DEPRECATION
import dep.Old

@Deprecated("old")
class Old {
    companion object {
        val a = ""
    }
}

class Holder {
    var test2: String = ""
        @Deprecated("get") get
        @Deprecated("set") set

    var test4: String = ""
        @Deprecated("set") set

    @set:Deprecated("set")
    var withSetter: String = ""

    @Deprecated("p")
    var name = ""

    @all:Deprecated("all")
    var everything = 1
}

fun Holder.ext() {
    test2 = "ext" // DEPRECATION
    test4
    test4 = "" // DEPRECATION
}

fun writes(h: Holder) {
    h.test4
    h.test4 = "" // DEPRECATION
    h.withSetter
    h.withSetter = "" // DEPRECATION
    h.name = "" // DEPRECATION
    h.everything // DEPRECATION
    h.everything = 2 // DEPRECATION
    h.everything++ // DEPRECATION
    h.everything += 1 // DEPRECATION
}

@Deprecated("x")
fun inDeprecated(h: Holder) {
    h.name = "" // DEPRECATION
}

fun chars(c: Char) {
    c.toInt() // DEPRECATION RETURN_VALUE_NOT_USED
    c.toLong() // DEPRECATION RETURN_VALUE_NOT_USED
    c.toDouble() // DEPRECATION RETURN_VALUE_NOT_USED
    c.code // RETURN_VALUE_NOT_USED
    'a'.toByte() // DEPRECATION RETURN_VALUE_NOT_USED
}

@Deprecated("text")
annotation class Obsolete

@Obsolete // DEPRECATION
class UsesObsolete

class Relevant {
    companion object {
        val value = ""
    }
}

@Deprecated("Use Relevant")
typealias OldRelevant = Relevant

fun aliasObject() = OldRelevant // DEPRECATION
fun aliasMember() = OldRelevant.value // DEPRECATION

enum class E {
    A,
    @Deprecated("b") B,
}

fun entries() {
    E.A // RETURN_VALUE_NOT_USED
    E.B // DEPRECATION RETURN_VALUE_NOT_USED
}

// Classes deprecated in qualifiers, and typealiases of String.
class QA {
    @Deprecated("Deprecated companion")
    companion object
}

class QTop {
    @Deprecated("Nested")
    class Nested {
        companion object { fun use() {} }
        class Nested2
    }
}

class QHolder {
    @Deprecated(message = "test")
    typealias S2 = String
}

@Deprecated(message = "test")
typealias QS = String

fun qualifiers(): String {
    println(QA::class)
    println(QA.Companion::class) // DEPRECATION
    QTop.Nested.use() // DEPRECATION
    QTop.Nested.Nested2() // DEPRECATION
    return QHolder.S2() + QS() // DEPRECATION
}

// The 2.5 standard library deprecates BuilderInference at level ERROR.
@OptIn(kotlin.experimental.ExperimentalTypeInference::class)
fun <T> holder(@BuilderInference b: MutableList<T>.() -> Unit): MutableList<T> = mutableListOf<T>().apply(b) // error
