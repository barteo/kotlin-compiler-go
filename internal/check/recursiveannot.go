package check

import (
	"slices"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
)

// recursiveHeaderAnnotations reports, as kotlinc does, the arguments of
// the annotations in the header of a member of local class d that use the
// member itself while its type is inferred from its body: a function
// with an expression body and no return type, or a property whose type
// is its getter's expression body's. kotlinc resolves a local class's
// members' annotations with their implicit types, so the use runs into
// the type's resolution (TYPECHECKER_HAS_RUN_INTO_RECURSIVE_PROBLEM),
// besides not being a constant. A top-level or member class's annotations
// are resolved apart, without the cycle; and a property whose type comes
// from its initializer, or annotations on its setter or field, aren't in
// it either.
func (c *Checker) recursiveHeaderAnnotations(d *syntax.ClassDecl) {
	seen := map[syntax.Pos]bool{}
	var name string
	report := func(p syntax.Pos) {
		if seen[p] {
			return
		}
		seen[p] = true
		c.errorf(p, "TYPECHECKER_HAS_RUN_INTO_RECURSIVE_PROBLEM", "type checking has run into a recursive problem")
		c.constNotUnresolved(p, name)
	}
	for _, m := range d.Members {
		switch m := m.(type) {
		case *syntax.FunDecl:
			if m.Ret != nil || m.ExprBody == nil || m.Body != nil {
				continue
			}
			name = m.Name
			uses := func(as []syntax.Annotation) { recursiveArgs(as, m.Name, true, report) }
			uses(m.Annotations)
			for _, p := range m.Params {
				uses(p.Annotations)
				typeAnnotationsOf(p.Type, uses)
				if p.Default != nil && callsName(p.Default, m.Name) {
					report(syntax.StartPos(p.Default))
				}
			}
			typeAnnotationsOf(m.Recv, uses)
			uses(m.RecvAnnotations)
			for _, tp := range m.TypeParams {
				uses(tp.Annotations)
			}
		case *syntax.PropDecl:
			g := m.Getter
			if m.Type != nil || m.Init != nil || m.DelegateOf != nil || g == nil || g.Ret != nil || g.ExprBody == nil {
				continue
			}
			name = m.Name
			uses := func(as []syntax.Annotation) {
				var kept []syntax.Annotation
				for _, a := range as {
					switch a.Target {
					case "", "get", "property", "receiver":
						kept = append(kept, a)
					}
				}
				recursiveArgs(kept, m.Name, false, report)
			}
			uses(m.Annotations)
			uses(g.Annotations)
			typeAnnotationsOf(m.Recv, uses)
			uses(m.RecvAnnotations)
			for _, tp := range m.TypeParams {
				uses(tp.Annotations)
			}
		}
	}
}

// constNotUnresolved makes kc's errors that name, an extension member of
// a local class used in the annotation argument at p in its own header,
// doesn't resolve, the argument's ANNOTATION_ARGUMENT_MUST_BE_CONST:
// kotlinc resolves the member before it runs into its type, and reports
// that the argument isn't constant.
func (c *Checker) constNotUnresolved(p syntax.Pos, name string) {
	isConst := func(e *syntax.Error) bool {
		return e.File == c.file.Path && e.Pos == p && e.Name == "ANNOTATION_ARGUMENT_MUST_BE_CONST"
	}
	hasConst := slices.ContainsFunc(c.errs, isConst)
	c.errs = slices.DeleteFunc(c.errs, func(e *syntax.Error) bool {
		if e.File != c.file.Path || e.Pos.Line != p.Line || e.Name != "UNRESOLVED_REFERENCE" || e.Msg != "unresolved reference: "+name {
			return false
		}
		if hasConst {
			return true
		}
		e.Pos, e.Name, e.Msg = p, "ANNOTATION_ARGUMENT_MUST_BE_CONST", nonConstArgMsg
		hasConst = true
		return false
	})
}

// typeAnnotationsOf calls f with the annotations written in type ref, at
// any depth.
func typeAnnotationsOf(ref *syntax.TypeRef, f func([]syntax.Annotation)) {
	if ref == nil {
		return
	}
	f(ref.Annotations)
	for _, a := range ref.Args {
		typeAnnotationsOf(a.Type, f)
	}
	for _, p := range ref.Params {
		typeAnnotationsOf(p, f)
	}
	for _, r := range []*syntax.TypeRef{ref.Ret, ref.Recv, ref.Outer, ref.And} {
		typeAnnotationsOf(r, f)
	}
}

// recursiveArgs calls report with the start of each argument of as, at
// any depth, that uses name: a call of it if call is set, else a read.
func recursiveArgs(as []syntax.Annotation, name string, call bool, report func(syntax.Pos)) {
	for _, a := range as {
		for _, arg := range a.Args {
			switch {
			case arg.X != nil:
				if call && callsName(arg.X, name) || !call && readsName(arg.X, name) {
					report(syntax.StartPos(arg.X))
				}
			case len(arg.Toks) > 0 && toksUse(arg.Toks, name, call):
				report(arg.Toks[0].Pos)
			}
		}
	}
}

// toksUse reports whether the tokens of an annotation's argument use
// name: call it, name( or name<, if call is set, else read it.
func toksUse(toks []syntax.Token, name string, call bool) bool {
	for i, t := range toks {
		if t.Kind != syntax.IDENT || t.Text != name || i > 0 && toks[i-1].Kind == syntax.AT {
			continue
		}
		next := syntax.EOF
		if i+1 < len(toks) {
			next = toks[i+1].Kind
		}
		if call == (next == syntax.LPAREN || next == syntax.LT) {
			return true
		}
	}
	return false
}

// callsName reports whether expression x calls a function named name.
func callsName(x syntax.Expr, name string) bool {
	found := false
	syntax.Inspect(x, func(n any) bool {
		if call, ok := n.(*syntax.Call); ok {
			switch f := call.Fun.(type) {
			case *syntax.Ident:
				found = found || f.Name == name
			case *syntax.Member:
				found = found || f.Name == name
			}
		}
		return !found
	})
	return found
}

// readsName reports whether expression x reads a property named name.
func readsName(x syntax.Expr, name string) bool {
	found := false
	syntax.Inspect(x, func(n any) bool {
		switch n := n.(type) {
		case *syntax.Ident:
			found = found || n.Name == name
		case *syntax.Member:
			found = found || n.Name == name
		}
		return !found
	})
	return found
}
