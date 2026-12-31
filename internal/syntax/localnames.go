package syntax

import "strconv"

// LocalNamer names the classes of a file's lambdas and callable
// references (by *Lambda), object expressions and local classes (by
// their *ClassDecl), and the continuations of its suspend functions (by
// *FunDecl), as kotlinc's JVM backend invents them
// (InventNamesForLocalClasses), whether or not a class is written: in
// the code of a function, property or local variable, its class's name
// (or the one of the code around it) and $name, and then $n for each
// lambda, reference or object, numbered in the order they are written
// among those of the same code, or $Name for a local class. A lambda's
// own code is the code around those in it, and so is an object's or a
// local class's for its members. The code of a class's constructors,
// init blocks, superclass call and delegates is the class's, but an
// object expression's superclass call is the code around's, numbered
// after the object. A delegated property's reference counts before its
// delegate, and a suspend function's continuation before its body.
//
// The checker adds the lambdas kotlinc makes that the source doesn't
// write, a suspend conversion's (see Insert), which number among the
// others by their positions, so a name is only final once the file is
// checked.
type LocalNamer struct {
	entries map[any]*nameEntry
	// at finds the entries of the copies of nodes the checker makes on
	// trial, which keep their positions, by their kinds and positions;
	// nil where two share one.
	at     map[posKey]*nameEntry
	scopes map[scopeKey]*nameScope
	order  []*nameScope // in the order they are found
	// inserted are the entries Insert added, in order, which Undo
	// takes back.
	inserted []*nameEntry
}

// nameScope is the code whose lambdas and objects are numbered together:
// its prefix is base, or the name of the entry it is in followed by
// suffix, as $x for a variable x in a lambda.
type nameScope struct {
	base    string
	parent  *nameEntry
	suffix  string
	entries []*nameEntry // in order
	ranges  [][2]Pos     // where its code is written, for Insert
}

// posKey is a node's kind and position.
type posKey struct {
	kind int
	p    Pos
}

// keyOf returns the posKey of node, a *Lambda, *ClassDecl or *FunDecl.
func keyOf(node any) (posKey, bool) {
	switch x := node.(type) {
	case *Lambda:
		return posKey{1, x.P}, x.P.Line != 0
	case *ClassDecl:
		return posKey{2, x.P}, x.P.Line != 0
	case *FunDecl:
		return posKey{3, x.P}, x.P.Line != 0
	}
	return posKey{}, false
}

// scopeKey identifies a scope: code of the same prefix is numbered
// together, as a property's getter's and setter's.
type scopeKey struct {
	base   string
	parent *nameEntry
	suffix string
}

// nameEntry is a numbered lambda, reference, object or continuation, or
// a local class, named simple after its scope's prefix.
type nameEntry struct {
	scope  *nameScope
	p      Pos
	simple string
}

// NewLocalNamer finds the names of file f's classes (see LocalNamer).
// The classes declared in the file must have their symbols: the names
// of their members' classes are made from theirs.
func NewLocalNamer(f *File) *LocalNamer {
	n := &LocalNamer{entries: map[any]*nameEntry{}, at: map[posKey]*nameEntry{}, scopes: map[scopeKey]*nameScope{}}
	n.members(n.scope(f.Class(), nil, ""), nil, f.Decls, false)
	return n
}

// Name returns the name of the class of node, if the file declares it
// or node is a copy of such a node, at its position.
func (n *LocalNamer) Name(node any) (string, bool) {
	e, ok := n.entries[node]
	if !ok {
		k, has := keyOf(node)
		if e, ok = n.at[k]; !has || e == nil {
			return "", false
		}
	}
	return e.name(), true
}

// Names returns the names of the classes of all the file's nodes.
func (n *LocalNamer) Names() map[any]string {
	m := make(map[any]string, len(n.entries))
	for node, e := range n.entries {
		m[node] = e.name()
	}
	return m
}

// Insert numbers node, a lambda that kotlinc makes where p is, as a
// suspend conversion's, among the others of the code it is in, and
// returns its name. Another inserted at p is the same.
func (n *LocalNamer) Insert(node any, p Pos) (string, bool) {
	if e, ok := n.entries[node]; ok {
		return e.name(), true
	}
	s := n.scopeAt(p)
	if s == nil {
		return "", false
	}
	for _, e := range n.inserted {
		if e.scope == s && e.p == p {
			n.entries[node] = e
			return e.name(), true
		}
	}
	e := &nameEntry{scope: s, p: p}
	i := len(s.entries)
	for j, o := range s.entries {
		if before(p, o.p) {
			i = j
			break
		}
	}
	s.entries = append(s.entries[:i:i], append([]*nameEntry{e}, s.entries[i:]...)...)
	n.inserted = append(n.inserted, e)
	n.entries[node] = e
	return e.name(), true
}

