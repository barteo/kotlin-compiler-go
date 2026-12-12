package ppp

class C {
    companion object {
        val onlyInapplicable: C = C()
        val inapplicableAndInvisible: C = C()
        val invisibleInapplicable: C = C()
    }
}

class Context<T>

context(_: Context<Int>)
val onlyInapplicable: C
    get() = C()

context(_: Context<Int>)
val inapplicableAndInvisible: C
    get() = C()
