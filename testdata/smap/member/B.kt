package q

class Foo {
    inline fun m(f: (Int) -> Int): Int {
        val k = 2
        return f(k)
    }

    fun use(): Int {
        return m { it * 3 }
    }
}

fun top(foo: Foo): () -> Int = {
    foo.m { x ->
        x + 1
    }
}
