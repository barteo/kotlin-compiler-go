package vm

import (
	"math"
	"slices"
	"strings"
)

// This file has java.util.stream's Stream, IntStream, LongStream and
// DoubleStream. One engine serves the four: a stream is a Go object whose
// payload is a stage, and a stage opens, when its terminal operation
// starts, into a pull function that returns the next element. Each
// intermediate operation wraps its parent's pull function, so streams are
// lazy and short-circuit as the JDK's are. Elements are Values of the
// stage's kind: 'L' (references), 'I', 'J' or 'D'. Parallel streams run
// sequentially, which the specification allows.

// pull returns a stream's next element, or false at its end.
type pull func(t *Thread) (Value, bool, *Object)

// pipeState is what a pipeline's stages share.
type pipeState struct {
	onClose  []*Object
	closed   bool
	parallel bool
	// cleanup runs when a terminal operation ends: flatMap closes the
	// inner stream it stopped in.
	cleanup []func(t *Thread) *Object
}

// stage is a stream object's payload.
type stage struct {
	k      byte
	sh     *pipeState
	linked bool
	open   func(t *Thread) (pull, *Object)
	// size, if not nil, counts the stage's elements without traversing
	// them, as the JDK's count() does for a SIZED pipeline.
	size  func(t *Thread) (int64, *Object)
	chars int32
}

// kinfo is what a stream kind's interfaces are called.
type kinfo struct {
	k      byte
	d      string // the element's descriptor
	X      string // "Int", "Long", "Double" or ""
	stream string // the stream interface
	pipe   string // its Go class
	opt    string // its Optional
	pred   string
	unop   string
	binop  string
	cons   string
	sup    string
	fn     string // to Object
	stats  string
	iter   string // the iterator interface
	spl    string // the spliterator interface
	arr    string // the array descriptor
}

const (
	streamPkg = "java/util/stream/"
	objD      = "Ljava/lang/Object;"
)

// kinds are the stream kinds' names, set before any init function runs.
var kinds = makeKinds()

func makeKinds() map[byte]*kinfo {
	kinds := map[byte]*kinfo{}
	kinds['L'] = &kinfo{k: 'L', d: objD, stream: streamPkg + "Stream", pipe: streamPkg + "ReferencePipeline",
		opt: "java/util/Optional", pred: fnPkg + "Predicate", unop: fnPkg + "UnaryOperator", binop: fnPkg + "BinaryOperator",
		cons: fnPkg + "Consumer", sup: fnPkg + "Supplier", fn: fnPkg + "Function", iter: "java/util/Iterator",
		spl: "java/util/Spliterator", arr: "[Ljava/lang/Object;"}
	for _, k := range []byte{'I', 'J', 'D'} {
		X := kindNames[k]
		kinds[k] = &kinfo{k: k, d: string(k), X: X, stream: streamPkg + X + "Stream", pipe: streamPkg + X + "Pipeline",
			opt: "java/util/Optional" + X, pred: fnPkg + X + "Predicate", unop: fnPkg + X + "UnaryOperator",
			binop: fnPkg + X + "BinaryOperator", cons: fnPkg + X + "Consumer", sup: fnPkg + X + "Supplier",
			fn: fnPkg + X + "Function", stats: "java/util/" + X + "SummaryStatistics",
			iter: "java/util/PrimitiveIterator$Of" + X, spl: "java/util/Spliterator$Of" + X, arr: "[" + string(k)}
	}
	return kinds
}

// Spliterator characteristics.
const (
	splOrdered    = 0x10
	splDistinct   = 0x1
	splSorted     = 0x4
	splSized      = 0x40
	splNonNull    = 0x100
	splImmutable  = 0x400
	splConcurrent = 0x1000
	splSubsized   = 0x4000
)

// ---- calling the program's lambdas, by kind ----

func (t *Thread) callPred(k byte, p *Object, v Value) (bool, *Object) {
	r, exc := t.vcall(p, "test", "("+kinds[k].d+")Z", v)
	return r.Z(), exc
}

func (t *Thread) callUnop(k byte, f *Object, v Value) (Value, *Object) {
	if k == 'L' {
		return t.vcall(f, "apply", "("+objD+")"+objD, v)
	}
	return t.vcall(f, "applyAs"+kindNames[k], "("+string(k)+")"+string(k), v)
}

func (t *Thread) callBinop(k byte, f *Object, x, y Value) (Value, *Object) {
	if k == 'L' {
		return t.vcall(f, "apply", "("+objD+objD+")"+objD, x, y)
	}
	d := string(k)
	return t.vcall(f, "applyAs"+kindNames[k], "("+d+d+")"+d, x, y)
}

func (t *Thread) callCons(k byte, f *Object, v Value) *Object {
	_, exc := t.vcall(f, "accept", "("+kinds[k].d+")V", v)
	return exc
}

// callMap calls a function from kind from to kind to: Function,
// IntFunction, ToIntFunction, IntToLongFunction...
func (t *Thread) callMap(from, to byte, f *Object, v Value) (Value, *Object) {
	if to == 'L' {
		return t.vcall(f, "apply", "("+kinds[from].d+")"+objD, v)
	}
	return t.vcall(f, "applyAs"+kindNames[to], "("+kinds[from].d+")"+string(to), v)
}

// boxV returns a stream element as an object.
func (t *Thread) boxV(k byte, v Value) *Object {
	if k == 'L' {
		return v.R
	}
	return t.vm.box(v, k)
}

// unboxV returns an object as an element of a stream of kind k.
func (t *Thread) unboxV(k byte, o *Object) (Value, *Object) {
	if k == 'L' {
		return Ref(o), nil
	}
	if o == nil {
		return Value{}, t.npe("")
	}
	ok, v := unbox(o)
	return widen(v, ok, k), nil
}

// convert widens an element of kind from to kind to, as asLongStream and
// asDoubleStream do.
func convert(v Value, from, to byte) Value {
	if from == to {
		return v
	}
	return widen(v, from, to)
}

// ---- stages ----

func (t *Thread) newStage(s *stage) Value {
	return Ref(t.vm.newGo(kinds[s.k].pipe, s))
}

func stageOf(o *Object) *stage {
	s, _ := o.native.(*stage)
	return s
}

// link marks a stage as used, or throws if it is.
func (t *Thread) link(s *stage) *Object {
	if s.linked || s.sh.closed {
		return t.throwNew("java/lang/IllegalStateException", "stream has already been operated upon or closed")
	}
	s.linked = true
	return nil
}

// source returns a new stream of a new pipeline.
func (t *Thread) source(k byte, open func(t *Thread) (pull, *Object), size func(t *Thread) (int64, *Object)) Value {
	return t.newStage(&stage{k: k, sh: &pipeState{}, open: open, size: size, chars: splOrdered})
}

// fixedSize returns a size function of a known size.
func fixedSize(n int64) func(t *Thread) (int64, *Object) {
	return func(t *Thread) (int64, *Object) { return n, nil }
}

