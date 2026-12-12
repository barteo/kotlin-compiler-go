open class B : A() // ERROR cycle in the inheritance hierarchy
open class K : J() // ERROR cycle in the inheritance hierarchy
interface StorageManager : ExceptionTracker { // ERROR cycle in the inheritance hierarchy
    fun foo()
}
