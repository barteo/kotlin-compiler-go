package lower

import (
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/psi"
)

// buEntry is an item of bottomUp's stack: a token, or a node and its
// value.
type buEntry struct {
	kind       psi.Kind
	sub        psi.Kind // the kind of a node's first child; of its operator, for an OPERATION_REFERENCE
	last       psi.Kind // the kind of a node's last token
	leaf       bool
	vk         uint8 // what the value is: one of the bu constants
	start, end int32
	x          syntax.Expr
	a, b       int32 // per vk
}

// What a buEntry's value is.
const (
	buNone   = iota // a token, or a node of no value
	buExpr          // x
	buRef           // an unfinished REFERENCE_EXPRESSION: its name is the node's token
	buCall          // an unfinished CALL_EXPRESSION: calls[a]
	buArgs          // a VALUE_ARGUMENT_LIST: calls[a]
	buArg           // a VALUE_ARGUMENT x, named [a, b) when a < b, spread at -b when a = -1
	buLambda        // a LAMBDA_ARGUMENT x
)

// buPending is a call whose function the node around it gives.
type buPending struct {
	c      *syntax.Call
	callee buEntry
	args   bool // it has a VALUE_ARGUMENT_LIST
}

// bottomUp lowers a compile tree as psi gives it, in post-order
// (psimode.Sink).
type bottomUp struct {
	l     lowerer
	stack []buEntry
	calls []buPending
	// lastKind is the kind of the last token given.
	lastKind psi.Kind
	// declined is set when the tree has something the bottom-up lowering
	// doesn't lower as File would.
	declined bool
	// shadow keeps lowering after a decline, with stand-ins for what it
	// declined: for timing only.
	shadow bool
	stub   syntax.Expr
	// noop keeps only the stack, and counts covered the nodes an action
	// lowers: for timing only.
	noop           bool
	nodes, covered int
}

func (u *bottomUp) reset(path, src string, lines []int32) {
	u.l = lowerer{src: src, path: path, lines: lines}
	u.stack, u.calls = u.stack[:0], u.calls[:0]
	u.declined = false
	if u.stub == nil {
		u.stub = &syntax.NullLit{}
	}
}

// decline notes that the tree is to be lowered top-down.
func (u *bottomUp) decline() {
	u.declined = true
}

func (u *bottomUp) Leaf(k uint16, s, e int32) {
	u.lastKind = psi.Kind(k)
	u.stack = append(u.stack, buEntry{kind: psi.Kind(k), leaf: true, start: s, end: e})
}

func (u *bottomUp) Node(k uint16, kids, s, e int32) bool {
	n := len(u.stack) - int(kids)
	kk := u.stack[n:]
	r := buEntry{kind: psi.Kind(k), start: s, end: e}
	if u.noop {
		u.nodes++
		if u.covers(psi.Kind(k)) {
			u.covered++
		}
		u.stack = append(u.stack[:n], r)
		return true
	}
	if len(kk) > 0 {
		r.sub = kk[0].kind
		r.last = u.lastKind
	}
	switch psi.Kind(k) {
	case psi.KindREFERENCE_EXPRESSION:
		if len(kk) != 1 || !kk[0].leaf || r.sub == psi.KindTHIS_KEYWORD || r.sub == psi.KindSUPER_KEYWORD {
			u.decline()
		}
		r.vk = buRef
	case psi.KindOPERATION_REFERENCE:
		// sub is the operator.
	case psi.KindINTEGER_CONSTANT:
		u.intConst(&r)
	case psi.KindBOOLEAN_CONSTANT:
		u.glued(&r)
		b := &syntax.BoolLit{Val: r.sub == psi.KindTRUE_KEYWORD}
		b.P = u.l.posAt(int(s))
		r.vk, r.x = buExpr, b
	case psi.KindNULL:
		x := &syntax.NullLit{}
		x.P = u.l.posAt(int(s))
		r.vk, r.x = buExpr, x
	case psi.KindSTRING_TEMPLATE:
		u.glued(&r)
		u.stringLit(&r, kk)
	case psi.KindLITERAL_STRING_TEMPLATE_ENTRY, psi.KindESCAPE_STRING_TEMPLATE_ENTRY:
	case psi.KindSHORT_STRING_TEMPLATE_ENTRY, psi.KindLONG_STRING_TEMPLATE_ENTRY:
		r.vk, r.x = buExpr, u.exprIn(kk, 0)
	case psi.KindBINARY_EXPRESSION:
		u.binary(&r, kk)
	case psi.KindPREFIX_EXPRESSION:
		u.prefix(&r, kk)
	case psi.KindPOSTFIX_EXPRESSION:
		u.postfix(&r, kk)
	case psi.KindDOT_QUALIFIED_EXPRESSION, psi.KindSAFE_ACCESS_EXPRESSION:
		u.qualified(&r, kk)
	case psi.KindCALL_EXPRESSION:
		u.call(&r, kk)
	case psi.KindVALUE_ARGUMENT_LIST:
		u.valueArgs(&r, kk)
	case psi.KindVALUE_ARGUMENT:
		u.valueArg(&r, kk)
	case psi.KindVALUE_ARGUMENT_NAME:
	case psi.KindLAMBDA_ARGUMENT:
		r.vk, r.x = buLambda, u.exprIn(kk, 0)
	default:
		u.decline()
		if exprKinds[k] {
			r.vk, r.x = buExpr, u.stub
		}
	}
	u.stack = append(u.stack[:n], r)
	return !u.declined || u.shadow
}

