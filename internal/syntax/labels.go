package syntax

// LabelKind is what the label of a return names: see Jump.LabelKind.
type LabelKind uint8

const (
	LabelNone   LabelKind = iota // no enclosing code has the label
	LabelFun                     // an enclosing function or lambda
	LabelNotFun                  // an enclosing loop, statement or expression
)

// deadLabel records label on n, a statement or an expression that a
// return can't name.
func (p *parser) deadLabel(n any, label string) {
	if p.deadLabels == nil {
		p.deadLabels = map[any][]string{}
	}
	p.deadLabels[n] = append(p.deadLabels[n], label)
}

// ResolveReturnLabels sets the LabelKind of each return@label in f: what
// the innermost enclosing code with the label is, a function or lambda,
// or a loop or other labeled code that dead lists, which a return can't
// leave. The checker resolves the labels it can return to itself.
func ResolveReturnLabels(f *File, dead map[any][]string) {
	r := labelResolver{dead: dead}
	for _, d := range f.Decls {
		r.decl(d)
	}
}

type labelScope struct {
	name string
	fun  bool
	decl *FunDecl // of a function's
}

type labelResolver struct {
	dead  map[any][]string
	stack []labelScope
}

func (r *labelResolver) decl(d Decl) {
	switch d := d.(type) {
	case *FunDecl:
		r.fun(d)
	case *ClassDecl:
		r.class(d)
	case *PropDecl:
		r.node(d.Init)
		if d.Getter != nil {
			r.fun(d.Getter)
		}
		if d.Setter != nil {
			r.fun(d.Setter)
		}
	case *InitBlock:
		r.node(d.Body)
	case *CompanionBlock:
		for _, m := range d.Members {
			r.decl(m)
		}
	}
}

func (r *labelResolver) class(c *ClassDecl) {
	if c == nil {
		return
	}
	for _, m := range c.Members {
		r.decl(m)
	}
}

func (r *labelResolver) fun(d *FunDecl) {
	if d == nil {
		return
	}
	r.stack = append(r.stack, labelScope{d.Name, true, d})
	r.node(d.Body)
	if d.ExprBody != nil {
		r.node(d.ExprBody)
	}
	r.stack = r.stack[:len(r.stack)-1]
}

// node walks n, a statement or expression, with the labels it has.
func (r *labelResolver) node(n any) {
	if n == nil {
		return
	}
	if x, ok := n.(Expr); ok && isNil(x) {
		return
	}
	if b, ok := n.(*Block); ok && b == nil {
		return
	}
	switch m := n.(type) {
	case *LocalFun:
		r.fun(m.Decl)
		return
	case *LocalClass:
		r.class(m.Decl)
		return
	case *ObjectExpr:
		// An expression body that is an object: fun g() = object { }.
		r.class(m.Decl)
		return
	}
	depth := len(r.stack)
	for _, l := range r.dead[n] {
		r.stack = append(r.stack, labelScope{l, false, nil})
	}
	switch n := n.(type) {
	case *Lambda:
		if n.Label != "" && n.Ref == nil {
			r.stack = append(r.stack, labelScope{n.Label, true, nil})
		}
	case *While:
		if n.Label != "" {
			r.stack = append(r.stack, labelScope{n.Label, false, nil})
		}
	case *For:
		if n.Label != "" {
			r.stack = append(r.stack, labelScope{n.Label, false, nil})
		}
	}
	Inspect(n, func(m any) bool {
		if m == n {
			if j, ok := m.(*Jump); ok {
				r.jump(j)
			}
			return true
		}
		switch m := m.(type) {
		case *LocalFun:
			r.fun(m.Decl)
			return false
		case *LocalClass:
			r.class(m.Decl)
			return false
		case *ObjectExpr:
			r.class(m.Decl)
			return false
		case *Lambda, *While, *For:
			r.node(m)
			return false
		}
		if len(r.dead[m]) > 0 {
			r.node(m)
			return false
		}
		if j, ok := m.(*Jump); ok {
			r.jump(j)
		}
		return true
	})
	r.stack = r.stack[:depth]
}

func (r *labelResolver) jump(j *Jump) {
	if j.Kind != RETURN {
		return
	}
	if j.Label == "" {
		for i := len(r.stack) - 1; i >= 0; i-- {
			if d := r.stack[i].decl; d != nil {
				j.Target = d
				return
			}
		}
		return
	}
	for i := len(r.stack) - 1; i >= 0; i-- {
		if s := r.stack[i]; s.name == j.Label {
			if s.fun {
				j.LabelKind = LabelFun
				j.Target = s.decl
			} else {
				j.LabelKind = LabelNotFun
			}
			return
		}
	}
}
