// A Java class's package-private constructors are for its package's
// code: another's can't call them, nor a subclass's in another package.
// IntelliJ's Java PSI, as K2 reads Java sources, keeps a method without a
// name, void () {}, as such a constructor (kotlinc's
// recovery/namelessInJava), and the class has no default one.
package q

import p.*

class K : Nameless() // ERROR package-private

class L : Hidden() // ERROR package-private

fun f() = Nameless() // ERROR package-private

fun g() = Hidden() // ERROR package-private
