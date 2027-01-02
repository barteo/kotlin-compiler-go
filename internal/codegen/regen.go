package codegen

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/inline"
	"github.com/barteo/kotlin-compiler-go/internal/kmeta"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// Lambdas passed for the parameters of a library's inline function that
// its body passes to the constructor of a lambda or object, a template
// that keeps them in fields its methods only invoke (thenBy's comparator,
// inline.Regen), are inlined into a copy of that class, as kotlinc's
// inliner does it: the copy, Caller$f$$inlined$name$N, has the
// template's other fields, and the lambdas' captures and the caller's
// this in fields of their own; its methods are the template's, copied as
// inline bodies whose field parameters are the lambdas.

// regenUse is a template that a copy regenerates.
type regenUse struct {
	r       *inline.Regen
	name    string
	lambdas map[string]*syntax.Lambda // by field
	this    bool                      // a lambda uses this, which this$0 keeps
	caps    []*types.VarSym           // the lambdas' captures
	ctor    string                    // the constructor's descriptor
	made    bool
	// line is set where the copy keeps the template's lines (see
	// templateLines): the line of the copy's call in the caller's file.
	line int
}

// regenerates reports whether the code being generated regenerates the
// templates that it passes lambdas marked syntax.Lambda.Template to: not
// in the method of a public inline function, which kotlinc's inliner
// copies, with the classes it creates, into other modules. The lambdas
// are objects there.
func (g *gen) regenerates() bool {
	return !g.publicInline
}

// regenField names the field of a regenerated class that keeps a capture,
// as kotlinc's: $x$inlined.
func regenField(v *types.VarSym) string {
	return lambdaField(v) + "$inlined"
}

// findRegens records the templates of the body that the copy
// regenerates: those whose lambda parameters all get inlined lambdas.
func (in *inliner) findRegens() {
	for n, r := range in.b.Regens {
		ru := &regenUse{r: r, lambdas: map[string]*syntax.Lambda{}}
		ks := slices.Sorted(func(yield func(int) bool) {
			for k := range r.Args {
				if !yield(k) {
					return
				}
			}
		})
		for _, k := range ks {
			l := in.lambdas[r.Args[k]]
			if l == nil || !l.Template {
				ru = nil
				break
			}
			ru.lambdas[r.Fields[k]] = l
			ru.this = ru.this || l.This
			for _, v := range l.Captures {
				if !slices.Contains(ru.caps, v) {
					ru.caps = append(ru.caps, v)
				}
			}
		}
		if ru == nil {
			// Lambdas are inlined only where the checker saw that all are.
			for _, pi := range r.Args {
				if in.lambdas[pi] != nil {
					panic("a template's lambda is inlined without the others")
				}
			}
			continue
		}
		d := "("
		for k, pd := range cf.DescParams(r.Ctor) {
			if _, ok := r.Args[k]; !ok {
				d += pd
			}
		}
		if ru.this {
			d += "L" + in.g.thisClass().Name + ";"
		}
		for _, v := range ru.caps {
			d += storageDesc(v)
		}
		ru.ctor = d + ")V"
		if in.regens == nil {
			in.regens, in.regenAt = map[int]*regenUse{}, map[int]*regenUse{}
		}
		in.regens[n], in.regenAt[r.Init] = ru, ru
	}
}

// regenInsn copies instruction i if it creates a regenerated template:
// its new creates the copy, which is generated first, and its
// constructor's call takes the lambdas' captures in place of the
// lambdas. It reports whether it did.
func (in *inliner) regenInsn(i int) bool {
	g, c := in.g, in.c
	if ru := in.regens[i]; ru != nil {
		if !ru.made {
			in.regenerate(ru)
		}
		c.New(ru.name)
		return true
	}
	ru := in.regenAt[i]
	if ru == nil {
		return false
	}
	if ru.this {
		g.loadThis()
		if g.thisClass().Value {
			// Boxed, as a lambda's class keeps it: see loadThis.
			g.boxValue(g.thisClass().This())
		}
	}
	for _, v := range ru.caps {
		g.loadStorage(v)
	}
	c.Invoke(cf.INVOKESPECIAL, ru.name, "<init>", ru.ctor)
	return true
}

