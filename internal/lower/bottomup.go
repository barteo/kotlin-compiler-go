package lower

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/psi"
)

// The bottom-up lowering builds kc's AST as psi writes a compile tree,
// node by node in post-order (psimode.Sink), with no tree in between:
// each node's action combines its children's values. It lowers what the
// top-down lowering (lowerFile) lowers without an error, and gives the
// same AST; on anything else it declines, and the file is lowered
// top-down (Compiler). Most actions build their node's AST at once; a
// node whose lowering depends on where it is, a declaration, a type, a
// parameter or a list of modifiers, keeps its children (buDefer) for
// the node around it to lower, with the top-down lowering's code ported
// to children's values.

// buEntry is an item of bottomUp's stack: a token, or a node and its
// value.
type buEntry struct {
	kind psi.Kind
	sub  psi.Kind // the kind of a node's first child
	leaf bool
	vk   uint8 // what the value is: one of the bu constants
	fl   uint8 // flags of the subtree: bit set of the fl constants
	// start and end are the node's range, that of its first and last
	// tokens, or, if it has none, empty at the start of the token after
	// it. lt is the start of its last token as lastTok sees it, or -1.
	start, end, lt int32
	c              int32 // per vk
	a, b           int32 // per vk
	// val is the node's value, vals[val]: an entry holds no pointers, so
	// that the stack and the chunks of deferred children need no write
	// barriers and no scanning.
	val int32
}

// buVal is a node's value: its expression x, or v, per vk.
type buVal struct {
	x syntax.Expr
	v any
}

// What a buEntry's value is.
const (
	buNone   = iota // a token, or a node of no value
	buExpr          // the expression x
	buRef           // an unfinished REFERENCE_EXPRESSION: its name is its token
	buCall          // an unfinished CALL_EXPRESSION: calls[a]
	buDefer         // a node whose children are deferred[a]
	buAssign        // an assignment, a BINARY_EXPRESSION: its children are deferred[a]
	buStmt          // a statement that isn't an expression, v
	buBlock         // a block, v
	buLabel         // a LABEL or LABEL_QUALIFIER: the name is [a, b)
	buArg           // a VALUE_ARGUMENT x, named [a, b) when a < b, its value from c
)

// Flags of a subtree.
const (
	// flAnnot: it has annotations or an anonymous function, which a
	// string template's expressions don't record (see stringLit).
	flAnnot = 1 << iota
	// flSide: lowering it changed the lowerer's state, which lowering
	// an annotation's arguments, which are only tokenized, must not.
	flSide
	// flTargs: it has a call with type arguments only, which a class
	// literal or a callable reference reads as a type (colonColonLeft).
	flTargs
	// flLead: the node's leftmost operands have annotations that a
	// statement takes (lowerer.hoist): pend[c-1] is the outermost. Not
	// inherited: Node passes it on.
	flLead
)

// buAnn is the annotations of an ANNOTATED_EXPRESSION whose statement,
// if any, isn't known yet: they are its value x's, or, when it starts a
// statement, the statement's (lowerer.hoist).
type buAnn struct {
	expr syntax.Expr // nil for a block, a loop, an assignment or a labeled expression
	as   []syntax.Annotation
	next int32 // the annotations it annotates, pend[next-1], or 0
	done bool
}

// buPending is a call whose function the node around it gives.
type buPending struct {
	c      *syntax.Call
	callee buEntry
	// targsOnly is set for a call with type arguments only, x<Int>,
	// whose arguments are targs, at taP.
	targsOnly bool
	targs     []*syntax.TypeArg
	taP       syntax.Pos
}

// buDecline is the panic that declines a file.
type buDecline struct {
	kind psi.Kind
	at   int32 // the start of the node whose action declined
	// why is the caller of decline, with debugDeclines set.
	why string
}

// debugDeclines makes decline note its caller: for tests.
var debugDeclines bool

