package check

import "github.com/barteo/kotlin-compiler-go/internal/syntax"

// This file reports kotlinc's REDUNDANT_RETURN: a function's expression
// body that is a return from it, fun f(): Int = return 42, which is the
// same as fun f(): Int = 42. Only of a function whose result type is
// written, or a property's accessor whose type is, where kotlinc allows
// the return: of one whose type is inferred, it is an error. A return
// with a label is judged only if the label is the function's name.

// redundantReturns reports the redundant returns of the file's functions,
// accessors, local functions and anonymous functions.
func (c *Checker) redundantReturns() {
	body := func(x syntax.Expr, name string) {
		if j, ok := x.(*syntax.Jump); ok && j.Kind == syntax.RETURN && (j.Label == "" || j.Label == name) {
			c.warnf(j.P, "REDUNDANT_RETURN", "return is redundant when used as expression body")
		}
	}
	fun := func(d *syntax.FunDecl, typed bool) {
		if d != nil && !d.Generated && typed && d.ExprBody != nil {
			body(d.ExprBody, d.Name)
		}
	}
	var decls func(ds []syntax.Decl)
	decls = func(ds []syntax.Decl) {
		for _, d := range ds {
			switch d := d.(type) {
			case *syntax.FunDecl:
				fun(d, d.Ret != nil)
			case *syntax.PropDecl:
				if d.Generated {
					continue
				}
				if g := d.Getter; g != nil {
					fun(g, g.Ret != nil || d.Type != nil)
				}
				fun(d.Setter, true)
			case *syntax.ClassDecl:
				if d.Generated || d.Synthetic {
					continue
				}
				decls(d.Members)
				for _, e := range d.Entries {
					if e.Body != nil {
						decls(e.Body.Members)
					}
				}
			}
		}
	}
	decls(c.file.Decls)
	walkCode(c.file.Decls, func(n any) bool {
		switch n := n.(type) {
		case *syntax.LocalFun:
			fun(n.Decl, n.Decl.Ret != nil)
		case *syntax.LocalClass:
			decls(n.Decl.Members)
		case *syntax.ObjectExpr:
			decls(n.Decl.Members)
		case *syntax.Lambda:
			if n.Anon && n.AnonExpr && n.AnonRet != nil && n.Body != nil && len(n.Body.Stmts) == 1 {
				if es, ok := n.Body.Stmts[0].(*syntax.ExprStmt); ok {
					body(es.X, n.Label)
				}
			}
		}
		return true
	})
}
