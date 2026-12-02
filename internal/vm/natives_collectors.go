package vm

// This file has java.util.stream's Collector and Collectors. A collector
// Collectors makes is a Go object over a goCollector, which Stream.collect
// and the collectors that take a downstream run directly; a program's own
// Collector runs through its interface methods.

// goCollector is the payload of a Collector the VM makes.
type goCollector struct {
	supply     func(t *Thread) (*Object, *Object)
	accumulate func(t *Thread, acc, v *Object) *Object
	combine    func(t *Thread, a, b *Object) (*Object, *Object) // nil: unsupported
	finish     func(t *Thread, acc *Object) (*Object, *Object)  // nil: IDENTITY_FINISH
	chars      []string                                         // Characteristics' names, but IDENTITY_FINISH
	// fns are the Collector.of arguments, which its interface methods
	// return as they were given.
	fns map[string]*Object
}

const (
	collPkg      = streamPkg + "Collectors"
	collImpl     = collPkg + "$CollectorImpl"
	boxClass     = collPkg + "$Box"
	characterist = streamPkg + "Collector$Characteristics"
)

// accBox is the payload of an accumulation that is not a Java object of
// its own: a count, a sum, a partition's two containers.
type accBox struct{ v any }

func (t *Thread) newBox(v any) *Object { return t.vm.newGo(boxClass, &accBox{v}) }

func boxOf(o *Object) *accBox { return o.native.(*accBox) }

func (t *Thread) newCollector(gc *goCollector) Value { return Ref(t.vm.newGo(collImpl, gc)) }

// asGoCollector returns a Collector's functions.
func (t *Thread) asGoCollector(c *Object) (*goCollector, *Object) {
	if c == nil {
		return nil, t.npe("")
	}
	if gc, ok := c.native.(*goCollector); ok {
		return gc, nil
	}
	const fd = "Ljava/util/function/"
	sup, exc := t.vcall(c, "supplier", "()"+fd+"Supplier;")
	if exc != nil {
		return nil, exc
	}
	accf, exc := t.vcall(c, "accumulator", "()"+fd+"BiConsumer;")
	if exc != nil {
		return nil, exc
	}
	gc := &goCollector{
		supply: func(t *Thread) (*Object, *Object) {
			r, exc := t.vcall(sup.R, "get", "()"+objD)
			return r.R, exc
		},
		accumulate: func(t *Thread, acc, v *Object) *Object {
			_, exc := t.vcall(accf.R, "accept", "("+objD+objD+")V", Ref(acc), Ref(v))
			return exc
		},
	}
	identity, exc := t.collectorIdentity(c)
	if exc != nil {
		return nil, exc
	}
	if !identity {
		fin, exc := t.vcall(c, "finisher", "()"+fd+"Function;")
		if exc != nil {
			return nil, exc
		}
		gc.finish = func(t *Thread, acc *Object) (*Object, *Object) {
			r, exc := t.vcall(fin.R, "apply", "("+objD+")"+objD, Ref(acc))
			return r.R, exc
		}
	}
	return gc, nil
}

func (gc *goCollector) result(t *Thread, acc *Object) (*Object, *Object) {
	if gc.finish == nil {
		return acc, nil
	}
	return gc.finish(t, acc)
}

// collect runs a Collector over a stage.
func (t *Thread) collect(s *stage, c *Object) (Value, *Object) {
	gc, exc := t.asGoCollector(c)
	if exc != nil {
		return Value{}, exc
	}
	acc, exc := gc.supply(t)
	if exc != nil {
		return Value{}, exc
	}
	exc = t.each(s, func(v Value) (bool, *Object) { return false, gc.accumulate(t, acc, v.R) })
	if exc != nil {
		return Value{}, exc
	}
	r, exc := gc.result(t, acc)
	return Ref(r), exc
}

// collectorIdentity reports whether a Collector's characteristics have
// IDENTITY_FINISH.
func (t *Thread) collectorIdentity(c *Object) (bool, *Object) {
	cs, exc := t.vcall(c, "characteristics", "()Ljava/util/Set;")
	if exc != nil {
		return false, exc
	}
	id, exc := t.characteristic("IDENTITY_FINISH")
	if exc != nil {
		return false, exc
	}
	r, exc := t.vcall(cs.R, "contains", "("+objD+")Z", Ref(id))
	return r.Z(), exc
}