// regenerate generates the copy of a template.
func (in *inliner) regenerate(ru *regenUse) {
	g := in.g
	for t, copy := range in.renamed {
		// A class nested in the template whose copy's method this is, as
		// map's collector: kotlinc names its copy after that copy's,
		// Copy$2 for Template$2.
		if rest, ok := strings.CutPrefix(ru.r.Name, t+"$"); ok {
			ru.name = copy + "$" + rest
		}
	}
	key := in.copyClassPrefix()
	for ru.name == "" || g.file.Named[ru.name] {
		g.shared.count[key]++
		ru.name = key + "$" + strconv.Itoa(g.shared.count[key])
	}
	ru.made = true
	var sigs map[string]string
	if ru.r.Reifies() {
		sigs = g.reifiedSigs() // see instantiate
	}
	in.regenClass(ru, sigs)
}

// regenClass generates the class of a template's copy, ru.name, whose
// generic signatures name the type arguments of sigs (see
// inline.Template.Instantiate).
func (in *inliner) regenClass(ru *regenUse, sigs map[string]string) {
	g, r := in.g, ru.r
	super := r.Info.Super
	if super == "" {
		super = "java/lang/Object"
	}
	c := g.newClass(cf.AccPublic|cf.AccFinal|cf.AccSuper, ru.name, super)
	c.ParamNames = false // as kotlinc writes the classes it copies
	c.Interfaces = slices.Clone(r.Info.Interfaces)
	c.Signature = inline.SubstVars(r.Info.Sig, sigs)
	self := func(d string) string { return strings.ReplaceAll(d, "L"+r.Name+";", "L"+ru.name+";") }
	for _, f := range r.Info.Fields {
		if r.LambdaField(f.Name) {
			continue
		}
		c.AddField(f.Access, f.Name, self(f.Desc))
		if f.Sig != "" {
			c.LastField().SetSignature(inline.SubstVars(f.Sig, sigs))
		}
	}
	owner := ""
	if ru.this {
		owner = "L" + g.thisClass().Name + ";"
		c.AddField(cf.AccFinal|cf.AccSynthetic, "this$0", owner)
	}
	for _, v := range ru.caps {
		c.AddField(cf.AccFinal|cf.AccSynthetic, regenField(v), storageDesc(v))
	}

	// The constructor: the template's stores of its other parameters,
	// the captures', and its call of the superclass's constructor.
	code := c.NewMethod(cf.AccPublic, "<init>", ru.ctor)
	code.AllocLocal("L" + ru.name + ";")
	ds := cf.DescParams(r.Ctor)
	slots := map[int]int{}  // the template's parameters' new locals, by index
	byslot := map[int]int{} // the template's parameters, by slot
	s := 1
	for k, d := range ds {
		byslot[s] = k
		s += cf.KindOf(d).Size
		if _, ok := r.Args[k]; !ok {
			slots[k] = code.AllocLocal(d)
		}
	}
	thisSlot := -1
	if ru.this {
		thisSlot = code.AllocLocal(owner)
	}
	capSlots := make([]int, len(ru.caps))
	for k, v := range ru.caps {
		capSlots[k] = code.AllocLocal(storageDesc(v))
	}
	for _, st := range r.Stores {
		code.Local(cf.ALOAD, 0)
		code.Local(loadOpOf(st.Desc), slots[st.Param])
		code.FieldInsn(cf.PUTFIELD, ru.name, st.Field, st.Desc)
	}
	if ru.this {
		code.Local(cf.ALOAD, 0)
		code.Local(cf.ALOAD, thisSlot)
		code.FieldInsn(cf.PUTFIELD, ru.name, "this$0", owner)
	}
	for k, v := range ru.caps {
		code.Local(cf.ALOAD, 0)
		code.Local(loadOpOf(storageDesc(v)), capSlots[k])
		code.FieldInsn(cf.PUTFIELD, ru.name, regenField(v), storageDesc(v))
	}
	if templateBody(g, r) != nil {
		// As the template's, whose lines the copy keeps (see
		// templateLines).
		code.Line(r.CtorLine)
	}
	code.Local(cf.ALOAD, 0)
	for _, ins := range slices.Concat(r.Super, r.After) {
		switch op := ins.Op; {
		case op == cf.INVOKESPECIAL:
			code.Invoke(cf.INVOKESPECIAL, ins.Owner, "<init>", ins.Desc)
		case op == cf.PUTFIELD:
			code.FieldInsn(op, ru.name, ins.Name, ins.Desc)
		case op == cf.ALOAD && ins.Local == 0:
			code.Local(op, 0)
		case cf.ILOAD <= op && op <= cf.ALOAD:
			code.Local(op, slots[byslot[ins.Local]])
		case op == cf.ACONST_NULL:
			code.Op(op)
		default:
			code.Iconst(int32(ins.Int))
		}
	}
	code.Op(cf.RETURN)
	finishCode(code)

	ru.line = in.templateLines(c, ru)
	for _, m := range r.Methods {
		m.Sig = inline.SubstVars(m.Sig, sigs)
		if m.Suspend {
			in.regenSuspendMethod(c, ru, m)
		} else {
			in.regenMethod(c, ru, m)
		}
	}
	if r.Singleton {
		// Its INSTANCE, as the template's static initializer creates it,
		// last, as kotlinc's copy has it.
		code := c.NewMethod(cf.AccStatic, "<clinit>", "()V")
		code.New(ru.name)
		code.Op(cf.DUP)
		code.Invoke(cf.INVOKESPECIAL, ru.name, "<init>", "()V")
		code.FieldInsn(cf.PUTSTATIC, ru.name, "INSTANCE", "L"+ru.name+";")
		code.Op(cf.RETURN)
		finishCode(code)
	}
	line := 0
	if in.x != nil {
		line = in.x.Pos().Line
	}
	g.localClass(c, g.cls, g.code.Name(), g.code.Desc(), line, kmeta.WriteSynthetic())
	// Public, as kotlinc's copies of a template are.
	c.InnerClasses[len(c.InnerClasses)-1].Access |= cf.AccPublic
	g.cls.InnerClasses[len(g.cls.InnerClasses)-1].Access |= cf.AccPublic
	if ru.line != 0 {
		c.Line = 0 // the constructor's line is the template's
	}
}

