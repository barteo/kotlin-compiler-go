// A class that overrides one of Any's members as abstract makes it
// abstract below it: super.hashCode() of a subclass calls nothing, even
// next to an interface that inherits Any's
// (ForbidSuperDelegationToAbstractAnyMethod).
abstract class A {
    abstract override fun hashCode(): Int
}

interface I

class B : A(), I {
    override fun hashCode() = super.hashCode() // ERROR abstract member cannot be accessed directly
}

class C : A() {
    override fun hashCode() = super.hashCode() // ERROR abstract member cannot be accessed directly
}
