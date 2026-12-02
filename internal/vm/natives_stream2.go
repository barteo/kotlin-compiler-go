package vm

import (
	"math"
	"strings"
)

// This file has the sources of streams elsewhere in java.util and
// java.lang (Collection.stream, Arrays.stream, String.chars...), the
// primitive Optionals and the summary statistics.

// ---- summary statistics ----

// stats is an Int-, Long- or DoubleSummaryStatistics's payload.
type stats struct {
	k     byte
	count int64
	sumJ  int64
	sumD  compensated
	minJ  int64
	maxJ  int64
	minD  float64
	maxD  float64
}

func newStats(k byte) *stats {
	s := &stats{k: k, minD: math.Inf(1), maxD: math.Inf(-1)}
	if k == 'I' {
		s.minJ, s.maxJ = math.MaxInt32, math.MinInt32
	} else {
		s.minJ, s.maxJ = math.MaxInt64, math.MinInt64
	}
	return s
}

func (s *stats) accept(v Value) {
	s.count++
	switch s.k {
	case 'I':
		x := int64(v.I())
		s.sumJ += x
		s.minJ, s.maxJ = min(s.minJ, x), max(s.maxJ, x)
	case 'J':
		x := v.J()
		s.sumJ += x
		s.minJ, s.maxJ = min(s.minJ, x), max(s.maxJ, x)
	default:
		x := v.D()
		s.sumD.add(x)
		s.minD, s.maxD = javaMin(s.minD, x), javaMax(s.maxD, x)
	}
}

func (s *stats) combine(o *stats) {
	s.count += o.count
	s.sumJ += o.sumJ
	s.sumD.add(o.sumD.sum)
	s.sumD.add(-o.sumD.c)
	s.sumD.simple += o.sumD.simple - o.sumD.sum + o.sumD.c
	s.minJ, s.maxJ = min(s.minJ, o.minJ), max(s.maxJ, o.maxJ)
	s.minD, s.maxD = javaMin(s.minD, o.minD), javaMax(s.maxD, o.maxD)
}

func (s *stats) average() float64 {
	if s.count == 0 {
		return 0
	}
	if s.k == 'D' {
		return s.sumD.result() / float64(s.count)
	}
	return float64(s.sumJ) / float64(s.count)
}

func (s *stats) min() Value {
	switch s.k {
	case 'I':
		return Int(int32(s.minJ))
	case 'J':
		return Long(s.minJ)
	}
	return Double(s.minD)
}

func (s *stats) max() Value {
	switch s.k {
	case 'I':
		return Int(int32(s.maxJ))
	case 'J':
		return Long(s.maxJ)
	}
	return Double(s.maxD)
}

func (s *stats) sum() Value {
	if s.k == 'D' {
		return Double(s.sumD.result())
	}
	return Long(s.sumJ)
}

func (t *Thread) newStatsObject(s *stats) *Object {
	o := t.vm.alloc(t.vm.mustLoad(kinds[s.k].stats))
	o.native = s
	return o
}

func init() {
	for _, k := range []byte{'I', 'J', 'D'} {
		registerStats(kinds[k])
		registerOptPrim(kinds[k])
	}
	registerSources()
}

