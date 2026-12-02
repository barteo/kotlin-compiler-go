package vm

// This file has java.util's Spliterator, Spliterators and the
// PrimitiveIterators, and java.util.stream.StreamSupport. A spliterator
// the VM makes is a Go object over a pull function; a program's own is
// pulled through its tryAdvance.

// goSpl is the payload of a spliterator the VM makes.
type goSpl struct {
	k     byte
	open  func(t *Thread) (pull, *Object)
	p     pull
	done  bool
	est   int64 // -1: unknown, or when estFn says
	estFn func(t *Thread) (int64, *Object)
	chars int32
	cmp   func(t *Thread) (*Object, *Object) // a SORTED spliterator's comparator
}

func (s *goSpl) next(t *Thread) (Value, bool, *Object) {
	if s.done {
		return Value{}, false, nil
	}
	if s.p == nil {
		p, exc := s.open(t)
		if exc != nil {
			return Value{}, false, exc
		}
		s.p = p
	}
	v, ok, exc := s.p(t)
	if exc != nil {
		return Value{}, false, exc
	}
	if !ok {
		s.done = true
		if s.est > 0 {
			s.est = 0
		}
		return Value{}, false, nil
	}
	if s.estFn == nil && s.est > 0 && s.chars&splSized != 0 {
		s.est--
	}
	return v, true, nil
}

func (s *goSpl) estimate(t *Thread) (int64, *Object) {
	if s.estFn != nil {
		if s.done {
			return 0, nil
		}
		return s.estFn(t)
	}
	if s.est < 0 {
		return 0x7fffffffffffffff, nil
	}
	return s.est, nil
}

func splClass(k byte) string {
	if k == 'L' {
		return "java/util/Spliterators$GoSpliterator"
	}
	return "java/util/Spliterators$Go" + kindNames[k] + "Spliterator"
}

func (t *Thread) newGoSpl(s *goSpl) *Object { return t.vm.newGo(splClass(s.k), s) }

// sink calls a consumer of a spliterator of kind k: a primitive consumer
// gets the primitive, any other consumer the boxed value, as the JDK's
// OfInt.tryAdvance(Consumer) does.
func (t *Thread) sink(k byte, f *Object, v Value) *Object {
	if f == nil {
		return t.npe("")
	}
	if k == 'L' || f.class.isA(kinds[k].cons) {
		return t.callCons(k, f, v)
	}
	_, exc := t.vcall(f, "accept", "("+objD+")V", Ref(t.boxV(k, v)))
	return exc
}

// isA reports whether a class is a subclass or implementation of the
// class or interface named.
func (c *Class) isA(name string) bool {
	for k := c; k != nil; k = k.Super {
		if k.Name == name {
			return true
		}
		for _, i := range k.Interfaces {
			if i.Name == name || i.isA(name) {
				return true
			}
		}
	}
	return false
}

// splPull returns the elements of any spliterator.
func (t *Thread) splPull(spl *Object, k byte) pull {
	if s, ok := spl.native.(*goSpl); ok {
		return s.next
	}
	var got Value
	var have bool
	sinkFn := t.mkFn(kinds[k].cons, func(t *Thread, b []Value) (Value, *Object) {
		got, have = b[1], true
		return void, nil
	})
	desc := "(L" + kinds[k].cons + ";)Z"
	return func(t *Thread) (Value, bool, *Object) {
		for {
			have = false
			r, exc := t.vcall(spl, "tryAdvance", desc, Ref(sinkFn))
			if exc != nil {
				return Value{}, false, exc
			}
			if have {
				return got, true, nil
			}
			if !r.Z() {
				return Value{}, false, nil
			}
		}
	}
}

// splStream returns a stream over a spliterator, or over the one a
// Supplier returns when the stream runs.
func (t *Thread) splStream(k byte, get func(t *Thread) (*Object, *Object), chars int32, eager *Object, parallel bool) Value {
	var spl *Object
	resolve := func(t *Thread) (*Object, *Object) {
		if spl == nil {
			s, exc := get(t)
			if exc != nil {
				return nil, exc
			}
			if s == nil {
				return nil, t.npe("")
			}
			spl = s
		}
		return spl, nil
	}
	st := &stage{k: k, sh: &pipeState{parallel: parallel}, chars: chars}
	st.open = func(t *Thread) (pull, *Object) {
		s, exc := resolve(t)
		if exc != nil {
			return nil, exc
		}
		return t.splPull(s, k), nil
	}
	sized := func(t *Thread) (int64, *Object) {
		s, exc := resolve(t)
		if exc != nil {
			return 0, exc
		}
		r, exc := t.vcall(s, "estimateSize", "()J")
		return r.J(), exc
	}
	if eager != nil {
		spl = eager
		c, _ := t.vcall(eager, "characteristics", "()I")
		st.chars = c.I()
	}
	if st.chars&splSized != 0 {
		st.size = sized
	}
	return t.newStage(st)
}