// templateBody returns a method body of template r with lines, whose
// copy keeps the template's lines, or nil if the template has none or
// the copy's code has no lines.
func templateBody(g *gen, r *inline.Regen) *inline.Body {
	if g.noLines > 0 {
		return nil // an inline-only function's template keeps its lines
	}
	for _, m := range r.Methods {
		if m.Body.Source != "" && len(m.Body.Lines) > 0 {
			return m.Body
		}
	}
	return nil
}

// templateLines makes class c, a template's copy, of the template's
// source file, as kotlinc's inliner copies it: its methods' code keeps
// the template's own lines, and the lines of the code inlined into it,
// the template's and the caller's lambdas', are mapped past them as they
// come (see inliner.mapLine and regenGen). It
// returns the line of the copy's call in the caller's file, or 0 if the
// template has no lines, whose copy is of the caller's file.
func (in *inliner) templateLines(c *cf.Class, ru *regenUse) int {
	g := in.g
	r := templateBody(g, ru.r)
	if r == nil {
		c.SourceFile = filepath.Base(g.file.Path) // for the methods' lines: see mapLine
		return 0
	}
	c.SourceFile = r.Source
	if s := r.SMAP(); s != nil {
		// The template's own file, which for a template that is itself a
		// copy is its template's.
		c.SMAP = cf.NewSMAP(s.Files[0].Name, s.Files[0].Path, s.Lines())
	} else {
		last := 0
		for _, m := range ru.r.Methods {
			for _, e := range m.Body.Lines {
				last = max(last, e[1])
			}
		}
		c.SMAP = cf.NewSMAP(r.Source, r.Class, last)
	}
	c.SMAP.Keep = true
	if in.x != nil {
		return in.x.Pos().Line
	}
	return g.regenLine // a template nested in another's copy
}

