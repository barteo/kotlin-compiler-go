package vm

// This file has the functional interfaces of primitives, and Go classes
// that implement any functional interface over a Native payload, for
// natives that hand the program a lambda of their own (a stream's sink,
// an andThen's result).

const fnPkg = "java/util/function/"

// fnSAMs maps the functional interfaces with an "$Fn" Go class to their
// abstract method.
var fnSAMs = map[string]string{
	"java/lang/Runnable":           "run()V",
	fnPkg + "Consumer":             "accept(Ljava/lang/Object;)V",
	fnPkg + "BiConsumer":           "accept(Ljava/lang/Object;Ljava/lang/Object;)V",
	fnPkg + "Function":             "apply(Ljava/lang/Object;)Ljava/lang/Object;",
	fnPkg + "BiFunction":           "apply(Ljava/lang/Object;Ljava/lang/Object;)Ljava/lang/Object;",
	fnPkg + "BinaryOperator":       "apply(Ljava/lang/Object;Ljava/lang/Object;)Ljava/lang/Object;",
	fnPkg + "UnaryOperator":        "apply(Ljava/lang/Object;)Ljava/lang/Object;",
	fnPkg + "Predicate":            "test(Ljava/lang/Object;)Z",
	fnPkg + "BiPredicate":          "test(Ljava/lang/Object;Ljava/lang/Object;)Z",
	fnPkg + "Supplier":             "get()Ljava/lang/Object;",
	fnPkg + "BooleanSupplier":      "getAsBoolean()Z",
	fnPkg + "IntPredicate":         "test(I)Z",
	fnPkg + "LongPredicate":        "test(J)Z",
	fnPkg + "DoublePredicate":      "test(D)Z",
	fnPkg + "IntUnaryOperator":     "applyAsInt(I)I",
	fnPkg + "LongUnaryOperator":    "applyAsLong(J)J",
	fnPkg + "DoubleUnaryOperator":  "applyAsDouble(D)D",
	fnPkg + "IntBinaryOperator":    "applyAsInt(II)I",
	fnPkg + "LongBinaryOperator":   "applyAsLong(JJ)J",
	fnPkg + "DoubleBinaryOperator": "applyAsDouble(DD)D",
	fnPkg + "IntConsumer":          "accept(I)V",
	fnPkg + "LongConsumer":         "accept(J)V",
	fnPkg + "DoubleConsumer":       "accept(D)V",
	fnPkg + "IntSupplier":          "getAsInt()I",
	fnPkg + "LongSupplier":         "getAsLong()J",
	fnPkg + "DoubleSupplier":       "getAsDouble()D",
	fnPkg + "IntFunction":          "apply(I)Ljava/lang/Object;",
	fnPkg + "LongFunction":         "apply(J)Ljava/lang/Object;",
	fnPkg + "DoubleFunction":       "apply(D)Ljava/lang/Object;",
	fnPkg + "ToIntFunction":        "applyAsInt(Ljava/lang/Object;)I",
	fnPkg + "ToLongFunction":       "applyAsLong(Ljava/lang/Object;)J",
	fnPkg + "ToDoubleFunction":     "applyAsDouble(Ljava/lang/Object;)D",
	fnPkg + "ObjIntConsumer":       "accept(Ljava/lang/Object;I)V",
	fnPkg + "ObjLongConsumer":      "accept(Ljava/lang/Object;J)V",
	fnPkg + "ObjDoubleConsumer":    "accept(Ljava/lang/Object;D)V",
}

// mkFn returns an object of iface's "$Fn" Go class whose abstract method
// runs f, with the receiver as f's a[0].
func (t *Thread) mkFn(iface string, f Native) *Object {
	return t.vm.newGo(iface+"$Fn", f)
}

// kindNames are the names primitive functional interfaces use.
var kindNames = map[byte]string{'I': "Int", 'J': "Long", 'D': "Double"}

