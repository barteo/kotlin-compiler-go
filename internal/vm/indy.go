package vm

import (
	"fmt"
	"strings"
	"sync"
	"sync/atomic"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// callSite is a linked invokedynamic call site: it makes the call's
// result from its arguments.
type callSite struct {
	slots int // the arguments' slots
	call  func(t *Thread, args []Value) (Value, *Object)
}

var lambdaCount atomic.Int64

// invokeDynamic runs an invokedynamic instruction on the operand stack
// stack: it returns the result and how many slots the arguments took.
func (t *Thread) invokeDynamic(s *symbol, stack []Value) (Value, int, *Object) {
	r := s.res.Load()
	if r == nil {
		site, exc := t.linkCallSite(s)
		if exc != nil {
			n, _ := argSlots(s.desc)
			return Value{}, n, exc
		}
		r = &resolved{site: site}
		s.res.Store(r)
	}
	site := r.site
	args := stack[len(stack)-site.slots:]
	v, exc := site.call(t, args)
	return v, site.slots, exc
}

func (t *Thread) linkCallSite(s *symbol) (*callSite, *Object) {
	b := s.bsm
	slots, _ := argSlots(s.desc)
	switch b.Owner + "." + b.Name {
	case "java/lang/invoke/LambdaMetafactory.metafactory", "java/lang/invoke/LambdaMetafactory.altMetafactory":
		return t.linkLambda(s, slots)
	case "java/lang/invoke/StringConcatFactory.makeConcatWithConstants", "java/lang/invoke/StringConcatFactory.makeConcat":
		return t.linkConcat(s, slots)
	}
	t.vm.missing("bootstrap " + b.Owner + "." + b.Name)
	return nil, t.throwNew("java/lang/BootstrapMethodError", "kc run: unsupported bootstrap method "+dotted(b.Owner)+"."+b.Name)
}

// linkLambda links a LambdaMetafactory call site: the class of the
// lambda objects, which implement the interface the call returns by
// calling the implementation method with the captured arguments.
func (t *Thread) linkLambda(s *symbol, slots int) (*callSite, *Object) {
	args := s.bsm.Args
	if len(args) < 3 || args[1].Handle == nil {
		return nil, t.throwNew("java/lang/BootstrapMethodError", "kc run: bad LambdaMetafactory arguments")
	}
	samType, impl, instType := args[0].Str, args[1].Handle, args[2].Str
	ifaceName := returnType(s.desc)
	ifaceName = ifaceName[1 : len(ifaceName)-1]
	iface, exc := t.LoadClass(ifaceName)
	if exc != nil {
		return nil, exc
	}
	ifaces := []*Class{iface}
	bridges := []string{}
	if s.bsm.Name == "altMetafactory" && len(args) > 3 {
		flags := args[3].Int
		i := 4
		if flags&2 != 0 { // FLAG_MARKERS
			n := int(args[i].Int)
			i++
			for range n {
				if c, exc := t.LoadClass(args[i].Str); exc == nil {
					ifaces = append(ifaces, c)
				}
				i++
			}
		}
		if flags&4 != 0 { // FLAG_BRIDGES
			n := int(args[i].Int)
			i++
			for range n {
				bridges = append(bridges, args[i].Str)
				i++
			}
		}
	}
	owner, exc := t.LoadClass(impl.Owner)
	if exc != nil {
		return nil, exc
	}
	target := owner.method(impl.Name + impl.Desc)
	if target == nil {
		return nil, t.throwNew("java/lang/NoSuchMethodError", impl.Owner+"."+impl.Name+impl.Desc)
	}
	captured := paramTypes(s.desc)
	object := t.vm.mustLoad("java/lang/Object")
	n := lambdaCount.Add(1)
	c := &Class{vm: t.vm, Name: fmt.Sprintf("%s$$Lambda/0x%x", strings.SplitN(impl.Owner, "$", 2)[0], 0x1000+n*8),
		Access: cf.AccFinal | cf.AccSynthetic | cf.AccSuper, Super: object, Interfaces: ifaces, methods: map[string]*Method{}}
	c.initCond = sync.NewCond(&c.initMu)
	c.state.Store(stateInitialized)
	name := s.name
	for _, desc := range append([]string{samType}, bridges...) {
		m := &Method{Class: c, Name: name, Desc: desc, Access: cf.AccPublic}
		m.slots, m.ret = argSlots(desc)
		m.slots++
		sam := paramTypes(desc)
		ret := returnType(desc)
		_ = instType
		code := func(t *Thread, a []Value) (Value, *Object) {
			self := a[0].R
			caps := self.native.([]Value)
			call := make([]Value, 0, len(caps)+len(sam))
			call = append(call, caps...)
			ps := paramTypes(impl.Desc)
			recv := impl.Kind == 5 || impl.Kind == 7 || impl.Kind == 9
			for i, v := range a[1:] {
				p := len(caps) + i // the position in the impl call
				if recv {
					p--
				}
				if p < 0 {
					call = append(call, v) // the receiver
					continue
				}
				if p >= len(ps) {
					break
				}
				cv, exc := t.convert(v, sam[i], ps[p])
				if exc != nil {
					return Value{}, exc
				}
				call = append(call, cv)
			}
			var res Value
			var exc *Object
			switch impl.Kind {
			case 8: // newInvokeSpecial
				if owner.state.Load() != stateInitialized {
					if exc := t.initClass(owner); exc != nil {
						return Value{}, exc
					}
				}
				o := t.vm.alloc(owner)
				if _, exc = t.Invoke(target, append([]Value{Ref(o)}, call...)...); exc != nil {
					return Value{}, exc
				}
				res = Ref(o)
				return t.convert(res, "L"+owner.Name+";", ret)
			case 5, 9: // invokeVirtual, invokeInterface
				if call[0].R == nil {
					return Value{}, t.npe("")
				}
				m := call[0].R.class.findVirtual(target.Name + target.Desc)
				if m == nil {
					m = target
				}
				res, exc = t.Invoke(m, call...)
			default:
				res, exc = t.Invoke(target, call...)
			}
			if exc != nil {
				return Value{}, exc
			}
			return t.convert(res, returnType(impl.Desc), ret)
		}
		m.native = adapt(m, code)
		m.ready.Store(true)
		m.once.Do(func() {})
		c.methods[name+desc] = m
	}
	var singleton *Object
	if len(captured) == 0 {
		singleton = &Object{class: c, native: []Value{}}
	}
	return &callSite{slots: slots, call: func(t *Thread, a []Value) (Value, *Object) {
		if singleton != nil {
			return Ref(singleton), nil
		}
		caps := make([]Value, 0, len(captured))
		i := 0
		for _, p := range captured {
			caps = append(caps, a[i])
			i++
			if wide(p[0]) {
				i++
			}
		}
		return Ref(&Object{class: c, native: caps}), nil
	}}, nil
}

// convert converts a value of descriptor from to descriptor to, as a
// method handle's asType does: boxing, unboxing, widening.
func (t *Thread) convert(v Value, from, to string) (Value, *Object) {
	if from == to || to == "V" {
		return v, nil
	}
	fp, tp := from[0] != 'L' && from[0] != '[', to[0] != 'L' && to[0] != '['
	switch {
	case fp && tp:
		return widen(v, from[0], to[0]), nil
	case fp && !tp:
		if from[0] == 'V' {
			return Value{}, nil
		}
		return Ref(t.vm.box(v, from[0])), nil
	case !fp && tp:
		if v.R == nil {
			return Value{}, t.npe("")
		}
		k, pv := unbox(v.R)
		if k == 0 {
			return Value{}, t.throwNew("java/lang/ClassCastException", "class "+v.R.class.JavaName()+" cannot be cast to a primitive")
		}
		return widen(pv, k, to[0]), nil
	}
	return v, nil
}

// widen converts a primitive between types.
func widen(v Value, from, to byte) Value {
	if from == to {
		return v
	}
	var l int64
	var d float64
	isF := false
	switch from {
	case 'J':
		l = v.J()
	case 'F':
		d, isF = float64(v.F()), true
	case 'D':
		d, isF = v.D(), true
	default:
		l = int64(v.I())
	}
	switch to {
	case 'J':
		if isF {
			return Long(f2l(d))
		}
		return Long(l)
	case 'F':
		if isF {
			return Float(float32(d))
		}
		return Float(float32(l))
	case 'D':
		if isF {
			return Double(d)
		}
		return Double(float64(l))
	}
	if isF {
		return Int(f2i(d))
	}
	return Int(int32(l))
}

// linkConcat links a StringConcatFactory call site.
func (t *Thread) linkConcat(s *symbol, slots int) (*callSite, *Object) {
	ps := paramTypes(s.desc)
	recipe := ""
	var consts []string
	if s.bsm.Name == "makeConcatWithConstants" {
		recipe = s.bsm.Args[0].Str
		for _, a := range s.bsm.Args[1:] {
			consts = append(consts, a.Str)
		}
	} else {
		recipe = strings.Repeat("\x01", len(ps))
	}
	return &callSite{slots: slots, call: func(t *Thread, a []Value) (Value, *Object) {
		var b []uint16
		ai, ci, si := 0, 0, 0
		for _, r := range recipe {
			switch r {
			case '\x01':
				p := ps[ai]
				v := a[si]
				ai++
				si++
				if wide(p[0]) {
					si++
				}
				str, exc := t.formatValue(v, p)
				if exc != nil {
					return Value{}, exc
				}
				b = append(b, str...)
			case '\x02':
				b = append(b, toUTF16(consts[ci])...)
				ci++
			default:
				b = append(b, toUTF16(string(r))...)
			}
		}
		return Ref(t.vm.NewStringUTF16(b)), nil
	}}, nil
}

// formatValue returns String.valueOf of a value of a descriptor's type.
func (t *Thread) formatValue(v Value, desc string) ([]uint16, *Object) {
	switch desc[0] {
	case 'L', '[':
		if v.R != nil && v.R.class == t.vm.stringClass {
			return chars(v.R), nil
		}
		s, exc := t.toStringObj(v.R)
		if exc != nil {
			return nil, exc
		}
		return chars(s), nil
	case 'C':
		return []uint16{uint16(v.I())}, nil
	}
	return toUTF16(primString(v, desc[0])), nil
}
