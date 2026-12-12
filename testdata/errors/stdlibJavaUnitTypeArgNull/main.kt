// A Java T that is Unit is a platform Unit, which takes null, unless the
// getter's @NotNull T gives the property a Unit (KT-57979).
fun test(j: J<Unit>) {
    j.value1 = Unit
    j.value2 = Unit
    j.value3 = Unit

    j.value1 = null
    j.value2 = null // ERROR inferred type is Nothing? but Unit was expected
    j.value3 = null
    j.setValue2(null)
    j.setValue3(null)
}
