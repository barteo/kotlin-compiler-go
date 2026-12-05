// A package-private Java class is less visible than an inline function
// that isn't private, in its package too (KTLC-283).

internal inline fun check(arg: Any): Boolean = arg is Hidden // ERROR 'public/*package*/' type 'Hidden' is accessed from 'internal' inline declaration

internal inline fun field() {
    Hidden.foo // ERROR the signature of 'val foo: Int' contains 'public/*package*/' type 'Hidden'
}