// bottomUp lowers a compile tree as psi gives it, in post-order
// (psimode.Sink).
type bottomUp struct {
	l     lowerer
	stack []buEntry
	calls []buPending
	vals  []buVal
	pend  []buAnn
	anons []buAnon
	// deferred are the children of deferred nodes, slices of chunks that
	// are never reallocated.
	deferred [][]buEntry
	chunk    []buEntry
	// chunks are the chunks, kept between files; chunk is chunks[ci].
	chunks [][]buEntry
	ci     int
	// cur is the kind of the node whose action runs, at curAt.
	cur   psi.Kind
	curAt int32
	side  int // the changes to the lowerer's state (flSide)
	file  *syntax.File
	// noop keeps only the stack, and counts nodes: for timing only.
	noop  bool
	nodes int
}

func (u *bottomUp) reset(path, src string, lines []int32) {
	u.l = lowerer{src: src, path: path, lines: lines}
	clear(u.stack)
	clear(u.calls)
	clear(u.pend)
	clear(u.vals)
	u.vals = append(u.vals[:0], buVal{})
	clear(u.anons)
	u.anons = u.anons[:0]
	u.stack, u.calls, u.deferred, u.pend = u.stack[:0], u.calls[:0], u.deferred[:0], u.pend[:0]
	u.ci = 0
	u.chunk = nil
	if len(u.chunks) > 0 {
		u.chunk = u.chunks[0][:0]
	}
	u.file = nil
}

// finish returns the file lowered, as lowerFile finishes it.
func (u *bottomUp) finish() *syntax.File {
	f, l := u.file, &u.l
	if f == nil || len(u.stack) != 1 {
		u.decline()
	}
	for i := range u.pend {
		if !u.pend[i].done && u.pend[i].expr != nil {
			u.decline() // annotations neither hoisted nor given
		}
	}
	f.Lines = len(l.lines)
	f.SuppressInvisible = l.suppressInvisible
	f.SuppressShadowed = l.suppressShadowed
	f.SuppressDSL = l.suppressDSL
	f.NoIntroducedAt = !l.introducedAt
	f.NoLocals = !l.locals
	f.Annotated = l.annotated
	f.PropTypeArgs = l.propTypeArgs
	f.PropTypeArgLists = l.propTypeArgLists
	f.QualifierTypeArgs = l.qualTypeArgs
	f.MissingOperands = l.missingOps
	u.numberAnons()
	syntax.ResolveReturnLabels(f, l.deadLabels)
	syntax.FinishFile(f, l.path)
	return f
}

// decline stops the lowering: the file is to be lowered top-down.
func (u *bottomUp) decline() {
	d := buDecline{kind: u.cur, at: u.curAt}
	if debugDeclines {
		for i := 1; i < 4; i++ {
			_, file, line, _ := runtime.Caller(i)
			d.why += fmt.Sprintf(" %s:%d", filepath.Base(file), line)
		}
	}
	panic(d)
}

// Fail, Later and Unsupported decline: the shared checks found an error.
func (u *bottomUp) Fail(syntax.Pos, string, ...any)                { u.decline() }
func (u *bottomUp) Later(syntax.Pos, string, ...any)               { u.decline() }
func (u *bottomUp) Unsupported(syntax.Pos, string, string, ...any) { u.decline() }

func (u *bottomUp) Leaf(k uint16, s, e int32) {
	lt := s
	if psi.Kind(k) == psi.KindSEMICOLON {
		lt = -1
	}
	u.stack = append(u.stack, buEntry{kind: psi.Kind(k), leaf: true, start: s, end: e, lt: lt})
}

