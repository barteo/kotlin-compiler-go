package inline

import (
	"slices"
	"strings"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// A Regen is a template that a body's function-typed parameters are
// passed to the constructor of: a lambda or object of the function's
// class that keeps them in fields, which its methods only invoke, as
// thenBy's comparator its selector. kotlinc's inliner regenerates such a
// class for each call, Caller$f$$inlined$name$N, with the lambdas
// inlined in place of the fields' invokes, and the lambdas' captures in
// fields of their own; a copy does it too.
type Regen struct {
	*Template
	Info *cf.Info
	// Init is the index of the body's invokespecial of the constructor,
	// and Ctor its descriptor.
	Init int
	Ctor string
	// Args are the parameters of the body passed to the constructor, by
	// the constructor's parameters' indexes, and Fields the fields that
	// keep them.
	Args   map[int]int
	Fields map[int]string
	// Stores are the constructor's stores of its other parameters in
	// fields, in order, Super the instructions that call the
	// superclass's constructor, after this is loaded: constants and
	// loads of the other parameters, and After those that initialize
	// properties then: loads of this, of the other parameters and
	// constants, and stores in the class's fields.
	Stores []CtorStore
	Super  []cf.Insn
	After  []cf.Insn
	// CtorLine is the first line of the constructor's line table, or 0.
	CtorLine int
	// Singleton is set on a lambda or object without captures whose
	// static initializer creates its INSTANCE, which a copy's does too.
	Singleton bool
	// Methods are the class's other methods, whose bodies have a field
	// parameter for each of Fields.
	Methods []RegenMethod
}

// CtorStore is a constructor's store of its parameter Param, in local
// Slot, in field Field.
type CtorStore struct {
	Param, Slot int
	Field, Desc string
}

// RegenMethod is a method of a Regen's class. Suspend is set on a
// suspend member whose body is its m$$forInline twin's, without the
// continuation that the twin creates: a copy is a state machine of its
// own (see Template.Twins).
type RegenMethod struct {
	cf.Member
	Body    *Body
	Suspend bool
	// Cont is the continuation class that a Suspend member's twin
	// creates, or "", and ContSMAP its SMAP, which the copy's keeps.
	Cont     string
	ContSMAP *cf.SMAP
}

// Reifies reports whether the template's code operates on reified type
// parameters, whose copies take the call's type arguments.
func (r *Regen) Reifies() bool { return len(r.ops) > 0 }

// LambdaField reports whether a field of the class is one that keeps a
// lambda, which a regenerated class doesn't have.
func (r *Regen) LambdaField(name string) bool {
	for _, f := range r.Fields {
		if f == name {
			return true
		}
	}
	return false
}

// regens finds the templates that the body's function-typed parameters
// are passed to, whose classes can be regenerated, and marks the
// parameters that are passed only to those, and otherwise only invoked,
// IntoTemplate.
func (b *Body) regens(read func(class string) ([]byte, error)) {
	type ctorCall struct {
		new, init int
		args      map[int]int
	}
	calls := map[int]*ctorCall{}
	for pi, p := range b.Params {
		for _, u := range p.into {
			c := calls[u.new]
			if c == nil {
				c = &ctorCall{new: u.new, init: u.init, args: map[int]int{}}
				calls[u.new] = c
			}
			if c.init != u.init || u.new < 0 {
				c.init = -1 // created where kc can't follow
			}
			c.args[u.arg] = pi
		}
	}
	failed := map[int]bool{}
	for _, c := range calls {
		var r *Regen
		t := b.Copies[c.new]
		if t == nil {
			t = b.Templates[c.new] // one with reified operations
		}
		name, ok := b.anon[c.new]
		if !ok && t == nil {
			// A class nested in the template whose method the body is, as
			// the collector that map's Flow creates in collect.
			name, ok = b.copy[c.new]
		}
		if ok && c.init >= 0 {
			if a, err := loadTemplate(name, read, nil); err == nil && len(a.ops) == 0 {
				t = a
			}
		}
		if t != nil && c.init >= 0 {
			r = b.regen(t, c.init, c.args, read)
		}
		if r == nil {
			for _, pi := range c.args {
				failed[pi] = true
			}
			continue
		}
		if b.Regens == nil {
			b.Regens = map[int]*Regen{}
		}
		b.Regens[c.new] = r
	}
	for pi, p := range b.Params {
		if len(p.into) == 0 {
			continue
		}
		if failed[pi] {
			p.Why = "the body passes it to a class's constructor"
			p.Loads, p.Invokes, p.Swaps, p.InTry, p.into = nil, nil, nil, nil, nil
			continue
		}
		p.IntoTemplate = true
	}
	// A template a failed parameter is passed to with another is created
	// with both as it is.
	for n, r := range b.Regens {
		for _, pi := range r.Args {
			if failed[pi] {
				delete(b.Regens, n)
				break
			}
		}
	}
	for _, p := range b.Params {
		if !p.IntoTemplate {
			continue
		}
		for _, u := range p.into {
			if b.Regens[u.new] == nil {
				p.IntoTemplate = false
				p.Loads, p.Invokes, p.Swaps, p.InTry = nil, nil, nil, nil
				break
			}
		}
	}
}

// regen returns the Regen of template t, whose constructor the body's
// instruction init calls with its parameters args, by the constructor's
// parameters, or nil if kc can't regenerate it: its code must keep each
// of them in a field that its methods only invoke, and it may create no
// classes of its own. Its reified operations take the copy's type
// arguments, as its methods' copies are inline bodies.
func (b *Body) regen(t *Template, init int, args map[int]int, read func(class string) ([]byte, error)) *Regen {
	if len(t.copied) > 0 || t.selfInit >= 0 {
		return nil
	}
	// Its nested classes are those its methods create without reified
	// operations (see Template.nested): the continuations of the suspend
	// members, which the twins the copy copies don't create.
	for _, n := range t.nested {
		if n.call >= 0 {
			return nil
		}
	}
	// The class appears in the body only where it is created.
	for i, in := range b.Insns {
		if in.Class == t.Name && in.Op != cf.NEW || in.Owner == t.Name && i != init {
			return nil
		}
	}
	for _, f := range b.Frames {
		for _, v := range slices.Concat(f.Locals, f.Stack) {
			if v.Tag() == cf.VObject && v.Class() == t.Name {
				return nil
			}
		}
	}
	info, err := cf.Parse(t.data)
	if err != nil {
		return nil
	}
	methods, err := cf.ReadMethods(t.data)
	if err != nil {
		return nil
	}
	r := &Regen{Template: t, Info: info, Init: init, Ctor: b.Insns[init].Desc, Args: args, Fields: map[int]string{}}
	var ctor *cf.Method
	for _, m := range methods {
		switch {
		case m.Name == "<init>" && m.Desc == r.Ctor:
			ctor = m
		case m.Name == "<init>" || m.Name == "<clinit>":
			return nil
		}
	}
	if ctor == nil || !r.readCtor(ctor) {
		return nil
	}
	var fields []templateField
	for k := range args {
		f := r.Fields[k]
		i := slices.IndexFunc(info.Fields, func(m cf.Member) bool { return m.Name == f })
		if i < 0 || info.Fields[i].Access&cf.AccStatic != 0 {
			return nil
		}
		fields = append(fields, templateField{f, info.Fields[i].Desc})
	}
	slices.SortFunc(fields, func(a, b templateField) int { return strings.Compare(a.name, b.name) })
	reader, err := cf.NewMethodReader(t.data)
	if err != nil {
		return nil
	}
	has := func(name, desc string) bool {
		return slices.ContainsFunc(methods, func(f *cf.Method) bool { return f.Name == name && f.Desc == desc })
	}
	for _, m := range methods {
		if m.Name == "<init>" {
			continue
		}
		// A suspend member is regenerated from its m$$forInline twin, as
		// kotlinc's inliner does: a state machine of its own whose body
		// is the twin's, with the lambdas inlined (see RegenMethod).
		name, twin := strings.CutSuffix(m.Name, "$$forInline")
		if !twin && has(m.Name+"$$forInline", m.Desc) {
			continue
		}
		if twin && !has(name, m.Desc) {
			return nil
		}
		mi := slices.IndexFunc(info.Methods, func(e cf.Member) bool { return e.Name == name && e.Desc == m.Desc })
		if mi < 0 {
			return nil
		}
		mb, err := analyzeWith(m, reader.ReadMethod, 0, fields)
		if err != nil || len(mb.reify) > 0 || !twin && len(mb.Suspends) > 0 {
			return nil
		}
		mb.keepNullChecks()
		// The lambdas that it passes on to the classes nested in the
		// template, which are regenerated with it (see Regen.Nested).
		mb.regens(read)
		for i := range mb.copy {
			if mb.Regens[i] == nil {
				return nil
			}
		}
		for _, p := range mb.Params {
			if p.Field != "" && !p.Inlinable && !p.IntoTemplate {
				return nil
			}
		}
		if usesFields(mb, t.Name, r) {
			return nil
		}
		r.Methods = append(r.Methods, RegenMethod{Member: info.Methods[mi], Body: mb, Suspend: twin, Cont: mb.twinCont(t.Name)})
		r.Methods[len(r.Methods)-1].ContSMAP = t.nestedSMAP(r.Methods[len(r.Methods)-1].Cont)
	}
	return r
}

// nestedSMAP returns the SMAP of the class nested in the template named
// name, or nil.
func (t *Template) nestedSMAP(name string) *cf.SMAP {
	for _, n := range t.nested {
		if n.t.Name != name {
			continue
		}
		methods, err := cf.ReadMethods(n.t.data)
		if err != nil || len(methods) == 0 {
			return nil
		}
		return methods[0].SMAP()
	}
	return nil
}

// twinCont returns the continuation class, nested in template class,
// that the body, a suspend member's twin, creates between the markers
// that a copy leaves out, or "".
func (b *Body) twinCont(class string) string {
	for i, in := range b.Insns {
		if in.Op == cf.NEW && b.Drop[i] && strings.HasPrefix(in.Class, class+"$") {
			return in.Class
		}
	}
	return ""
}

// usesFields reports whether the private methods that body b inlines,
// or b itself other than through its field parameters, use the fields
// that keep r's lambdas.
func usesFields(b *Body, class string, r *Regen) bool {
	for i, in := range b.Insns {
		if (in.Op == cf.GETFIELD || in.Op == cf.PUTFIELD) && in.Owner == class && r.LambdaField(in.Name) && b.fieldParam(i) < 0 {
			return true
		}
	}
	for _, c := range b.Calls {
		for _, in := range c.Insns {
			if (in.Op == cf.GETFIELD || in.Op == cf.PUTFIELD) && in.Owner == class && r.LambdaField(in.Name) {
				return true
			}
		}
		if usesFields(c, class, r) {
			return true
		}
	}
	return false
}

// readCtor reads the constructor m of a lambda or object, as kotlinc
// writes them: stores of its parameters in fields, this.f = p, then the
// call of the superclass's constructor with constants and parameters,
// and a return. It reports whether the constructor is so.
func (r *Regen) readCtor(m *cf.Method) bool {
	insns, err := m.Decode()
	if err != nil || len(m.Handlers) > 0 {
		return false
	}
	if len(m.Lines) > 0 {
		r.CtorLine = m.Lines[0][1]
	}
	ds := cf.DescParams(m.Desc)
	slots := make([]int, len(ds)) // the parameters' slots
	byslot := map[int]int{}
	s := 1
	for k, d := range ds {
		slots[k] = s
		byslot[s] = k
		s += cf.KindOf(d).Size
	}
	i := 0
	for i+2 < len(insns) && insns[i].Op == cf.ALOAD && insns[i].Local == 0 && isLoad(insns[i+1].Op) && insns[i+2].Op == cf.PUTFIELD {
		k, ok := byslot[insns[i+1].Local]
		put := &insns[i+2]
		if !ok || put.Owner != m.Class || put.Desc != ds[k] {
			return false
		}
		if _, ok := r.Args[k]; ok {
			if _, dup := r.Fields[k]; dup {
				return false
			}
			r.Fields[k] = put.Name
		} else {
			r.Stores = append(r.Stores, CtorStore{Param: k, Slot: slots[k], Field: put.Name, Desc: put.Desc})
		}
		i += 3
	}
	if len(r.Fields) != len(r.Args) || i >= len(insns) || insns[i].Op != cf.ALOAD || insns[i].Local != 0 {
		return false
	}
	super := r.Info.Super
	if super == "" {
		super = "java/lang/Object"
	}
	for i++; i < len(insns); i++ {
		in := insns[i]
		switch {
		case in.Op == cf.INVOKESPECIAL && in.Name == "<init>" && in.Owner == super:
			r.Super = append(r.Super, in)
			return r.readAfter(insns[i+1:], m.Class, byslot)
		case isLoad(in.Op):
			k, ok := byslot[in.Local]
			if _, lambda := r.Args[k]; !ok || lambda {
				return false
			}
		case constOp(in.Op):
		default:
			return false
		}
		r.Super = append(r.Super, in)
	}
	return false
}

// readAfter reads the instructions of a constructor after its call of the
// superclass's, into r.After, and reports whether they are as readCtor
// says, ending in a return.
func (r *Regen) readAfter(insns []cf.Insn, class string, byslot map[int]int) bool {
	for i, in := range insns {
		switch {
		case in.Op == cf.RETURN:
			return i == len(insns)-1
		case in.Op == cf.ALOAD && in.Local == 0:
		case isLoad(in.Op):
			k, ok := byslot[in.Local]
			if _, lambda := r.Args[k]; !ok || lambda {
				return false
			}
		case in.Op == cf.PUTFIELD:
			if in.Owner != class || r.LambdaField(in.Name) {
				return false
			}
		case constOp(in.Op):
		default:
			return false
		}
		r.After = append(r.After, in)
	}
	return false
}

// constOp reports whether op pushes a constant that it holds.
func constOp(op byte) bool {
	return op == cf.ACONST_NULL || cf.ICONST_M1 <= op && op <= cf.ICONST_5 || op == cf.BIPUSH || op == cf.SIPUSH
}

// isLoad reports whether op loads a local.
func isLoad(op byte) bool {
	return cf.ILOAD <= op && op <= cf.ALOAD
}

// twinRegen returns the Regen of a template whose suspend members a copy
// can't copy (see Template.Twins), with its methods, or nil if kc can't
// regenerate it: its constructor must be as readCtor reads them, and its
// methods, each suspend member's twin in the member's place, may create
// no classes of their own but the members' continuations, which the
// twins create between markers that the copy leaves out.
func (t *Template) twinRegen(methods []*cf.Method) *Regen {
	info, err := cf.Parse(t.data)
	if err != nil {
		return nil
	}
	reader, err := cf.NewMethodReader(t.data)
	if err != nil {
		return nil
	}
	var ctor *cf.Method
	singleton := false
	for _, m := range methods {
		switch {
		case m.Name == "<init>" && ctor == nil:
			ctor = m
		case m.Name == "<clinit>" && !singleton && t.singleton(m):
			singleton = true
		case m.Name == "<init>" || m.Name == "<clinit>":
			return nil
		}
	}
	if ctor == nil || singleton && ctor.Desc != "()V" {
		return nil
	}
	r := &Regen{Template: t, Info: info, Init: -1, Ctor: ctor.Desc, Args: map[int]int{}, Fields: map[int]string{}, Singleton: singleton}
	if !r.readCtor(ctor) {
		return nil
	}
	has := func(name, desc string) bool {
		return slices.ContainsFunc(methods, func(f *cf.Method) bool { return f.Name == name && f.Desc == desc })
	}
	for _, m := range methods {
		if m.Name == "<init>" || m.Name == "<clinit>" {
			continue
		}
		name, twin := strings.CutSuffix(m.Name, "$$forInline")
		if !twin && has(m.Name+"$$forInline", m.Desc) {
			continue // its twin's body takes its place
		}
		if twin && !has(name, m.Desc) {
			return nil
		}
		mi := slices.IndexFunc(info.Methods, func(e cf.Member) bool { return e.Name == name && e.Desc == m.Desc })
		if mi < 0 {
			return nil
		}
		mb, err := analyze(m, reader.ReadMethod, 0)
		if err != nil || len(mb.reify) > 0 || len(mb.copy) > 0 || !twin && len(mb.Suspends) > 0 {
			return nil
		}
		mb.keepNullChecks()
		r.Methods = append(r.Methods, RegenMethod{Member: info.Methods[mi], Body: mb, Suspend: twin, Cont: mb.twinCont(t.Name)})
		r.Methods[len(r.Methods)-1].ContSMAP = t.nestedSMAP(r.Methods[len(r.Methods)-1].Cont)
	}
	return r
}

// singleton reports whether m, the template's static initializer, only
// creates its INSTANCE, as kotlinc writes a lambda or object without
// captures: new, dup, the constructor's call without arguments,
// putstatic INSTANCE and return, after needClassReification if the
// class has reified operations.
func (t *Template) singleton(m *cf.Method) bool {
	insns, err := m.Decode()
	if err == nil && len(insns) == 6 && insns[0].Op == cf.INVOKESTATIC && insns[0].Owner == "kotlin/jvm/internal/Intrinsics" && insns[0].Name == "needClassReification" {
		insns = insns[1:] // the marker of a class with reified operations
	}
	if err != nil || len(insns) != 5 {
		return false
	}
	self := "L" + t.Name + ";"
	return insns[0].Op == cf.NEW && insns[0].Class == t.Name && insns[1].Op == cf.DUP &&
		insns[2].Op == cf.INVOKESPECIAL && insns[2].Owner == t.Name && insns[2].Name == "<init>" && insns[2].Desc == "()V" &&
		insns[3].Op == cf.PUTSTATIC && insns[3].Owner == t.Name && insns[3].Name == "INSTANCE" && insns[3].Desc == self &&
		insns[4].Op == cf.RETURN
}