func registerStats(ki *kinfo) {
	k := ki.k
	d := ki.d
	ss := func(a []Value) *stats {
		if s, ok := a[0].R.native.(*stats); ok {
			return s
		}
		s := newStats(k)
		a[0].R.native = s
		return s
	}
	sumD := "J"
	if k == 'D' {
		sumD = "D"
	}
	ms := []any{
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			a[0].R.native = newStats(k)
			return void, nil
		}),
		"<init>(J" + d + d + sumD + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			n := a[1].J()
			s := newStats(k)
			if n < 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "Negative count value")
			}
			if n > 0 {
				lo, hi := a[2], a[3]
				if primCompare(k, lo, hi) > 0 {
					return void, t.throwNew("java/lang/IllegalArgumentException", "Minimum greater than maximum")
				}
				s.count = n
				switch k {
				case 'I':
					s.minJ, s.maxJ, s.sumJ = int64(lo.I()), int64(hi.I()), a[4].J()
				case 'J':
					s.minJ, s.maxJ, s.sumJ = lo.J(), hi.J(), a[4].J()
				default:
					// The JDK checks that the values are consistent.
					ncount := 0
					for _, v := range []float64{lo.D(), hi.D(), a[4].D()} {
						if math.IsNaN(v) {
							ncount++
						}
					}
					if ncount > 0 && ncount < 3 {
						return void, t.throwNew("java/lang/IllegalArgumentException", "Some, not all, of the minimum, maximum, or sum is NaN")
					}
					s.minD, s.maxD = lo.D(), hi.D()
					s.sumD = compensated{sum: a[4].D(), simple: a[4].D()}
				}
			}
			a[0].R.native = s
			return void, nil
		}),
		"accept(" + d + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			ss(a).accept(a[1])
			return void, nil
		}),
		"combine(L" + ki.stats + ";)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			o, _ := a[1].R.native.(*stats)
			if o == nil {
				o = newStats(k)
			}
			ss(a).combine(o)
			return void, nil
		}),
		"getCount()J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(ss(a).count), nil }),
		"getSum()" + sumD, nat(func(t *Thread, a []Value) (Value, *Object) { return ss(a).sum(), nil }),
		"getMin()" + d, nat(func(t *Thread, a []Value) (Value, *Object) { return ss(a).min(), nil }),
		"getMax()" + d, nat(func(t *Thread, a []Value) (Value, *Object) { return ss(a).max(), nil }),
		"getAverage()D", nat(func(t *Thread, a []Value) (Value, *Object) { return Double(ss(a).average()), nil }),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			// String.format("%s{count=%d, sum=%d, min=%d, average=%f, max=%d}", ...)
			s := ss(a)
			conv := "d"
			if k == 'D' {
				conv = "f"
			}
			f := "%s{count=%d, sum=%" + conv + ", min=%" + conv + ", average=%f, max=%" + conv + "}"
			name := a[0].R.class.JavaName()
			name = name[strings.LastIndexAny(name, ".$")+1:]
			args := []*Object{t.vm.NewString(name), t.vm.box(Long(s.count), 'J'), t.boxV(sumD[0], s.sum()),
				t.boxV(k, s.min()), t.vm.box(Double(s.average()), 'D'), t.boxV(k, s.max())}
			r, exc := t.format(t.vm.NewString(f), t.vm.NewObjectArray("java/lang/Object", args))
			return Ref(r), exc
		}),
	}
	if k == 'J' {
		ms = append(ms, "accept(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			ss(a).accept(Long(int64(a[1].I())))
			return void, nil
		}))
	}
	reg(ki.stats, ms...)
}

// ---- OptionalInt, OptionalLong, OptionalDouble ----