func init() {
	for iface, sam := range fnSAMs {
		defGoClass(iface+"$Fn", "", []string{iface}, sam, nat(func(t *Thread, a []Value) (Value, *Object) {
			return a[0].R.native.(Native)(t, a)
		}))
	}
	nonNull := func(t *Thread, o *Object) *Object {
		if o == nil {
			return t.npe("")
		}
		return nil
	}
	for _, k := range []byte{'I', 'J', 'D'} {
		X := kindNames[k]
		d := string(k)
		pred := fnPkg + X + "Predicate"
		unop := fnPkg + X + "UnaryOperator"
		cons := fnPkg + X + "Consumer"
		pd := "(L" + pred + ";)L" + pred + ";"
		test := func(t *Thread, p *Object, v Value) (bool, *Object) {
			r, exc := t.vcall(p, "test", "("+d+")Z", v)
			return r.Z(), exc
		}
		reg(pred,
			"and"+pd, nat(func(t *Thread, a []Value) (Value, *Object) {
				p, q := a[0].R, a[1].R
				if exc := nonNull(t, q); exc != nil {
					return void, exc
				}
				return Ref(t.mkFn(pred, func(t *Thread, b []Value) (Value, *Object) {
					r, exc := test(t, p, b[1])
					if exc != nil || !r {
						return Bool(false), exc
					}
					r, exc = test(t, q, b[1])
					return Bool(r), exc
				})), nil
			}),
			"or"+pd, nat(func(t *Thread, a []Value) (Value, *Object) {
				p, q := a[0].R, a[1].R
				if exc := nonNull(t, q); exc != nil {
					return void, exc
				}
				return Ref(t.mkFn(pred, func(t *Thread, b []Value) (Value, *Object) {
					r, exc := test(t, p, b[1])
					if exc != nil || r {
						return Bool(r), exc
					}
					r, exc = test(t, q, b[1])
					return Bool(r), exc
				})), nil
			}),
			"negate()L"+pred+";", nat(func(t *Thread, a []Value) (Value, *Object) {
				p := a[0].R
				return Ref(t.mkFn(pred, func(t *Thread, b []Value) (Value, *Object) {
					r, exc := test(t, p, b[1])
					return Bool(!r), exc
				})), nil
			}),
		)
		apply := "applyAs" + X
		ud := "(L" + unop + ";)L" + unop + ";"
		call := func(t *Thread, f *Object, v Value) (Value, *Object) { return t.vcall(f, apply, "("+d+")"+d, v) }
		compose := func(first, second func(a []Value) *Object) Native {
			return nat(func(t *Thread, a []Value) (Value, *Object) {
				if exc := nonNull(t, a[1].R); exc != nil {
					return void, exc
				}
				f, g := first(a), second(a)
				return Ref(t.mkFn(unop, func(t *Thread, b []Value) (Value, *Object) {
					v, exc := call(t, f, b[1])
					if exc != nil {
						return void, exc
					}
					return call(t, g, v)
				})), nil
			})
		}
		self := func(a []Value) *Object { return a[0].R }
		other := func(a []Value) *Object { return a[1].R }
		reg(unop,
			"andThen"+ud, compose(self, other),
			"compose"+ud, compose(other, self),
			"identity()L"+unop+";", nat(func(t *Thread, a []Value) (Value, *Object) {
				return Ref(t.mkFn(unop, func(t *Thread, b []Value) (Value, *Object) { return b[1], nil })), nil
			}),
		)
		reg(cons, "andThen(L"+cons+";)L"+cons+";", nat(func(t *Thread, a []Value) (Value, *Object) {
			f, g := a[0].R, a[1].R
			if exc := nonNull(t, g); exc != nil {
				return void, exc
			}
			return Ref(t.mkFn(cons, func(t *Thread, b []Value) (Value, *Object) {
				if _, exc := t.vcall(f, "accept", "("+d+")V", b[1]); exc != nil {
					return void, exc
				}
				return t.vcall(g, "accept", "("+d+")V", b[1])
			})), nil
		}))
	}

	const obj = "Ljava/lang/Object;"
	bp := fnPkg + "BiPredicate"
	bpd := "(L" + bp + ";)L" + bp + ";"
	test2 := func(t *Thread, p *Object, x, y Value) (bool, *Object) {
		r, exc := t.vcall(p, "test", "("+obj+obj+")Z", x, y)
		return r.Z(), exc
	}
	reg(bp,
		"and"+bpd, nat(func(t *Thread, a []Value) (Value, *Object) {
			p, q := a[0].R, a[1].R
			if exc := nonNull(t, q); exc != nil {
				return void, exc
			}
			return Ref(t.mkFn(bp, func(t *Thread, b []Value) (Value, *Object) {
				r, exc := test2(t, p, b[1], b[2])
				if exc != nil || !r {
					return Bool(false), exc
				}
				r, exc = test2(t, q, b[1], b[2])
				return Bool(r), exc
			})), nil
		}),
		"or"+bpd, nat(func(t *Thread, a []Value) (Value, *Object) {
			p, q := a[0].R, a[1].R
			if exc := nonNull(t, q); exc != nil {
				return void, exc
			}
			return Ref(t.mkFn(bp, func(t *Thread, b []Value) (Value, *Object) {
				r, exc := test2(t, p, b[1], b[2])
				if exc != nil || r {
					return Bool(r), exc
				}
				r, exc = test2(t, q, b[1], b[2])
				return Bool(r), exc
			})), nil
		}),
		"negate()L"+bp+";", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := a[0].R
			return Ref(t.mkFn(bp, func(t *Thread, b []Value) (Value, *Object) {
				r, exc := test2(t, p, b[1], b[2])
				return Bool(!r), exc
			})), nil
		}),
	)
}
