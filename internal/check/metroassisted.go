package check

import (
	"fmt"
	"slices"
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// The assisted factories of generate-factories=true. For an
// @AssistedFactory, Metro 1.6.0 writes a class Impl nested in it, whose
// function calls the invoke of its target's MetroFactory, and whose
// static create(delegateFactory) returns a Provider of it; and it keeps
// an AssistedFactoryImplProto in the factory's metadata, which a graph in
// another module reads to call create. See docs/metro-factories.md.

// mImplName is the simple name of an assisted factory's implementation.
const mImplName = "Impl"

// assistedImpls writes the Impl of each @AssistedFactory of the program
// whose target's MetroFactory kc wrote (see injectedFactory), or the
// class path has.
func (m *metroAnalysis) assistedImpls() {
	for _, d := range m.assistedFactories {
		m.assistedImpl(d)
	}
}

// assistedImpl writes the Impl of @AssistedFactory d, an interface or an
// abstract class, which Impl extends with its constructor without
// parameters, if kc can: one whose single abstract function returns its
// target, a class with an assisted MetroFactory, of the program or the
// class path, and has a parameter of each of the target's assisted
// parameters' names.
func (m *metroAnalysis) assistedImpl(d *syntax.ClassDecl) {
	f := d.Sym
	if f.Private || f.Inner {
		return
	}
	super := ""
	if !f.Interface {
		if !f.Abstract || f.Ctor == nil && len(f.Ctors) == 0 || !slices.ContainsFunc(append([]*types.FunSym{f.Ctor}, f.Ctors...), func(c *types.FunSym) bool {
			return c != nil && len(c.Params) == 0 && !c.Private
		}) {
			return
		}
		super = "()"
	}
	var sam *mMember
	for _, mm := range m.inherited(f) {
		if mm.abstract {
			if sam != nil {
				return
			}
			sam = mm
		}
	}
	if sam == nil || sam.prop || sam.recv != nil || sam.suspend || len(sam.typeParams) > 0 || sam.ret.K != types.Class || sam.ret.N {
		return
	}
	target := sam.ret.C
	if !m.assistedTargets[target] && (isSource(target) || !m.classPathAssistedFactory(target)) {
		return
	}
	ctor, pa, _, _ := m.ctorOf(target)
	if ctor == nil {
		return
	}
	byName := map[string]bool{}
	var params []string
	for _, p := range sam.params {
		ts, ok := kotlinTypeSrc(p.Type)
		if !ok {
			return
		}
		byName[p.Name] = true
		params = append(params, backtick(p.Name)+": "+ts)
	}
	var args []string
	for i, p := range ctor.Params {
		if i < len(pa) && m.findRole(pa[i], rAssisted) != nil {
			if !byName[p.Name] {
				return // Metro reports it
			}
			args = append(args, backtick(p.Name))
		}
	}
	tdecl, targs, ok := classTypeParams(f)
	if !ok {
		return
	}
	ret, ok := kotlinTypeSrc(sam.ret)
	if !ok {
		return
	}
	factory := metroClassName(target) + "." + mFactoryName
	if sam.ret.A != nil && len(sam.ret.A.List) > 0 {
		var ts []string
		for _, a := range sam.ret.A.List {
			s, ok := kotlinTypeSrc(a.T)
			if !ok || a.T.K == types.Invalid {
				return
			}
			ts = append(ts, s)
		}
		factory += "<" + strings.Join(ts, ", ") + ">"
	}
	self := metroClassName(f) + targs
	var b strings.Builder
	fmt.Fprintf(&b, "class %s%s private constructor(private val delegateFactory: %s) : %s%s {\n", mImplName, tdecl, factory, self, super)
	fmt.Fprintf(&b, "final override fun %s(%s): %s = delegateFactory.invoke(%s)\n", backtick(sam.name), strings.Join(params, ", "), ret, strings.Join(args, ", "))
	fmt.Fprintf(&b, "companion object {\n@kotlin.jvm.JvmStatic fun %s create(delegateFactory: %s): %s<%s> = dev.zacsweers.metro.providerOf<%s>(%s%s(delegateFactory))\n}\n}",
		tdecl, factory, mProviderSrc, self, self, mImplName, targs)
	m.plan.members[f.Name] = append(m.plan.members[f.Name], b.String())
	m.facts.of(f.Name).assistedImpl = sam.name
}

// classPathAssistedFactory reports whether class target of the class path
// has the MetroFactory of an assisted-injected class, which Metro, or kc,
// wrote, and Metro annotates @AssistedMarker.
func (m *metroAnalysis) classPathAssistedFactory(target *types.ClassSym) bool {
	cf := m.classfile(target.Name + "$" + mFactoryName)
	if cf == nil {
		return false
	}
	for _, a := range convertAll(cf.Class) {
		if a.cls == "dev/zacsweers/metro/internal/AssistedMarker" {
			return true
		}
	}
	return false
}