// expr finishes e as an expression whose parent is of kind parent.
func (u *bottomUp) expr(e *buEntry, parent psi.Kind) syntax.Expr {
	switch e.vk {
	case buExpr:
		return e.x
	case buRef:
		return u.ident(e, false)
	case buCall:
		p := &u.calls[e.a]
		p.c.Fun = u.calleeExpr(&p.callee)
		syntax.LabelLambdas(p.c)
		return p.c
	}
	u.decline()
	return u.stub
}

// exprIn finishes the first expression of kk after index from.
func (u *bottomUp) exprIn(kk []buEntry, from int) syntax.Expr {
	for i := from; i < len(kk); i++ {
		if exprKinds[kk[i].kind] {
			return u.expr(&kk[i], 0)
		}
	}
	u.decline()
	return u.stub
}

// ident finishes a REFERENCE_EXPRESSION as a name.
func (u *bottomUp) ident(e *buEntry, underscore bool) *syntax.Ident {
	text := u.l.src[e.start:e.end]
	if text != "" && strings.Trim(text, "_") == "" {
		u.decline() // underscoreRef's error, or Ident.Underscore
	}
	id := &syntax.Ident{Name: unquote(text)}
	id.P = u.l.posAt(int(e.start))
	return id
}

// calleeExpr finishes a call's callee.
func (u *bottomUp) calleeExpr(e *buEntry) syntax.Expr {
	if e.vk == buRef {
		return u.ident(e, false)
	}
	return u.expr(e, psi.KindCALL_EXPRESSION)
}

func unquote(s string) string {
	if len(s) >= 2 && s[0] == '`' && s[len(s)-1] == '`' {
		return s[1 : len(s)-1]
	}
	return s
}

// glued declines a literal that may be written against a name, a number
// or a keyword (checkGlued): the bytes around it must be ones no such
// token starts or ends with.
func (u *bottomUp) glued(r *buEntry) {
	src := u.l.src
	if r.start > 0 && !gapByte[src[r.start-1]] || int(r.end) < len(src) && !gapByte[src[r.end]] {
		u.decline()
	}
}

// gapByte are the bytes a name, a number or a keyword doesn't start or
// end with.
var gapByte = func() (m [256]bool) {
	for _, c := range " \t\r\n\f()[]{},;.:+-*/%=<>?&|\"'" {
		m[c] = true
	}
	return m
}()

