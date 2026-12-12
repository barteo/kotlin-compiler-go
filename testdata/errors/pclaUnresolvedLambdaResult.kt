// A builder's lambda that has an unresolved member still gives its
// result's type to the builder's variable, as in K2 (KT-53422): PTV is
// TargetType, not TargetTypeBase from the other lambda's argument.

class ConcreteType
open class TargetTypeBase
class TargetType : TargetTypeBase() {
    val concreteTypeMemberProperty: ConcreteType = ConcreteType()
}

fun consumeTargetTypeBase(value: TargetTypeBase) {}

class Buildee<TV>

fun <PTV> stepByStepBuild(
    instructionsA: Buildee<PTV>.(PTV) -> PTV,
    instructionsB: Buildee<PTV>.(PTV) -> Unit,
): Buildee<PTV> = null!!

fun test() {
    val buildee = stepByStepBuild(
        {
            it.concreteTypeMemberProperty // ERROR unresolved reference: concreteTypeMemberProperty
            TargetType()
        },
        {
            consumeTargetTypeBase(it)
        }
    )
    val exact: Buildee<TargetType> = buildee
}
