// The warnings kotlinc 2.4.21 reports of type arguments a call infers
// out of a bound over its other type parameters, which only become
// errors later: each line ends with a comment naming the warnings it
// reports, if any. kotlinc compiles the file.
abstract class Shape
interface SmithyBuilder<T> { fun build(): T }
interface ToSmithyBuilder<T> { fun toBuilder(): SmithyBuilder<T> }
abstract class AbstractShapeBuilder<B : AbstractShapeBuilder<B, S>, S : Shape> : SmithyBuilder<S> {
    @Suppress("UNCHECKED_CAST")
    fun removeTrait(): B = this as B
}
abstract class OperationShape : Shape(), ToSmithyBuilder<OperationShape>
abstract class SimpleShape : Shape()

// KT-85405.
fun <T, B> T.removeTraitIfPresent(): T
        where T : Shape, T : ToSmithyBuilder<T>, B : AbstractShapeBuilder<B, T>, B : SmithyBuilder<T> {
    @Suppress("UNCHECKED_CAST")
    return (this.toBuilder() as B).removeTrait().build()
}

@Suppress("UNCHECKED_CAST", "CAST_NEVER_SUCCEEDS")
fun <B : AbstractShapeBuilder<B, S>, S : Shape> shapeToBuilder(shape: S): B = null as B

fun shapes(shape: OperationShape, target: SimpleShape) {
    shape.removeTraitIfPresent() // UPPER_BOUND_VIOLATED_DEPRECATION_WARNING
    val builder: AbstractShapeBuilder<*, *> = shapeToBuilder(target) // UPPER_BOUND_VIOLATED_DEPRECATION_WARNING
}

interface Sh<T>
interface C<X : C<X, S>, S>
class L<out E>
fun <X : C<X, S>, S> makeC(s: S): X = TODO()
fun <E, S> en(s: S): L<E> where E : C<E, S> = TODO()
fun <T, Q> T.rt(): T where Q : C<Q, T>, Q : Sh<T> = this
fun <X : C<X, S>, S> within(s: S, x: X): X = x
class Impl : C<Impl, String>

fun dependent(x: String) {
    val a: C<*, *> = makeC("") // UPPER_BOUND_VIOLATED_DEPRECATION_WARNING
    val b: Any = makeC("") // UPPER_BOUND_VIOLATED_DEPRECATION_WARNING
    val c: L<Any> = en("") // UPPER_BOUND_VIOLATED_DEPRECATION_WARNING
    val d: L<String> = en("") // UPPER_BOUND_VIOLATED_DEPRECATION_WARNING
    x.rt() // UPPER_BOUND_VIOLATED_DEPRECATION_WARNING
    val e = within("", Impl())
}