func init() {
	for _, k := range []byte{'L', 'I', 'J', 'D'} {
		defGoSpl(kinds[k])
	}
	registerSplDefaults()
	registerSpliterators()
	registerStreamSupport()
}

func defGoSpl(ki *kinfo) {
	k := ki.k
	gs := func(a []Value) *goSpl { return a[0].R.native.(*goSpl) }
	adv := nat(func(t *Thread, a []Value) (Value, *Object) {
		s := gs(a)
		if a[1].R == nil {
			return Value{}, t.npe("")
		}
		v, ok, exc := s.next(t)
		if exc != nil || !ok {
			return Bool(false), exc
		}
		return Bool(true), t.sink(k, a[1].R, v)
	})
	each := nat(func(t *Thread, a []Value) (Value, *Object) {
		s := gs(a)
		if a[1].R == nil {
			return Value{}, t.npe("")
		}
		for {
			v, ok, exc := s.next(t)
			if exc != nil || !ok {
				return void, exc
			}
			if exc := t.sink(k, a[1].R, v); exc != nil {
				return void, exc
			}
		}
	})
	ms := []any{
		"tryAdvance(Ljava/util/function/Consumer;)Z", adv,
		"forEachRemaining(Ljava/util/function/Consumer;)V", each,
		"estimateSize()J", nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := gs(a).estimate(t)
			return Long(n), exc
		}),
		"getExactSizeIfKnown()J", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := gs(a)
			if s.chars&splSized == 0 {
				return Long(-1), nil
			}
			n, exc := s.estimate(t)
			return Long(n), exc
		}),
		"characteristics()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(gs(a).chars), nil }),
		"hasCharacteristics(I)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Bool(gs(a).chars&a[1].I() == a[1].I()), nil
		}),
		"trySplit()L" + ki.spl + ";", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(nil), nil }),
		"getComparator()Ljava/util/Comparator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := gs(a)
			if s.chars&splSorted == 0 {
				return Value{}, t.throwNew("java/lang/IllegalStateException", "")
			}
			if s.cmp == nil {
				return Ref(nil), nil
			}
			c, exc := s.cmp(t)
			return Ref(c), exc
		}),
	}
	if k != 'L' {
		ms = append(ms,
			"tryAdvance(L"+ki.cons+";)Z", adv,
			"tryAdvance(Ljava/lang/Object;)Z", adv,
			"forEachRemaining(L"+ki.cons+";)V", each,
			"forEachRemaining(Ljava/lang/Object;)V", each,
			"trySplit()Ljava/util/Spliterator$OfPrimitive;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(nil), nil }),
			"trySplit()Ljava/util/Spliterator;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(nil), nil }),
		)
	}
	defGoClass(splClass(k), "", []string{ki.spl}, ms...)
}