func (u *bottomUp) intConst(r *buEntry) {
	u.glued(r)
	text := u.l.src[r.start:r.end]
	if r.sub != psi.KindINTEGER_LITERAL || strings.IndexByte(text, '_') >= 0 || len(syntax.IntLiteralErrors(text)) > 0 {
		u.decline()
	}
	lit, ok := syntax.IntLiteral(u.l.posAt(int(r.start)), text, strings.ContainsAny(text, "uU"))
	if !ok {
		u.decline()
	}
	r.vk, r.x = buExpr, lit
}

func (u *bottomUp) stringLit(r *buEntry, kk []buEntry) {
	text := u.l.src[r.start:r.end]
	s := &syntax.StringLit{Src: text}
	s.P = u.l.posAt(int(r.start))
	var sb strings.Builder
	flush := func() {
		if sb.Len() > 0 {
			s.Parts = append(s.Parts, syntax.TmplPart{Lit: sb.String()})
			sb.Reset()
		}
	}
	for i := range kk {
		e := &kk[i]
		switch e.kind {
		case psi.KindSTRING_INTERPOLATION_PREFIX:
			u.decline()
		case psi.KindLITERAL_STRING_TEMPLATE_ENTRY:
			sb.WriteString(u.l.src[e.start:e.end])
		case psi.KindESCAPE_STRING_TEMPLATE_ENTRY:
			seq := u.l.src[e.start:e.end]
			c, ok := syntax.EscapeValue(seq)
			if !ok {
				u.decline()
			}
			if strings.HasPrefix(seq, `\u`) {
				sb.WriteRune(c)
			} else {
				sb.WriteByte(byte(c))
			}
		case psi.KindSHORT_STRING_TEMPLATE_ENTRY, psi.KindLONG_STRING_TEMPLATE_ENTRY:
			flush()
			s.Parts = append(s.Parts, syntax.TmplPart{X: e.x})
		}
	}
	flush()
	r.vk, r.x = buExpr, s
}

// operands returns the indices in kk of the first two expressions, and
// their number.
func operands(kk []buEntry) (x, y, n int) {
	for i := range kk {
		if exprKinds[kk[i].kind] {
			switch n {
			case 0:
				x = i
			case 1:
				y = i
			}
			n++
		}
	}
	return x, y, n
}

// opIndex returns the index of kk's OPERATION_REFERENCE, or -1.
func opIndex(kk []buEntry) int {
	for i := range kk {
		if kk[i].kind == psi.KindOPERATION_REFERENCE {
			return i
		}
	}
	return -1
}

func (u *bottomUp) binary(r *buEntry, kk []buEntry) {
	x, y, n := operands(kk)
	o := opIndex(kk)
	if n != 2 || o < 0 {
		u.decline()
		r.vk, r.x = buExpr, u.stub
		return
	}
	op := &kk[o]
	opPos := u.l.posAt(int(op.start))
	r.vk = buExpr
	if op.sub == psi.KindIDENTIFIER {
		var k syntax.Kind
		switch name := u.l.src[op.start:op.end]; name {
		case "until":
			k = syntax.UNTIL
		case "downTo":
			k = syntax.DOWN_TO
		case "step":
			k = syntax.STEP
		default:
			m := &syntax.Member{X: u.expr(&kk[x], psi.KindBINARY_EXPRESSION), Name: unquote(name)}
			m.P = opPos
			c := &syntax.Call{Fun: m, Args: []syntax.Expr{u.expr(&kk[y], psi.KindBINARY_EXPRESSION)}, Infix: true}
			if _, lambda := c.Args[0].(*syntax.Lambda); lambda {
				u.decline() // lambdaLike
			}
			c.P = opPos
			syntax.LabelLambdas(c)
			r.x = c
			return
		}
		b := &syntax.Binary{Op: k, X: u.expr(&kk[x], psi.KindBINARY_EXPRESSION), Y: u.expr(&kk[y], psi.KindBINARY_EXPRESSION)}
		b.P = opPos
		r.x = b
		return
	}
	k := binaryOps[op.sub]
	if k == 0 {
		u.decline()
	}
	b := &syntax.Binary{Op: k, X: u.expr(&kk[x], psi.KindBINARY_EXPRESSION), Y: u.expr(&kk[y], psi.KindBINARY_EXPRESSION)}
	b.P = opPos
	r.x = b
}

