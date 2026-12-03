package check

import (
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
)

// unaliasAnnotations renames the annotations written by the alias of an
// import of an annotation class of the standard library, import
// kotlin.Deprecated as MyDeprecated, to the names the checker knows them
// by, which it matches as written (syntax.Annotation.Is): their qualified
// names. kotlinc resolves the compiler-required annotations, as
// @Deprecated and @Target, by the aliases too, so that @MyDeprecated(level
// = ERROR) hides what it is on and @MyTarget gives an annotation class its
// targets.
func unaliasAnnotations(files []*syntax.File) {
	for _, f := range files {
		names := map[string]string{}
		for _, imp := range f.Imports {
			if imp.Star || imp.Alias == "" || !strings.HasPrefix(imp.Path, "kotlin.") {
				continue
			}
			names[imp.Alias] = imp.Path
		}
		if len(names) == 0 {
			continue
		}
		u := unaliaser{names}
		u.annotations(f.Annotations)
		for _, as := range f.Annotated {
			u.annotations(as)
		}
		u.decls(f.Decls)
	}
}

type unaliaser struct{ names map[string]string }

func (u unaliaser) annotations(as []syntax.Annotation) {
	for i := range as {
		if n, ok := u.names[as[i].Name]; ok {
			as[i].Name = n
		}
	}
}

func (u unaliaser) params(ps []*syntax.Param) {
	for _, p := range ps {
		u.annotations(p.Annotations)
		u.body(p.Default)
	}
}

func (u unaliaser) decls(ds []syntax.Decl) {
	for _, d := range ds {
		u.decl(d)
	}
}

func (u unaliaser) decl(d syntax.Decl) {
	switch d := d.(type) {
	case *syntax.ClassDecl:
		if d == nil {
			return
		}
		u.annotations(d.Annotations)
		u.annotations(d.CtorMods.Annotations)
		for _, cp := range d.CtorParams {
			u.annotations(cp.Modifiers.Annotations)
			u.annotations(cp.Param.Annotations)
			u.body(cp.Default)
		}
		u.decls(d.Members)
	case *syntax.FunDecl:
		if d == nil {
			return
		}
		u.annotations(d.Annotations)
		u.params(d.Params)
		u.body(d.Body)
		u.body(d.ExprBody)
	case *syntax.PropDecl:
		if d == nil {
			return
		}
		u.annotations(d.Annotations)
		u.body(d.Init)
		u.decl(d.Getter)
		u.decl(d.Setter)
	case *syntax.SecondaryCtor:
		u.annotations(d.Annotations)
		u.params(d.Params)
		u.body(d.Body)
	case *syntax.TypeAliasDecl:
		u.annotations(d.Annotations)
	case *syntax.InitBlock:
		u.body(d.Body)
	}
}

// body renames the annotations of the local declarations in n, a block
// or an expression.
func (u unaliaser) body(n any) {
	syntax.Inspect(n, func(n any) bool {
		switch n := n.(type) {
		case *syntax.LocalClass:
			u.annotations(n.Annotations)
			u.decl(n.Decl)
		case *syntax.LocalFun:
			u.annotations(n.Decl.Annotations)
			u.params(n.Decl.Params)
		case *syntax.ObjectExpr:
			u.decl(n.Decl)
		}
		return true
	})
}