func registerOptPrim(ki *kinfo) {
	k := ki.k
	d := ki.d
	O := "L" + ki.opt + ";"
	op := func(a []Value) *optPrim {
		if p, ok := a[0].R.native.(*optPrim); ok {
			return p
		}
		return &optPrim{}
	}
	get := func(t *Thread, a []Value) (Value, *Object) {
		p := op(a)
		if !p.present {
			return Value{}, t.nsee("No value present")
		}
		return p.v, nil
	}
	reg(ki.opt,
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			a[0].R.native = &optPrim{}
			return void, nil
		}),
		"empty()"+O, nat(func(t *Thread, a []Value) (Value, *Object) { return t.newOptional(k, Value{}, false) }),
		"of("+d+")"+O, nat(func(t *Thread, a []Value) (Value, *Object) { return t.newOptional(k, a[0], true) }),
		"getAs"+ki.X+"()"+d, nat(get),
		"orElseThrow()"+d, nat(get),
		"isPresent()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(op(a).present), nil }),
		"isEmpty()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(!op(a).present), nil }),
		"ifPresent(L"+ki.cons+";)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if p := op(a); p.present {
				if a[1].R == nil {
					return void, t.npe("")
				}
				return void, t.callCons(k, a[1].R, p.v)
			}
			return void, nil
		}),
		"ifPresentOrElse(L"+ki.cons+";Ljava/lang/Runnable;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if p := op(a); p.present {
				if a[1].R == nil {
					return void, t.npe("")
				}
				return void, t.callCons(k, a[1].R, p.v)
			}
			if a[2].R == nil {
				return void, t.npe("")
			}
			_, exc := t.vcall(a[2].R, "run", "()V")
			return void, exc
		}),
		"orElse("+d+")"+d, nat(func(t *Thread, a []Value) (Value, *Object) {
			if p := op(a); p.present {
				return p.v, nil
			}
			return a[1], nil
		}),
		"orElseGet(L"+ki.sup+";)"+d, nat(func(t *Thread, a []Value) (Value, *Object) {
			if p := op(a); p.present {
				return p.v, nil
			}
			if a[1].R == nil {
				return void, t.npe("")
			}
			return t.vcall(a[1].R, "getAs"+ki.X, "()"+d)
		}),
		"orElseThrow(Ljava/util/function/Supplier;)"+d, nat(func(t *Thread, a []Value) (Value, *Object) {
			if p := op(a); p.present {
				return p.v, nil
			}
			if a[1].R == nil {
				return void, t.npe("")
			}
			e, exc := t.vcall(a[1].R, "get", "()"+objD)
			if exc != nil {
				return void, exc
			}
			if e.R == nil {
				return void, t.npe("")
			}
			return void, e.R
		}),
		"stream()L"+ki.stream+";", nat(func(t *Thread, a []Value) (Value, *Object) {
			if p := op(a); p.present {
				return t.sliceSource(k, []Value{p.v}), nil
			}
			return t.sliceSource(k, nil), nil
		}),
		"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == a[1].R {
				return Bool(true), nil
			}
			if a[1].R == nil || a[1].R.class != a[0].R.class {
				return Bool(false), nil
			}
			p, q := op(a), op(a[1:])
			if p.present != q.present {
				return Bool(false), nil
			}
			return Bool(!p.present || primCompare(k, p.v, q.v) == 0), nil
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := op(a)
			if !p.present {
				return Int(0), nil
			}
			switch k {
			case 'I':
				return p.v, nil
			case 'J':
				return Int(int32(p.v.J() ^ int64(uint64(p.v.J())>>32))), nil
			}
			b := int64(primKey('D', p.v))
			return Int(int32(b ^ int64(uint64(b)>>32))), nil
		}),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := op(a)
			name := "Optional" + ki.X
			if !p.present {
				return t.str(name + ".empty"), nil
			}
			s, exc := t.toString(t.boxV(k, p.v))
			return t.str(name + "[" + s + "]"), exc
		}),
	)
}

// ---- sources ----

// isNativeMethod reports whether a class's method of key is one of the
// runtime library's natives, not the program's.
func isNativeMethod(c *Class, key string) bool {
	m := c.findVirtual(key)
	return m != nil && m.Access&0x0100 != 0 && isKrtClass(m.Class)
}

// isKrtClass reports whether a class is the runtime library's.
func isKrtClass(c *Class) bool {
	return strings.HasPrefix(c.Name, "java/") || strings.HasPrefix(c.Name, "javax/")
}

// collStream returns a stream of a collection's elements. Unless the
// program overrides spliterator(), it pulls the collection's iterator,
// taken when the stream runs, and counts with size().
func (t *Thread) collStream(c *Object, parallel bool) (Value, *Object) {
	if !isNativeMethod(c.class, "spliterator()Ljava/util/Spliterator;") {
		spl, exc := t.vcall(c, "spliterator", "()Ljava/util/Spliterator;")
		if exc != nil {
			return Value{}, exc
		}
		if spl.R == nil {
			return Value{}, t.npe("")
		}
		return t.splStream('L', func(t *Thread) (*Object, *Object) { return spl.R, nil }, 0, spl.R, parallel), nil
	}
	st := &stage{k: 'L', sh: &pipeState{parallel: parallel}, chars: collChars(c.class)}
	st.open = func(t *Thread) (pull, *Object) {
		it, exc := t.vcall(c, "iterator", "()Ljava/util/Iterator;")
		if exc != nil {
			return nil, exc
		}
		return t.iterPull(it.R, 'L'), nil
	}
	st.size = func(t *Thread) (int64, *Object) {
		r, exc := t.vcall(c, "size", "()I")
		return int64(r.I()), exc
	}
	return t.newStage(st), nil
}

// collChars returns the characteristics of a collection class's
// spliterator.
func collChars(c *Class) int32 {
	var ch int32 = splSized | splSubsized
	switch {
	case c.isA("java/util/SortedSet"):
		ch |= splOrdered | splDistinct | splSorted
	case c.isA("java/util/Set"):
		ch |= splDistinct
		if c.isA("java/util/LinkedHashSet") || c.isA("java/util/SequencedCollection") {
			ch |= splOrdered
		}
	case c.isA("java/util/List"), c.isA("java/util/Deque"):
		ch |= splOrdered
	}
	if c.isA("java/util/ArrayDeque") || c.isA("java/util/PriorityQueue") {
		ch |= splNonNull
	}
	return ch
}