// Mark returns the state that Undo goes back to.
func (n *LocalNamer) Mark() int { return len(n.inserted) }

// Undo takes back the entries Insert added after mark.
func (n *LocalNamer) Undo(mark int) {
	if mark >= len(n.inserted) {
		return
	}
	gone := map[*nameEntry]bool{}
	for _, e := range n.inserted[mark:] {
		gone[e] = true
		s := e.scope
		for i, o := range s.entries {
			if o == e {
				s.entries = append(s.entries[:i:i], s.entries[i+1:]...)
				break
			}
		}
	}
	for node, e := range n.entries {
		if gone[e] {
			delete(n.entries, node)
		}
	}
	n.inserted = n.inserted[:mark]
}

// scopeAt returns the innermost scope whose code is written at p.
func (n *LocalNamer) scopeAt(p Pos) *nameScope {
	var best *nameScope
	var bestR [2]Pos
	for _, s := range n.order {
		for _, r := range s.ranges {
			if before(p, r[0]) || before(r[1], p) {
				continue
			}
			if best == nil || !before(r[0], bestR[0]) && !before(bestR[1], r[1]) {
				best, bestR = s, r
			}
		}
	}
	return best
}

// before reports whether p comes before q.
func before(p, q Pos) bool { return p.Line < q.Line || p.Line == q.Line && p.Col < q.Col }

func (s *nameScope) prefix() string {
	if s.parent == nil {
		return s.base
	}
	return s.parent.name() + s.suffix
}

func (e *nameEntry) name() string {
	if e.simple != "" {
		return e.scope.prefix() + "$" + e.simple
	}
	k := 0
	for _, o := range e.scope.entries {
		if o.simple == "" {
			k++
		}
		if o == e {
			break
		}
	}
	return e.scope.prefix() + "$" + strconv.Itoa(k)
}

// scope returns the scope of prefix base followed by suffix, or of the
// entry parent's name followed by suffix.
func (n *LocalNamer) scope(base string, parent *nameEntry, suffix string) *nameScope {
	if parent == nil {
		base, suffix = base+suffix, ""
	}
	k := scopeKey{base, parent, suffix}
	s := n.scopes[k]
	if s == nil {
		s = &nameScope{base: base, parent: parent, suffix: suffix}
		n.scopes[k] = s
		n.order = append(n.order, s)
	}
	return s
}

// sub returns the scope of the code of s followed by suffix: a
// variable's or a function's in it.
func (n *LocalNamer) sub(s *nameScope, suffix string) *nameScope {
	return n.scope(s.base, s.parent, s.suffix+suffix)
}

// add adds an entry to scope s, numbered unless simple is set, for node.
func (n *LocalNamer) add(s *nameScope, node any, p Pos, simple string) *nameEntry {
	e := &nameEntry{scope: s, p: p, simple: simple}
	s.entries = append(s.entries, e)
	if node != nil {
		n.entries[node] = e
		if k, ok := keyOf(node); ok {
			if _, dup := n.at[k]; dup {
				n.at[k] = nil
			} else {
				n.at[k] = e
			}
		}
	}
	return e
}

// walk numbers the lambdas and objects of node, code of scope s.
func (n *LocalNamer) walk(node any, s *nameScope) {
	if node == nil {
		return
	}
	var lo, hi Pos
	seen := false
	note := func(p Pos) {
		if p.Line == 0 {
			return
		}
		if !seen || before(p, lo) {
			lo = p
		}
		if !seen || before(hi, p) {
			hi = p
		}
		seen = true
	}
	defer func() {
		if seen {
			s.ranges = append(s.ranges, [2]Pos{lo, hi})
		}
	}()
	Inspect(node, func(x any) bool {
		if e, ok := x.(Expr); ok {
			note(e.Pos())
		}
		switch x := x.(type) {
		case *Block:
			note(x.End)
		case *VarStmt:
			v := s
			if !x.Unnamed && x.Name != "" && x.Name[0] != '<' {
				v = n.sub(s, "$"+x.Name)
			}
			note(x.P)
			n.walk(x.Init, v)
			if x.Delegate != nil {
				n.add(v, nil, x.P, "") // its KProperty
				n.walk(x.Delegate, v)
			}
			return false
		case *Destructure:
			// Not the variables the checker declares for it, which
			// hold its value.
			note(x.P)
			n.walk(x.Init, s)
			return false
		case *When:
			if x.SubjVar != "" && !x.SubjUnnamed && x.Subject != nil {
				note(x.P)
				n.walk(x.Subject, n.sub(s, "$"+x.SubjVar))
				for _, b := range x.Branches {
					for _, c := range b.Conds {
						n.walk(c.X, s)
					}
					n.walk(b.Guard, s)
					n.walk(b.Body, s)
				}
				return false
			}
		case *LocalFun:
			n.fun(n.sub(s, "$"+x.Decl.Name), x.Decl)
			return false
		case *LocalClass:
			note(x.Decl.P)
			e := n.add(s, x.Decl, x.Decl.P, x.Decl.Name)
			n.members(n.scope("", e, ""), x.Decl, x.Decl.Members, true)
			return false
		case *ObjectExpr:
			// Its superclass's call is the code around's, numbered
			// after it; its delegates are its own.
			e := n.add(s, x.Decl, x.P, "")
			own := n.scope("", e, "")
			for _, st := range x.Decl.Supers {
				if st.Call != nil {
					n.walk(st.Call, s)
				}
			}
			for _, st := range x.Decl.Supers {
				if st.Delegate != nil {
					n.walk(st.Delegate, own)
				}
			}
			n.members(own, nil, x.Decl.Members, false)
			return false
		case *Lambda:
			e := n.add(s, x, x.P, "")
			if x.Ref != nil {
				if x.Ref.X != nil {
					n.walk(x.Ref.X, s)
				}
				if x.Ref.BoundExpr != nil {
					n.walk(x.Ref.BoundExpr, s)
				}
			}
			if x.Body != nil {
				n.walk(x.Body, n.scope("", e, ""))
			}
			return false
		}
		return true
	})
}