// characteristic returns a Collector.Characteristics constant.
func (t *Thread) characteristic(name string) (*Object, *Object) {
	return t.staticRef(characterist, name)
}

// staticRef returns a reference in a static field, initializing its class.
func (t *Thread) staticRef(class, name string) (*Object, *Object) {
	c := t.vm.mustLoad(class)
	if c.state.Load() != stateInitialized {
		if exc := t.initClass(c); exc != nil {
			return nil, exc
		}
	}
	f := c.Field(name)
	if f == nil {
		return nil, t.throwNew("java/lang/NoSuchFieldError", name)
	}
	return c.statics[f.slot].R, nil
}

// newInstance returns a new object of a class through its no-argument
// constructor.
func (t *Thread) newInstance(class string) (*Object, *Object) {
	o, exc := t.allocInit(class)
	if exc != nil {
		return nil, exc
	}
	m := o.class.DeclaredMethod("<init>", "()V")
	if m == nil {
		return nil, t.throwNew("java/lang/NoSuchMethodError", class+".<init>()V")
	}
	_, exc = t.Invoke(m, Ref(o))
	return o, exc
}

func (t *Thread) supplierOf(class string) func(t *Thread) (*Object, *Object) {
	return func(t *Thread) (*Object, *Object) { return t.newInstance(class) }
}

func (t *Thread) supplierFn(sup *Object) func(t *Thread) (*Object, *Object) {
	return func(t *Thread) (*Object, *Object) {
		r, exc := t.vcall(sup, "get", "()"+objD)
		return r.R, exc
	}
}

func (t *Thread) apply1(f *Object, v *Object) (*Object, *Object) {
	r, exc := t.vcall(f, "apply", "("+objD+")"+objD, Ref(v))
	return r.R, exc
}

func (t *Thread) addTo(c, v *Object) *Object {
	_, exc := t.vcall(c, "add", "("+objD+")Z", Ref(v))
	return exc
}

func init() {
	const C = "Ljava/util/stream/Collector;"
	const F = "Ljava/util/function/"
	gcOf := func(a []Value) *goCollector { return a[0].R.native.(*goCollector) }
	defGoClass(boxClass, "", nil)
	defGoClass(collImpl, "", []string{streamPkg + "Collector"},
		"supplier()"+F+"Supplier;", nat(func(t *Thread, a []Value) (Value, *Object) {
			gc := gcOf(a)
			if f := gc.fns["supplier"]; f != nil {
				return Ref(f), nil
			}
			return Ref(t.mkFn(fnPkg+"Supplier", func(t *Thread, b []Value) (Value, *Object) {
				r, exc := gc.supply(t)
				return Ref(r), exc
			})), nil
		}),
		"accumulator()"+F+"BiConsumer;", nat(func(t *Thread, a []Value) (Value, *Object) {
			gc := gcOf(a)
			if f := gc.fns["accumulator"]; f != nil {
				return Ref(f), nil
			}
			return Ref(t.mkFn(fnPkg+"BiConsumer", func(t *Thread, b []Value) (Value, *Object) {
				return void, gc.accumulate(t, b[1].R, b[2].R)
			})), nil
		}),
		"combiner()"+F+"BinaryOperator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			gc := gcOf(a)
			if f := gc.fns["combiner"]; f != nil {
				return Ref(f), nil
			}
			return Ref(t.mkFn(fnPkg+"BinaryOperator", func(t *Thread, b []Value) (Value, *Object) {
				if gc.combine == nil {
					return void, t.throwNew("java/lang/UnsupportedOperationException", "kc run runs streams sequentially")
				}
				r, exc := gc.combine(t, b[1].R, b[2].R)
				return Ref(r), exc
			})), nil
		}),
		"finisher()"+F+"Function;", nat(func(t *Thread, a []Value) (Value, *Object) {
			gc := gcOf(a)
			if f := gc.fns["finisher"]; f != nil {
				return Ref(f), nil
			}
			return Ref(t.mkFn(fnPkg+"Function", func(t *Thread, b []Value) (Value, *Object) {
				r, exc := gc.result(t, b[1].R)
				return Ref(r), exc
			})), nil
		}),
		"characteristics()Ljava/util/Set;", nat(func(t *Thread, a []Value) (Value, *Object) {
			gc := gcOf(a)
			names := gc.chars
			if gc.finish == nil {
				names = append([]string{"IDENTITY_FINISH"}, names...)
			}
			var os []*Object
			for _, n := range names {
				o, exc := t.characteristic(n)
				if exc != nil {
					return void, exc
				}
				os = append(os, o)
			}
			return t.InvokeStatic("java/util/Set", "of", "([Ljava/lang/Object;)Ljava/util/Set;",
				Ref(t.vm.NewObjectArray(characterist, os)))
		}),
	)

	// Collector.of.
	of := func(withFinisher bool) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			sup, acc, comb := a[0].R, a[1].R, a[2].R
			fin, chs := (*Object)(nil), a[3].R
			if withFinisher {
				fin, chs = a[3].R, a[4].R
			}
			if sup == nil || acc == nil || comb == nil || chs == nil || withFinisher && fin == nil {
				return void, t.npe("")
			}
			gc := &goCollector{
				supply: t.supplierFn(sup),
				accumulate: func(t *Thread, x, v *Object) *Object {
					_, exc := t.vcall(acc, "accept", "("+objD+objD+")V", Ref(x), Ref(v))
					return exc
				},
				combine: func(t *Thread, x, y *Object) (*Object, *Object) {
					r, exc := t.vcall(comb, "apply", "("+objD+objD+")"+objD, Ref(x), Ref(y))
					return r.R, exc
				},
				fns: map[string]*Object{"supplier": sup, "accumulator": acc, "combiner": comb},
			}
			identity := !withFinisher
			for _, ch := range chs.native.([]*Object) {
				if ch == nil {
					return void, t.npe("")
				}
				n := GoString(ch.native.(*enumState).name)
				if n == "IDENTITY_FINISH" {
					identity = true
					continue
				}
				gc.chars = append(gc.chars, n)
			}
			if !identity {
				gc.fns["finisher"] = fin
				gc.finish = func(t *Thread, x *Object) (*Object, *Object) { return t.apply1(fin, x) }
			}
			return t.newCollector(gc), nil
		})
	}
	reg(streamPkg+"Collector",
		"of("+F+"Supplier;"+F+"BiConsumer;"+F+"BinaryOperator;[L"+characterist+";)"+C, of(false),
		"of("+F+"Supplier;"+F+"BiConsumer;"+F+"BinaryOperator;"+F+"Function;[L"+characterist+";)"+C, of(true),
	)

	registerCollectors()
}