// sliceSource returns a stream over a Go slice of elements.
func (t *Thread) sliceSource(k byte, xs []Value) Value {
	return t.source(k, func(t *Thread) (pull, *Object) { return slicePull(xs), nil }, fixedSize(int64(len(xs))))
}

func slicePull(xs []Value) pull {
	i := 0
	return func(t *Thread) (Value, bool, *Object) {
		if i >= len(xs) {
			return Value{}, false, nil
		}
		i++
		return xs[i-1], true, nil
	}
}

func emptyPull(t *Thread) (Value, bool, *Object) { return Value{}, false, nil }

// derive returns a stage of kind k2 after s, whose elements wrap makes
// from s's when the pipeline opens. keepSize says whether the operation
// keeps the number of elements.
func (t *Thread) derive(s *stage, k2 byte, keepSize bool, wrap func(t *Thread, in pull) (pull, *Object)) (Value, *Object) {
	if exc := t.link(s); exc != nil {
		return Value{}, exc
	}
	n := &stage{k: k2, sh: s.sh, chars: s.chars}
	n.open = func(t *Thread) (pull, *Object) {
		in, exc := s.open(t)
		if exc != nil {
			return nil, exc
		}
		return wrap(t, in)
	}
	if keepSize {
		n.size = s.size
	}
	return t.newStage(n), nil
}

// terminal opens a stage for its terminal operation.
func (t *Thread) terminal(s *stage) (pull, *Object) {
	if exc := t.link(s); exc != nil {
		return nil, exc
	}
	return s.open(t)
}

// each runs f on a stage's elements until f says stop, then runs the
// pipeline's cleanups.
func (t *Thread) each(s *stage, f func(v Value) (stop bool, exc *Object)) *Object {
	p, exc := t.terminal(s)
	if exc == nil {
		for {
			v, ok, e := p(t)
			if e != nil || !ok {
				exc = e
				break
			}
			stop, e := f(v)
			if e != nil || stop {
				exc = e
				break
			}
		}
	}
	cl := s.sh.cleanup
	s.sh.cleanup = nil
	for _, c := range cl {
		if e := c(t); e != nil && exc == nil {
			exc = e
		}
	}
	return exc
}

// all returns a stage's elements.
func (t *Thread) all(s *stage) ([]Value, *Object) {
	var xs []Value
	exc := t.each(s, func(v Value) (bool, *Object) {
		xs = append(xs, v)
		return false, nil
	})
	return xs, exc
}

// closeStage closes a stream: its pipeline's onClose handlers run once,
// the first exception thrown after all of them, with the later ones
// suppressed in it.
func (t *Thread) closeStage(s *stage) *Object {
	s.linked = true
	if s.sh.closed {
		return nil
	}
	s.sh.closed = true
	hs := s.sh.onClose
	s.sh.onClose = nil
	return t.runAll(hs)
}

func (t *Thread) runAll(hs []*Object) *Object {
	var first *Object
	for _, h := range hs {
		_, exc := t.vcall(h, "run", "()V")
		if exc == nil {
			continue
		}
		if first == nil {
			first = exc
		} else if exc != first {
			t.vcall(first, "addSuppressed", "(Ljava/lang/Throwable;)V", Ref(exc))
		}
	}
	return first
}

// innerPull opens a stream that a flatMap's mapper returned, of any class,
// and returns its elements and how to close it.
func (t *Thread) innerPull(r *Object, k byte) (pull, func(t *Thread) *Object, *Object) {
	if s := stageOf(r); s != nil {
		p, exc := t.terminal(s)
		if exc != nil {
			return nil, nil, exc
		}
		return p, func(t *Thread) *Object {
			cl := s.sh.cleanup
			s.sh.cleanup = nil
			for _, c := range cl {
				if exc := c(t); exc != nil {
					return exc
				}
			}
			return t.closeStage(s)
		}, nil
	}
	it, exc := t.vcall(r, "iterator", "()Ljava/util/Iterator;")
	if exc != nil {
		return nil, nil, exc
	}
	return t.iterPull(it.R, k), func(t *Thread) *Object {
		_, exc := t.vcall(r, "close", "()V")
		return exc
	}, nil
}

// iterPull pulls an Iterator's elements, or a PrimitiveIterator's.
func (t *Thread) iterPull(it *Object, k byte) pull {
	return func(t *Thread) (Value, bool, *Object) {
		h, exc := t.vcall(it, "hasNext", "()Z")
		if exc != nil || !h.Z() {
			return Value{}, false, exc
		}
		if k == 'L' {
			v, exc := t.vcall(it, "next", "()"+objD)
			return v, exc == nil, exc
		}
		v, exc := t.vcall(it, "next"+kindNames[k], "()"+string(k))
		return v, exc == nil, exc
	}
}

// ---- Optionals ----

// optPrim is the payload of an OptionalInt, OptionalLong or OptionalDouble.
type optPrim struct {
	present bool
	v       Value
}

func (t *Thread) newOptional(k byte, v Value, present bool) (Value, *Object) {
	if k == 'L' {
		if present && v.R == nil {
			return Value{}, t.npe("")
		}
		o := t.vm.alloc(t.vm.mustLoad("java/util/Optional"))
		o.native = &optional{}
		if present {
			o.native = &optional{v: v.R}
		}
		return Ref(o), nil
	}
	o := t.vm.alloc(t.vm.mustLoad(kinds[k].opt))
	o.native = &optPrim{present: present, v: v}
	return Ref(o), nil
}

// ---- sorting and comparing primitives ----

func primCompare(k byte, x, y Value) int {
	switch k {
	case 'I':
		return int(cmp3(x.I() < y.I(), x.I() > y.I()))
	case 'J':
		return int(cmp3(x.J() < y.J(), x.J() > y.J()))
	}
	return javaCmp(x.D(), y.D())
}

// primKey is a primitive's identity for distinct: Double.equals's.
func primKey(k byte, v Value) uint64 {
	if k == 'D' && math.IsNaN(v.D()) {
		return 0x7ff8000000000000
	}
	if k == 'I' {
		return uint64(uint32(v.I()))
	}
	return v.N
}

// compensated is the JDK's Kahan summation of doubles (Collectors.
// sumWithCompensation and computeFinalSum).
type compensated struct{ sum, c, simple float64 }

func (s *compensated) add(v float64) {
	tmp := v - s.c
	velvel := s.sum + tmp
	s.c = (velvel - s.sum) - tmp
	s.sum = velvel
	s.simple += v
}

func (s *compensated) result() float64 {
	tmp := s.sum - s.c
	if math.IsNaN(tmp) && math.IsInf(s.simple, 0) {
		return s.simple
	}
	return tmp
}

// ---- the stream classes ----

