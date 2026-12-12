package check

import (
	"slices"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// topFuns returns the program's top-level functions that a simple name
// can call, in Kotlin's order: explicit imports, the file's package, then
// star imports. An explicit import from the class path hides them.
func (c *Checker) topFuns(name string) []*types.FunSym {
	if levels := c.topFunLevels(name); len(levels) > 0 {
		return levels[0]
	}
	return nil
}

// topFunsFor is topFuns for call x: as in Kotlin, a level whose functions
// can't take the arguments' types gives way to the next one that can, as
// kotlinx.coroutines.time's delay(Duration) to kotlinx.coroutines'
// delay(Long) for delay(duration.coerceToMillis()).
func (c *Checker) topFunsFor(name string, x *syntax.Call) []*types.FunSym {
	levels := c.topFunLevels(name)
	switch len(levels) {
	case 0:
		return nil
	case 1:
		return levels[0]
	}
	ts := c.argTypes(x)
	for _, fs := range levels {
		if slices.ContainsFunc(fs, func(f *types.FunSym) bool { return c.mayTake(f, x) && c.takeTypes([]*types.FunSym{f}, x, ts) }) {
			return fs
		}
	}
	return levels[0]
}

// topFunLevels returns the levels of topFuns that have functions named
// name, in order.
func (c *Checker) topFunLevels(name string) [][]*types.FunSym {
	var levels [][]*types.FunSym
	if fs := nonExt(c.userFuns[name]); len(fs) > 0 {
		levels = append(levels, fs)
	}
	if _, ok := c.callableImport(name); ok || len(c.funImports[name]) > 0 {
		return levels
	}
	if fs := nonExt(c.funsOf(c.pkg, name)); len(fs) > 0 {
		levels = append(levels, fs)
	}
	cls, ok := c.imports[name]
	if !ok && !c.renamedAway(c.pkg.Name, name) {
		cls = c.pkg.Classes[name]
	}
	if cls != nil && !cls.Object && constructible(cls) {
		// A class imported explicitly or of the file's package comes
		// before the star imports: its constructor is called.
		return levels
	}
	var fs []*types.FunSym
	for _, p := range c.userStars {
		fs = append(fs, nonExt(c.funsOf(p, name))...)
	}
	if len(fs) > 0 {
		levels = append(levels, fs)
	}
	return levels
}

// visible leaves out the private top-level functions of other files,
// which aren't candidates for call x, unless no other may take it: then
// the call reports that it can't access them.
func (c *Checker) visible(fs []*types.FunSym, x *syntax.Call) []*types.FunSym {
	if !slices.ContainsFunc(fs, c.hiddenFun) || !slices.ContainsFunc(fs, func(f *types.FunSym) bool { return !c.hiddenFun(f) && c.mayTake(f, x) }) {
		return fs
	}
	return slices.DeleteFunc(slices.Clone(fs), c.hiddenFun)
}

// hiddenFun reports whether the code can't see function f: another
// file's private top-level function, or a class's private or protected
// member extension.
func (c *Checker) hiddenFun(f *types.FunSym) bool {
	return !c.funVisible(f)
}

// topVar returns the program's top-level property that a simple name
// refers to, in the same order, or nil.
func (c *Checker) topVar(name string) *types.VarSym {
	return c.propAlt(c.topVar1(name))
}

func (c *Checker) topVar1(name string) *types.VarSym {
	if v, ok := c.userVars[name]; ok {
		return v
	}
	if c.valueImport(name) {
		return nil // an explicitly imported member comes first
	}
	if c.renamedAway(c.pkg.Name, name) {
		return c.topVarOutside(name)
	}
	if v, ok := c.fileVars[name]; ok {
		return v
	}
	if v, ok := c.pkg.Vars[name]; ok {
		if w, ok := c.pkg.PrivateVars[name]; ok && len(w.Contexts) == 0 && c.contextsMissing(v) {
			// As K2 has it, of a property whose context arguments aren't
			// found and another file's private one that is only
			// invisible, the invisible one is the more applicable: its
			// INVISIBLE_REFERENCE, which context-sensitive resolution
			// then looks past (see csrInstead), not NO_CONTEXT_ARGUMENT.
			return w
		}
		return v
	}
	if v := c.topVarOutside(name); v != nil {
		return v
	}
	if v, ok := c.pkg.PrivateVars[name]; ok {
		return v // another file's, which checkTopVar reports
	}
	return nil
}

// topVarOutside is topVar1 below the file's package: the star imports,
// then the default imports.
func (c *Checker) topVarOutside(name string) *types.VarSym {
	for _, p := range c.userStars {
		if v, ok := p.Vars[name]; ok && !c.renamedAway(p.Name, name) {
			return v
		}
	}
	if c.u.ext.kotlin {
		// A Kotlin library's, by a star import, then the standard
		// library's default imports: DEFAULT_BUFFER_SIZE.
		for _, r := range c.starPkgs() {
			if c.renamedAway(r.name, name) {
				continue
			}
			if v := c.u.ext.pkgVarIn(r, name); v != nil {
				return v
			}
		}
		for _, r := range c.u.ext.defaultRefs() {
			if c.renamedAway(r.name, name) {
				continue
			}
			if v := c.u.ext.pkgVarIn(r, name); v != nil {
				return v
			}
		}
	}
	return nil
}

// starVarAmbiguous reports whether v, a top-level property of the
// program's packages that one star import gives, is also, as another
// property, given by another: as in Kotlin, the use is ambiguous. So is
// the file's private property that another file of its package declares
// public.
func (c *Checker) starVarAmbiguous(name string, v *types.VarSym) bool {
	if v.Kind != types.Global {
		return false
	}
	if w, ok := c.pkg.Vars[name]; ok && w != v && w.Facade != v.Facade && w.Alt == nil && v.Alt == nil && len(w.Contexts) == 0 && len(v.Contexts) == 0 && c.fileVars[name] == v {
		// The file's private property and another file's public one of
		// the package, a redeclaration that a use doesn't resolve.
		return true
	}
	mine, others := false, false
	for _, p := range c.userStars {
		if w, ok := p.Vars[name]; ok && !c.renamedAway(p.Name, name) && c.propVisible(w) {
			if w == v {
				mine = true
			} else {
				others = true
			}
		}
	}
	return mine && others
}

// libraryVar reports whether v is a top-level property of a library, which
// a star import gives, rather than of the program.
func (c *Checker) libraryVar(v *types.VarSym) bool {
	_, ok := v.Decl.(*syntax.PropDecl)
	return !ok
}

// contextsMissing reports whether no implicit value fits one of property
// v's context parameters whose types have no type parameters.
func (c *Checker) contextsMissing(v *types.VarSym) bool {
	for _, cp := range v.Contexts {
		want := cp.Type
		if want.HasParams() {
			continue
		}
		if _, _, ok, _ := c.contextValue(syntax.Pos{}, func(t types.Type) bool { return c.subtype(t, want) }); !ok {
			return true
		}
	}
	return false
}
