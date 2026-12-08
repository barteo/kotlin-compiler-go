// kotlinc: -Xcompanion-blocks-and-extensions
package shapes

var initialized = ""

open class Base {
    companion {
        val baseValue = run { initialized += "base "; 1 }
        var label = "base"
        const val VERSION = 2
        fun describe(x: Int = 7) = "base $x"
        inline fun <reified T> typeName(): String = T::class.java.simpleName
    }
}

open class Derived : Base() {
    companion {
        val derivedValue = run { initialized += "derived "; 2 }
        fun make() = Derived()
    }
}

interface Factory {
    fun make(): String

    companion {
        private var count = 0
        fun create(): Factory {
            count++
            val n = count
            return object : Factory {
                override fun make() = "made $n"
            }
        }
        val created: Int get() = count
    }
}

class Ext

companion fun Ext.hello(name: String) = "hello $name"

companion val Ext.answer: Int get() = 42

companion var Ext.state = "initial"