func init() {
	for _, k := range []byte{'L', 'I', 'J', 'D'} {
		ki := kinds[k]
		defGoClass(ki.pipe, "", []string{ki.stream}, streamMethods(ki)...)
		defGoClass(ki.stream+"$GoIterator", "", []string{ki.iter}, pullIterMethods(ki)...)
		defGoClass(streamPkg+"Streams$"+ki.X+"BuilderImpl", "", []string{ki.stream + "$Builder", ki.cons}, builderMethods(ki)...)
	}
	for _, k := range []byte{'L', 'I', 'J', 'D'} {
		registerStreamStatics(kinds[k])
	}
}

// pullIter is the payload of a stream's iterator.
type pullIter struct {
	p      pull
	have   bool
	done   bool
	v      Value
	k      byte
	opened func(t *Thread) (pull, *Object)
}

func (it *pullIter) fill(t *Thread) *Object {
	if it.have || it.done {
		return nil
	}
	if it.p == nil {
		p, exc := it.opened(t)
		if exc != nil {
			return exc
		}
		it.p = p
	}
	v, ok, exc := it.p(t)
	if exc != nil {
		return exc
	}
	if !ok {
		it.done = true
		return nil
	}
	it.v, it.have = v, true
	return nil
}

func (it *pullIter) next(t *Thread) (Value, *Object) {
	if exc := it.fill(t); exc != nil {
		return Value{}, exc
	}
	if !it.have {
		return Value{}, t.nsee("")
	}
	it.have = false
	return it.v, nil
}

func (t *Thread) newPullIter(k byte, open func(t *Thread) (pull, *Object)) *Object {
	return t.vm.newGo(kinds[k].stream+"$GoIterator", &pullIter{k: k, opened: open})
}

func pullIterMethods(ki *kinfo) []any {
	k := ki.k
	pi := func(a []Value) *pullIter { return a[0].R.native.(*pullIter) }
	ms := []any{
		"hasNext()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			it := pi(a)
			if exc := it.fill(t); exc != nil {
				return Value{}, exc
			}
			return Bool(it.have), nil
		}),
	}
	if k == 'L' {
		return append(ms, "next()"+objD, nat(func(t *Thread, a []Value) (Value, *Object) { return pi(a).next(t) }))
	}
	return append(ms,
		"next"+ki.X+"()"+ki.d, nat(func(t *Thread, a []Value) (Value, *Object) { return pi(a).next(t) }),
		"next()"+objD, nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := pi(a).next(t)
			return Ref(t.boxV(k, v)), exc
		}),
	)
}

// builder is a Stream.Builder's payload.
type builder struct {
	xs    []Value
	built bool
}

func builderMethods(ki *kinfo) []any {
	k := ki.k
	add := func(t *Thread, a []Value) *Object {
		b := a[0].R.native.(*builder)
		if b.built {
			return t.throwNew("java/lang/IllegalStateException", "")
		}
		b.xs = append(b.xs, a[1])
		return nil
	}
	return []any{
		"accept(" + ki.d + ")V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, add(t, a) }),
		"add(" + ki.d + ")L" + ki.stream + "$Builder;", nat(func(t *Thread, a []Value) (Value, *Object) { return a[0], add(t, a) }),
		"build()L" + ki.stream + ";", nat(func(t *Thread, a []Value) (Value, *Object) {
			b := a[0].R.native.(*builder)
			if b.built {
				return Value{}, t.throwNew("java/lang/IllegalStateException", "")
			}
			b.built = true
			return t.sliceSource(k, b.xs), nil
		}),
	}
}