func (u *bottomUp) prefix(r *buEntry, kk []buEntry) {
	o := opIndex(kk)
	x, _, n := operands(kk)
	if o < 0 || n == 0 || prefixOps[kk[o].sub] == 0 {
		u.decline()
		r.vk, r.x = buExpr, u.stub
		return
	}
	op := &kk[o]
	k := prefixOps[op.sub]
	operand := &kk[x]
	v := u.expr(operand, psi.KindPREFIX_EXPRESSION)
	r.vk = buExpr
	if lit, ok := v.(*syntax.IntLit); ok && k == syntax.MINUS {
		if operand.kind != psi.KindINTEGER_CONSTANT {
			u.decline() // a label or annotations before a literal
		} else if text := u.l.src[operand.start:operand.end]; !strings.ContainsAny(text, "uU") &&
			syntax.NegateLiteral(lit, text, u.l.posAt(int(op.start))) {
			r.x = lit
			return
		}
	}
	un := &syntax.Unary{Op: k, X: v, Prefix: k == syntax.INC || k == syntax.DEC}
	un.P = u.l.posAt(int(op.start))
	r.x = un
}

func (u *bottomUp) postfix(r *buEntry, kk []buEntry) {
	o := opIndex(kk)
	x, _, n := operands(kk)
	r.vk = buExpr
	if o < 0 || n == 0 {
		u.decline()
		r.x = u.stub
		return
	}
	op := &kk[o]
	v := u.expr(&kk[x], psi.KindPOSTFIX_EXPRESSION)
	switch op.sub {
	case psi.KindEXCLEXCL:
		nn := &syntax.NotNull{X: v}
		nn.P = u.l.posAt(int(op.start))
		r.x = nn
	case psi.KindPLUSPLUS, psi.KindMINUSMINUS:
		un := &syntax.Unary{Op: prefixOps[op.sub], X: v}
		un.P = u.l.posAt(int(op.start))
		r.x = un
	default:
		u.decline()
		r.x = u.stub
	}
}

func (u *bottomUp) qualified(r *buEntry, kk []buEntry) {
	x, y, n := operands(kk)
	r.vk = buExpr
	if n != 2 {
		u.decline()
		r.x = u.stub
		return
	}
	safe := r.kind == psi.KindSAFE_ACCESS_EXPRESSION
	recv := u.expr(&kk[x], r.kind)
	var dot syntax.Pos
	for i := x + 1; i < y; i++ {
		if k := kk[i].kind; k == psi.KindDOT || k == psi.KindSAFE_ACCESS {
			dot = u.l.posAt(int(kk[i].start))
		}
	}
	sel := &kk[y]
	switch sel.vk {
	case buRef:
		r.x = u.member(recv, sel, safe, dot)
		return
	case buCall:
		p := &u.calls[sel.a]
		if p.callee.vk == buRef {
			p.c.Fun = u.member(recv, &p.callee, safe, dot)
			syntax.LabelLambdas(p.c)
			r.x = p.c
			return
		}
	}
	u.decline()
	r.x = u.stub
}

// member finishes a REFERENCE_EXPRESSION as the member x.name.
func (u *bottomUp) member(x syntax.Expr, name *buEntry, safe bool, dot syntax.Pos) *syntax.Member {
	text := u.l.src[name.start:name.end]
	if name.sub != psi.KindIDENTIFIER || text != "" && strings.Trim(text, "_") == "" {
		u.decline()
	}
	m := &syntax.Member{X: x, Name: unquote(text), Safe: safe, Written: true, Dot: dot}
	m.P = u.l.posAt(int(name.start))
	return m
}