// regenMethod generates a method of a template's copy: the template's
// method, copied as an inline body whose field parameters are the
// lambdas, which read their captures from the copy's fields.
func (in *inliner) regenMethod(c *cf.Class, ru *regenUse, m inline.RegenMethod) {
	g := in.g
	lc := &lambdaCtx{slots: map[*types.VarSym]int{}, class: true}
	rg := in.regenGen(c, ru, m, lc)
	if m.Sig != "" {
		c.LastMethod().SetSignature(m.Sig)
	}
	code := rg.code
	static := m.Access&cf.AccStatic != 0
	if !static {
		code.AllocLocal("L" + c.Name + ";")
	}
	ds := cf.DescParams(m.Desc)
	slots := make([]int, len(ds))
	for k, d := range ds {
		slots[k] = code.AllocLocal(d)
	}
	if ru.this {
		owner := "L" + g.thisClass().Name + ";"
		lc.this = code.AllocLocal(owner)
		code.Local(cf.ALOAD, 0)
		code.FieldInsn(cf.GETFIELD, c.Name, "this$0", owner)
		code.Local(cf.ASTORE, lc.this)
	}
	for _, v := range ru.caps {
		slot := code.AllocLocal(storageDesc(v))
		code.Local(cf.ALOAD, 0)
		code.FieldInsn(cf.GETFIELD, c.Name, regenField(v), storageDesc(v))
		code.Local(storeOpOf(storageDesc(v)), slot)
		lc.slots[v] = slot
	}
	// The body's arguments: this and the parameters, which are the
	// method's own locals where the body doesn't assign them. Its field
	// parameters, which are inlined, take no placeholders.
	b := m.Body
	bound := bindParams(b, slots, len(ds))
	if !static && !bound.has(0) {
		code.Local(cf.ALOAD, 0)
	}
	first := 0
	if b.This {
		first = 1
	}
	for k, d := range ds {
		if !bound.has(k + first) {
			code.Local(loadOpOf(d), slots[k])
		}
	}
	rg.inlineWith(b, nil, func(rin *inliner) {
		rin.renamed = map[string]string{ru.r.Name: c.Name}
		rin.bind(bound)
		rin.fieldLambdas(ru)
	})
	if ret := cf.RetDesc(m.Desc); ret == "V" {
		code.Op(cf.RETURN)
	} else {
		code.Op(cf.KindOf(ret).Return)
	}
	rg.check()
}

// boundParams are the parameters of a template's method body that are
// its copy's own locals, by the body's parameter index (see
// inliner.bound).
type boundParams map[int]int

func (bp boundParams) has(i int) bool { _, ok := bp[i]; return ok }

// bindParams returns the parameters of body b, a template's method, that
// its copy's method, whose own parameters' locals are slots, takes in
// place: this, in local 0, and the first n of its descriptor's, where the
// body doesn't assign them, as kotlinc's copy, which is the method with
// the lambdas inlined.
func bindParams(b *inline.Body, slots []int, n int) boundParams {
	bp := boundParams{}
	first := 0
	if b.This {
		first = 1
		if !b.Stores(0) {
			bp[0] = 0
		}
	}
	for k := 0; k < n; k++ {
		if p := b.Params[first+k]; !b.Stores(p.Slot) {
			bp[first+k] = slots[k]
		}
	}
	return bp
}