// registerSplDefaults registers the default methods of Spliterator and
// PrimitiveIterator, for a program's own.
func registerSplDefaults() {
	const sp = "java/util/Spliterator"
	reg(sp,
		"forEachRemaining(Ljava/util/function/Consumer;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return Value{}, t.npe("")
			}
			for {
				r, exc := t.vcall(a[0].R, "tryAdvance", "(Ljava/util/function/Consumer;)Z", a[1])
				if exc != nil || !r.Z() {
					return void, exc
				}
			}
		}),
		"getExactSizeIfKnown()J", nat(func(t *Thread, a []Value) (Value, *Object) {
			c, exc := t.vcall(a[0].R, "characteristics", "()I")
			if exc != nil || c.I()&splSized == 0 {
				return Long(-1), exc
			}
			return t.vcall(a[0].R, "estimateSize", "()J")
		}),
		"hasCharacteristics(I)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			c, exc := t.vcall(a[0].R, "characteristics", "()I")
			return Bool(c.I()&a[1].I() == a[1].I()), exc
		}),
		"getComparator()Ljava/util/Comparator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Value{}, t.throwNew("java/lang/IllegalStateException", "")
		}),
	)
	reg(sp+"$OfPrimitive", "forEachRemaining(Ljava/lang/Object;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
		if a[1].R == nil {
			return Value{}, t.npe("")
		}
		for {
			r, exc := t.vcall(a[0].R, "tryAdvance", "(Ljava/lang/Object;)Z", a[1])
			if exc != nil || !r.Z() {
				return void, exc
			}
		}
	}))
	for _, k := range []byte{'I', 'J', 'D'} {
		ki := kinds[k]
		k := k
		cd := "(L" + ki.cons + ";)"
		// A Consumer that is not also the primitive consumer gets boxed
		// values.
		adapt := func(t *Thread, f *Object) *Object {
			if f.class.isA(ki.cons) {
				return f
			}
			return t.mkFn(ki.cons, func(t *Thread, b []Value) (Value, *Object) {
				_, exc := t.vcall(f, "accept", "("+objD+")V", Ref(t.boxV(k, b[1])))
				return void, exc
			})
		}
		reg(ki.spl,
			"forEachRemaining"+cd+"V", nat(func(t *Thread, a []Value) (Value, *Object) {
				if a[1].R == nil {
					return Value{}, t.npe("")
				}
				for {
					r, exc := t.vcall(a[0].R, "tryAdvance", cd+"Z", a[1])
					if exc != nil || !r.Z() {
						return void, exc
					}
				}
			}),
			"tryAdvance(Ljava/util/function/Consumer;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
				if a[1].R == nil {
					return Value{}, t.npe("")
				}
				return t.vcall(a[0].R, "tryAdvance", cd+"Z", Ref(adapt(t, a[1].R)))
			}),
			"forEachRemaining(Ljava/util/function/Consumer;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
				if a[1].R == nil {
					return Value{}, t.npe("")
				}
				return t.vcall(a[0].R, "forEachRemaining", cd+"V", Ref(adapt(t, a[1].R)))
			}),
		)
		reg(ki.iter,
			"next()Ljava/lang/"+boxName(k)+";", nat(func(t *Thread, a []Value) (Value, *Object) {
				v, exc := t.vcall(a[0].R, "next"+ki.X, "()"+ki.d)
				if exc != nil {
					return Value{}, exc
				}
				return Ref(t.boxV(k, v)), nil
			}),
			"forEachRemaining"+cd+"V", nat(func(t *Thread, a []Value) (Value, *Object) {
				if a[1].R == nil {
					return Value{}, t.npe("")
				}
				for {
					h, exc := t.vcall(a[0].R, "hasNext", "()Z")
					if exc != nil || !h.Z() {
						return void, exc
					}
					v, exc := t.vcall(a[0].R, "next"+ki.X, "()"+ki.d)
					if exc != nil {
						return void, exc
					}
					if exc := t.callCons(k, a[1].R, v); exc != nil {
						return void, exc
					}
				}
			}),
			"forEachRemaining(Ljava/util/function/Consumer;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
				if a[1].R == nil {
					return Value{}, t.npe("")
				}
				return t.vcall(a[0].R, "forEachRemaining", cd+"V", Ref(adapt(t, a[1].R)))
			}),
		)
	}
}

func boxName(k byte) string {
	switch k {
	case 'I':
		return "Integer"
	case 'J':
		return "Long"
	}
	return "Double"
}

// absSpl is the payload of a Spliterators.AbstractSpliterator.
type absSpl struct {
	est   int64
	chars int32
}

func registerSpliterators() {
	const sps = "java/util/Spliterators"
	for _, k := range []byte{'L', 'I', 'J', 'D'} {
		ki := kinds[k]
		k := k
		abs := sps + "$Abstract" + ki.X + "Spliterator"
		as := func(a []Value) *absSpl {
			if s, ok := a[0].R.native.(*absSpl); ok {
				return s
			}
			return &absSpl{}
		}
		reg(abs,
			"<init>(JI)V", nat(func(t *Thread, a []Value) (Value, *Object) {
				chars := a[2].I()
				if chars&splSized != 0 {
					chars |= splSubsized
				}
				a[0].R.native = &absSpl{est: a[1].J(), chars: chars}
				return void, nil
			}),
			"estimateSize()J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(as(a).est), nil }),
			"characteristics()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(as(a).chars), nil }),
			"trySplit()L"+ki.spl+";", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(nil), nil }),
		)
		ms := []any{
			"empty" + ki.X + "Spliterator()L" + ki.spl + ";", nat(func(t *Thread, a []Value) (Value, *Object) {
				return Ref(t.newGoSpl(&goSpl{k: k, open: func(t *Thread) (pull, *Object) { return emptyPull, nil }, chars: splSized | splSubsized})), nil
			}),
			"iterator(L" + ki.spl + ";)L" + ki.iter + ";", nat(func(t *Thread, a []Value) (Value, *Object) {
				spl := a[0].R
				if spl == nil {
					return Value{}, t.npe("")
				}
				return Ref(t.newPullIter(k, func(t *Thread) (pull, *Object) { return t.splPull(spl, k), nil })), nil
			}),
			"spliterator(L" + ki.iter + ";JI)L" + ki.spl + ";", nat(func(t *Thread, a []Value) (Value, *Object) {
				it := a[0].R
				if it == nil {
					return Value{}, t.npe("")
				}
				chars := a[2].I()
				if chars&splConcurrent == 0 {
					chars |= splSized | splSubsized
				}
				return Ref(t.newGoSpl(&goSpl{k: k, open: func(t *Thread) (pull, *Object) { return t.iterPull(it, k), nil }, est: a[1].J(), chars: chars})), nil
			}),
			"spliteratorUnknownSize(L" + ki.iter + ";I)L" + ki.spl + ";", nat(func(t *Thread, a []Value) (Value, *Object) {
				it := a[0].R
				if it == nil {
					return Value{}, t.npe("")
				}
				chars := a[1].I() &^ (splSized | splSubsized)
				return Ref(t.newGoSpl(&goSpl{k: k, open: func(t *Thread) (pull, *Object) { return t.iterPull(it, k), nil }, est: -1, chars: chars})), nil
			}),
			"spliterator(" + ki.arr + "I)L" + ki.spl + ";", nat(func(t *Thread, a []Value) (Value, *Object) {
				return t.arraySpl(a[0].R, 0, -1, a[1].I())
			}),
			"spliterator(" + ki.arr + "III)L" + ki.spl + ";", nat(func(t *Thread, a []Value) (Value, *Object) {
				return t.arraySpl(a[0].R, int(a[1].I()), int(a[2].I()), a[3].I())
			}),
		}
		if k == 'L' {
			ms[0] = "emptySpliterator()Ljava/util/Spliterator;"
			ms = append(ms, "spliterator(Ljava/util/Collection;I)Ljava/util/Spliterator;", nat(func(t *Thread, a []Value) (Value, *Object) {
				if a[0].R == nil {
					return Value{}, t.npe("")
				}
				return Ref(t.collSpl(a[0].R, a[1].I())), nil
			}))
		}
		reg(sps, ms...)
	}
}

