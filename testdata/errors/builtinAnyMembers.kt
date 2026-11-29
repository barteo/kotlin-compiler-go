// Any's members of a built-in type, which kotlinc finds without the
// standard library's extensions: hashCode on a String, read as a property.
fun test() = ("").hashCode::hashCode // ERROR function invocation 'hashCode()' expected