func (u *bottomUp) Node(k uint16, kids, s, e int32) bool {
	n := len(u.stack) - int(kids)
	kk := u.stack[n:]
	r := buEntry{kind: psi.Kind(k), start: s, end: e, lt: -1}
	if u.noop {
		u.nodes++
		u.stack = append(u.stack[:n], r)
		return true
	}
	if len(kk) > 0 {
		r.sub = kk[0].kind
		for i := len(kk) - 1; i >= 0; i-- {
			if kk[i].lt >= 0 {
				r.lt = kk[i].lt
				if kk[i].kind == psi.KindLABEL_QUALIFIER && labeledKeywords[k] {
					r.lt = s // this@L: kc scans the keyword and its label as one token
				}
				break
			}
		}
		if r.lt >= 0 && psi.Kind(k) == psi.KindSTRING_TEMPLATE {
			r.lt = s
		}
		for i := range kk {
			r.fl |= kk[i].fl
		}
	}
	lead := r.fl&flLead != 0
	r.fl &^= flLead
	u.cur, u.curAt = r.kind, s
	side := u.side
	u.act(&r, kk)
	if lead {
		u.passLead(&r, kk)
	}
	if u.side != side {
		r.fl |= flSide
	}
	u.stack = append(u.stack[:n], r)
	return true
}

// passLead passes on the annotations to hoist of r's leftmost operand,
// if r is a node a statement's annotations reach through (hoist), and
// gives the others to their expressions.
func (u *bottomUp) passLead(r *buEntry, kk []buEntry) {
	keep := -1
	switch {
	case r.kind == psi.KindANNOTATED_EXPRESSION:
		keep = index(kk, exprKid(kk)) // annotated by r's own
	case r.kind == psi.KindWHEN_ENTRY:
		keep = index(kk, exprAfterKid(kk, psi.KindARROW)) // a statement (whenEntry)
	case leftOperandKinds[r.kind] && len(kk) > 0 && exprKinds[kk[0].kind]:
		if kk[0].fl&flLead != 0 {
			r.fl |= flLead
			r.c = kk[0].c
		}
		keep = 0
	}
	for i := range kk {
		if kk[i].fl&flLead != 0 && i != keep {
			u.unhoisted(kk[i].c)
		}
	}
}

// unhoisted gives annotations pend[c-1] and those they annotate to
// their expressions, innermost first, as lowerer.expr does.
func (u *bottomUp) unhoisted(c int32) {
	if c == 0 {
		return
	}
	a := &u.pend[c-1]
	if a.done {
		return
	}
	a.done = true
	u.unhoisted(a.next)
	if a.expr != nil {
		if lam, ok := a.expr.(*syntax.Lambda); ok {
			for _, an := range a.as {
				syntax.AnnotateLambda(lam, an)
			}
		}
		syntax.Annotate(&u.l.annotated, a.expr, a.as)
		u.changed()
	}
}

// hoist returns the annotations that start statement n, and marks them
// given (lowerer.hoist).
func (u *bottomUp) hoist(n *buEntry) []syntax.Annotation {
	if n.fl&flLead == 0 {
		return nil
	}
	var as []syntax.Annotation
	for c := n.c; c != 0; {
		a := &u.pend[c-1]
		if a.done {
			u.decline()
		}
		a.done = true
		as = append(as, a.as...)
		c = a.next
	}
	return as
}

// annotated lowers an ANNOTATED_EXPRESSION: its annotations wait for
// its statement, if any (buAnn).
func (u *bottomUp) annotated(r *buEntry, kk []buEntry) {
	inner := exprKid(kk)
	if inner == nil {
		u.decline()
	}
	a := buAnn{as: u.annotationsOf(kk)}
	if inner.fl&flLead != 0 {
		a.next = inner.c
	}
	if inner.kind == psi.KindLABELED_EXPRESSION {
		switch exprKid(u.innermostLabel(inner)).kind {
		case psi.KindFOR, psi.KindWHILE, psi.KindDO_WHILE, psi.KindBLOCK:
		default:
			// @A l@{ }: its value, kept for its statement (expr).
			a.expr = u.expr(inner)
		}
	}
	switch {
	case inner.kind == psi.KindLABELED_EXPRESSION:
	case inner.kind == psi.KindBLOCK, inner.vk == buAssign,
		inner.kind == psi.KindFOR, inner.kind == psi.KindWHILE, inner.kind == psi.KindDO_WHILE:
		// Only a statement: see stmt and bodyOf.
	case inner.kind == psi.KindANNOTATED_EXPRESSION:
		a.expr = u.xOf(inner)
		if a.expr == nil {
			break
		}
	default:
		a.expr = u.expr(inner)
	}
	u.deferKids(r, kk)
	u.setX(r, a.expr)
	r.fl |= flAnnot | flLead
	u.pend = append(u.pend, a)
	r.c = int32(len(u.pend))
}

