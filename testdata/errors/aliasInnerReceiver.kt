// A typealias of an inner class whose expansion fixes the outer class's
// type arguments needs a receiver of that outer type, implicit or
// explicit, with its explicit type arguments too; the call is still of
// the alias's type, as in K2. import p.Owner.* imports the class's nested
// typealiases.
package p

import p.Owner.*

open class Owner<TO> {
    inner class Inner
    typealias InnerTA = Owner<Int>.Inner
    typealias InnerTAWithTP<T> = Owner<T>.Inner

    fun ok(): Owner<Int>.Inner = Owner<Int>().InnerTA()
    fun implicit(): Inner = InnerTA() // ERROR which needs a receiver of type Owner<Int>
    fun <T> explicitArgs(): Inner = this.InnerTAWithTP<T>() // ERROR which needs a receiver of type Owner<T>
    fun inferred(): Inner = this.InnerTAWithTP()
    fun explicit(): Inner = this.InnerTA() // ERROR which needs a receiver of type Owner<Int>
}

fun test() {
    Owner<Int>().InnerTA()
    Owner<Int>().InnerTAWithTP<Int>()
    Owner<String>().InnerTAWithTP<Int>() // ERROR which needs a receiver of type Owner<Int>
}
