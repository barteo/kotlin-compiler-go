// The warnings kotlinc 2.5.0 reports of the valid code below, as
// TestResolutionCases reads them. From
// typeArguments/inTypeRefsInPackagesInternalError (KT-84167): type
// arguments of a package are a warning in 2.5, and left out.
package part1.part2.part3

class C {
    fun m() {}
}

fun test() {
    val c: part1.part2<Int>.part3.C = C() // TYPE_ARGUMENTS_NOT_ALLOWED_WARNING
    if (c is part1<Int>.part2.part3.C) { // USELESS_IS_CHECK TYPE_ARGUMENTS_NOT_ALLOWED_WARNING
        c.m()
    }
}