// xOf returns e's expression, or nil.
func (u *bottomUp) xOf(e *buEntry) syntax.Expr { return u.vals[e.val].x }

// vOf returns e's value of its vk but buExpr, or nil.
func (u *bottomUp) vOf(e *buEntry) any { return u.vals[e.val].v }

func (u *bottomUp) setX(r *buEntry, x syntax.Expr) {
	u.slot(r)
	u.vals[r.val].x = x
}

func (u *bottomUp) setV(r *buEntry, v any) {
	u.slot(r)
	u.vals[r.val].v = v
}

// slot gives r a value, if it has none.
func (u *bottomUp) slot(r *buEntry) {
	if r.val == 0 {
		u.vals = append(u.vals, buVal{})
		r.val = int32(len(u.vals) - 1)
	}
}

// changed notes a change to the lowerer's state (flSide).
func (u *bottomUp) changed() { u.side++ }

// deferKids keeps kk as r's children.
func (u *bottomUp) deferKids(r *buEntry, kk []buEntry) {
	if cap(u.chunk)-len(u.chunk) < len(kk) {
		u.nextChunk(len(kk))
	}
	i := len(u.chunk)
	u.chunk = append(u.chunk, kk...)
	r.a = int32(len(u.deferred))
	u.deferred = append(u.deferred, u.chunk[i:len(u.chunk):len(u.chunk)])
	if r.vk == buNone {
		r.vk = buDefer
	}
}

// nextChunk makes chunk one with room for n entries: the next of
// chunks, or a new one.
func (u *bottomUp) nextChunk(n int) {
	if u.chunk != nil {
		u.ci++
	}
	for u.ci < len(u.chunks) && cap(u.chunks[u.ci]) < n {
		u.ci++
	}
	if u.ci == len(u.chunks) {
		u.chunks = append(u.chunks, make([]buEntry, 0, max(8192, n)))
	}
	u.chunk = u.chunks[u.ci][:0]
}

// kids returns the children of a deferred node e, nil for any other or
// for nil.
func (u *bottomUp) kids(e *buEntry) []buEntry {
	if e == nil || e.vk != buDefer && e.vk != buAssign {
		return nil
	}
	return u.deferred[e.a]
}

// ---- children ----

// kid returns the first of kk of kind k, or nil.
func kid(kk []buEntry, k psi.Kind) *buEntry {
	for i := range kk {
		if kk[i].kind == k {
			return &kk[i]
		}
	}
	return nil
}

func hasKid(kk []buEntry, k psi.Kind) bool { return kid(kk, k) != nil }

// exprKid returns the first of kk that is an expression, or nil.
func exprKid(kk []buEntry) *buEntry {
	for i := range kk {
		if exprKinds[kk[i].kind] {
			return &kk[i]
		}
	}
	return nil
}

// exprAfterKid returns the first expression of kk after its first child
// of kind k, or nil.
func exprAfterKid(kk []buEntry, k psi.Kind) *buEntry {
	for i := range kk {
		if kk[i].kind == k {
			return exprKid(kk[i+1:])
		}
	}
	return nil
}

// index returns the index of e in kk.
func index(kk []buEntry, e *buEntry) int {
	for i := range kk {
		if &kk[i] == e {
			return i
		}
	}
	return -1
}

