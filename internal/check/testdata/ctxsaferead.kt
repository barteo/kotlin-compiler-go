// A safe call reading a property with context parameters is null where
// its receiver is, as any safe call: no UNNECESSARY_SAFE_CALL after it,
// nor USELESS_ELVIS. One on a receiver that isn't null is unnecessary.
class Session
class Scope { val names: List<String> = emptyList() }
open class Sym
class ClassSym : Sym()
context(_: Session) val ClassSym.memberScope: Scope get() = Scope()
class Dd
context(_: Session) val Dd.symbol: Sym get() = Sym()
class Param(val destructuringDeclaration: Dd?)

context(_: Session)
fun count(s: Sym): Int = (s as? ClassSym)?.memberScope?.names.orEmpty().size

context(_: Session)
fun symbolOf(ps: List<Param>, other: () -> Sym): Sym = ps.singleOrNull()?.destructuringDeclaration?.symbol ?: other()

context(_: Session)
fun scope(): List<String> = ClassSym().memberScope?.names.orEmpty() // UNNECESSARY_SAFE_CALL
