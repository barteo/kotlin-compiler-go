package codegen

import (
	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/mavenver"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// Version overloading. A function or constructor whose optional
// parameters say the version they were introduced at, @IntroducedAt("v"),
// keeps, for Java callers and code compiled against an older version, an
// overload for each older version: the function without the parameters
// of the newer ones, as kotlinc's VersionOverloadsLowering writes it. It
// is deprecated (ERROR), not in the metadata, and calls the function's
// name$default (or the constructor's) with the dropped parameters
// omitted. As it keeps the default values of the parameters it takes, it
// has a name$default of its own. kotlinc 2.4 and 2.5 write the same
// overloads; 2.5 also allows a final override whose parameters inherit
// their default values, whose overloads call the overridden function's
// name$default.

// versionWrapper is an overload for an older version.
type versionWrapper struct {
	omitted argMask // the parameters of newer versions
	version string  // the version, "" for the parameters without one
}

// introducedAtVersion returns the version of the @IntroducedAt among
// annotations anns, if there is one.
func introducedAtVersion(anns []syntax.Annotation) (string, bool) {
	for i := range anns {
		if a := &anns[i]; a.Is("IntroducedAt") && (a.Target == "" || a.Target == "param") {
			s, _ := a.Str("version")
			return s, true
		}
	}
	return "", false
}

// versionWrappers returns the overloads for the older versions of a
// function with parameters params, the newest first, as kotlinc writes
// them. more, if not nil, gives the other annotations of parameter i, a
// primary constructor's modifiers'.
func versionWrappers(params []*syntax.Param, more func(i int) []syntax.Annotation) []versionWrapper {
	versions := make([]*string, len(params))
	for i, p := range params {
		s, ok := introducedAtVersion(p.Annotations)
		if !ok && more != nil {
			s, ok = introducedAtVersion(more(i))
		}
		if ok {
			versions[i] = &s
		}
	}
	var out []versionWrapper
	for _, l := range mavenver.Levels(versions) {
		w := versionWrapper{version: l.Version}
		for i, o := range l.Omitted {
			if o {
				w.omitted.set(i)
			}
		}
		out = append(out, w)
	}
	return out
}

// versionWrappersOf returns the overloads that versionOverloads writes
// for function fd, a method of owner or, if it is nil, a top-level
// function.
func versionWrappersOf(fd *syntax.FunDecl, owner *types.ClassSym) []versionWrapper {
	f := fd.Sym
	if f == nil || f.Abstract || f.Composable || owner != nil && (owner.Value || owner.Interface) || len(fd.Params) != len(f.Params) {
		return nil
	}
	return versionWrappers(fd.Params, nil)
}

// sameMask reports whether masks a and b have the same bits set.
func sameMask(a, b argMask) bool {
	for i := range max(len(a), len(b)) * 32 {
		if a.has(i) != b.has(i) {
			return false
		}
	}
	return true
}

// deprecateWrapper marks method m as kotlinc marks a version overload.
func deprecateWrapper(m cf.MemberRef, version string) {
	which := "the initial version."
	if version != "" {
		which = "version " + version + "."
	}
	m.Deprecate()
	m.Annotate(cf.Annotation{Type: "Lkotlin/Deprecated;", Values: []cf.ElementPair{
		{Name: "message", Value: cf.ElementValue{Tag: 's', Const: "This method is kept for binary compatibility purposes, please use the main overload. This overload corresponds to " + which}},
		{Name: "level", Value: cf.ElementValue{Tag: 'e', Enum: [2]string{"Lkotlin/DeprecationLevel;", "ERROR"}}},
	}}, true)
}

// versionOverloads generates the version overloads of function fd, a
// method of owner or, if it is nil, a top-level function, with access,
// and their name$default methods.
func (g *gen) versionOverloads(fd *syntax.FunDecl, owner *types.ClassSym, access uint16) {
	f := fd.Sym
	ws := versionWrappersOf(fd, owner)
	if len(ws) == 0 {
		return
	}
	switch {
	case f.Private || fd.Visibility == syntax.Private:
		access = access&^(cf.AccPublic|cf.AccProtected) | cf.AccPrivate
	case fd.Visibility == syntax.Protected:
		access = access&^cf.AccPublic | cf.AccProtected
	}
	shift := len(f.Contexts) // the mask's bit of the first parameter
	for _, w := range ws {
		kept := taken(f.Params, w.omitted)
		ws := *f
		ws.Params, ws.Desc = kept, ""
		wd := funDesc(&ws)
		acc := access &^ cf.AccVarargs
		if hasVararg(kept) && !f.Suspend {
			acc |= cf.AccVarargs
		}
		g.code = g.cls.NewMethod(acc, f.JVM(), wd)
		m := g.cls.LastMethod()
		g.signParams(m, f, fd, wd, types.InvalidType, kept, nil)
		g.cls.Throws(f.Throws...)
		stubAnnotations(m, fd, f.Ext, kept)
		deprecateWrapper(m, w.version)
		g.code.Line(fd.P.Line)
		if owner != nil {
			g.code.Local(cf.ALOAD, g.code.AllocLocal("L"+owner.Name+";"))
		}
		for _, p := range f.Contexts {
			slot := g.code.AllocLocal(paramDesc(p.Type))
			g.code.Local(loadOp(p.Type), slot)
		}
		if f.Ext {
			slot := g.code.AllocLocal(desc(f.Recv))
			g.checkParam(slot, f.Recv, "<this>")
			g.code.Local(loadOp(f.Recv), slot)
		}
		var mask argMask
		for i, p := range f.Params {
			pd := desc(p.Type)
			if w.omitted.has(i) {
				mask.set(shift + i)
				g.zero(pd)
				continue
			}
			slot := g.code.AllocLocal(pd)
			g.code.NameLocal(slot, p.Name)
			g.checkParam(slot, p.Type, p.Name)
			g.code.Local(loadOpOf(pd), slot)
		}
		if f.Suspend {
			k := g.code.AllocLocal(types.ContinuationDesc)
			g.code.NameLocal(k, "$completion")
			g.code.Local(cf.ALOAD, k)
		}
		if owner != nil {
			g.invokeDefault(f, mask)
		} else {
			g.invokeStatic(g.cls.Name, f, mask, false)
		}
		g.code.Op(returnOpOf(cf.RetDesc(wd)))
		g.check()

		// The overload's own name$default, for the default values of the
		// parameters it takes.
		var params []*syntax.Param
		for i, p := range fd.Params {
			if !w.omitted.has(i) {
				params = append(params, p)
			}
		}
		if hasDefaults(params) && !fd.Inline {
			wfd := *fd
			wfd.Params, wfd.Sym, wfd.Body, wfd.ExprBody = params, &ws, nil, nil
			g.defaults(&wfd, owner)
			g.cls.LastMethod().Deprecate()
		}
	}
}

// ctorVersionOverloads generates the version overloads of constructor
// ctor, declared with modifiers m and parameters params, which more, if
// not nil, gives a primary constructor's parameters' other annotations
// of: each calls the constructor with the newer parameters omitted.
func (g *gen) ctorVersionOverloads(m *syntax.Modifiers, ctor *types.FunSym, params []*syntax.Param, more func(i int) []syntax.Annotation) {
	ws := versionWrappers(params, more)
	if cls := ctor.Owner; len(ws) == 0 || len(params) != len(ctor.Params) || cls == nil || cls.Value ||
		cls.Inner || cls.Entries != nil || cls.Local || cls.Anonymous {
		// Not yet those whose constructors take more than their
		// parameters: an inner class's outer instance, an enum entry's
		// name and ordinal, a local class's captures.
		return
	}
	d := defaultsDesc(methodDesc(ctor.Params, types.UnitType), len(ctor.Params), ctorMarker)
	access := uint16(cf.AccPublic)
	switch {
	case m.Visibility == syntax.Private || ctor.Private:
		access = cf.AccPrivate
	case m.Visibility == syntax.Protected:
		access = cf.AccProtected
	}
	for _, w := range ws {
		kept := taken(ctor.Params, w.omitted)
		wd := methodDesc(kept, types.UnitType)
		if g.cls.HasMethod("<init>", wd) {
			continue // a @JvmOverloads overload's, which kotlinc reports a clash of
		}
		acc := access
		if hasVararg(kept) {
			acc |= cf.AccVarargs
		}
		g.code = g.cls.NewMethod(acc, "<init>", wd)
		mr := g.cls.LastMethod()
		var ps []sigPart
		for i, p := range ctor.Params {
			if !w.omitted.has(i) {
				var ref *syntax.TypeRef
				if !params[i].Vararg {
					ref = params[i].Type
				}
				ps = append(ps, typedPart(p.Type, ref))
			}
		}
		if s := methodSig(nil, ps, sigPart{t: types.UnitType}, wd, 0, g.wildcards(m.Annotations, ctor.Owner)); s != "" {
			mr.SetSignature(s)
		}
		deprecateWrapper(mr, w.version)
		g.code.Local(cf.ALOAD, g.code.AllocLocal("L"+ctor.Owner.Name+";"))
		for i, p := range ctor.Params {
			pd := desc(p.Type)
			if w.omitted.has(i) {
				g.zero(pd)
				continue
			}
			slot := g.code.AllocLocal(pd)
			g.code.NameLocal(slot, p.Name)
			g.checkParam(slot, p.Type, p.Name)
			g.code.Local(loadOpOf(pd), slot)
		}
		g.pushMask(w.omitted, len(ctor.Params))
		g.code.Invoke(cf.INVOKESPECIAL, ctor.Owner.Name, "<init>", d)
		g.code.Op(cf.RETURN)
		g.check()

		// The overload's own constructor for omitted arguments.
		var keptParams []*syntax.Param
		for i, p := range params {
			if !w.omitted.has(i) {
				keptParams = append(keptParams, p)
			}
		}
		if hasDefaults(keptParams) {
			wc := *ctor
			wc.Params, wc.Desc = kept, ""
			g.defaultConstructor(&wc, keptParams)
		}
	}
}

// copyVersionOverloads generates the version overloads of the copy
// function f of data class cd, whose properties are props: each calls copy$default with the newer parameters omitted, and has a
// copy$default of its own, whose omitted arguments are the properties'
// values.
func (g *gen) copyVersionOverloads(cd *syntax.ClassDecl, f *types.FunSym, props []*types.VarSym) {
	cls := cd.Sym
	access, dflt := uint16(cf.AccPublic|cf.AccFinal), uint16(cf.AccPublic|cf.AccStatic|cf.AccSynthetic)
	switch {
	case f.Private:
		access, dflt = cf.AccPrivate|cf.AccFinal, cf.AccStatic|cf.AccSynthetic
	case f.Protected:
		access = cf.AccProtected | cf.AccFinal
	}
	params := make([]*syntax.Param, len(cd.CtorParams))
	for i, cp := range cd.CtorParams {
		params[i] = &cp.Param
	}
	ws := versionWrappers(params, func(i int) []syntax.Annotation { return cd.CtorParams[i].Modifiers.Annotations })
	if len(ws) == 0 || len(f.Params) != len(params) || len(props) != len(params) || cls.Local {
		return
	}
	self := "L" + cls.Name + ";"
	full := defaultsDesc("("+self+methodDesc(f.Params, f.Ret)[1:], len(f.Params), objMarker)
	for _, w := range ws {
		kept := taken(f.Params, w.omitted)
		wd := methodDesc(kept, f.Ret)
		g.code = g.cls.NewMethod(access, f.JVM(), wd)
		m := g.cls.LastMethod()
		deprecateWrapper(m, w.version)
		nullability(methodAdder(m), f.Ret)
		g.code.AllocLocal(self)
		var keptProps []*types.VarSym
		for i, p := range f.Params {
			if w.omitted.has(i) {
				continue
			}
			keptProps = append(keptProps, props[i])
			g.setSlot(p, g.code.AllocLocal(paramDesc(p.Type)))
			g.named(p)
			nullability(paramAdder(m, len(keptProps)-1), p.Type)
		}
		g.checkParams(nil, nil, kept)
		g.code.Local(cf.ALOAD, 0)
		for i, p := range f.Params {
			if w.omitted.has(i) {
				g.zero(desc(p.Type))
				continue
			}
			g.code.Local(loadOp(p.Type), g.slot(p))
		}
		g.pushMask(w.omitted, len(f.Params))
		g.code.Invoke(cf.INVOKESTATIC, cls.Name, f.JVM()+"$default", full)
		g.code.Op(cf.ARETURN)
		g.check()

		// Its copy$default: an omitted argument is the property's value.
		g.code = g.cls.NewMethod(dflt, f.JVM()+"$default", defaultsDesc("("+self+wd[1:], len(kept), objMarker))
		g.cls.LastMethod().Deprecate()
		g.code.AllocLocal(self)
		for _, p := range kept {
			g.setSlot(p, g.code.AllocLocal(paramDesc(p.Type)))
			g.named(p)
		}
		masks := g.allocMasks(len(kept), objMarker)
		for j, p := range kept {
			skip := cf.NewLabel()
			g.jumpIfPassed(masks, j, skip)
			g.code.Local(cf.ALOAD, 0)
			g.code.FieldInsn(cf.GETFIELD, cls.Name, keptProps[j].Name, desc(types.FieldType(keptProps[j])))
			g.code.Local(storeOp(p.Type), g.slot(p))
			g.code.Place(skip)
		}
		g.code.Local(cf.ALOAD, 0)
		for _, p := range kept {
			g.code.Local(loadOp(p.Type), g.slot(p))
		}
		g.code.Invoke(cf.INVOKEVIRTUAL, cls.Name, f.JVM(), wd)
		g.code.Op(cf.ARETURN)
		g.check()
	}
}