// nextKid returns the child after e in kk, or nil.
func nextKid(kk []buEntry, e *buEntry) *buEntry {
	if i := index(kk, e); i >= 0 && i+1 < len(kk) {
		return &kk[i+1]
	}
	return nil
}

// prevKid returns the child before e in kk, or nil.
func prevKid(kk []buEntry, e *buEntry) *buEntry {
	if i := index(kk, e); i > 0 {
		return &kk[i-1]
	}
	return nil
}

// kindOf returns e's kind, 0 for nil.
func kindOf(e *buEntry) psi.Kind {
	if e == nil {
		return 0
	}
	return e.kind
}

func (u *bottomUp) text(e *buEntry) string { return u.l.src[e.start:e.end] }

// ident returns the text of e, an IDENTIFIER leaf, without backticks.
func (u *bottomUp) ident(e *buEntry) string {
	if e == nil {
		u.decline()
	}
	return unquote(u.text(e))
}

func unquote(s string) string {
	if len(s) >= 2 && s[0] == '`' && s[len(s)-1] == '`' {
		return s[1 : len(s)-1]
	}
	return s
}

func (u *bottomUp) pos(e *buEntry) syntax.Pos {
	if e == nil {
		u.decline()
	}
	return u.l.posAt(int(e.start))
}

func (u *bottomUp) end(e *buEntry) syntax.Pos { return u.l.posAt(int(e.end)) }

// lastTok is lowerer.lastTok.
func (u *bottomUp) lastTok(e *buEntry) syntax.Pos {
	if e.lt < 0 {
		return u.pos(e)
	}
	return u.l.posAt(int(e.lt))
}

// underscoreRef declines a name that is all underscores (see
// lowerer.underscoreRef).
func (u *bottomUp) underscoreRef(e *buEntry) {
	if s := u.text(e); s != "" && strings.Trim(s, "_") == "" {
		u.decline()
	}
}

// reserved is lowerer.reserved.
func (u *bottomUp) reserved(name *buEntry, unnamed bool) {
	if name != nil {
		syntax.ReservedName(u.ident(name), strings.HasPrefix(u.text(name), "`"), unnamed, u.pos(name), u)
	}
}

// ---- the actions ----

