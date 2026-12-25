// A Java array in a type argument, Array<(out) Any!>!, takes arrays of
// subtypes only where the argument is covariant: an invariant one,
// Consumer<Object[]>, takes neither a Consumer<Array<Long>> nor a
// Supplier<Array<Long>>, as in kotlinc. Nor do arrays of primitives or
// of other types fit.
import java.util.function.Consumer
import java.util.function.Supplier

fun ok(rows: List<Array<Long>>, any: Consumer<Array<Any>>, out: Consumer<Array<out Any>>, s: Supplier<Array<Any>>) {
    Rows.run(rows)
    Rows.names(listOf(arrayOf("a")))
    Rows.each(any)
    Rows.each(out)
    Rows.make(s)
}

fun bad(c: Consumer<Array<Long>>, s: Supplier<Array<Long>>, longs: List<LongArray>, ints: List<Array<Int>>) {
    Rows.each(c) // ERROR type mismatch
    Rows.make(s) // ERROR type mismatch
    Rows.run(longs) // ERROR type mismatch
    Rows.names(ints) // ERROR type mismatch
}