// streamMethods returns the natives of a stream kind's Go class.
func streamMethods(ki *kinfo) []any {
	k := ki.k
	d := ki.d
	S := "L" + ki.stream + ";"
	st := func(a []Value) *stage { return a[0].R.native.(*stage) }
	nn := func(t *Thread, o *Object) *Object {
		if o == nil {
			return t.npe("")
		}
		return nil
	}
	var ms []any
	add := func(kv ...any) { ms = append(ms, kv...) }

	// BaseStream.
	add(
		"iterator()L"+ki.iter+";", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := st(a)
			if exc := t.link(s); exc != nil {
				return Value{}, exc
			}
			return Ref(t.newPullIter(k, s.open)), nil
		}),
		"spliterator()L"+ki.spl+";", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := st(a)
			if exc := t.link(s); exc != nil {
				return Value{}, exc
			}
			sp := &goSpl{k: k, open: s.open, est: -1, chars: s.chars &^ (splSized | splSubsized)}
			if s.size != nil {
				n, exc := s.size(t)
				if exc != nil {
					return Value{}, exc
				}
				sp.est, sp.chars = n, sp.chars|splSized|splSubsized
			}
			return Ref(t.newGoSpl(sp)), nil
		}),
		"isParallel()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(st(a).sh.parallel), nil }),
		"sequential()"+S, nat(func(t *Thread, a []Value) (Value, *Object) {
			st(a).sh.parallel = false
			return a[0], nil
		}),
		"parallel()"+S, nat(func(t *Thread, a []Value) (Value, *Object) {
			st(a).sh.parallel = true
			return a[0], nil
		}),
		"unordered()"+S, nat(func(t *Thread, a []Value) (Value, *Object) {
			s := st(a)
			if s.linked || s.sh.closed {
				return Value{}, t.link(s)
			}
			return a[0], nil
		}),
		"onClose(Ljava/lang/Runnable;)"+S, nat(func(t *Thread, a []Value) (Value, *Object) {
			s := st(a)
			if exc := nn(t, a[1].R); exc != nil {
				return Value{}, exc
			}
			if s.linked || s.sh.closed {
				return Value{}, t.link(s)
			}
			s.sh.onClose = append(s.sh.onClose, a[1].R)
			return a[0], nil
		}),
		"close()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, t.closeStage(st(a)) }),
	)

	// BaseStream's erased descriptors, which calls through BaseStream use.
	for i, n := 0, len(ms); i < n; i += 2 {
		key := ms[i].(string)
		var alias string
		switch {
		case strings.HasSuffix(key, ")"+S):
			alias = strings.TrimSuffix(key, S) + "Ljava/util/stream/BaseStream;"
		case strings.HasPrefix(key, "iterator()") && k != 'L':
			alias = "iterator()Ljava/util/Iterator;"
		case strings.HasPrefix(key, "spliterator()") && k != 'L':
			alias = "spliterator()Ljava/util/Spliterator;"
		default:
			continue
		}
		ms = append(ms, alias, ms[i+1])
	}

	// Intermediate operations.
	add(
		"filter(L"+ki.pred+";)"+S, nat(func(t *Thread, a []Value) (Value, *Object) {
			f := a[1].R
			if exc := nn(t, f); exc != nil {
				return Value{}, exc
			}
			return t.derive(st(a), k, false, func(t *Thread, in pull) (pull, *Object) {
				return func(t *Thread) (Value, bool, *Object) {
					for {
						v, ok, exc := in(t)
						if exc != nil || !ok {
							return v, ok, exc
						}
						r, exc := t.callPred(k, f, v)
						if exc != nil {
							return Value{}, false, exc
						}
						if r {
							return v, true, nil
						}
					}
				}, nil
			})
		}),
		"peek(L"+ki.cons+";)"+S, nat(func(t *Thread, a []Value) (Value, *Object) {
			f := a[1].R
			if exc := nn(t, f); exc != nil {
				return Value{}, exc
			}
			return t.derive(st(a), k, true, func(t *Thread, in pull) (pull, *Object) {
				return func(t *Thread) (Value, bool, *Object) {
					v, ok, exc := in(t)
					if exc != nil || !ok {
						return v, ok, exc
					}
					return v, true, t.callCons(k, f, v)
				}, nil
			})
		}),
		"limit(J)"+S, nat(func(t *Thread, a []Value) (Value, *Object) {
			n := a[1].J()
			if n < 0 {
				return Value{}, t.throwNew("java/lang/IllegalArgumentException", itoa(n))
			}
			return t.derive(st(a), k, false, func(t *Thread, in pull) (pull, *Object) {
				var i int64
				return func(t *Thread) (Value, bool, *Object) {
					if i >= n {
						return Value{}, false, nil
					}
					i++
					return in(t)
				}, nil
			})
		}),
		"skip(J)"+S, nat(func(t *Thread, a []Value) (Value, *Object) {
			n := a[1].J()
			if n < 0 {
				return Value{}, t.throwNew("java/lang/IllegalArgumentException", itoa(n))
			}
			return t.derive(st(a), k, false, func(t *Thread, in pull) (pull, *Object) {
				skipped := false
				return func(t *Thread) (Value, bool, *Object) {
					for !skipped {
						for i := int64(0); i < n; i++ {
							if _, ok, exc := in(t); exc != nil || !ok {
								skipped = true
								return Value{}, false, exc
							}
						}
						skipped = true
					}
					return in(t)
				}, nil
			})
		}),
		"distinct()"+S, nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.derive(st(a), k, false, func(t *Thread, in pull) (pull, *Object) {
				seen := newHashMap(-1, 0.75, false)
				prims := map[uint64]bool{}
				return func(t *Thread) (Value, bool, *Object) {
					for {
						v, ok, exc := in(t)
						if exc != nil || !ok {
							return v, ok, exc
						}
						if k != 'L' {
							key := primKey(k, v)
							if !prims[key] {
								prims[key] = true
								return v, true, nil
							}
							continue
						}
						_, had, exc := t.mapPut(seen, v.R, v.R, true)
						if exc != nil {
							return Value{}, false, exc
						}
						if !had {
							return v, true, nil
						}
					}
				}, nil
			})
		}),
		"takeWhile(L"+ki.pred+";)"+S, nat(func(t *Thread, a []Value) (Value, *Object) {
			f := a[1].R
			if exc := nn(t, f); exc != nil {
				return Value{}, exc
			}
			return t.derive(st(a), k, false, func(t *Thread, in pull) (pull, *Object) {
				done := false
				return func(t *Thread) (Value, bool, *Object) {
					if done {
						return Value{}, false, nil
					}
					v, ok, exc := in(t)
					if exc != nil || !ok {
						return v, ok, exc
					}
					r, exc := t.callPred(k, f, v)
					if exc != nil {
						return Value{}, false, exc
					}
					if !r {
						done = true
						return Value{}, false, nil
					}
					return v, true, nil
				}, nil
			})
		}),
		"dropWhile(L"+ki.pred+";)"+S, nat(func(t *Thread, a []Value) (Value, *Object) {
			f := a[1].R
			if exc := nn(t, f); exc != nil {
				return Value{}, exc
			}
			return t.derive(st(a), k, false, func(t *Thread, in pull) (pull, *Object) {
				dropping := true
				return func(t *Thread) (Value, bool, *Object) {
					for {
						v, ok, exc := in(t)
						if exc != nil || !ok || !dropping {
							return v, ok, exc
						}
						r, exc := t.callPred(k, f, v)
						if exc != nil {
							return Value{}, false, exc
						}
						if !r {
							dropping = false
							return v, true, nil
						}
					}
				}, nil
			})
		}),
	)
	sortNat := func(cmpArg bool) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			var c *Object
			if cmpArg {
				c = a[1].R
			}
			return t.derive(st(a), k, true, func(t *Thread, in pull) (pull, *Object) {
				var out pull
				return func(t *Thread) (Value, bool, *Object) {
					if out == nil {
						var xs []Value
						for {
							v, ok, exc := in(t)
							if exc != nil {
								return Value{}, false, exc
							}
							if !ok {
								break
							}
							xs = append(xs, v)
						}
						if k == 'L' {
							os := make([]*Object, len(xs))
							for i, v := range xs {
								os[i] = v.R
							}
							if exc := t.sortObjects(os, t.comparator(c)); exc != nil {
								return Value{}, false, exc
							}
							for i, o := range os {
								xs[i] = Ref(o)
							}
						} else {
							slices.SortStableFunc(xs, func(x, y Value) int { return primCompare(k, x, y) })
						}
						out = slicePull(xs)
					}
					return out(t)
				}, nil
			})
		})
	}
	add("sorted()"+S, sortNat(false))
	if k == 'L' {
		add("sorted(Ljava/util/Comparator;)"+S, sortNat(true))
	}

	// Maps to each kind.
	mapTo := func(to byte) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			f := a[1].R
			if exc := nn(t, f); exc != nil {
				return Value{}, exc
			}
			return t.derive(st(a), to, true, func(t *Thread, in pull) (pull, *Object) {
				return func(t *Thread) (Value, bool, *Object) {
					v, ok, exc := in(t)
					if exc != nil || !ok {
						return v, ok, exc
					}
					r, exc := t.callMap(k, to, f, v)
					return r, exc == nil, exc
				}, nil
			})
		})
	}
	flatTo := func(to byte) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			f := a[1].R
			if exc := nn(t, f); exc != nil {
				return Value{}, exc
			}
			s := st(a)
			return t.derive(s, to, false, func(t *Thread, in pull) (pull, *Object) {
				var cur pull
				var closeCur func(t *Thread) *Object
				s.sh.cleanup = append(s.sh.cleanup, func(t *Thread) *Object {
					if closeCur != nil {
						c := closeCur
						closeCur = nil
						return c(t)
					}
					return nil
				})
				return func(t *Thread) (Value, bool, *Object) {
					for {
						if cur != nil {
							v, ok, exc := cur(t)
							if exc != nil || ok {
								return v, ok, exc
							}
							cur = nil
							c := closeCur
							closeCur = nil
							if exc := c(t); exc != nil {
								return Value{}, false, exc
							}
						}
						v, ok, exc := in(t)
						if exc != nil || !ok {
							return v, ok, exc
						}
						r, exc := t.callMap(k, 'L', f, v)
						if exc != nil {
							return Value{}, false, exc
						}
						if r.R == nil {
							continue
						}
						p, c, exc := t.innerPull(r.R, to)
						if exc != nil {
							return Value{}, false, exc
						}
						cur, closeCur = p, c
					}
				}, nil
			})
		})
	}
	// mapMulti's BiConsumer gets a consumer that buffers what it is given.
	multiTo := func(to byte) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			f := a[1].R
			if exc := nn(t, f); exc != nil {
				return Value{}, exc
			}
			return t.derive(st(a), to, false, func(t *Thread, in pull) (pull, *Object) {
				var buf []Value
				sink := t.mkFn(kinds[to].cons, func(t *Thread, b []Value) (Value, *Object) {
					buf = append(buf, b[1])
					return void, nil
				})
				return func(t *Thread) (Value, bool, *Object) {
					for len(buf) == 0 {
						v, ok, exc := in(t)
						if exc != nil || !ok {
							return v, ok, exc
						}
						if k == 'L' {
							_, exc = t.vcall(f, "accept", "("+objD+objD+")V", v, Ref(sink))
						} else {
							_, exc = t.vcall(f, "accept", "("+d+"L"+kinds[to].cons+";)V", v, Ref(sink))
						}
						if exc != nil {
							return Value{}, false, exc
						}
					}
					v := buf[0]
					buf = buf[1:]
					return v, true, nil
				}, nil
			})
		})
	}
	if k == 'L' {
		add(
			"map(Ljava/util/function/Function;)"+S, mapTo('L'),
			"mapToInt(Ljava/util/function/ToIntFunction;)Ljava/util/stream/IntStream;", mapTo('I'),
			"mapToLong(Ljava/util/function/ToLongFunction;)Ljava/util/stream/LongStream;", mapTo('J'),
			"mapToDouble(Ljava/util/function/ToDoubleFunction;)Ljava/util/stream/DoubleStream;", mapTo('D'),
			"flatMap(Ljava/util/function/Function;)"+S, flatTo('L'),
			"flatMapToInt(Ljava/util/function/Function;)Ljava/util/stream/IntStream;", flatTo('I'),
			"flatMapToLong(Ljava/util/function/Function;)Ljava/util/stream/LongStream;", flatTo('J'),
			"flatMapToDouble(Ljava/util/function/Function;)Ljava/util/stream/DoubleStream;", flatTo('D'),
			"mapMulti(Ljava/util/function/BiConsumer;)"+S, multiTo('L'),
			"mapMultiToInt(Ljava/util/function/BiConsumer;)Ljava/util/stream/IntStream;", multiTo('I'),
			"mapMultiToLong(Ljava/util/function/BiConsumer;)Ljava/util/stream/LongStream;", multiTo('J'),
			"mapMultiToDouble(Ljava/util/function/BiConsumer;)Ljava/util/stream/DoubleStream;", multiTo('D'),
		)
	} else {
		add(
			"map(L"+ki.unop+";)"+S, mapTo(k),
			"mapToObj(L"+ki.fn+";)Ljava/util/stream/Stream;", mapTo('L'),
			"flatMap(L"+ki.fn+";)"+S, flatTo(k),
			"mapMulti(L"+ki.stream+"$"+ki.X+"MapMultiConsumer;)"+S, multiTo(k),
			"boxed()Ljava/util/stream/Stream;", nat(func(t *Thread, a []Value) (Value, *Object) {
				return t.derive(st(a), 'L', true, func(t *Thread, in pull) (pull, *Object) {
					return func(t *Thread) (Value, bool, *Object) {
						v, ok, exc := in(t)
						if exc != nil || !ok {
							return v, ok, exc
						}
						return Ref(t.boxV(k, v)), true, nil
					}, nil
				})
			}),
		)
		for _, to := range []byte{'I', 'J', 'D'} {
			if to == k {
				continue
			}
			to := to
			fname := fnPkg + ki.X + "To" + kindNames[to] + "Function"
			add("mapTo"+kindNames[to]+"(L"+fname+";)L"+kinds[to].stream+";", mapTo(to))
			if to == 'J' && k == 'I' || to == 'D' {
				add("as"+kindNames[to]+"Stream()L"+kinds[to].stream+";", nat(func(t *Thread, a []Value) (Value, *Object) {
					return t.derive(st(a), to, true, func(t *Thread, in pull) (pull, *Object) {
						return func(t *Thread) (Value, bool, *Object) {
							v, ok, exc := in(t)
							return convert(v, k, to), ok, exc
						}, nil
					})
				}))
			}
		}
	}

	// Terminal operations.
	forEach := nat(func(t *Thread, a []Value) (Value, *Object) {
		f := a[1].R
		if exc := nn(t, f); exc != nil {
			return Value{}, exc
		}
		return void, t.each(st(a), func(v Value) (bool, *Object) { return false, t.callCons(k, f, v) })
	})
	add(
		"forEach(L"+ki.cons+";)V", forEach,
		"forEachOrdered(L"+ki.cons+";)V", forEach,
		"count()J", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := st(a)
			if s.size != nil {
				if exc := t.link(s); exc != nil {
					return Value{}, exc
				}
				n, exc := s.size(t)
				return Long(n), exc
			}
			var n int64
			exc := t.each(s, func(Value) (bool, *Object) {
				n++
				return false, nil
			})
			return Long(n), exc
		}),
	)
	match := func(want, stopOn bool) Native {
		// anyMatch stops on true and answers true; allMatch stops on false
		// and answers false; noneMatch stops on true and answers false.
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			f := a[1].R
			if exc := nn(t, f); exc != nil {
				return Value{}, exc
			}
			r := !want
			exc := t.each(st(a), func(v Value) (bool, *Object) {
				b, exc := t.callPred(k, f, v)
				if exc != nil {
					return true, exc
				}
				if b == stopOn {
					r = want
					return true, nil
				}
				return false, nil
			})
			return Bool(r), exc
		})
	}
	find := nat(func(t *Thread, a []Value) (Value, *Object) {
		var r Value
		found := false
		exc := t.each(st(a), func(v Value) (bool, *Object) {
			r, found = v, true
			return true, nil
		})
		if exc != nil {
			return Value{}, exc
		}
		return t.newOptional(k, r, found)
	})
	add(
		"anyMatch(L"+ki.pred+";)Z", match(true, true),
		"allMatch(L"+ki.pred+";)Z", match(false, false),
		"noneMatch(L"+ki.pred+";)Z", match(false, true),
		"findFirst()L"+ki.opt+";", find,
		"findAny()L"+ki.opt+";", find,
	)
	add(
		"reduce("+d+"L"+ki.binop+";)"+d, nat(func(t *Thread, a []Value) (Value, *Object) {
			acc, f := a[1], a[2].R
			if exc := nn(t, f); exc != nil {
				return Value{}, exc
			}
			exc := t.each(st(a), func(v Value) (bool, *Object) {
				r, exc := t.callBinop(k, f, acc, v)
				acc = r
				return false, exc
			})
			return acc, exc
		}),
		"reduce(L"+ki.binop+";)L"+ki.opt+";", nat(func(t *Thread, a []Value) (Value, *Object) {
			f := a[1].R
			if exc := nn(t, f); exc != nil {
				return Value{}, exc
			}
			var acc Value
			found := false
			exc := t.each(st(a), func(v Value) (bool, *Object) {
				if !found {
					acc, found = v, true
					return false, nil
				}
				r, exc := t.callBinop(k, f, acc, v)
				acc = r
				return false, exc
			})
			if exc != nil {
				return Value{}, exc
			}
			return t.newOptional(k, acc, found)
		}),
	)
	collect3 := nat(func(t *Thread, a []Value) (Value, *Object) {
		sup, acc := a[1].R, a[2].R
		if exc := nn(t, sup); exc != nil {
			return Value{}, exc
		}
		if exc := nn(t, acc); exc != nil {
			return Value{}, exc
		}
		if exc := nn(t, a[3].R); exc != nil {
			return Value{}, exc
		}
		c, exc := t.vcall(sup, "get", "()"+objD)
		if exc != nil {
			return Value{}, exc
		}
		exc = t.each(st(a), func(v Value) (bool, *Object) {
			_, exc := t.vcall(acc, "accept", "("+objD+d+")V", c, v)
			return false, exc
		})
		return c, exc
	})
	if k == 'L' {
		add(
			"reduce("+objD+"Ljava/util/function/BiFunction;Ljava/util/function/BinaryOperator;)"+objD, nat(func(t *Thread, a []Value) (Value, *Object) {
				acc, f := a[1], a[2].R
				if exc := nn(t, f); exc != nil {
					return Value{}, exc
				}
				if exc := nn(t, a[3].R); exc != nil {
					return Value{}, exc
				}
				exc := t.each(st(a), func(v Value) (bool, *Object) {
					r, exc := t.vcall(f, "apply", "("+objD+objD+")"+objD, acc, v)
					acc = r
					return false, exc
				})
				return acc, exc
			}),
			"collect(Ljava/util/function/Supplier;Ljava/util/function/BiConsumer;Ljava/util/function/BiConsumer;)"+objD, collect3,
			"collect(Ljava/util/stream/Collector;)"+objD, nat(func(t *Thread, a []Value) (Value, *Object) {
				if exc := nn(t, a[1].R); exc != nil {
					return Value{}, exc
				}
				return t.collect(st(a), a[1].R)
			}),
			"toArray()[Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) {
				xs, exc := t.all(st(a))
				if exc != nil {
					return Value{}, exc
				}
				os := make([]*Object, len(xs))
				for i, v := range xs {
					os[i] = v.R
				}
				return Ref(t.vm.NewObjectArray("java/lang/Object", os)), nil
			}),
			"toArray(Ljava/util/function/IntFunction;)[Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) {
				g := a[1].R
				if exc := nn(t, g); exc != nil {
					return Value{}, exc
				}
				xs, exc := t.all(st(a))
				if exc != nil {
					return Value{}, exc
				}
				arr, exc := t.vcall(g, "apply", "(I)"+objD, Int(int32(len(xs))))
				if exc != nil {
					return Value{}, exc
				}
				os, ok := arr.R.native.([]*Object)
				if !ok {
					return Value{}, t.npe("")
				}
				if len(os) != len(xs) {
					return Value{}, t.throwNew("java/lang/IllegalStateException", "Begin size "+itoa(len(xs))+" is not equal to fixed size "+itoa(len(os)))
				}
				for i, v := range xs {
					if v.R != nil && !v.R.class.SubclassOf(arr.R.class.Elem) {
						return Value{}, t.throwNew("java/lang/ArrayStoreException", v.R.class.JavaName())
					}
					os[i] = v.R
				}
				return arr, nil
			}),
			"toList()Ljava/util/List;", nat(func(t *Thread, a []Value) (Value, *Object) {
				xs, exc := t.all(st(a))
				if exc != nil {
					return Value{}, exc
				}
				os := make([]*Object, len(xs))
				for i, v := range xs {
					os[i] = v.R
				}
				return Ref(t.newFixedList(os, true)), nil
			}),
		)
		minMax := func(sign int32) Native {
			return nat(func(t *Thread, a []Value) (Value, *Object) {
				c := a[1].R
				if exc := nn(t, c); exc != nil {
					return Value{}, exc
				}
				var best *Object
				found := false
				exc := t.each(st(a), func(v Value) (bool, *Object) {
					if !found {
						best, found = v.R, true
						return false, nil
					}
					r, exc := t.vcall(c, "compare", "("+objD+objD+")I", Ref(best), v)
					if exc != nil {
						return true, exc
					}
					if r.I()*sign > 0 {
						best = v.R
					}
					return false, nil
				})
				if exc != nil {
					return Value{}, exc
				}
				return t.newOptional('L', Ref(best), found)
			})
		}
		// min keeps the first of equal elements, max the last, as
		// BinaryOperator.minBy and maxBy do.
		add(
			"min(Ljava/util/Comparator;)Ljava/util/Optional;", minMax(1),
			"max(Ljava/util/Comparator;)Ljava/util/Optional;", nat(func(t *Thread, a []Value) (Value, *Object) {
				c := a[1].R
				if exc := nn(t, c); exc != nil {
					return Value{}, exc
				}
				var best *Object
				found := false
				exc := t.each(st(a), func(v Value) (bool, *Object) {
					if !found {
						best, found = v.R, true
						return false, nil
					}
					r, exc := t.vcall(c, "compare", "("+objD+objD+")I", Ref(best), v)
					if exc != nil {
						return true, exc
					}
					if r.I() < 0 {
						best = v.R
					}
					return false, nil
				})
				if exc != nil {
					return Value{}, exc
				}
				return t.newOptional('L', Ref(best), found)
			}),
		)
		return ms
	}

	// Primitive terminal operations.
	add(
		"collect(Ljava/util/function/Supplier;L"+fnPkg+"Obj"+ki.X+"Consumer;Ljava/util/function/BiConsumer;)"+objD, collect3,
		"toArray()"+ki.arr, nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := t.all(st(a))
			if exc != nil {
				return Value{}, exc
			}
			arr := t.vm.newPrimArray(k, len(xs))
			switch p := arr.native.(type) {
			case []int32:
				for i, v := range xs {
					p[i] = v.I()
				}
			case []int64:
				for i, v := range xs {
					p[i] = v.J()
				}
			case []float64:
				for i, v := range xs {
					p[i] = v.D()
				}
			}
			return Ref(arr), nil
		}),
		"sum()"+d, nat(func(t *Thread, a []Value) (Value, *Object) {
			var si int32
			var sj int64
			var sd compensated
			exc := t.each(st(a), func(v Value) (bool, *Object) {
				si += v.I()
				sj += v.J()
				if k == 'D' {
					sd.add(v.D())
				}
				return false, nil
			})
			switch k {
			case 'I':
				return Int(si), exc
			case 'J':
				return Long(sj), exc
			}
			return Double(sd.result()), exc
		}),
		"average()Ljava/util/OptionalDouble;", nat(func(t *Thread, a []Value) (Value, *Object) {
			var n, sum int64
			var sd compensated
			exc := t.each(st(a), func(v Value) (bool, *Object) {
				n++
				switch k {
				case 'I':
					sum += int64(v.I())
				case 'J':
					sum += v.J()
				default:
					sd.add(v.D())
				}
				return false, nil
			})
			if exc != nil {
				return Value{}, exc
			}
			if n == 0 {
				return t.newOptional('D', Value{}, false)
			}
			if k == 'D' {
				return t.newOptional('D', Double(sd.result()/float64(n)), true)
			}
			return t.newOptional('D', Double(float64(sum)/float64(n)), true)
		}),
		"summaryStatistics()L"+ki.stats+";", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := newStats(k)
			exc := t.each(st(a), func(v Value) (bool, *Object) {
				s.accept(v)
				return false, nil
			})
			if exc != nil {
				return Value{}, exc
			}
			return Ref(t.newStatsObject(s)), nil
		}),
	)
	minMax := func(max bool) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			var best Value
			found := false
			exc := t.each(st(a), func(v Value) (bool, *Object) {
				if !found {
					best, found = v, true
					return false, nil
				}
				switch k {
				case 'D':
					if max {
						best = Double(javaMax(best.D(), v.D()))
					} else {
						best = Double(javaMin(best.D(), v.D()))
					}
				default:
					c := primCompare(k, v, best)
					if max && c > 0 || !max && c < 0 {
						best = v
					}
				}
				return false, nil
			})
			if exc != nil {
				return Value{}, exc
			}
			return t.newOptional(k, best, found)
		})
	}
	add(
		"min()L"+ki.opt+";", minMax(false),
		"max()L"+ki.opt+";", minMax(true),
	)
	return ms
}