// arraySpl returns a spliterator over an array's elements.
func (t *Thread) arraySpl(arr *Object, from, to int, chars int32) (Value, *Object) {
	if arr == nil {
		return Value{}, t.npe("")
	}
	k, n := arrayKind(arr)
	if to < 0 {
		to = n
	}
	if from > to {
		return Value{}, t.throwNew("java/lang/ArrayIndexOutOfBoundsException", "origin("+itoa(from)+") > fence("+itoa(to)+")")
	}
	if from < 0 {
		return Value{}, t.throwNew("java/lang/ArrayIndexOutOfBoundsException", "Array index out of range: "+itoa(from))
	}
	if to > n {
		return Value{}, t.throwNew("java/lang/ArrayIndexOutOfBoundsException", "Array index out of range: "+itoa(to))
	}
	return Ref(t.newGoSpl(&goSpl{k: k, open: func(t *Thread) (pull, *Object) { return arrayPull(arr, from, to), nil },
		est: int64(to - from), chars: chars | splSized | splSubsized})), nil
}

// collSpl returns a spliterator over a collection's iterator, which it
// takes when first used, and of its size, as Spliterators'
// IteratorSpliterator is.
func (t *Thread) collSpl(c *Object, chars int32) *Object {
	if chars&splConcurrent == 0 {
		chars |= splSized | splSubsized
	}
	// The size is the collection's until iteration starts, then counts
	// down from what it was then.
	s := &goSpl{k: 'L', chars: chars}
	s.estFn = func(t *Thread) (int64, *Object) {
		r, exc := t.vcall(c, "size", "()I")
		return int64(r.I()), exc
	}
	s.open = func(t *Thread) (pull, *Object) {
		n, exc := s.estFn(t)
		if exc != nil {
			return nil, exc
		}
		s.est, s.estFn = n, nil
		it, exc := t.vcall(c, "iterator", "()Ljava/util/Iterator;")
		if exc != nil {
			return nil, exc
		}
		return t.iterPull(it.R, 'L'), nil
	}
	return t.newGoSpl(s)
}

func registerStreamSupport() {
	const ss = streamPkg + "StreamSupport"
	for _, k := range []byte{'L', 'I', 'J', 'D'} {
		ki := kinds[k]
		k := k
		name := "stream"
		if k != 'L' {
			name = map[byte]string{'I': "int", 'J': "long", 'D': "double"}[k] + "Stream"
		}
		reg(ss,
			name+"(L"+ki.spl+";Z)L"+ki.stream+";", nat(func(t *Thread, a []Value) (Value, *Object) {
				spl := a[0].R
				if spl == nil {
					return Value{}, t.npe("")
				}
				return t.splStream(k, func(t *Thread) (*Object, *Object) { return spl, nil }, 0, spl, a[1].Z()), nil
			}),
			name+"(Ljava/util/function/Supplier;IZ)L"+ki.stream+";", nat(func(t *Thread, a []Value) (Value, *Object) {
				sup := a[0].R
				if sup == nil {
					return Value{}, t.npe("")
				}
				return t.splStream(k, func(t *Thread) (*Object, *Object) {
					r, exc := t.vcall(sup, "get", "()"+objD)
					return r.R, exc
				}, a[1].I(), nil, a[2].Z()), nil
			}),
		)
	}
}
