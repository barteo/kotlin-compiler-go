package check

import (
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
)

// This file reports kotlinc's INVALID_CHARACTERS and DANGEROUS_CHARACTERS
// (FirJvmNamesChecker) of declarations' names, which only names in
// backticks can have. INVALID_CHARACTERS is an error: a name has a
// character the JVM doesn't allow in one, .;[]/<>:\ (see
// syntax.InvalidNameChars), which as a class's name would also make a
// path of its class file that isn't under the output directory.
// DANGEROUS_CHARACTERS is a warning: a name has a character that file
// names can't have on Windows, or that expands an environment variable
// there, ?*"|%.

// dangerousChars are the characters DANGEROUS_CHARACTERS reports.
const dangerousChars = `?*"|%`

// invalidChars are the characters INVALID_CHARACTERS reports.
const invalidChars = `.;[]/<>:\`

// specialName reports whether name is one kc gives what has no name of
// its own, as FIR's special names: an object declaration written without
// one (lower.NoNameProvided), or a temporary the checker declares (see
// temp). The checker doesn't check them, as kotlinc doesn't check FIR's.
// A name in backticks of that form, as `<x>`, isn't checked either.
func specialName(name string) bool {
	inner, ok := strings.CutPrefix(name, "<")
	if inner, ok = strings.CutSuffix(inner, ">"); !ok || inner == "" {
		return false // `<>` is the program's
	}
	return !strings.ContainsAny(inner, invalidChars)
}

// checkName reports name, of a declaration at pos: as an error if it has
// one of invalidChars, or else, with warn, as a warning if it has one of
// dangerousChars.
func (c *Checker) checkName(name string, pos syntax.Pos, warn bool) {
	if syntax.InvalidNameChars(name) {
		if !specialName(name) {
			c.errorf(pos, "INVALID_CHARACTERS", "name contains illegal characters: %s", charsOf(name, invalidChars))
		}
		return
	}
	if warn && strings.ContainsAny(name, dangerousChars) {
		c.warnf(pos, "DANGEROUS_CHARACTERS", "name contains characters which can cause problems on Windows: %s", charsOf(name, dangerousChars))
	}
}

// charsOf returns the characters of set that name has, in set's order.
func charsOf(name, set string) []byte {
	var found []byte
	for i := range len(set) {
		if strings.IndexByte(name, set[i]) >= 0 {
			found = append(found, set[i])
		}
	}
	return found
}

// checkNames reports the names of the file's declarations, local ones
// too, with invalid characters, and with warn those of its package and
// declarations with dangerous characters. The parser reports a package's
// invalid characters.
func (c *Checker) checkNames(warn bool) {
	if warn && strings.ContainsAny(c.file.Package, dangerousChars) {
		for _, seg := range strings.Split(c.file.Package, ".") {
			if !syntax.InvalidNameChars(seg) {
				c.checkName(seg, c.file.PackageP, warn)
			}
		}
	}
	check := func(name string, pos syntax.Pos) { c.checkName(name, pos, warn) }
	// The names of function types' parameters, (`x:y`: Int) -> Unit, at
	// Named, which has the positions of the named ones.
	for _, ref := range c.funcTypes {
		k := 0
		for _, name := range ref.Names {
			if name == "" {
				continue
			}
			if k < len(ref.Named) {
				check(name, ref.Named[k])
			}
			k++
		}
	}
	typeParams := func(tps []*syntax.TypeParam) {
		for _, tp := range tps {
			check(tp.Name, tp.P)
		}
	}
	params := func(ps []*syntax.Param) {
		for _, p := range ps {
			check(p.Name, p.P)
		}
	}
	var decl func(d syntax.Decl)
	fun := func(d *syntax.FunDecl) {
		if d == nil || d.Generated {
			return
		}
		check(d.Name, d.P)
		typeParams(d.TypeParams)
		params(d.Params)
	}
	class := func(d *syntax.ClassDecl) {
		if d == nil || d.Generated || d.Synthetic {
			return
		}
		if !d.Anonymous && !d.EnumEntry {
			check(d.Name, d.P)
		}
		typeParams(d.TypeParams)
		for _, cp := range d.CtorParams {
			check(cp.Name, cp.P)
		}
		for _, e := range d.Entries {
			check(e.Name, e.P)
		}
		for _, m := range d.Members {
			decl(m)
		}
	}
	decl = func(d syntax.Decl) {
		switch d := d.(type) {
		case *syntax.FunDecl:
			fun(d)
		case *syntax.PropDecl:
			if d.Generated || d.Plugin || d.DelegateOf != nil {
				return
			}
			check(d.Name, d.P)
			typeParams(d.TypeParams)
			fun(d.Setter)
		case *syntax.TypeAliasDecl:
			check(d.Name, d.P)
			typeParams(d.TypeParams)
		case *syntax.SecondaryCtor:
			params(d.Params)
		case *syntax.ClassDecl:
			class(d)
		}
	}
	for _, d := range c.file.Decls {
		decl(d)
	}
	walkCode(c.file.Decls, func(n any) bool {
		switch n := n.(type) {
		case *syntax.LocalFun:
			fun(n.Decl)
		case *syntax.LocalClass:
			class(n.Decl)
		case *syntax.ObjectExpr:
			class(n.Decl)
		case *syntax.VarStmt:
			check(n.Name, n.P)
		case *syntax.Destructure:
			for _, s := range n.Stmts {
				check(s.Name, s.P)
			}
		case *syntax.For:
			if n.Names == nil {
				check(n.Var, n.P)
			}
		case *syntax.Try:
			for _, k := range n.Catches {
				check(k.Name, k.P)
			}
		case *syntax.Lambda:
			if n.Ref == nil && n.KProp == nil && n.KFun == nil {
				for _, p := range n.Params {
					check(p.Name, p.P)
				}
			}
		}
		return true
	})
}
