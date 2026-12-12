package ppp

private val inapplicableAndInvisible: C = C()

context(_: Context<Int>)
private val invisibleInapplicable: C
    get() = C()