func registerSources() {
	const coll = "java/util/Collection"
	const SL = "Ljava/util/stream/Stream;"
	collSplNat := nat(func(t *Thread, a []Value) (Value, *Object) {
		o := t.collSpl(a[0].R, collChars(a[0].R.class)&^(splSized|splSubsized))
		c := a[0].R
		if c.class.isA("java/util/SortedSet") {
			o.native.(*goSpl).cmp = func(t *Thread) (*Object, *Object) {
				r, exc := t.vcall(c, "comparator", "()Ljava/util/Comparator;")
				return r.R, exc
			}
		}
		return Ref(o), nil
	})
	reg(coll,
		"stream()"+SL, nat(func(t *Thread, a []Value) (Value, *Object) { return t.collStream(a[0].R, false) }),
		"parallelStream()"+SL, nat(func(t *Thread, a []Value) (Value, *Object) { return t.collStream(a[0].R, true) }),
		"spliterator()Ljava/util/Spliterator;", collSplNat,
		"toArray(Ljava/util/function/IntFunction;)[Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			arr, exc := t.vcall(a[1].R, "apply", "(I)"+objD, Int(0))
			if exc != nil {
				return void, exc
			}
			return t.vcall(a[0].R, "toArray", "([Ljava/lang/Object;)[Ljava/lang/Object;", arr)
		}),
	)
	for _, c := range []string{"java/util/List", "java/util/Set", "java/util/SortedSet", "java/util/ArrayList",
		"java/util/ArrayDeque", "java/util/HashSet", "java/util/LinkedHashSet", "java/util/LinkedList",
		"java/util/PriorityQueue", "java/util/TreeSet", "java/util/Vector", "java/util/concurrent/ArrayBlockingQueue",
		"java/util/concurrent/ConcurrentLinkedDeque", "java/util/concurrent/ConcurrentLinkedQueue",
		"java/util/concurrent/CopyOnWriteArrayList", "java/util/concurrent/LinkedBlockingQueue"} {
		reg(c, "spliterator()Ljava/util/Spliterator;", collSplNat)
	}
	reg("java/lang/Iterable", "spliterator()Ljava/util/Spliterator;", nat(func(t *Thread, a []Value) (Value, *Object) {
		it, exc := t.vcall(a[0].R, "iterator", "()Ljava/util/Iterator;")
		if exc != nil {
			return void, exc
		}
		return Ref(t.newGoSpl(&goSpl{k: 'L', open: func(t *Thread) (pull, *Object) { return t.iterPull(it.R, 'L'), nil }, est: -1})), nil
	}))
	reg("java/util/Optional", "stream()"+SL, nat(func(t *Thread, a []Value) (Value, *Object) {
		if v := a[0].R.native.(*optional).v; v != nil {
			return t.sliceSource('L', []Value{Ref(v)}), nil
		}
		return t.sliceSource('L', nil), nil
	}))

	// Arrays.
	const arrays = "java/util/Arrays"
	for _, k := range []byte{'L', 'I', 'J', 'D'} {
		ki := kinds[k]
		S := "L" + ki.stream + ";"
		reg(arrays,
			"stream("+ki.arr+")"+S, nat(func(t *Thread, a []Value) (Value, *Object) {
				if a[0].R == nil {
					return void, t.npe("")
				}
				return t.arraySource(a[0].R, 0, -1)
			}),
			"stream("+ki.arr+"II)"+S, nat(func(t *Thread, a []Value) (Value, *Object) {
				if a[0].R == nil {
					return void, t.npe("")
				}
				return t.arraySource(a[0].R, int(a[1].I()), int(a[2].I()))
			}),
			"spliterator("+ki.arr+")L"+ki.spl+";", nat(func(t *Thread, a []Value) (Value, *Object) {
				return t.arraySpl(a[0].R, 0, -1, splOrdered|splImmutable)
			}),
			"spliterator("+ki.arr+"II)L"+ki.spl+";", nat(func(t *Thread, a []Value) (Value, *Object) {
				return t.arraySpl(a[0].R, int(a[1].I()), int(a[2].I()), splOrdered|splImmutable)
			}),
		)
		k := k
		gen := "Ljava/util/function/IntFunction;"
		if k != 'L' {
			gen = "Ljava/util/function/IntTo" + ki.X + "Function;"
			if k == 'I' {
				gen = "Ljava/util/function/IntUnaryOperator;"
			}
		}
		setAll := nat(func(t *Thread, a []Value) (Value, *Object) {
			arr, f := a[0].R, a[1].R
			if arr == nil || f == nil {
				return void, t.npe("")
			}
			_, n := arrayKind(arr)
			for i := 0; i < n; i++ {
				v, exc := t.callMap('I', k, f, Int(int32(i)))
				if exc != nil {
					return void, exc
				}
				switch p := arr.native.(type) {
				case []int32:
					p[i] = v.I()
				case []int64:
					p[i] = v.J()
				case []float64:
					p[i] = v.D()
				case []*Object:
					if v.R != nil && !v.R.class.SubclassOf(arr.class.Elem) {
						return void, t.throwNew("java/lang/ArrayStoreException", v.R.class.JavaName())
					}
					p[i] = v.R
				}
			}
			return void, nil
		})
		reg(arrays,
			"setAll("+ki.arr+gen+")V", setAll,
			"parallelSetAll("+ki.arr+gen+")V", setAll,
		)
		binop := "L" + ki.binop + ";"
		prefix := func(t *Thread, arr, f *Object, from, to int) *Object {
			if arr == nil || f == nil {
				return t.npe("")
			}
			_, n := arrayKind(arr)
			if to < 0 {
				to = n
			}
			if from > to {
				return t.throwNew("java/lang/IllegalArgumentException", "fromIndex("+itoa(from)+") > toIndex("+itoa(to)+")")
			}
			if from < 0 {
				return t.aioobe(int32(from), n)
			}
			if to > n {
				return t.aioobe(int32(to), n)
			}
			get := func(i int) Value {
				v, _, _ := arrayPull(arr, i, i+1)(t)
				return v
			}
			for i := from + 1; i < to; i++ {
				v, exc := t.callBinop(k, f, get(i-1), get(i))
				if exc != nil {
					return exc
				}
				switch p := arr.native.(type) {
				case []int32:
					p[i] = v.I()
				case []int64:
					p[i] = v.J()
				case []float64:
					p[i] = v.D()
				case []*Object:
					p[i] = v.R
				}
			}
			return nil
		}
		reg(arrays,
			"parallelPrefix("+ki.arr+binop+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
				return void, prefix(t, a[0].R, a[1].R, 0, -1)
			}),
			"parallelPrefix("+ki.arr+"II"+binop+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
				return void, prefix(t, a[0].R, a[3].R, int(a[1].I()), int(a[2].I()))
			}),
		)
	}

	// Strings.
	for _, c := range []string{"java/lang/CharSequence", "java/lang/String", "java/lang/StringBuilder", "java/lang/StringBuffer"} {
		reg(c,
			"chars()Ljava/util/stream/IntStream;", charsNat(false),
			"codePoints()Ljava/util/stream/IntStream;", charsNat(true),
		)
	}
	reg("java/lang/String", "lines()"+SL, nat(func(t *Thread, a []Value) (Value, *Object) {
		cs := chars(a[0].R)
		var lines []Value
		start := 0
		for i := 0; i < len(cs); i++ {
			if cs[i] == '\n' || cs[i] == '\r' {
				lines = append(lines, Ref(t.vm.NewStringUTF16(cs[start:i])))
				if cs[i] == '\r' && i+1 < len(cs) && cs[i+1] == '\n' {
					i++
				}
				start = i + 1
			}
		}
		if start < len(cs) {
			lines = append(lines, Ref(t.vm.NewStringUTF16(cs[start:])))
		}
		return t.sliceSource('L', lines), nil
	}))
	reg("java/io/BufferedReader", "lines()"+SL, nat(func(t *Thread, a []Value) (Value, *Object) {
		r := a[0].R
		v := t.source('L', func(t *Thread) (pull, *Object) {
			return func(t *Thread) (Value, bool, *Object) {
				l, exc := t.vcall(r, "readLine", "()Ljava/lang/String;")
				if exc != nil {
					if exc.class.isA("java/io/IOException") {
						return Value{}, false, t.newThrowable("java/io/UncheckedIOException", nil, exc)
					}
					return Value{}, false, exc
				}
				return l, l.R != nil, nil
			}, nil
		}, nil)
		stageOf(v.R).chars = splOrdered | splNonNull
		return v, nil
	}))
	reg("java/util/BitSet", "stream()Ljava/util/stream/IntStream;", nat(func(t *Thread, a []Value) (Value, *Object) {
		o := a[0].R
		return t.source('I', func(t *Thread) (pull, *Object) {
			b := o.native.(*bitSet)
			i := 0
			return func(t *Thread) (Value, bool, *Object) {
				for i < len(b.w)*64 {
					j := i
					i++
					if b.w[j/64]&(1<<(j%64)) != 0 {
						return Int(int32(j)), true, nil
					}
				}
				return Value{}, false, nil
			}, nil
		}, func(t *Thread) (int64, *Object) {
			r, exc := t.vcall(o, "cardinality", "()I")
			return int64(r.I()), exc
		}), nil
	}))

	registerRandomStreams()
}