// registerStreamStatics registers a stream interface's static and default
// methods.
func registerStreamStatics(ki *kinfo) {
	k := ki.k
	d := ki.d
	S := "L" + ki.stream + ";"
	nn := func(t *Thread, o *Object) *Object {
		if o == nil {
			return t.npe("")
		}
		return nil
	}
	var ms []any
	add := func(kv ...any) { ms = append(ms, kv...) }
	add(
		"builder()L"+ki.stream+"$Builder;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.newGo(streamPkg+"Streams$"+ki.X+"BuilderImpl", &builder{})), nil
		}),
		"empty()"+S, nat(func(t *Thread, a []Value) (Value, *Object) { return t.sliceSource(k, nil), nil }),
		"of("+d+")"+S, nat(func(t *Thread, a []Value) (Value, *Object) { return t.sliceSource(k, []Value{a[0]}), nil }),
		"of(["+d+")"+S, nat(func(t *Thread, a []Value) (Value, *Object) {
			if exc := nn(t, a[0].R); exc != nil {
				return Value{}, exc
			}
			return t.arraySource(a[0].R, 0, -1)
		}),
		"iterate("+d+"L"+ki.unop+";)"+S, nat(func(t *Thread, a []Value) (Value, *Object) {
			seed, f := a[0], a[1].R
			if exc := nn(t, f); exc != nil {
				return Value{}, exc
			}
			return t.source(k, func(t *Thread) (pull, *Object) {
				started := false
				var prev Value
				return func(t *Thread) (Value, bool, *Object) {
					if !started {
						started, prev = true, seed
						return prev, true, nil
					}
					v, exc := t.callUnop(k, f, prev)
					prev = v
					return v, exc == nil, exc
				}, nil
			}, nil), nil
		}),
		"iterate("+d+"L"+ki.pred+";L"+ki.unop+";)"+S, nat(func(t *Thread, a []Value) (Value, *Object) {
			seed, has, f := a[0], a[1].R, a[2].R
			if exc := nn(t, has); exc != nil {
				return Value{}, exc
			}
			if exc := nn(t, f); exc != nil {
				return Value{}, exc
			}
			return t.source(k, func(t *Thread) (pull, *Object) {
				started, finished := false, false
				var prev Value
				return func(t *Thread) (Value, bool, *Object) {
					if finished {
						return Value{}, false, nil
					}
					v := seed
					if started {
						var exc *Object
						if v, exc = t.callUnop(k, f, prev); exc != nil {
							return Value{}, false, exc
						}
					}
					started = true
					ok, exc := t.callPred(k, has, v)
					if exc != nil {
						return Value{}, false, exc
					}
					if !ok {
						finished, prev = true, Value{}
						return Value{}, false, nil
					}
					prev = v
					return v, true, nil
				}, nil
			}, nil), nil
		}),
		"generate(L"+ki.sup+";)"+S, nat(func(t *Thread, a []Value) (Value, *Object) {
			f := a[0].R
			if exc := nn(t, f); exc != nil {
				return Value{}, exc
			}
			get := "get"
			if k != 'L' {
				get = "getAs" + ki.X
			}
			s := t.source(k, func(t *Thread) (pull, *Object) {
				return func(t *Thread) (Value, bool, *Object) {
					v, exc := t.vcall(f, get, "()"+d)
					return v, exc == nil, exc
				}, nil
			}, nil)
			stageOf(s.R).chars = 0
			return s, nil
		}),
		"concat("+S+S+")"+S, nat(func(t *Thread, a []Value) (Value, *Object) {
			x, y := a[0].R, a[1].R
			if exc := nn(t, x); exc != nil {
				return Value{}, exc
			}
			if exc := nn(t, y); exc != nil {
				return Value{}, exc
			}
			px, cx, exc := t.innerPull(x, k)
			if exc != nil {
				return Value{}, exc
			}
			py, cy, exc := t.innerPull(y, k)
			if exc != nil {
				return Value{}, exc
			}
			sh := &pipeState{}
			if sx := stageOf(x); sx != nil {
				sh.parallel = sx.sh.parallel
			}
			if sy := stageOf(y); sy != nil {
				sh.parallel = sh.parallel || sy.sh.parallel
			}
			// Closing the result closes both, as Streams.composedClose does.
			sh.onClose = []*Object{t.mkFn("java/lang/Runnable", func(t *Thread, b []Value) (Value, *Object) {
				e1 := cx(t)
				e2 := cy(t)
				if e1 == nil {
					return void, e2
				}
				if e2 != nil && e2 != e1 {
					t.vcall(e1, "addSuppressed", "(Ljava/lang/Throwable;)V", Ref(e2))
				}
				return void, e1
			})}
			n := &stage{k: k, sh: sh, chars: splOrdered}
			n.open = func(t *Thread) (pull, *Object) {
				first := true
				return func(t *Thread) (Value, bool, *Object) {
					if first {
						v, ok, exc := px(t)
						if exc != nil || ok {
							return v, ok, exc
						}
						first = false
					}
					return py(t)
				}, nil
			}
			return t.newStage(n), nil
		}),
	)
	if k == 'L' {
		add(
			"ofNullable("+objD+")"+S, nat(func(t *Thread, a []Value) (Value, *Object) {
				if a[0].R == nil {
					return t.sliceSource(k, nil), nil
				}
				return t.sliceSource(k, []Value{a[0]}), nil
			}),
			"toList()Ljava/util/List;", nat(func(t *Thread, a []Value) (Value, *Object) {
				arr, exc := t.vcall(a[0].R, "toArray", "()[Ljava/lang/Object;")
				if exc != nil {
					return Value{}, exc
				}
				os := arr.R.native.([]*Object)
				return Ref(t.newFixedList(append([]*Object(nil), os...), true)), nil
			}),
		)
		// The defaults for a program's own Stream: built on its other
		// methods, as the JDK's are.
		add(
			"takeWhile(Ljava/util/function/Predicate;)"+S, defaultViaIterator(k, "takeWhile"),
			"dropWhile(Ljava/util/function/Predicate;)"+S, defaultViaIterator(k, "dropWhile"),
		)
	}
	if k == 'I' || k == 'J' {
		rng := func(closed bool) Native {
			return nat(func(t *Thread, a []Value) (Value, *Object) {
				var lo, hi int64
				if k == 'I' {
					lo, hi = int64(a[0].I()), int64(a[1].I())
				} else {
					lo, hi = a[0].J(), a[1].J()
				}
				if !closed {
					if lo >= hi {
						return t.sliceSource(k, nil), nil
					}
					hi--
				} else if lo > hi {
					return t.sliceSource(k, nil), nil
				}
				n := uint64(hi - lo + 1) // may overflow for a full long range
				size := int64(n)
				if n > math.MaxInt64 || n == 0 {
					size = math.MaxInt64
				}
				return t.source(k, func(t *Thread) (pull, *Object) {
					cur, done := lo, false
					return func(t *Thread) (Value, bool, *Object) {
						if done {
							return Value{}, false, nil
						}
						v := cur
						if cur == hi {
							done = true
						} else {
							cur++
						}
						if k == 'I' {
							return Int(int32(v)), true, nil
						}
						return Long(v), true, nil
					}, nil
				}, fixedSize(size)), nil
			})
		}
		add(
			"range("+d+d+")"+S, rng(false),
			"rangeClosed("+d+d+")"+S, rng(true),
		)
	}
	if k != 'L' {
		add(
			"takeWhile(L"+ki.pred+";)"+S, defaultViaIterator(k, "takeWhile"),
			"dropWhile(L"+ki.pred+";)"+S, defaultViaIterator(k, "dropWhile"),
		)
	}
	reg(ki.stream, ms...)
	reg(ki.stream+"$Builder", "add("+d+")L"+ki.stream+"$Builder;", nat(func(t *Thread, a []Value) (Value, *Object) {
		_, exc := t.vcall(a[0].R, "accept", "("+d+")V", a[1])
		return a[0], exc
	}))
	mm := "mapMulti(Ljava/util/function/BiConsumer;)" + S
	if k != 'L' {
		mm = "mapMulti(L" + ki.stream + "$" + ki.X + "MapMultiConsumer;)" + S
	}
	_ = mm
}

