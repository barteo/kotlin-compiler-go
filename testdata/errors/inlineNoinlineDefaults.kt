// Kotlin 2.5 checks the default values of an inline function's noinline
// parameters for the less visible types and declarations they use, as
// the rest of the function, though they aren't inlined.
private class Private
internal class Internal

internal inline fun t1(noinline a: (Any) -> Unit = { it is Private }) {} // ERROR 'private-in-file' type 'Private' is accessed from 'internal' inline declaration
internal inline fun t2(noinline a: (Any) -> Unit = { Private() }) {} // ERROR cannot access members of private class
inline fun p1(noinline a: (Any) -> Unit = { it is Internal }) {} // ERROR 'internal' type 'Internal' is accessed from 'public' inline declaration
inline fun p2(noinline a: () -> Unit = { Internal() }) {} // ERROR public-API inline function cannot access non-public-API class 'Internal'