// bind sets up the inliner's bound parameters (see inliner.bound).
func (in *inliner) bind(bp boundParams) {
	in.bound, in.boundSlots = bp, map[int]bool{}
	for i := range bp {
		in.boundSlots[in.b.Params[i].Slot] = true
	}
}

// fieldLambdas sets up the inliner of a method of a template's copy ru:
// its field parameters are ru's lambdas, inlined at their invokes.
func (in *inliner) fieldLambdas(ru *regenUse) {
	for i, p := range in.b.Params {
		if p.Field == "" {
			continue
		}
		l := ru.lambdas[p.Field]
		if l == nil {
			continue // the template of a twin without lambdas
		}
		in.lambdas[i] = l
		for _, ld := range slices.Concat(p.Loads, p.Swaps) {
			in.skip[ld] = true
		}
		for _, inv := range p.Invokes {
			in.invokes[inv] = l
			if !l.Composable {
				in.unbox(inv, p, l)
			}
		}
	}
	in.findRegens()
}

// regenGen returns the generator of method m of a template's copy c,
// whose lambdas' context is lc, with the method started. The copy's
// marked operations take the call's type arguments.
func (in *inliner) regenGen(c *cf.Class, ru *regenUse, m inline.RegenMethod, lc *lambdaCtx) *gen {
	g := in.g
	lines := g.lines.inLambda()
	if ru.line != 0 {
		// The copy keeps the template's lines: the caller's lambdas'
		// are mapped past them, for no call, as kotlinc's inliner maps
		// them.
		if lines == nil {
			caller := cf.SMAPFile{Name: filepath.Base(g.file.Path), Path: g.cls.Name}
			if g.regen != nil {
				caller = g.regen.caller
			}
			lines = &lineMap{file: caller}
		}
		lines.call = 0
	}
	rg := &gen{file: g.file, cls: c, owner: g.thisClass(), shared: g.shared, copied: g.copyStack(), prefix: m.Name + "$lambda",
		lam: lc, noLines: g.noLines, lines: lines, lambdaReified: g.reifiedSubst(), libLine: g.libLine, libFn: g.libFn,
		reified: in.reified, reifiedTypes: g.reifiedTypes, regenLine: ru.line}
	if ru.line != 0 {
		// The template's code has lines, its own (see inliner.mapLine),
		// also where the function is inline-only.
		rg.libLine = ru.line
	}
	rg.code = c.NewMethod(m.Access, m.Name, m.Desc)
	return rg
}

