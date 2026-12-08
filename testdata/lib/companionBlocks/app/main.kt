// kotlinc: -Xcompanion-blocks-and-extensions
import shapes.*

class Leaf : Base() {
    companion {
        fun leaf() = "leaf"
    }
}

fun main() {
    println(Leaf.leaf())
    println(initialized.isEmpty())
    println(Derived.derivedValue)
    println(initialized)
    println(Base.baseValue + Base.VERSION)
    println(Base.describe() + ", " + Base.describe(1))
    Base.label = "changed"
    println(Base.label)
    println(Base.typeName<String>())
    println(Derived.make() is Base)
    println(Factory.create().make() + " " + Factory.create().make())
    println(Factory.created)
    println(Ext.hello("lib"))
    println(Ext.answer)
    Ext.state += "!"
    println(Ext.state)
}