// registerRandomStreams registers Random's ints, longs and doubles: the
// JDK's RandomSupport algorithms over the generator's nextInt, nextLong and
// nextDouble.
func registerRandomStreams() {
	const unbounded = math.MaxInt64
	for _, kc := range []struct {
		k  byte
		rc string
	}{{'I', "java/util/Random"}, {'J', "java/util/Random"}, {'D', "java/util/Random"},
		{'I', "java/util/concurrent/ThreadLocalRandom"}, {'J', "java/util/concurrent/ThreadLocalRandom"}, {'D', "java/util/concurrent/ThreadLocalRandom"}} {
		k, rc := kc.k, kc.rc
		ki := kinds[k]
		S := "L" + ki.stream + ";"
		name := map[byte]string{'I': "ints", 'J': "longs", 'D': "doubles"}[k]
		mk := func(t *Thread, r *Object, n int64, lo, hi Value, bounded bool) (Value, *Object) {
			if n < 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "size must be non-negative")
			}
			if bounded && !(primCompare(k, lo, hi) < 0) || bounded && k == 'D' && !(lo.D() < hi.D()) {
				return void, t.throwNew("java/lang/IllegalArgumentException", "bound must be greater than origin")
			}
			v := t.source(k, func(t *Thread) (pull, *Object) {
				var i int64
				return func(t *Thread) (Value, bool, *Object) {
					if i >= n {
						return Value{}, false, nil
					}
					i++
					if !bounded {
						v, exc := t.vcall(r, "next"+ki.X, "()"+ki.d)
						return v, exc == nil, exc
					}
					v, exc := t.boundedNext(r, k, lo, hi)
					return v, exc == nil, exc
				}, nil
			}, fixedSize(n))
			stageOf(v.R).chars = splImmutable | splNonNull
			return v, nil
		}
		d := ki.d
		reg(rc,
			name+"()"+S, nat(func(t *Thread, a []Value) (Value, *Object) {
				return mk(t, a[0].R, unbounded, Value{}, Value{}, false)
			}),
			name+"(J)"+S, nat(func(t *Thread, a []Value) (Value, *Object) {
				return mk(t, a[0].R, a[1].J(), Value{}, Value{}, false)
			}),
			name+"("+d+d+")"+S, nat(func(t *Thread, a []Value) (Value, *Object) {
				return mk(t, a[0].R, unbounded, a[1], a[2], true)
			}),
			name+"(J"+d+d+")"+S, nat(func(t *Thread, a []Value) (Value, *Object) {
				return mk(t, a[0].R, a[1].J(), a[2], a[3], true)
			}),
		)
	}
}

