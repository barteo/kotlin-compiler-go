package vm

// This file has AbstractMap.SimpleEntry and SimpleImmutableEntry, whose
// key and value are a Go payload.

type simpleEntry struct{ key, value *Object }

func (e *simpleEntry) clone() any { c := *e; return &c }

func entryOf(o *Object) *simpleEntry {
	e, ok := o.native.(*simpleEntry)
	if !ok {
		e = &simpleEntry{}
		o.native = e
	}
	return e
}

func init() {
	const obj = "Ljava/lang/Object;"
	for _, class := range []string{"java/util/AbstractMap$SimpleEntry", "java/util/AbstractMap$SimpleImmutableEntry"} {
		immutable := class == "java/util/AbstractMap$SimpleImmutableEntry"
		reg(class,
			"<init>("+obj+obj+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
				a[0].R.native = &simpleEntry{a[1].R, a[2].R}
				return void, nil
			}),
			"<init>(Ljava/util/Map$Entry;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
				if a[1].R == nil {
					return void, t.npe("")
				}
				k, exc := t.vcall(a[1].R, "getKey", "()"+obj)
				if exc != nil {
					return void, exc
				}
				v, exc := t.vcall(a[1].R, "getValue", "()"+obj)
				if exc != nil {
					return void, exc
				}
				a[0].R.native = &simpleEntry{k.R, v.R}
				return void, nil
			}),
			"getKey()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(entryOf(a[0].R).key), nil }),
			"getValue()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(entryOf(a[0].R).value), nil }),
			"setValue("+obj+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
				if immutable {
					return Value{}, t.throwNew("java/lang/UnsupportedOperationException", "")
				}
				e := entryOf(a[0].R)
				old := e.value
				e.value = a[1].R
				return Ref(old), nil
			}),
			"equals("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
				o := a[1].R
				if o == nil || !o.class.implements(t.vm.mustLoad("java/util/Map$Entry")) {
					return Bool(false), nil
				}
				e := entryOf(a[0].R)
				k, exc := t.vcall(o, "getKey", "()"+obj)
				if exc != nil {
					return Value{}, exc
				}
				if eq, exc := t.equals(e.key, k.R); exc != nil || !eq {
					return Bool(false), exc
				}
				v, exc := t.vcall(o, "getValue", "()"+obj)
				if exc != nil {
					return Value{}, exc
				}
				eq, exc := t.equals(e.value, v.R)
				return Bool(eq), exc
			}),
			"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
				e := entryOf(a[0].R)
				hk, exc := t.hashCode(e.key)
				if exc != nil {
					return Value{}, exc
				}
				hv, exc := t.hashCode(e.value)
				return Int(hk ^ hv), exc
			}),
			"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
				e := entryOf(a[0].R)
				k, exc := t.toString(e.key)
				if exc != nil {
					return Value{}, exc
				}
				v, exc := t.toString(e.value)
				return t.str(k + "=" + v), exc
			}),
		)
	}
}
