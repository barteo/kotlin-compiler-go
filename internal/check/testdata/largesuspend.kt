// K_SUSPEND_FUNCTION_TYPE_OF_DANGEROUSLY_LARGE_ARITY: a reference to a
// suspend function of 22 parameters or more, not 21.
suspend fun s22(
    p01: Int, p02: Int, p03: Int, p04: Int, p05: Int, p06: Int, p07: Int, p08: Int, p09: Int, p10: Int,
    p11: Int, p12: Int, p13: Int, p14: Int, p15: Int, p16: Int, p17: Int, p18: Int, p19: Int, p20: Int,
    p21: Int, p22: Int,
) {}
suspend fun s21(
    p01: Int, p02: Int, p03: Int, p04: Int, p05: Int, p06: Int, p07: Int, p08: Int, p09: Int, p10: Int,
    p11: Int, p12: Int, p13: Int, p14: Int, p15: Int, p16: Int, p17: Int, p18: Int, p19: Int, p20: Int,
    p21: Int,
) {}
fun use(f: Any) = f
fun main() {
    use(::s22) // K_SUSPEND_FUNCTION_TYPE_OF_DANGEROUSLY_LARGE_ARITY
    use(::s21)
    @Suppress("K_SUSPEND_FUNCTION_TYPE_OF_DANGEROUSLY_LARGE_ARITY")
    val r = ::s22
    use(r)
}