func registerCollectors() {
	const C = "Ljava/util/stream/Collector;"
	const F = "Ljava/util/function/"
	nn := func(t *Thread, os ...*Object) *Object {
		for _, o := range os {
			if o == nil {
				return t.npe("")
			}
		}
		return nil
	}
	collection := func(t *Thread, sup func(t *Thread) (*Object, *Object), finish func(t *Thread, acc *Object) (*Object, *Object), chars ...string) Value {
		return t.newCollector(&goCollector{
			supply:     sup,
			accumulate: func(t *Thread, acc, v *Object) *Object { return t.addTo(acc, v) },
			combine: func(t *Thread, x, y *Object) (*Object, *Object) {
				_, exc := t.vcall(x, "addAll", "(Ljava/util/Collection;)Z", Ref(y))
				return x, exc
			},
			finish: finish,
			chars:  chars,
		})
	}
	copyOf := func(class, desc string) func(t *Thread, acc *Object) (*Object, *Object) {
		return func(t *Thread, acc *Object) (*Object, *Object) {
			r, exc := t.InvokeStatic(class, "copyOf", desc, Ref(acc))
			return r.R, exc
		}
	}
	reg(collPkg,
		"toList()"+C, nat(func(t *Thread, a []Value) (Value, *Object) {
			return collection(t, t.supplierOf("java/util/ArrayList"), nil), nil
		}),
		"toUnmodifiableList()"+C, nat(func(t *Thread, a []Value) (Value, *Object) {
			return collection(t, t.supplierOf("java/util/ArrayList"), copyOf("java/util/List", "(Ljava/util/Collection;)Ljava/util/List;")), nil
		}),
		"toSet()"+C, nat(func(t *Thread, a []Value) (Value, *Object) {
			return collection(t, t.supplierOf("java/util/HashSet"), nil, "UNORDERED"), nil
		}),
		"toUnmodifiableSet()"+C, nat(func(t *Thread, a []Value) (Value, *Object) {
			return collection(t, t.supplierOf("java/util/HashSet"), copyOf("java/util/Set", "(Ljava/util/Collection;)Ljava/util/Set;"), "UNORDERED"), nil
		}),
		"toCollection("+F+"Supplier;)"+C, nat(func(t *Thread, a []Value) (Value, *Object) {
			if exc := nn(t, a[0].R); exc != nil {
				return void, exc
			}
			return collection(t, t.supplierFn(a[0].R), nil), nil
		}),
	)

	// toMap and its kin.
	toMap := func(t *Thread, kf, vf, merge *Object, sup func(t *Thread) (*Object, *Object), finish func(t *Thread, acc *Object) (*Object, *Object), chars ...string) Value {
		return t.newCollector(&goCollector{
			supply: sup,
			accumulate: func(t *Thread, m, e *Object) *Object {
				k, exc := t.apply1(kf, e)
				if exc != nil {
					return exc
				}
				v, exc := t.apply1(vf, e)
				if exc != nil {
					return exc
				}
				if merge != nil {
					_, exc = t.vcall(m, "merge", "("+objD+objD+"Ljava/util/function/BiFunction;)"+objD, Ref(k), Ref(v), Ref(merge))
					return exc
				}
				if v == nil {
					return t.npe("")
				}
				old, exc := t.vcall(m, "putIfAbsent", "("+objD+objD+")"+objD, Ref(k), Ref(v))
				if exc != nil {
					return exc
				}
				if old.R != nil {
					msg, exc := t.format(t.vm.NewString("Duplicate key %s (attempted merging values %s and %s)"),
						t.vm.NewObjectArray("java/lang/Object", []*Object{k, old.R, v}))
					if exc != nil {
						return exc
					}
					return t.newThrowable("java/lang/IllegalStateException", msg, nil)
				}
				return nil
			},
			finish: finish,
			chars:  chars,
		})
	}
	mapCopy := func(t *Thread, acc *Object) (*Object, *Object) {
		r, exc := t.InvokeStatic("java/util/Map", "copyOf", "(Ljava/util/Map;)Ljava/util/Map;", Ref(acc))
		return r.R, exc
	}
	for _, v := range []struct {
		name  string
		class string
		chars []string
	}{
		{"toMap", "java/util/HashMap", nil},
		{"toConcurrentMap", "java/util/concurrent/ConcurrentHashMap", []string{"CONCURRENT", "UNORDERED"}},
	} {
		v := v
		reg(collPkg,
			v.name+"("+F+"Function;"+F+"Function;)"+C, nat(func(t *Thread, a []Value) (Value, *Object) {
				if exc := nn(t, a[0].R, a[1].R); exc != nil {
					return void, exc
				}
				return toMap(t, a[0].R, a[1].R, nil, t.supplierOf(v.class), nil, v.chars...), nil
			}),
			v.name+"("+F+"Function;"+F+"Function;"+F+"BinaryOperator;)"+C, nat(func(t *Thread, a []Value) (Value, *Object) {
				if exc := nn(t, a[0].R, a[1].R, a[2].R); exc != nil {
					return void, exc
				}
				return toMap(t, a[0].R, a[1].R, a[2].R, t.supplierOf(v.class), nil, v.chars...), nil
			}),
			v.name+"("+F+"Function;"+F+"Function;"+F+"BinaryOperator;"+F+"Supplier;)"+C, nat(func(t *Thread, a []Value) (Value, *Object) {
				if exc := nn(t, a[0].R, a[1].R, a[2].R, a[3].R); exc != nil {
					return void, exc
				}
				return toMap(t, a[0].R, a[1].R, a[2].R, t.supplierFn(a[3].R), nil, v.chars...), nil
			}),
		)
	}
	reg(collPkg,
		"toUnmodifiableMap("+F+"Function;"+F+"Function;)"+C, nat(func(t *Thread, a []Value) (Value, *Object) {
			if exc := nn(t, a[0].R, a[1].R); exc != nil {
				return void, exc
			}
			return toMap(t, a[0].R, a[1].R, nil, t.supplierOf("java/util/HashMap"), mapCopy), nil
		}),
		"toUnmodifiableMap("+F+"Function;"+F+"Function;"+F+"BinaryOperator;)"+C, nat(func(t *Thread, a []Value) (Value, *Object) {
			if exc := nn(t, a[0].R, a[1].R, a[2].R); exc != nil {
				return void, exc
			}
			return toMap(t, a[0].R, a[1].R, a[2].R, t.supplierOf("java/util/HashMap"), mapCopy), nil
		}),
	)

	// joining.
	joining := func(t *Thread, delim, prefix, suffix *Object) (Value, *Object) {
		var d, p, s []uint16
		for _, x := range []struct {
			o   *Object
			dst *[]uint16
		}{{delim, &d}, {prefix, &p}, {suffix, &s}} {
			if x.o == nil {
				continue
			}
			cs, exc := t.charSeq(x.o)
			if exc != nil {
				return void, exc
			}
			*x.dst = append([]uint16(nil), cs...)
		}
		type joinAcc struct {
			b []uint16
			n int
		}
		return t.newCollector(&goCollector{
			supply: func(t *Thread) (*Object, *Object) { return t.newBox(&joinAcc{}), nil },
			accumulate: func(t *Thread, acc, v *Object) *Object {
				j := boxOf(acc).v.(*joinAcc)
				var cs []uint16
				if v == nil {
					cs = chars(t.vm.NewString("null"))
				} else {
					var exc *Object
					if cs, exc = t.charSeq(v); exc != nil {
						return exc
					}
				}
				if j.n > 0 {
					j.b = append(j.b, d...)
				}
				j.b = append(j.b, cs...)
				j.n++
				return nil
			},
			finish: func(t *Thread, acc *Object) (*Object, *Object) {
				j := boxOf(acc).v.(*joinAcc)
				out := append(append(append([]uint16(nil), p...), j.b...), s...)
				return t.vm.NewStringUTF16(out), nil
			},
		}), nil
	}
	reg(collPkg,
		"joining()"+C, nat(func(t *Thread, a []Value) (Value, *Object) { return joining(t, nil, nil, nil) }),
		"joining(Ljava/lang/CharSequence;)"+C, nat(func(t *Thread, a []Value) (Value, *Object) {
			if exc := nn(t, a[0].R); exc != nil {
				return void, exc
			}
			return joining(t, a[0].R, nil, nil)
		}),
		"joining(Ljava/lang/CharSequence;Ljava/lang/CharSequence;Ljava/lang/CharSequence;)"+C, nat(func(t *Thread, a []Value) (Value, *Object) {
			if exc := nn(t, a[0].R, a[1].R, a[2].R); exc != nil {
				return void, exc
			}
			return joining(t, a[0].R, a[1].R, a[2].R)
		}),
	)

	// Downstream adapters.
	reg(collPkg,
		"mapping("+F+"Function;"+C+")"+C, nat(func(t *Thread, a []Value) (Value, *Object) {
			f := a[0].R
			if exc := nn(t, f); exc != nil {
				return void, exc
			}
			d, exc := t.asGoCollector(a[1].R)
			if exc != nil {
				return void, exc
			}
			return t.newCollector(&goCollector{supply: d.supply, finish: d.finish, chars: d.chars,
				accumulate: func(t *Thread, acc, v *Object) *Object {
					m, exc := t.apply1(f, v)
					if exc != nil {
						return exc
					}
					return d.accumulate(t, acc, m)
				}}), nil
		}),
		"filtering("+F+"Predicate;"+C+")"+C, nat(func(t *Thread, a []Value) (Value, *Object) {
			p := a[0].R
			if exc := nn(t, p); exc != nil {
				return void, exc
			}
			d, exc := t.asGoCollector(a[1].R)
			if exc != nil {
				return void, exc
			}
			return t.newCollector(&goCollector{supply: d.supply, finish: d.finish, chars: d.chars,
				accumulate: func(t *Thread, acc, v *Object) *Object {
					ok, exc := t.callPred('L', p, Ref(v))
					if exc != nil || !ok {
						return exc
					}
					return d.accumulate(t, acc, v)
				}}), nil
		}),
		"flatMapping("+F+"Function;"+C+")"+C, nat(func(t *Thread, a []Value) (Value, *Object) {
			f := a[0].R
			if exc := nn(t, f); exc != nil {
				return void, exc
			}
			d, exc := t.asGoCollector(a[1].R)
			if exc != nil {
				return void, exc
			}
			return t.newCollector(&goCollector{supply: d.supply, finish: d.finish, chars: d.chars,
				accumulate: func(t *Thread, acc, v *Object) *Object {
					s, exc := t.apply1(f, v)
					if exc != nil || s == nil {
						return exc
					}
					p, closeS, exc := t.innerPull(s, 'L')
					if exc != nil {
						return exc
					}
					for {
						e, ok, exc := p(t)
						if exc == nil && ok {
							exc = d.accumulate(t, acc, e.R)
						}
						if exc != nil || !ok {
							if e := closeS(t); exc == nil {
								exc = e
							}
							return exc
						}
					}
				}}), nil
		}),
		"collectingAndThen("+C+F+"Function;)"+C, nat(func(t *Thread, a []Value) (Value, *Object) {
			f := a[1].R
			if exc := nn(t, f); exc != nil {
				return void, exc
			}
			d, exc := t.asGoCollector(a[0].R)
			if exc != nil {
				return void, exc
			}
			return t.newCollector(&goCollector{supply: d.supply, accumulate: d.accumulate, combine: d.combine, chars: d.chars,
				finish: func(t *Thread, acc *Object) (*Object, *Object) {
					r, exc := d.result(t, acc)
					if exc != nil {
						return nil, exc
					}
					return t.apply1(f, r)
				}}), nil
		}),
		"teeing("+C+C+F+"BiFunction;)"+C, nat(func(t *Thread, a []Value) (Value, *Object) {
			f := a[2].R
			if exc := nn(t, f); exc != nil {
				return void, exc
			}
			d1, exc := t.asGoCollector(a[0].R)
			if exc != nil {
				return void, exc
			}
			d2, exc := t.asGoCollector(a[1].R)
			if exc != nil {
				return void, exc
			}
			return t.newCollector(&goCollector{
				supply: func(t *Thread) (*Object, *Object) {
					x, exc := d1.supply(t)
					if exc != nil {
						return nil, exc
					}
					y, exc := d2.supply(t)
					return t.newBox([2]*Object{x, y}), exc
				},
				accumulate: func(t *Thread, acc, v *Object) *Object {
					p := boxOf(acc).v.([2]*Object)
					if exc := d1.accumulate(t, p[0], v); exc != nil {
						return exc
					}
					return d2.accumulate(t, p[1], v)
				},
				finish: func(t *Thread, acc *Object) (*Object, *Object) {
					p := boxOf(acc).v.([2]*Object)
					x, exc := d1.result(t, p[0])
					if exc != nil {
						return nil, exc
					}
					y, exc := d2.result(t, p[1])
					if exc != nil {
						return nil, exc
					}
					r, exc := t.vcall(f, "apply", "("+objD+objD+")"+objD, Ref(x), Ref(y))
					return r.R, exc
				},
			}), nil
		}),
	)

	// groupingBy and partitioningBy.
	grouping := func(t *Thread, kf *Object, mapSup func(t *Thread) (*Object, *Object), down *Object, chars ...string) (Value, *Object) {
		if exc := nn(t, kf); exc != nil {
			return void, exc
		}
		d, exc := t.asGoCollector(down)
		if exc != nil {
			return void, exc
		}
		gc := &goCollector{
			supply: mapSup,
			accumulate: func(t *Thread, m, v *Object) *Object {
				k, exc := t.apply1(kf, v)
				if exc != nil {
					return exc
				}
				if k == nil {
					return t.npe("element cannot be mapped to a null key")
				}
				c, exc := t.vcall(m, "get", "("+objD+")"+objD, Ref(k))
				if exc != nil {
					return exc
				}
				if c.R == nil {
					n, exc := d.supply(t)
					if exc != nil {
						return exc
					}
					if _, exc := t.vcall(m, "put", "("+objD+objD+")"+objD, Ref(k), Ref(n)); exc != nil {
						return exc
					}
					c = Ref(n)
				}
				return d.accumulate(t, c.R, v)
			},
			chars: chars,
		}
		if d.finish != nil {
			gc.finish = func(t *Thread, m *Object) (*Object, *Object) {
				fn := t.mkFn(fnPkg+"BiFunction", func(t *Thread, b []Value) (Value, *Object) {
					r, exc := d.finish(t, b[2].R)
					return Ref(r), exc
				})
				_, exc := t.vcall(m, "replaceAll", "(Ljava/util/function/BiFunction;)V", Ref(fn))
				return m, exc
			}
		}
		return t.newCollector(gc), nil
	}
	toListObj := func(t *Thread) (*Object, *Object) {
		r, exc := t.InvokeStatic(collPkg, "toList", "()"+C)
		return r.R, exc
	}
	for _, v := range []struct {
		name  string
		class string
		chars []string
	}{
		{"groupingBy", "java/util/HashMap", nil},
		{"groupingByConcurrent", "java/util/concurrent/ConcurrentHashMap", []string{"CONCURRENT", "UNORDERED"}},
	} {
		v := v
		reg(collPkg,
			v.name+"("+F+"Function;)"+C, nat(func(t *Thread, a []Value) (Value, *Object) {
				down, exc := toListObj(t)
				if exc != nil {
					return void, exc
				}
				return grouping(t, a[0].R, t.supplierOf(v.class), down, v.chars...)
			}),
			v.name+"("+F+"Function;"+C+")"+C, nat(func(t *Thread, a []Value) (Value, *Object) {
				return grouping(t, a[0].R, t.supplierOf(v.class), a[1].R, v.chars...)
			}),
			v.name+"("+F+"Function;"+F+"Supplier;"+C+")"+C, nat(func(t *Thread, a []Value) (Value, *Object) {
				if exc := nn(t, a[1].R); exc != nil {
					return void, exc
				}
				return grouping(t, a[0].R, t.supplierFn(a[1].R), a[2].R, v.chars...)
			}),
		)
	}
	partitioning := func(t *Thread, p, down *Object) (Value, *Object) {
		if exc := nn(t, p); exc != nil {
			return void, exc
		}
		d, exc := t.asGoCollector(down)
		if exc != nil {
			return void, exc
		}
		return t.newCollector(&goCollector{
			supply: func(t *Thread) (*Object, *Object) {
				f, exc := d.supply(t)
				if exc != nil {
					return nil, exc
				}
				tr, exc := d.supply(t)
				return t.newBox([2]*Object{f, tr}), exc
			},
			accumulate: func(t *Thread, acc, v *Object) *Object {
				ok, exc := t.callPred('L', p, Ref(v))
				if exc != nil {
					return exc
				}
				i := 0
				if ok {
					i = 1
				}
				return d.accumulate(t, boxOf(acc).v.([2]*Object)[i], v)
			},
			finish: func(t *Thread, acc *Object) (*Object, *Object) {
				pair := boxOf(acc).v.([2]*Object)
				m, exc := t.newInstance("java/util/LinkedHashMap")
				if exc != nil {
					return nil, exc
				}
				for i, key := range []bool{false, true} {
					r, exc := d.result(t, pair[i])
					if exc != nil {
						return nil, exc
					}
					if _, exc := t.vcall(m, "put", "("+objD+objD+")"+objD, Ref(t.vm.box(Bool(key), 'Z')), Ref(r)); exc != nil {
						return nil, exc
					}
				}
				r, exc := t.InvokeStatic("java/util/Collections", "unmodifiableMap", "(Ljava/util/Map;)Ljava/util/Map;", Ref(m))
				return r.R, exc
			},
		}), nil
	}
	reg(collPkg,
		"partitioningBy("+F+"Predicate;)"+C, nat(func(t *Thread, a []Value) (Value, *Object) {
			down, exc := toListObj(t)
			if exc != nil {
				return void, exc
			}
			return partitioning(t, a[0].R, down)
		}),
		"partitioningBy("+F+"Predicate;"+C+")"+C, nat(func(t *Thread, a []Value) (Value, *Object) {
			return partitioning(t, a[0].R, a[1].R)
		}),
	)

	// Reductions.
	type optBox struct {
		present bool
		v       *Object
	}
	reducing := func(t *Thread, identity *Object, hasIdentity bool, mapper, op *Object) (Value, *Object) {
		if exc := nn(t, op); exc != nil {
			return void, exc
		}
		gc := &goCollector{
			supply: func(t *Thread) (*Object, *Object) {
				return t.newBox(&optBox{present: hasIdentity, v: identity}), nil
			},
			accumulate: func(t *Thread, acc, v *Object) *Object {
				b := boxOf(acc).v.(*optBox)
				if mapper != nil {
					m, exc := t.apply1(mapper, v)
					if exc != nil {
						return exc
					}
					v = m
				}
				if !b.present {
					b.present, b.v = true, v
					return nil
				}
				r, exc := t.vcall(op, "apply", "("+objD+objD+")"+objD, Ref(b.v), Ref(v))
				b.v = r.R
				return exc
			},
		}
		if hasIdentity {
			gc.finish = func(t *Thread, acc *Object) (*Object, *Object) { return boxOf(acc).v.(*optBox).v, nil }
		} else {
			gc.finish = func(t *Thread, acc *Object) (*Object, *Object) {
				b := boxOf(acc).v.(*optBox)
				r, exc := t.newOptional('L', Ref(b.v), b.v != nil)
				return r.R, exc
			}
		}
		return t.newCollector(gc), nil
	}
	minMaxBy := func(sign int32) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			c := a[0].R
			if exc := nn(t, c); exc != nil {
				return void, exc
			}
			// BinaryOperator.minBy and maxBy: the first of equal elements.
			op := t.mkFn(fnPkg+"BinaryOperator", func(t *Thread, b []Value) (Value, *Object) {
				r, exc := t.vcall(c, "compare", "("+objD+objD+")I", b[1], b[2])
				if exc != nil {
					return void, exc
				}
				if r.I()*sign <= 0 {
					return b[1], nil
				}
				return b[2], nil
			})
			return reducing(t, nil, false, nil, op)
		})
	}
	reg(collPkg,
		"reducing("+F+"BinaryOperator;)"+C, nat(func(t *Thread, a []Value) (Value, *Object) {
			return reducing(t, nil, false, nil, a[0].R)
		}),
		"reducing("+objD+F+"BinaryOperator;)"+C, nat(func(t *Thread, a []Value) (Value, *Object) {
			return reducing(t, a[0].R, true, nil, a[1].R)
		}),
		"reducing("+objD+F+"Function;"+F+"BinaryOperator;)"+C, nat(func(t *Thread, a []Value) (Value, *Object) {
			if exc := nn(t, a[1].R); exc != nil {
				return void, exc
			}
			return reducing(t, a[0].R, true, a[1].R, a[2].R)
		}),
		"minBy(Ljava/util/Comparator;)"+C, minMaxBy(1),
		"maxBy(Ljava/util/Comparator;)"+C, minMaxBy(-1),
		"counting()"+C, nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.newCollector(&goCollector{
				supply: func(t *Thread) (*Object, *Object) { return t.newBox(new(int64)), nil },
				accumulate: func(t *Thread, acc, v *Object) *Object {
					*boxOf(acc).v.(*int64)++
					return nil
				},
				finish: func(t *Thread, acc *Object) (*Object, *Object) {
					return t.vm.box(Long(*boxOf(acc).v.(*int64)), 'J'), nil
				},
			}), nil
		}),
	)

	// summingX, averagingX, summarizingX.
	for _, k := range []byte{'I', 'J', 'D'} {
		ki := kinds[k]
		k := k
		fnD := F + "To" + ki.X + "Function;"
		stat := func(t *Thread, f *Object, finish func(t *Thread, s *stats) (*Object, *Object)) (Value, *Object) {
			if exc := nn(t, f); exc != nil {
				return void, exc
			}
			return t.newCollector(&goCollector{
				supply: func(t *Thread) (*Object, *Object) { return t.newBox(newStats(k)), nil },
				accumulate: func(t *Thread, acc, v *Object) *Object {
					x, exc := t.callMap('L', k, f, Ref(v))
					if exc != nil {
						return exc
					}
					boxOf(acc).v.(*stats).accept(x)
					return nil
				},
				finish: func(t *Thread, acc *Object) (*Object, *Object) { return finish(t, boxOf(acc).v.(*stats)) },
			}), nil
		}
		reg(collPkg,
			"summing"+ki.X+"("+fnD+")"+C, nat(func(t *Thread, a []Value) (Value, *Object) {
				return stat(t, a[0].R, func(t *Thread, s *stats) (*Object, *Object) {
					switch k {
					case 'I':
						return t.vm.box(Int(int32(s.sumJ)), 'I'), nil
					case 'J':
						return t.vm.box(Long(s.sumJ), 'J'), nil
					}
					return t.vm.box(Double(s.sumD.result()), 'D'), nil
				})
			}),
			"averaging"+ki.X+"("+fnD+")"+C, nat(func(t *Thread, a []Value) (Value, *Object) {
				return stat(t, a[0].R, func(t *Thread, s *stats) (*Object, *Object) {
					return t.vm.box(Double(s.average()), 'D'), nil
				})
			}),
			"summarizing"+ki.X+"("+fnD+")"+C, nat(func(t *Thread, a []Value) (Value, *Object) {
				return stat(t, a[0].R, func(t *Thread, s *stats) (*Object, *Object) {
					return t.newStatsObject(s), nil
				})
			}),
		)
	}
}
