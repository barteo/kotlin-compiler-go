// An annotation's argument that is a call or an operator with a name in
// it that doesn't resolve isn't constant either, as kotlinc reports at
// the argument; a bare or qualified name is only unresolved.
annotation class A(val s: String)
annotation class N(val i: Int)

@A("a" open "b") fun f1() {} // ERROR annotation argument must be a compile-time constant
@N(-foo) fun f2() {} // ERROR annotation argument must be a compile-time constant
@A(foo) fun f3() {} // ERROR unresolved reference: foo
@A(foo.bar) fun f4() {} // ERROR unresolved reference: foo