func (u *bottomUp) valueArgs(r *buEntry, kk []buEntry) {
	c := &syntax.Call{}
	c.P = u.l.posAt(int(r.start))
	args := 0
	for i := range kk {
		if kk[i].kind == psi.KindVALUE_ARGUMENT {
			args++
		}
	}
	c.Args = make([]syntax.Expr, 0, args)
	for i := range kk {
		a := &kk[i]
		if a.kind != psi.KindVALUE_ARGUMENT {
			continue
		}
		switch {
		case a.a < a.b:
			for len(c.Names) < len(c.Args) {
				c.Names = append(c.Names, "")
			}
			c.Names = append(c.Names, unquote(u.l.src[a.a:a.b]))
			c.Args = append(c.Args, a.x)
		case a.a == -1:
			s := &syntax.Spread{X: a.x}
			s.P = u.l.posAt(int(-a.b))
			c.Args = append(c.Args, s)
		default:
			c.Args = append(c.Args, a.x)
		}
	}
	r.vk, r.a = buArgs, int32(len(u.calls))
	u.calls = append(u.calls, buPending{c: c, args: true})
}

func (u *bottomUp) valueArg(r *buEntry, kk []buEntry) {
	r.vk = buArg
	i := 0
	switch kk[0].kind {
	case psi.KindVALUE_ARGUMENT_NAME:
		r.a, r.b = kk[0].start, kk[0].end
		i = 1
	case psi.KindMUL:
		r.a, r.b = -1, -kk[0].start
		i = 1
	}
	r.x = u.exprIn(kk, i)
}

func (u *bottomUp) call(r *buEntry, kk []buEntry) {
	if len(kk) == 0 || !exprKinds[kk[0].kind] {
		u.decline()
		r.vk, r.x = buExpr, u.stub
		return
	}
	var p *buPending
	pi := int32(-1)
	lambdas := 0
	for i := 1; i < len(kk); i++ {
		a := &kk[i]
		switch a.kind {
		case psi.KindVALUE_ARGUMENT_LIST:
			pi = a.a
			p = &u.calls[pi]
		case psi.KindLAMBDA_ARGUMENT:
			if lambdas++; lambdas > 1 {
				u.decline()
				continue
			}
			if p == nil {
				c := &syntax.Call{}
				c.P = u.l.posAt(int(a.start))
				pi = int32(len(u.calls))
				u.calls = append(u.calls, buPending{c: c})
				p = &u.calls[pi]
			}
			p.c.Args = append(p.c.Args, a.x)
			if p.args {
				p.c.TrailingNL = newlineInTrivia(u.l.src[kk[i-1].end:a.start])
			}
		default:
			u.decline() // type arguments
		}
	}
	if p == nil {
		u.decline()
		r.vk, r.x = buExpr, u.stub
		return
	}
	if lambdas > 0 {
		p.c.PassLast()
	}
	if kk[0].vk == buRef && u.l.src[kk[0].start:kk[0].end] == "suspend" && !p.args {
		u.decline()
	}
	p.c.ModifierForm = lambdas > 0 && !p.args
	p.callee = kk[0]
	r.vk, r.a = buCall, pi
}

// covers reports whether k has an action.
func (u *bottomUp) covers(k psi.Kind) bool {
	switch k {
	case psi.KindREFERENCE_EXPRESSION, psi.KindOPERATION_REFERENCE, psi.KindINTEGER_CONSTANT, psi.KindBOOLEAN_CONSTANT,
		psi.KindNULL, psi.KindSTRING_TEMPLATE, psi.KindLITERAL_STRING_TEMPLATE_ENTRY, psi.KindESCAPE_STRING_TEMPLATE_ENTRY,
		psi.KindSHORT_STRING_TEMPLATE_ENTRY, psi.KindLONG_STRING_TEMPLATE_ENTRY, psi.KindBINARY_EXPRESSION,
		psi.KindPREFIX_EXPRESSION, psi.KindPOSTFIX_EXPRESSION, psi.KindDOT_QUALIFIED_EXPRESSION, psi.KindSAFE_ACCESS_EXPRESSION,
		psi.KindCALL_EXPRESSION, psi.KindVALUE_ARGUMENT_LIST, psi.KindVALUE_ARGUMENT, psi.KindVALUE_ARGUMENT_NAME,
		psi.KindLAMBDA_ARGUMENT:
		return true
	}
	return false
}