// regenSuspendMethod generates suspend member m of a template's copy c,
// whose body is the member's m$$forInline twin (see
// inline.Template.Twins): a state machine, with a continuation class of
// its own, which copies the twin's body as an inline suspend function's.
func (in *inliner) regenSuspendMethod(c *cf.Class, ru *regenUse, m inline.RegenMethod) {
	g := in.g
	rg := in.regenGen(c, ru, m, &lambdaCtx{slots: map[*types.VarSym]int{}, class: true})
	if m.Sig != "" {
		c.LastMethod().SetSignature(m.Sig)
	}
	code := rg.code
	code.AllocLocal("L" + c.Name + ";")
	ds := cf.DescParams(m.Desc)
	slots := make([]int, len(ds))
	for k, d := range ds {
		slots[k] = code.AllocLocal(d)
	}
	// As kotlinc's, the copy is a state machine only if it has
	// suspension points: the twin's, or the inlined lambdas'.
	suspends := len(m.Body.Suspends) > 0
	for _, l := range ru.lambdas {
		suspends = suspends || hasSuspension([]syntax.Expr{l})
	}
	// As kotlinc's, the copy's classes are numbered in the order it
	// creates them: the continuation, then those the twin creates.
	cont := ""
	for suspends && (cont == "" || g.file.Named[cont]) {
		g.shared.count[c.Name]++
		cont = c.Name + "$" + strconv.Itoa(g.shared.count[c.Name])
	}
	line := 0
	switch {
	case ru.line != 0:
		// As kotlinc's, the line before the copy's call, not mapped.
		line = ru.line - 1
	case in.x != nil:
		line = in.x.Pos().Line
	}
	name, desc := m.Name, m.Desc
	sm := &stateMachine{name: name, desc: desc, cls: cont, completion: slots[len(slots)-1], this: true, public: true, line: line,
		ret: types.AnyType.Nullable(), skip: map[int]bool{}, call: func(g *gen) { g.code.Invoke(cf.INVOKEVIRTUAL, c.Name, name, desc) }}
	rg.sm = sm
	if suspends {
		code.TraceLiveness()
	}
	// The lambdas' captures and the caller's this, read from the copy's
	// fields on each entry, which the state machine doesn't save.
	if ru.this {
		owner := "L" + g.thisClass().Name + ";"
		rg.lam.this = code.AllocLocal(owner)
		code.Local(cf.ALOAD, 0)
		code.FieldInsn(cf.GETFIELD, c.Name, "this$0", owner)
		code.Local(cf.ASTORE, rg.lam.this)
		sm.skip[rg.lam.this] = true
	}
	for _, v := range ru.caps {
		slot := code.AllocLocal(storageDesc(v))
		code.Local(cf.ALOAD, 0)
		code.FieldInsn(cf.GETFIELD, c.Name, regenField(v), storageDesc(v))
		code.Local(storeOpOf(storageDesc(v)), slot)
		rg.lam.slots[v] = slot
		sm.skip[slot] = true
	}
	if suspends {
		lines := rg.lines
		if ru.line != 0 {
			rg.lines = nil // the state machine's line is the class's: see above
		}
		rg.stateMachineEntry(sm)
		rg.lines = lines
	}
	// As regenMethod's, but for the continuation, the state machine's.
	b := m.Body
	bound := bindParams(b, slots, len(ds)-1)
	if !bound.has(0) {
		code.Local(cf.ALOAD, 0)
	}
	for k, d := range ds[:len(ds)-1] {
		if !bound.has(k + 1) {
			code.Local(loadOpOf(d), slots[k])
		}
	}
	rg.currentContinuation()
	rg.inlineWith(b, nil, func(rin *inliner) {
		rin.renamed = map[string]string{ru.r.Name: c.Name}
		rin.suspend = true
		rin.bind(bound)
		rin.fieldLambdas(ru)
	})
	if code.Reachable() {
		code.Op(cf.ARETURN)
	}
	rg.endSuspend()
	if cc := g.shared.classes[cont]; cc != nil && ru.line != 0 && m.ContSMAP != nil {
		// The continuation is the copy of the twin's, as kotlinc's: of
		// the template's file, with its SMAP.
		cc.SourceFile = m.ContSMAP.Files[0].Name
		cc.SMAP = m.ContSMAP.Clone()
		cc.SMAP.Keep = true
	}
}

// copyClassPrefix returns the start of the names of the classes that the
// copy makes, as kotlinc names them: Caller$method$$inlined$name, with
// the method's JVM name, sort-impl in a value class. In a copy of the
// program's inline function, name is that function's, the outermost's,
// as kotlinc regenerates the classes that its method made for it.
func (in *inliner) copyClassPrefix() string {
	g := in.g
	method := strings.TrimSuffix(g.prefix, "$lambda")
	if n := g.code.Name(); strings.HasPrefix(n, method+"-") {
		method = n // mangled
	}
	// An inline suspend function's copy is of its m$$forInline twin.
	name := strings.TrimSuffix(in.b.Name, "$$forInline")
	for _, s := range g.srcInl {
		if !s.defaults {
			name = s.d.Name
			break
		}
	}
	return g.cls.Name + "$" + method + "$$inlined$" + name
}