// fun numbers the lambdas and objects of function d, whose code is of
// scope s.
func (n *LocalNamer) fun(s *nameScope, d *FunDecl) {
	if d == nil {
		return
	}
	if d.Suspend && (d.Body != nil || d.ExprBody != nil) {
		n.add(s, d, d.P, "") // its continuation
	}
	for _, p := range d.Params {
		if p.Default != nil {
			n.walk(p.Default, s)
		}
	}
	if d.Body != nil {
		n.walk(d.Body, s)
	}
	if d.ExprBody != nil {
		n.walk(d.ExprBody, s)
	}
}

// members numbers the lambdas and objects of the members ds of a class,
// whose own code is of scope s; with ctor, of the code of class cd's
// constructor too: its default values, the superclass's call and the
// delegates.
func (n *LocalNamer) members(s *nameScope, cd *ClassDecl, ds []Decl, ctor bool) {
	if ctor && cd != nil {
		for _, p := range cd.CtorParams {
			if p.Default != nil {
				n.walk(p.Default, s)
			}
		}
		for _, st := range cd.Supers {
			if st.Call != nil {
				n.walk(st.Call, s)
			}
			if st.Delegate != nil {
				n.walk(st.Delegate, s)
			}
		}
	}
	for _, d := range ds {
		switch d := d.(type) {
		case *FunDecl:
			n.fun(n.sub(s, "$"+d.Name), d)
		case *PropDecl:
			if d.Generated {
				continue
			}
			p := n.sub(s, "$"+d.Name)
			if d.DelegateOf != nil {
				p = n.sub(s, "$"+d.DelegateOf.Name)
				n.add(p, nil, d.P, "") // the property's KProperty
			}
			if d.Init != nil {
				n.walk(d.Init, p)
			}
			n.fun(p, d.Getter)
			n.fun(p, d.Setter)
		case *InitBlock:
			n.walk(d.Body, s)
		case *SecondaryCtor:
			for _, p := range d.Params {
				if p.Default != nil {
					n.walk(p.Default, s)
				}
			}
			if d.Delegation != nil {
				n.walk(d.Delegation, s)
			}
			if d.Body != nil {
				n.walk(d.Body, s)
			}
		case *ClassDecl:
			if d.Generated || cd != nil && isEntryBody(cd, d) {
				continue
			}
			var own *nameScope
			if d.Sym != nil {
				own = n.scope(d.Sym.Name, nil, "")
			} else {
				// A local class's nested class.
				own = n.sub(s, "$"+d.Name)
			}
			n.members(own, d, d.Members, true)
			for _, e := range d.Entries {
				switch {
				case e.Body != nil && e.Body.Sym != nil:
					// An entry's class calls the enum's constructor.
					es := n.scope(e.Body.Sym.Name, nil, "")
					if e.Call != nil {
						n.walk(e.Call, es)
					}
					n.members(es, nil, e.Body.Members, false)
				case e.Call != nil:
					n.walk(e.Call, own)
				}
			}
		}
	}
}

// isEntryBody reports whether d is the class of an entry of enum class
// cd, which its entry names.
func isEntryBody(cd, d *ClassDecl) bool {
	for _, e := range cd.Entries {
		if e.Body == d {
			return true
		}
	}
	return false
}