// defaultViaIterator is takeWhile's or dropWhile's default, for a
// program's own Stream class: over the stream's iterator.
func defaultViaIterator(k byte, op string) Native {
	return nat(func(t *Thread, a []Value) (Value, *Object) {
		src, f := a[0].R, a[1].R
		if f == nil {
			return Value{}, t.npe("")
		}
		it, exc := t.vcall(src, "iterator", "()L"+kinds[k].iter+";")
		if exc != nil {
			return Value{}, exc
		}
		in := t.iterPull(it.R, k)
		s := &stage{k: k, sh: &pipeState{onClose: []*Object{t.mkFn("java/lang/Runnable", func(t *Thread, b []Value) (Value, *Object) {
			return t.vcall(src, "close", "()V")
		})}}, chars: splOrdered}
		taking := op == "takeWhile"
		s.open = func(t *Thread) (pull, *Object) {
			state := true
			return func(t *Thread) (Value, bool, *Object) {
				for {
					if taking && !state {
						return Value{}, false, nil
					}
					v, ok, exc := in(t)
					if exc != nil || !ok {
						return v, ok, exc
					}
					if !taking && !state {
						return v, true, nil
					}
					r, exc := t.callPred(k, f, v)
					if exc != nil {
						return Value{}, false, exc
					}
					if taking {
						if r {
							return v, true, nil
						}
						state = false
						continue
					}
					if !r {
						state = false
						return v, true, nil
					}
				}
			}, nil
		}
		return t.newStage(s), nil
	})
}