func (t *Thread) boundedNext(r *Object, k byte, lo, hi Value) (Value, *Object) {
	switch k {
	case 'I':
		next := func() (int32, *Object) {
			v, exc := t.vcall(r, "nextInt", "()I")
			return v.I(), exc
		}
		x, exc := next()
		if exc != nil {
			return Value{}, exc
		}
		origin, bound := lo.I(), hi.I()
		n := bound - origin
		m := n - 1
		switch {
		case n&m == 0:
			x = x&m + origin
		case n > 0:
			for u := int32(uint32(x) >> 1); ; {
				x = u % n
				if u+m-x >= 0 {
					break
				}
				v, exc := next()
				if exc != nil {
					return Value{}, exc
				}
				u = int32(uint32(v) >> 1)
			}
			x += origin
		default:
			for x < origin || x >= bound {
				if x, exc = next(); exc != nil {
					return Value{}, exc
				}
			}
		}
		return Int(x), nil
	case 'J':
		next := func() (int64, *Object) {
			v, exc := t.vcall(r, "nextLong", "()J")
			return v.J(), exc
		}
		x, exc := next()
		if exc != nil {
			return Value{}, exc
		}
		origin, bound := lo.J(), hi.J()
		n := bound - origin
		m := n - 1
		switch {
		case n&m == 0:
			x = x&m + origin
		case n > 0:
			for u := int64(uint64(x) >> 1); ; {
				x = u % n
				if u+m-x >= 0 {
					break
				}
				v, exc := next()
				if exc != nil {
					return Value{}, exc
				}
				u = int64(uint64(v) >> 1)
			}
			x += origin
		default:
			for x < origin || x >= bound {
				if x, exc = next(); exc != nil {
					return Value{}, exc
				}
			}
		}
		return Long(x), nil
	}
	v, exc := t.vcall(r, "nextDouble", "()D")
	if exc != nil {
		return Value{}, exc
	}
	x := v.D()
	origin, bound := lo.D(), hi.D()
	if bound-origin < math.Inf(1) {
		x = x*(bound-origin) + origin
	} else {
		h := 0.5 * origin
		x = (x*(0.5*bound-h) + h) * 2.0
	}
	if x >= bound {
		x = math.Nextafter(bound, math.Inf(-1))
	}
	return Double(x), nil
}

