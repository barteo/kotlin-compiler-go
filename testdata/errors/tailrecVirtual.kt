// tailrec on a member that may be overridden, with a body or abstract.

open class A {
    open tailrec fun foo(x: Int) { // ERROR tailrec is prohibited on open and abstract members
        foo(x)
    }

    tailrec fun bar(x: Int) {
        bar(x)
    }
}

abstract class H {
    abstract tailrec fun foo(x: Int) // ERROR tailrec is prohibited on open and abstract members

    protected abstract tailrec fun baz(y: Int) // ERROR tailrec is prohibited on open and abstract members
}

interface I {
    tailrec fun foo(x: Int) // ERROR tailrec is prohibited on open and abstract members
}

class Final {
    tailrec fun foo(x: Int) {
        foo(x)
    }
}