// arraySource returns a stream over an array's elements from..to (to -1
// for its end), read when the stream runs, as the JDK's spliterator does.
func (t *Thread) arraySource(arr *Object, from, to int) (Value, *Object) {
	k, n := arrayKind(arr)
	if to < 0 {
		to = n
	}
	if from < 0 || to > n || from > to {
		if from > to {
			return Value{}, t.throwNew("java/lang/ArrayIndexOutOfBoundsException", "origin("+itoa(from)+") > fence("+itoa(to)+")")
		}
		bad := from
		if to > n {
			bad = to
		}
		return Value{}, t.throwNew("java/lang/ArrayIndexOutOfBoundsException", "Array index out of range: "+itoa(bad))
	}
	v := t.source(k, func(t *Thread) (pull, *Object) { return arrayPull(arr, from, to), nil }, fixedSize(int64(to-from)))
	stageOf(v.R).chars = splOrdered | splImmutable
	return v, nil
}

// arrayKind returns the stream kind of an array and its length.
func arrayKind(arr *Object) (byte, int) {
	switch p := arr.native.(type) {
	case []int32:
		return 'I', len(p)
	case []int64:
		return 'J', len(p)
	case []float64:
		return 'D', len(p)
	case []*Object:
		return 'L', len(p)
	}
	return 'L', 0
}

func arrayPull(arr *Object, from, to int) pull {
	i := from
	return func(t *Thread) (Value, bool, *Object) {
		if i >= to {
			return Value{}, false, nil
		}
		i++
		switch p := arr.native.(type) {
		case []int32:
			return Int(p[i-1]), true, nil
		case []int64:
			return Long(p[i-1]), true, nil
		case []float64:
			return Double(p[i-1]), true, nil
		case []*Object:
			return Ref(p[i-1]), true, nil
		}
		return Value{}, false, nil
	}
}