// ---- functional updates of atomics, and ConcurrentHashMap's reductions ----

func init() {
	const at = "java/util/concurrent/atomic/"
	for _, k := range []byte{'I', 'J'} {
		ki := kinds[k]
		k := k
		d := ki.d
		unop := "L" + ki.unop + ";"
		binop := "L" + ki.binop + ";"
		// update runs the JDK's loop: get, compute, compareAndSet, again
		// until it sets. key is the element's receiver arguments: none,
		// an index, or the updated object.
		update := func(t *Thread, o *Object, key []Value, keyD string, f func(prev Value) (Value, *Object), after bool) (Value, *Object) {
			for {
				prev, exc := t.vcall(o, "get", "("+keyD+")"+d, key...)
				if exc != nil {
					return Value{}, exc
				}
				next, exc := f(prev)
				if exc != nil {
					return Value{}, exc
				}
				ok, exc := t.vcall(o, "compareAndSet", "("+keyD+d+d+")Z", append(append([]Value(nil), key...), prev, next)...)
				if exc != nil {
					return Value{}, exc
				}
				if ok.Z() {
					if after {
						return next, nil
					}
					return prev, nil
				}
			}
		}
		box := map[byte]string{'I': "Integer", 'J': "Long"}[k] // AtomicInteger, not AtomicInt
		for _, cls := range []struct{ name, keyD string }{
			{at + "Atomic" + box, ""},
			{at + "Atomic" + box + "Array", "I"},
			{at + "Atomic" + box + "FieldUpdater", objD},
		} {
			cls := cls
			nk := 0
			if cls.keyD != "" {
				nk = 1
			}
			mk := func(acc, after bool) Native {
				return nat(func(t *Thread, a []Value) (Value, *Object) {
					key := a[1 : 1+nk]
					var x Value
					f := a[1+nk].R
					if acc {
						x, f = a[1+nk], a[2+nk].R
					}
					if f == nil {
						return Value{}, t.npe("")
					}
					return update(t, a[0].R, key, cls.keyD, func(prev Value) (Value, *Object) {
						if acc {
							return t.callBinop(k, f, prev, x)
						}
						return t.callUnop(k, f, prev)
					}, after)
				})
			}
			reg(cls.name,
				"getAndUpdate("+cls.keyD+unop+")"+d, mk(false, false),
				"updateAndGet("+cls.keyD+unop+")"+d, mk(false, true),
				"getAndAccumulate("+cls.keyD+d+binop+")"+d, mk(true, false),
				"accumulateAndGet("+cls.keyD+d+binop+")"+d, mk(true, true),
			)
		}
	}

	const chm = "java/util/concurrent/ConcurrentHashMap"
	for _, k := range []byte{'I', 'J', 'D'} {
		ki := kinds[k]
		k := k
		d := ki.d
		binop := "L" + ki.binop + ";"
		reduce := func(t *Thread, src *Object, f func(e *Object) (Value, *Object), basis Value, r *Object) (Value, *Object) {
			if f == nil || r == nil {
				return Value{}, t.npe("")
			}
			acc := basis
			exc := t.forEach(src, func(e *Object) *Object {
				v, exc := f(e)
				if exc != nil {
					return exc
				}
				acc, exc = t.callBinop(k, r, acc, v)
				return exc
			})
			return acc, exc
		}
		view := func(t *Thread, m *Object, name, desc string) (*Object, *Object) {
			v, exc := t.vcall(m, name, "()"+desc)
			return v.R, exc
		}
		for _, w := range []struct{ op, view, desc string }{
			{"Keys", "keySet", "Ljava/util/Set;"},
			{"Values", "values", "Ljava/util/Collection;"},
			{"Entries", "entrySet", "Ljava/util/Set;"},
		} {
			w := w
			reg(chm, "reduce"+w.op+"To"+ki.X+"(JL"+fnPkg+"To"+ki.X+"Function;"+d+binop+")"+d, nat(func(t *Thread, a []Value) (Value, *Object) {
				src, exc := view(t, a[0].R, w.view, w.desc)
				if exc != nil {
					return Value{}, exc
				}
				f := a[2].R
				return reduce(t, src, func(e *Object) (Value, *Object) { return t.callMap('L', k, f, Ref(e)) }, a[3], a[4].R)
			}))
		}
		reg(chm, "reduceTo"+ki.X+"(JL"+fnPkg+"To"+ki.X+"BiFunction;"+d+binop+")"+d, nat(func(t *Thread, a []Value) (Value, *Object) {
			src, exc := view(t, a[0].R, "entrySet", "Ljava/util/Set;")
			if exc != nil {
				return Value{}, exc
			}
			f := a[2].R
			return reduce(t, src, func(e *Object) (Value, *Object) {
				key, exc := t.vcall(e, "getKey", "()"+objD)
				if exc != nil {
					return Value{}, exc
				}
				val, exc := t.vcall(e, "getValue", "()"+objD)
				if exc != nil {
					return Value{}, exc
				}
				return t.vcall(f, "applyAs"+ki.X, "("+objD+objD+")"+d, key, val)
			}, a[3], a[4].R)
		}))
	}

	// Stream.mapMulti's defaults, for a program's own Stream: through
	// flatMap.
	for _, to := range []byte{'L', 'I', 'J', 'D'} {
		to := to
		name := "mapMulti"
		if to != 'L' {
			name += "To" + kindNames[to]
		}
		flat := "flatMap"
		if to != 'L' {
			flat += "To" + kindNames[to]
		}
		S := "L" + kinds[to].stream + ";"
		reg(streamPkg+"Stream", name+"(Ljava/util/function/BiConsumer;)"+S, nat(func(t *Thread, a []Value) (Value, *Object) {
			f := a[1].R
			if f == nil {
				return Value{}, t.npe("")
			}
			fn := t.mkFn(fnPkg+"Function", func(t *Thread, b []Value) (Value, *Object) {
				var buf []Value
				sink := t.mkFn(kinds[to].cons, func(t *Thread, c []Value) (Value, *Object) {
					buf = append(buf, c[1])
					return void, nil
				})
				if _, exc := t.vcall(f, "accept", "("+objD+objD+")V", b[1], Ref(sink)); exc != nil {
					return Value{}, exc
				}
				return t.sliceSource(to, buf), nil
			})
			return t.vcall(a[0].R, flat, "(Ljava/util/function/Function;)"+S, Ref(fn))
		}))
	}
}

// charsNat is CharSequence.chars, or codePoints if points.
func charsNat(points bool) Native {
	return Native(func(t *Thread, a []Value) (Value, *Object) {
		o := a[0].R
		return t.source('I', func(t *Thread) (pull, *Object) {
			cs, exc := t.charSeq(o)
			if exc != nil {
				return nil, exc
			}
			i := 0
			return func(t *Thread) (Value, bool, *Object) {
				if i >= len(cs) {
					return Value{}, false, nil
				}
				c := rune(cs[i])
				i++
				if points && utf16IsHigh(c) && i < len(cs) && cs[i] >= 0xDC00 && cs[i] <= 0xDFFF {
					c = (c-0xD800)<<10 + rune(cs[i]) - 0xDC00 + 0x10000
					i++
				}
				return Int(int32(c)), true, nil
			}, nil
		}, nil), nil
	})
}
