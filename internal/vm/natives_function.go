package vm

// The default and static methods of java.util.function's interfaces.
// Their results are Go classes whose payload is a Go function of the
// calling thread.

type goFunc func(t *Thread, x *Object) (*Object, *Object)
type goFunc2 func(t *Thread, x, y *Object) (*Object, *Object)
type goPred func(t *Thread, x *Object) (bool, *Object)
type goCons func(t *Thread, x *Object) *Object
type goCons2 func(t *Thread, x, y *Object) *Object

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const obj = "Ljava/lang/Object;"
	const fn = "java/util/function/"
	defGoClass(fn+"Function$Go", "", []string{fn + "Function", fn + "UnaryOperator"},
		"apply("+obj+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			r, exc := a[0].R.native.(goFunc)(t, a[1].R)
			return Ref(r), exc
		}))
	defGoClass(fn+"BiFunction$Go", "", []string{fn + "BiFunction", fn + "BinaryOperator"},
		"apply("+obj+obj+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			r, exc := a[0].R.native.(goFunc2)(t, a[1].R, a[2].R)
			return Ref(r), exc
		}))
	defGoClass(fn+"Predicate$Go", "", []string{fn + "Predicate"},
		"test("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			r, exc := a[0].R.native.(goPred)(t, a[1].R)
			return Bool(r), exc
		}))
	defGoClass(fn+"Consumer$Go", "", []string{fn + "Consumer"},
		"accept("+obj+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, a[0].R.native.(goCons)(t, a[1].R)
		}))
	defGoClass(fn+"BiConsumer$Go", "", []string{fn + "BiConsumer"},
		"accept("+obj+obj+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, a[0].R.native.(goCons2)(t, a[1].R, a[2].R)
		}))
	mk := func(t *Thread, class string, f any) (Value, *Object) { return Ref(t.vm.newGo(fn+class+"$Go", f)), nil }
	nonNull := func(t *Thread, o *Object) *Object {
		if o == nil {
			return t.npe("")
		}
		return nil
	}
	identity := nat(func(t *Thread, a []Value) (Value, *Object) {
		return mk(t, "Function", goFunc(func(t *Thread, x *Object) (*Object, *Object) { return x, nil }))
	})
	reg(fn+"Function",
		"identity()L"+fn+"Function;", identity,
		"andThen(L"+fn+"Function;)L"+fn+"Function;", nat(func(t *Thread, a []Value) (Value, *Object) {
			f, g := a[0].R, a[1].R
			if exc := nonNull(t, g); exc != nil {
				return void, exc
			}
			return mk(t, "Function", goFunc(func(t *Thread, x *Object) (*Object, *Object) {
				y, exc := t.apply(f, x)
				if exc != nil {
					return nil, exc
				}
				return t.apply(g, y)
			}))
		}),
		"compose(L"+fn+"Function;)L"+fn+"Function;", nat(func(t *Thread, a []Value) (Value, *Object) {
			f, g := a[0].R, a[1].R
			if exc := nonNull(t, g); exc != nil {
				return void, exc
			}
			return mk(t, "Function", goFunc(func(t *Thread, x *Object) (*Object, *Object) {
				y, exc := t.apply(g, x)
				if exc != nil {
					return nil, exc
				}
				return t.apply(f, y)
			}))
		}),
	)
	reg(fn+"UnaryOperator", "identity()L"+fn+"UnaryOperator;", identity)
	reg(fn+"BiFunction", "andThen(L"+fn+"Function;)L"+fn+"BiFunction;", nat(func(t *Thread, a []Value) (Value, *Object) {
		f, g := a[0].R, a[1].R
		if exc := nonNull(t, g); exc != nil {
			return void, exc
		}
		return mk(t, "BiFunction", goFunc2(func(t *Thread, x, y *Object) (*Object, *Object) {
			r, exc := t.apply2(f, x, y)
			if exc != nil {
				return nil, exc
			}
			return t.apply(g, r)
		}))
	}))
	by := func(max bool) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			c := a[0].R
			if exc := nonNull(t, c); exc != nil {
				return void, exc
			}
			return mk(t, "BiFunction", goFunc2(func(t *Thread, x, y *Object) (*Object, *Object) {
				r, exc := t.comparator(c)(x, y)
				if exc != nil {
					return nil, exc
				}
				if max == (r >= 0) {
					return x, nil
				}
				return y, nil
			}))
		})
	}
	reg(fn+"BinaryOperator",
		"minBy(Ljava/util/Comparator;)L"+fn+"BinaryOperator;", by(false),
		"maxBy(Ljava/util/Comparator;)L"+fn+"BinaryOperator;", by(true),
	)
	pred := func(t *Thread, f goPred) (Value, *Object) { return mk(t, "Predicate", f) }
	reg(fn+"Predicate",
		"and(L"+fn+"Predicate;)L"+fn+"Predicate;", nat(func(t *Thread, a []Value) (Value, *Object) {
			p, q := a[0].R, a[1].R
			if exc := nonNull(t, q); exc != nil {
				return void, exc
			}
			return pred(t, func(t *Thread, x *Object) (bool, *Object) {
				ok, exc := t.test(p, x)
				if exc != nil || !ok {
					return false, exc
				}
				return t.test(q, x)
			})
		}),
		"or(L"+fn+"Predicate;)L"+fn+"Predicate;", nat(func(t *Thread, a []Value) (Value, *Object) {
			p, q := a[0].R, a[1].R
			if exc := nonNull(t, q); exc != nil {
				return void, exc
			}
			return pred(t, func(t *Thread, x *Object) (bool, *Object) {
				ok, exc := t.test(p, x)
				if exc != nil || ok {
					return ok, exc
				}
				return t.test(q, x)
			})
		}),
		"negate()L"+fn+"Predicate;", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := a[0].R
			return pred(t, func(t *Thread, x *Object) (bool, *Object) {
				ok, exc := t.test(p, x)
				return !ok, exc
			})
		}),
		"not(L"+fn+"Predicate;)L"+fn+"Predicate;", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := a[0].R
			if exc := nonNull(t, p); exc != nil {
				return void, exc
			}
			return pred(t, func(t *Thread, x *Object) (bool, *Object) {
				ok, exc := t.test(p, x)
				return !ok, exc
			})
		}),
		"isEqual("+obj+")L"+fn+"Predicate;", nat(func(t *Thread, a []Value) (Value, *Object) {
			o := a[0].R
			return pred(t, func(t *Thread, x *Object) (bool, *Object) {
				if o == nil {
					return x == nil, nil
				}
				return t.equals(o, x)
			})
		}),
	)
	reg(fn+"Consumer", "andThen(L"+fn+"Consumer;)L"+fn+"Consumer;", nat(func(t *Thread, a []Value) (Value, *Object) {
		f, g := a[0].R, a[1].R
		if exc := nonNull(t, g); exc != nil {
			return void, exc
		}
		return mk(t, "Consumer", goCons(func(t *Thread, x *Object) *Object {
			if exc := t.accept(f, x); exc != nil {
				return exc
			}
			return t.accept(g, x)
		}))
	}))
	reg(fn+"BiConsumer", "andThen(L"+fn+"BiConsumer;)L"+fn+"BiConsumer;", nat(func(t *Thread, a []Value) (Value, *Object) {
		f, g := a[0].R, a[1].R
		if exc := nonNull(t, g); exc != nil {
			return void, exc
		}
		return mk(t, "BiConsumer", goCons2(func(t *Thread, x, y *Object) *Object {
			if _, exc := t.vcall(f, "accept", "("+obj+obj+")V", Ref(x), Ref(y)); exc != nil {
				return exc
			}
			_, exc := t.vcall(g, "accept", "("+obj+obj+")V", Ref(x), Ref(y))
			return exc
		}))
	}))
}