// act sets r to the value of the node of r's kind and children kk.
func (u *bottomUp) act(r *buEntry, kk []buEntry) {
	switch r.kind {
	case psi.KindREFERENCE_EXPRESSION:
		if len(kk) != 1 || !kk[0].leaf {
			u.decline()
		}
		r.vk = buRef
	case psi.KindOPERATION_REFERENCE:
		// sub is the operator.
	case psi.KindINTEGER_CONSTANT, psi.KindFLOAT_CONSTANT, psi.KindCHARACTER_CONSTANT,
		psi.KindBOOLEAN_CONSTANT, psi.KindNULL:
		u.constant(r, kk)
	case psi.KindSTRING_TEMPLATE:
		u.stringLit(r, kk)
	case psi.KindLITERAL_STRING_TEMPLATE_ENTRY, psi.KindESCAPE_STRING_TEMPLATE_ENTRY:
	case psi.KindSHORT_STRING_TEMPLATE_ENTRY, psi.KindLONG_STRING_TEMPLATE_ENTRY:
		if r.fl&flAnnot != 0 {
			u.decline() // see stringLit
		}
		r.vk = buExpr
		u.setX(r, u.expr(exprKid(kk)))
	case psi.KindBINARY_EXPRESSION:
		u.binary(r, kk)
	case psi.KindIS_EXPRESSION, psi.KindBINARY_WITH_TYPE:
		u.isAs(r, kk)
	case psi.KindPREFIX_EXPRESSION:
		u.prefix(r, kk)
	case psi.KindPOSTFIX_EXPRESSION:
		u.postfix(r, kk)
	case psi.KindPARENTHESIZED:
		x := u.expr(exprKid(kk))
		syntax.Parenthesized(x)
		r.vk = buExpr
		u.setX(r, x)
	case psi.KindDOT_QUALIFIED_EXPRESSION, psi.KindSAFE_ACCESS_EXPRESSION, psi.KindERROR_SAFE_ACCESS_EXPRESSION:
		u.qualified(r, kk)
	case psi.KindCALL_EXPRESSION:
		u.call(r, kk)
	case psi.KindVALUE_ARGUMENT:
		u.valueArg(r, kk)
	case psi.KindARRAY_ACCESS_EXPRESSION:
		u.indexExpr(r, kk)
	case psi.KindTHIS_EXPRESSION:
		th := &syntax.This{Label: u.label(kk, false)}
		th.P = u.pos(r)
		r.vk = buExpr
		u.setX(r, th)
	case psi.KindSUPER_EXPRESSION:
		s := &syntax.Super{Label: u.label(kk, false)}
		s.P = u.pos(r)
		if t := kid(kk, psi.KindTYPE_REFERENCE); t != nil {
			s.Iface = u.typeRef(t)
		}
		r.vk = buExpr
		u.setX(r, s)
	case psi.KindLABEL:
		id := kid(kk, psi.KindIDENTIFIER)
		if id == nil {
			u.decline()
		}
		r.vk, r.a, r.b = buLabel, id.start, id.end
	case psi.KindLABEL_QUALIFIER:
		lb := kid(kk, psi.KindLABEL)
		if lb == nil || lb.vk != buLabel {
			u.decline()
		}
		r.vk, r.a, r.b = buLabel, lb.a, lb.b
	case psi.KindRETURN, psi.KindBREAK, psi.KindCONTINUE:
		kind := syntax.RETURN
		if r.kind == psi.KindBREAK {
			kind = syntax.BREAK
		} else if r.kind == psi.KindCONTINUE {
			kind = syntax.CONTINUE
		}
		j := &syntax.Jump{Kind: kind, Label: u.label(kk, false)}
		j.P = u.pos(r)
		if x := exprKid(kk); x != nil {
			j.X = u.expr(x)
		}
		r.vk = buExpr
		u.setX(r, j)
	case psi.KindTHROW:
		j := &syntax.Jump{Kind: syntax.THROW, X: u.expr(exprKid(kk))}
		j.P = u.pos(r)
		r.vk = buExpr
		u.setX(r, j)
	case psi.KindCONDITION, psi.KindLOOP_RANGE:
		r.vk = buExpr
		u.setX(r, u.expr(exprKid(kk)))
	case psi.KindTHEN, psi.KindELSE, psi.KindBODY:
		r.vk = buBlock
		u.setV(r, u.body(r, kk))
	case psi.KindBLOCK:
		u.block(r, kk)
	case psi.KindIF:
		u.ifExpr(r, kk)
	case psi.KindWHEN:
		u.when(r, kk)
	case psi.KindTRY:
		u.try(r, kk)
	case psi.KindFOR, psi.KindWHILE, psi.KindDO_WHILE:
		u.loop(r, kk)
	case psi.KindLAMBDA_EXPRESSION:
		r.vk = buExpr
		u.setX(r, u.lambda(r, kk))
	case psi.KindCLASS_LITERAL_EXPRESSION, psi.KindCALLABLE_REFERENCE_EXPRESSION:
		u.colonColon(r, kk)
	case psi.KindOBJECT_LITERAL:
		u.objectExpr(r, kk)
	case psi.KindCOLLECTION_LITERAL_EXPRESSION:
		fn := &syntax.Ident{Name: "arrayOf"}
		fn.P = u.pos(r)
		c := &syntax.Call{Fun: fn, Literal: true}
		c.P = fn.P
		for i := range kk {
			if exprKinds[kk[i].kind] {
				c.Args = append(c.Args, u.expr(&kk[i]))
			}
		}
		r.vk = buExpr
		u.setX(r, c)
	case psi.KindANNOTATED_EXPRESSION:
		u.annotated(r, kk)
	case psi.KindANNOTATION_ENTRY, psi.KindANNOTATION:
		r.fl |= flAnnot
		u.deferKids(r, kk)
	case psi.KindFUN:
		r.fl |= flAnnot // which an anonymous function may be
		u.deferKids(r, kk)
	case psi.KindTYPE_PROJECTION:
		u.setV(r, u.typeProjection(r, kk))
	case psi.KindIMPORT_LIST:
		u.setV(r, u.imports(kk))
	case psi.KindFILE:
		u.file = u.fileOf(kk)
	default:
		if deferredKinds[r.kind] {
			u.deferKids(r, kk)
			return
		}
		u.decline()
	}
}

