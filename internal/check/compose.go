package check

import (
	"slices"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// Compose.
//
// With Library.Compose, kc compiles the program's @Composable functions
// as Compose's compiler plugin does, and calls those of the class path,
// which it knows by their descriptors: a composable function takes a
// Composer after its parameters, then ints of change flags and of masks of
// the omitted arguments (types.ComposeDesc). A Unit function's body runs
// in a restart group, whose scope calls the function again to recompose
// it, and skips if its arguments didn't change (see codegen/skip.go).
//
// A composable function type, @Composable (A) -> R, is a function type
// of its own (types.Functions), whose interface takes a Composer and an
// int of change flags after the parameters. A lambda whose expected type
// is one, or that is annotated @Composable, is composable: its body
// calls composables with the Composer it gets.
//
// An inline composable function gets no group: its body, copied into
// the caller, calls composables with the caller's Composer, and a
// composable lambda inlined into it with the Composer it is invoked
// with. Compose's key() { ... } is an intrinsic, as currentComposer is.
//
// A composable function can only be called from another one, or from a
// composable lambda, and lambdas inlined into their code. Conditional
// code that calls composables runs in replace groups of its own, as with
// kotlinc (see composeFlow); composable calls in catch and finally blocks
// run in none, as kotlinc's. A local composable is a static method that
// takes its captures first, an open member's body runs in a replace group
// that can't restart or skip, as kotlinc's plugin compiles them, and a
// reference to a composable where a composable function type is expected
// is a function reference that the caller remembers; with no function
// type expected, it is a KComposableFunctionN, which is one, and where
// another function type is, one too, which mismatches it. A generic
// function infers a composable function type of it, and of overloads
// that take a function type that isn't composable and one that is, it
// fits only the one that is (see refFunType). A
// composable property's getter, abstract or not, takes a Composer and
// change flags too, and a reference to the property is an error, as with
// kotlinc; tailrec composables recurse, as kotlinc's plugin's groups keep
// their calls out of tail position. @JvmStatic and value classes'
// composables restart as others do, and @JvmOverloads gives a composable
// no overloads, as with kotlinc. A return from the lambda of an inline
// composable ends the groups that the function opened with endToMarker
// (see syntax.Jump.ToMarker), and a class's delegated composable is a
// composable member that calls the delegate's (see composableDelegated).
// What kc doesn't compile yet is reported as unsupported, with the feature
// "compose", for kotlinc to compile, as is what kotlinc's plugin compiles
// to code that fails, such as non-local breaks from the lambdas of inline
// composables, which leave their groups open.

// composePkg is the package of Compose's runtime and its annotations.
const composePkg = "androidx.compose.runtime"

// composableLambdaArity is the largest number of parameters, with the
// receiver, of a composable lambda: kotlinc's plugin fails to compile
// those with more.
const composableLambdaArity = 9

// composeAnno reports whether the annotations as have Compose's annotation
// name on target ("" for the declaration's own), as the file names it.
func (c *Checker) composeAnno(as []syntax.Annotation, target, name string) bool {
	for _, a := range as {
		if a.Target == target && c.pluginAnno(a, composePkg, name) {
			return true
		}
	}
	return false
}

// composeFun marks d's function composable, if it is annotated
// @Composable, and reports what kc doesn't compile of it yet. owner is
// the class it is a member of, or nil.
func (c *Checker) composeFun(d *syntax.FunDecl, owner *types.ClassSym) {
	sym := d.Sym
	if !c.u.compose || !c.composeAnno(d.Annotations, "", "Composable") {
		return
	}
	defaults := false
	for _, p := range d.Params {
		defaults = defaults || p.Default != nil
	}
	sym.Composable = true
	slots := len(d.Params)
	if d.Recv != nil {
		slots++
	}
	if owner != nil {
		slots++ // the object it is called on
	}
	sym.Changed = types.ChangedInts(slots)
	switch {
	case defaults && owner != nil && !sym.Final:
		sym.ComposeDefaults = true
	case defaults:
		sym.Defaults = types.DefaultInts(len(d.Params))
	}
	if d.Suspend {
		c.errorf(namePos(d.NameP, d.P), "COMPOSABLE_SUSPEND_FUN", "composable function cannot be annotated as suspend")
		return
	}
}

// composeGetter marks the getter of property d, p's, composable, if it is
// annotated @Composable, as get() or with @get:Composable. hasField tells
// whether the property has a backing field, which a composable one can't
// have, as with kotlinc's plugin, nor can it be a var. An abstract one,
// without a getter, is composable too (p.Composable): its getter's method
// takes a Composer and an int of change flags, as an override's does.
func (c *Checker) composeGetter(d *syntax.PropDecl, p *types.VarSym, owner *types.ClassSym, hasField bool) {
	if !c.u.compose || !c.composeAnno(d.Annotations, "get", "Composable") &&
		(d.Getter == nil || !c.composeAnno(d.Getter.Annotations, "", "Composable")) {
		return
	}
	switch {
	case d.Mutable:
		c.errorf(namePos(d.NameP, d.P), "COMPOSABLE_VAR", "composable properties are not able to have backing fields")
		return
	case hasField:
		c.errorf(namePos(d.NameP, d.P), "COMPOSABLE_PROPERTY_BACKING_FIELD", "composable properties are not able to have backing fields")
		return
	}
	getter := d.Getter
	abstract := getter == nil || getter.Body == nil && getter.ExprBody == nil
	if abstract && (getter == nil && !p.Abstract || getter != nil && (getter.Sym == nil || !getter.Sym.Abstract)) {
		return // reported: see missingExtAccessors
	}
	p.Composable = true
	if getter == nil {
		return
	}
	g := getter.Sym
	g.Composable, g.ComposableGetter = true, true
	slots := 0
	if d.Recv != nil {
		slots++
	}
	if owner != nil {
		slots++
	}
	g.Changed = types.ChangedInts(slots)
}

// composeCall checks a call at p of a composable function f, or, if f is
// nil, of the getter of a property, named name.
func (c *Checker) composeCall(p syntax.Pos, name string, f *types.FunSym) {
	prop := f == nil
	if !c.u.compose {
		c.unsupported(p, "compose", "'%s' is @Composable: compile with -compose", name)
		return
	}
	switch c.composeScope() {
	case composeRef:
		if prop {
			// At the reference, its receiver's start: C::p.
			for i := len(c.lambdas) - 1; i >= c.base; i-- {
				if r := c.lambdas[i].Ref; r != nil {
					switch {
					case r.X != nil:
						p = syntax.StartPos(r.X)
					case r.Type != nil:
						p = r.Type.P
					}
					break
				}
			}
			c.errorf(p, "COMPOSABLE_PROPERTY_REFERENCE", "@Composable property references are not currently supported.")
			return
		}
		// A reference of a function type that isn't composable, as
		// KFunction1<Int, Unit>: a KComposableFunctionN, which kotlinc
		// reports a mismatch of (see Checker.lambda).
		for i := len(c.lambdas) - 1; i >= c.base; i-- {
			if l := c.lambdas[i]; l.Ref != nil {
				if c.composableRefs[l] == refPlain {
					c.composableRefs[l] = refComposable
					return
				}
				p = l.Ref.NameP
				break
			}
		}
		// Or one that a call's inference, or its overload, gives such a
		// type, which the reference's type, composable, doesn't fit (see
		// refFunType): kotlinc's inapplicable candidate, ::Item of
		// takeT(::Item) for a fun <T> takeT(f: (T) -> Unit).
		c.errorf(p, "INAPPLICABLE_CANDIDATE", "inapplicable candidate(s): %s", defaultsSignature(f))
	case composeNone:
		c.errorf(p, "COMPOSABLE_INVOCATION", "@Composable invocations can only happen from the context of a @Composable function")
	}
}

// What Checker.composableRefs records of a reference.
const (
	refPlain      = iota + 1 // checked against a function type that isn't composable
	refComposable            // and found to name a composable
)

// What composeScope finds.
const (
	composeNone = iota // code that isn't composable
	composeCode        // a composable function's or lambda's
	composeRef         // a callable reference's body
)

// composeScope reports whether the code being checked is composable: the
// innermost lambda whose body is code of its own is composable, or there
// is none and the function is, or the code is a default value of a
// composable's parameter, which its body computes. A lambda inlined into
// a composable's code is part of it.
func (c *Checker) composeScope() int {
	for i := len(c.lambdas) - 1; i >= c.base; i-- {
		l := c.lambdas[i]
		switch {
		case l.Ref != nil && l.Composable:
			return composeCode // see Lambda.ComposableRef
		case l.Ref != nil:
			return composeRef
		case l.Composable:
			return composeCode
		case l.Inline && !c.jumps[l].crossinline:
			continue
		}
		return composeNone
	}
	if f := c.fn; f != nil && f.Composable || f == nil && c.defaultsOf != nil && c.defaultsOf.Composable {
		return composeCode
	}
	return composeNone
}

// composeLambda checks composable lambda x, whose body has been checked,
// in the code around it.
func (c *Checker) composeLambda(x *syntax.Lambda) {
	if x.Ref != nil {
		return // a FunctionReference: see funRef
	}
	if !x.Inline {
		c.composeFlow(false, false, x.Body) // an inlined one's is the code around it's
	}
}

// composeFunCall checks a call at p of f, if it is a composable function.
func (c *Checker) composeFunCall(p syntax.Pos, f *types.FunSym) {
	if f != nil && f.Composable {
		c.composeCall(p, f.Name, f)
	}
}

// composeRead checks x, if it reads a property whose getter is
// composable.
func (c *Checker) composeRead(x syntax.Expr) {
	switch x := x.(type) {
	case *syntax.Ident:
		if x.Sym != nil && x.Sym.Composable || x.Getter != nil && x.Getter.Composable {
			c.composeCall(x.P, x.Name, nil)
		}
	case *syntax.Member:
		if x.Prop != nil && x.Prop.Composable || x.Getter != nil && x.Getter.Composable {
			c.composeCall(x.P, x.Name, nil)
		}
	}
}

// composeKey checks call x of Compose's key(keys...) { ... }, which kc
// compiles as kotlinc's plugin does: the lambda, inlined, runs in a
// movable group, whose key the keys joined are. The lambda is the
// trailing one, or block = { ... }: a lambda written after the keys in
// the parentheses is a key. As kotlinc's plugin, it leaves out spread
// arrays of keys, which it doesn't evaluate. A call with no key at all is
// an error, as with kotlinc; the plugin fails to compile the rest: a
// block that is a variable or a reference, where it expects a lambda,
// and keys that are all spread arrays, as a named keys = ks is, whose
// keys it joins with a reduce.
func (c *Checker) composeKey(x *syntax.Call, cl *callee) {
	n := len(x.Args) - 1
	if n < 0 {
		return // the checker reports the missing lambda
	}
	if n == 0 {
		c.errorf(calleePos(x), "KEY_CALL_WITH_NO_ARGUMENTS", "key requires at least one argument.")
	}
	l, ok := x.Args[n].(*syntax.Lambda)
	if !ok || l.Ref != nil || cl.paramIndex(n) != 1 {
		if n == 0 {
			return // kotlinc's error, before its plugin fails
		}
		c.unsupported(x.P, "compose", "key() with a block other than a lambda is not supported: kotlinc's Compose plugin fails to compile it")
		return
	}
	l.Inline = true
	j := c.jumps[l]
	j.callee, j.composable = "key", true
	c.jumps[l] = j
	if n > 0 && (x.Name(0) != "" || !slices.ContainsFunc(x.Args[:n], func(a syntax.Expr) bool { return !isSpread(a) })) {
		c.unsupported(x.P, "compose", "key() with only spread arrays of keys is not supported: kotlinc's Compose plugin fails to compile it")
	}
}

// composeFlow marks the code of a composable function or lambda, the
// roots of its body, that runs in groups of its own, as kotlinc's plugin
// does, which keep what the composables in each remember apart from what
// the code around it does:
//
//   - the branches of an if or a when whose branches call composables,
//     with an empty group for a missing else; the right side of &&, ||
//     and ?: that calls composables, and a safe call that does, with an
//     empty group for the code that skips them
//   - a loop, or a call of an inline function that isn't composable,
//     whose code calls composables, and that composable code in the same
//     group follows, or which runs where code may follow that kc doesn't
//     see: in a loop's body, a lambda that an inline function invokes, or
//     at the end of a function without a group of its own (inner)
//   - the body of a loop that calls composables and is continued
//
// Lambdas inlined into the code are part of it; a composable lambda that
// a composable remembers counts as a call. Composable calls in a try are
// an error, as with kotlinc; those in a catch or a finally block run in
// no group of their own.
//
// The code is a composable lambda's, whose method runs in a group, unless
// fun is set: a function's, which runs in one if restartable. It reports
// whether the code has a return before its end: a function without a
// restart group then runs in a replace group.
func (c *Checker) composeFlow(fun, restartable bool, roots ...any) bool {
	return c.composeFlowOf(&composeWalk{c: c, returns: map[*syntax.Jump]bool{}}, fun, restartable, roots...)
}

// composeFlowOf is composeFlow with walker w.
func (c *Checker) composeFlowOf(w *composeWalk, fun, restartable bool, roots ...any) bool {
	var last *syntax.Jump
	for _, r := range roots {
		w.calls(r)
		if b, ok := r.(*syntax.Block); ok && b != nil && len(b.Stmts) > 0 {
			if s, ok := b.Stmts[len(b.Stmts)-1].(*syntax.ExprStmt); ok {
				last, _ = s.X.(*syntax.Jump)
			}
		}
	}
	delete(w.returns, last)
	early := fun && len(w.returns) > 0
	if fun && !restartable && !early {
		w.event() // the caller's code follows, in the same group
	}
	return early
}

// composeWalk walks composable code for composeFlow.
type composeWalk struct {
	c *Checker
	// pending are the groups of loops and calls that composable code
	// after them realizes: the Group fields that it sets.
	pending []*bool
	events  int                   // the composable code walked
	returns map[*syntax.Jump]bool // the returns of the function
	// explicit is set in an @ExplicitGroupsComposable function, whose
	// conditional code, as kotlinc's plugin compiles it, runs in no
	// groups of its own: its groups are the code's own.
	explicit bool
}

// event records composable code, which realizes the groups pending.
func (w *composeWalk) event() {
	for _, p := range w.pending {
		*p = true
	}
	w.pending = nil
	w.events++
}

// pend records the group of a loop or call that calls composables, after
// the code before it, which it follows.
func (w *composeWalk) pend(group *bool) {
	w.event()
	w.pending = append(w.pending, group)
}

// owned walks code n, which runs in a group of its own: the groups that
// stay pending in it aren't realized. It reports whether n calls
// composables.
func (w *composeWalk) owned(n any) bool {
	return w.ownedBy(func() bool { return w.calls(n) })
}

// ownedBy is owned for the code that walk walks.
func (w *composeWalk) ownedBy(walk func() bool) bool {
	saved, events := w.pending, w.events
	w.pending = nil
	found := walk()
	w.pending, w.events = saved, events
	return found
}

// inner walks code n, which may run again, or be followed by code that
// isn't walked: the groups pending in it are realized at its end.
func (w *composeWalk) inner(n any) bool {
	from, events := len(w.pending), w.events
	found := w.calls(n)
	if w.events != events {
		from = 0 // an event in n realized those before it
	}
	for _, p := range w.pending[min(from, len(w.pending)):] {
		*p = true
	}
	w.pending = w.pending[:min(from, len(w.pending))]
	return found
}

// loop walks a loop's condition, cond, and body, and marks its groups.
func (w *composeWalk) loop(loop syntax.Stmt, cond syntax.Expr, body *syntax.Block, group, bodyGroup *bool) bool {
	found := w.inner(cond)
	if continued(loop, body) {
		*bodyGroup = w.owned(body)
		found = *bodyGroup || found
	} else {
		found = w.inner(body) || found
	}
	if found {
		w.pend(group)
	}
	return found
}

// calls walks n, marking its groups, and reports whether it calls
// composables.
func (w *composeWalk) calls(n any) bool {
	found := false
	syntax.Inspect(n, func(n any) bool {
		switch n := n.(type) {
		case *syntax.Lambda:
			found = w.lambda(n) || found
			return false
		case *syntax.LocalFun, *syntax.LocalClass, *syntax.ObjectExpr:
			return false
		case *syntax.If:
			found = w.calls(n.Cond) || found
			then := w.owned(n.Then)
			n.Groups = w.owned(n.Else) || then
		case *syntax.When:
			found = w.calls(n.Subject) || found
			for _, br := range n.Branches {
				for _, wc := range br.Conds {
					found = w.calls(wc.X) || found
				}
				found = w.calls(br.Guard) || found
				if w.owned(br.Body) {
					n.Groups = true
				}
			}
		case *syntax.While:
			found = w.loop(n, n.Cond, n.Body, &n.Group, &n.BodyGroup) || found
			return false
		case *syntax.For:
			found = w.calls(n.Range) || found
			found = w.loop(n, nil, n.Body, &n.Group, &n.BodyGroup) || found
			return false
		case *syntax.Try:
			if w.calls(n.Body) {
				w.c.errorf(n.P, "ILLEGAL_TRY_CATCH_AROUND_COMPOSABLE", "try catch is not supported around composable function invocations.")
			}
			// As with kotlinc, a catch or finally block's calls run in
			// no group of their own.
			for _, ct := range n.Catches {
				found = w.calls(ct.Body) || found
			}
			found = w.calls(n.Finally) || found
			return false
		case *syntax.Binary:
			if n.Op != syntax.AND && n.Op != syntax.OR && n.Op != syntax.ELVIS {
				return true
			}
			found = w.calls(n.X) || found
			n.Groups = w.owned(n.Y)
		case *syntax.Member:
			found = w.calls(n.X) || found
			composable := n.Getter != nil && n.Getter.Composable || n.Prop != nil && n.Prop.Composable
			if n.Safe {
				n.Groups = composable
			} else if composable {
				w.event()
				found = true
			}
		case *syntax.Ident:
			if n.Sym != nil && n.Sym.Composable && !currentComposer(n.Sym) || n.Getter != nil && n.Getter.Composable || composableDelegate(n.Sym) {
				w.event()
				found = true
			}
			return true
		case *syntax.Call:
			found = w.call(n) || found
			return false
		case *syntax.Jump:
			if n.Kind == syntax.RETURN && n.Lambda == nil {
				w.returns[n] = true
			}
			return true
		default:
			return true
		}
		// An if, a when, a binary operator or a member access, whose
		// parts were walked.
		if g := groups(n); g != nil && *g {
			*g = !w.explicit
			w.event()
			found = true
		}
		return false
	})
	return found
}

// composableDelegate reports whether v is a local delegated property
// whose delegate's getValue is composable, which its reads call.
func composableDelegate(v *types.VarSym) bool {
	if v == nil || v.Delegate == nil {
		return false
	}
	vs, ok := v.Decl.(*syntax.VarStmt)
	return ok && vs.Get != nil && vs.Get.Sym != nil && vs.Get.Sym.Composable
}

// currentComposer reports whether p is Compose's currentComposer, an
// intrinsic that calls no composable.
func currentComposer(p *types.VarSym) bool {
	return p.Name == "currentComposer" && p.Facade == "androidx/compose/runtime/ComposablesKt"
}

// groups returns the Groups field of an expression that has one.
func groups(n any) *bool {
	switch n := n.(type) {
	case *syntax.If:
		return &n.Groups
	case *syntax.When:
		return &n.Groups
	case *syntax.Binary:
		return &n.Groups
	case *syntax.Member:
		return &n.Groups
	}
	return nil
}

// lambda walks lambda x, and reports whether it calls composables where
// it is: a composable lambda that a composable remembers does, and an
// inlined one's code is the code around it's. A lambda inlined into a
// composable runs in a replace group if it returns a value, but for
// key()'s. Other lambdas are code of their own, see composeLambda, whose
// object the composable remembers, as a composable call does a value.
func (w *composeWalk) lambda(x *syntax.Lambda) bool {
	j := w.c.jumps[x]
	switch {
	case remembered(x):
		w.event()
		return true
	case !x.Inline && !x.Composable && x.KProp == nil && !x.DontMemoize:
		w.event()
		return true
	case !x.Inline || j.crossinline:
		return false
	case x.Composable && (x.Ret.K != types.Unit || x.Ret.N) && j.callee != "key":
		return w.owned(x.Body)
	}
	return w.inner(x.Body)
}

// call walks call x, after its receiver and arguments, as they run.
func (w *composeWalk) call(x *syntax.Call) bool {
	recv := false
	m, member := x.Fun.(*syntax.Member)
	switch {
	case member:
		recv = w.calls(m.X)
	case x.Invoke:
		recv = w.calls(x.Fun)
	}
	inlined := false // calls in a lambda that an inline function invokes
	args := func() bool {
		found := false
		for _, a := range x.Args {
			calls := w.calls(a)
			if l, ok := a.(*syntax.Lambda); ok && l.Inline && !l.Composable {
				inlined = inlined || calls
			}
			found = found || calls
		}
		return found
	}
	composable := x.Sym != nil && x.Sym.Composable
	if member && m.Safe {
		// The arguments and the call run in the safe call's group.
		m.Groups = w.ownedBy(args) || composable
		if m.Groups {
			w.event()
		}
		return recv || m.Groups
	}
	found := args() || recv
	switch {
	case composable:
		w.event()
		return true
	case inlined && !x.Ungrouped:
		w.pend(&x.Group)
	}
	return found
}

// continued reports whether loop, whose body is body, is continued.
func continued(loop syntax.Stmt, body *syntax.Block) bool {
	found := false
	syntax.Inspect(body, func(n any) bool {
		if j, ok := n.(*syntax.Jump); ok && j.Kind == syntax.CONTINUE && j.Loop == loop {
			found = true
		}
		return !found
	})
	return found
}

// composeFunFlow checks the flow of composable function d: see
// composeFlow.
func (c *Checker) composeFunFlow(d *syntax.FunDecl) {
	var roots []any
	for _, p := range d.Params {
		roots = append(roots, p.Default)
	}
	if d.Body != nil {
		roots = append(roots, d.Body)
	}
	_, local := d.Sym.Decl.(*syntax.LocalFun)
	value := d.Sym.ComposableGetter && d.Sym.Owner != nil && d.Sym.Owner.Value // see codegen's restartable
	// As kotlinc's plugin, an @ExplicitGroupsComposable function has no
	// group of its own, nor its conditional code: see composeWalk.
	explicit := c.composeAnno(d.Annotations, "", "ExplicitGroupsComposable")
	restartable := d.Sym.Ret.K == types.Unit && !d.Sym.Ret.N && !d.Inline && !local && !value && !d.Sym.Overridable() &&
		!c.composeAnno(d.Annotations, "", "NonRestartableComposable") && !c.composeAnno(d.Annotations, "", "ReadOnlyComposable") && !explicit
	w := &composeWalk{c: c, returns: map[*syntax.Jump]bool{}, explicit: explicit}
	d.Group = c.composeFlowOf(w, true, restartable, append(roots, d.ExprBody)...) && !explicit
	if d.Sym.Overridable() && (d.Body != nil || d.ExprBody != nil) {
		// As kotlinc's plugin, the body of a function that can be
		// overridden runs in a replace group, and it doesn't restart.
		d.Group = true
	}
}

// remembered reports whether lambda x is a composable lambda whose object
// a composable remembers, rememberComposableLambda: one that returns
// Unit and isn't inlined, but for a singleton, which a static field
// holds.
func remembered(x *syntax.Lambda) bool {
	return x.Composable && !x.Inline && x.Ret.K == types.Unit && !x.Ret.N && !x.Singleton()
}
