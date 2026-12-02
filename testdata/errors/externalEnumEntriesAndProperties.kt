// external on an enum entry or a constructor property is an error since
// Kotlin 2.5 (ForbidExternalEnumEntriesAndPrimaryConstructorProperties),
// which no @Suppress silences, as kotlinc 2.5.0 reports.
enum class E {
    external A { // ERROR modifier 'external' is not applicable to 'enum entry'
        fun foo() {}
    },
    B,
    external C, // ERROR modifier 'external' is not applicable to 'enum entry'
    @Suppress("DEPRECATED_MODIFIER_FOR_TARGET") external D, // ERROR modifier 'external' is not applicable to 'enum entry'
    @Deprecated("") external F // ERROR modifier 'external' is not applicable to 'enum entry'
}
class P(external val a: String, external var b: Int, val c: Int) // ERROR modifier 'external' is not applicable to 'value parameter'
class P2(@Suppress("DEPRECATED_MODIFIER_FOR_TARGET") external val a: String) // ERROR modifier 'external' is not applicable to 'value parameter'
data class P3(private external val a: String) // ERROR modifier 'external' is not applicable to 'value parameter'
annotation class An(external val a: String) // ERROR modifier 'external' is not applicable to 'value parameter'
enum class E2(external val x: Int) { A(1) } // ERROR modifier 'external' is not applicable to 'value parameter'
enum class E5 {
    external A { // ERROR modifier 'external' is not applicable to 'enum entry'
        fun foo() {}
    },
    B,
    external C(), // ERROR modifier 'external' is not applicable to 'enum entry'
    @Deprecated("") external F; // ERROR modifier 'external' is not applicable to 'enum entry'
}