// deferredKinds are the nodes whose children are kept for the node
// around them to lower.
var deferredKinds = func() *kindSet {
	m := new(kindSet)
	for _, k := range []psi.Kind{
		psi.KindVALUE_ARGUMENT_LIST, psi.KindVALUE_ARGUMENT_NAME, psi.KindLAMBDA_ARGUMENT, psi.KindTYPE_ARGUMENT_LIST,
		psi.KindINDICES, psi.KindLABELED_EXPRESSION, psi.KindWHEN_ENTRY, psi.KindWHEN_CONDITION_IN_RANGE,
		psi.KindWHEN_CONDITION_IS_PATTERN, psi.KindWHEN_CONDITION_EXPRESSION, psi.KindWHEN_ENTRY_GUARD,
		psi.KindCATCH, psi.KindFINALLY, psi.KindFUNCTION_LITERAL, psi.KindVALUE_PARAMETER_LIST,
		psi.KindVALUE_PARAMETER, psi.KindDESTRUCTURING_DECLARATION, psi.KindDESTRUCTURING_DECLARATION_ENTRY,
		psi.KindMODIFIER_LIST, psi.KindTYPE_REFERENCE, psi.KindUSER_TYPE, psi.KindNULLABLE_TYPE,
		psi.KindFUNCTION_TYPE, psi.KindFUNCTION_TYPE_RECEIVER, psi.KindTYPE_PARAMETER_LIST, psi.KindTYPE_PARAMETER,
		psi.KindTYPE_CONSTRAINT_LIST, psi.KindTYPE_CONSTRAINT, psi.KindCONSTRUCTOR_CALLEE, psi.KindANNOTATION_TARGET,
		psi.KindPROPERTY, psi.KindPROPERTY_ACCESSOR, psi.KindPROPERTY_DELEGATE, psi.KindBACKING_FIELD,
		psi.KindCLASS, psi.KindOBJECT_DECLARATION, psi.KindCLASS_BODY, psi.KindPRIMARY_CONSTRUCTOR,
		psi.KindSUPER_TYPE_LIST, psi.KindSUPER_TYPE_ENTRY, psi.KindSUPER_TYPE_CALL_ENTRY,
		psi.KindDELEGATED_SUPER_TYPE_ENTRY, psi.KindENUM_ENTRY, psi.KindINITIALIZER_LIST,
		psi.KindSECONDARY_CONSTRUCTOR, psi.KindCONSTRUCTOR_DELEGATION_CALL, psi.KindCONSTRUCTOR_DELEGATION_REFERENCE,
		psi.KindCLASS_INITIALIZER, psi.KindTYPEALIAS, psi.KindPACKAGE_DIRECTIVE,
		psi.KindIMPORT_DIRECTIVE, psi.KindIMPORT_ALIAS, psi.KindFILE_ANNOTATION_LIST, psi.KindCONTEXT_PARAMETER_LIST,
		psi.KindCONTEXT_RECEIVER, psi.KindCOMPANION_BLOCK, psi.KindDYNAMIC_TYPE, psi.KindINTERSECTION_TYPE,
		psi.KindUNION_TYPE, psi.KindENUM_ENTRY_SUPERCLASS_REFERENCE_EXPRESSION,
	} {
		m[k] = true
	}
	return m
}()
