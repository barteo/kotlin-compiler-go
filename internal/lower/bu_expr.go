package lower

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/psi"
)

// The bottom-up lowering of expressions: see bottomup.go. Each function
// is the top-down one of the same name, on children's values.

// expr finishes e as an expression (lowerer.expr).
func (u *bottomUp) expr(e *buEntry) syntax.Expr {
	if e == nil {
		u.decline()
	}
	switch e.vk {
	case buExpr:
		return u.xOf(e)
	case buRef:
		return u.identExpr(e)
	case buCall:
		return u.finishCall(e, false)
	case buDefer:
		switch e.kind {
		case psi.KindLABELED_EXPRESSION:
			// Once: an annotated one's may be asked again (annotated).
			if x := u.xOf(e); x != nil {
				return x
			}
			x := u.labeledExpr(e)
			u.setX(e, x)
			return x
		case psi.KindANNOTATED_EXPRESSION:
			if u.xOf(e) != nil {
				return u.xOf(e)
			}
		case psi.KindFUN:
			return u.anonFun(e, "")
		}
	}
	u.decline()
	return nil
}

// identExpr finishes a REFERENCE_EXPRESSION as a name (lowerer.ident).
func (u *bottomUp) identExpr(e *buEntry) *syntax.Ident {
	if e.sub == psi.KindTHIS_KEYWORD || e.sub == psi.KindSUPER_KEYWORD {
		u.decline()
	}
	u.underscoreRef(e) // and Ident.Underscore, of _ only
	id := &syntax.Ident{Name: u.ident(e)}
	id.P = u.pos(e)
	return id
}

// finishCall finishes an unfinished call (lowerer.call); recv is set for
// the receiver of a dot.
func (u *bottomUp) finishCall(e *buEntry, recv bool) syntax.Expr {
	p := &u.calls[e.a]
	if p.targsOnly {
		if p.callee.vk != buRef {
			u.decline()
		}
		x := u.identExpr(&p.callee)
		if recv {
			// typedQualifier
			if u.l.qualTypeArgs == nil {
				u.l.qualTypeArgs = map[syntax.Expr]syntax.Pos{}
			}
			u.l.qualTypeArgs[x] = p.taP
			u.changed()
			return x
		}
		u.propTypeArg(x, p)
		return x
	}
	p.c.Fun = u.expr(&p.callee)
	syntax.LabelLambdas(p.c)
	return p.c
}

// propTypeArg is lowerer.propTypeArg.
func (u *bottomUp) propTypeArg(x syntax.Expr, p *buPending) {
	l := &u.l
	if l.propTypeArgs == nil {
		l.propTypeArgs = map[syntax.Expr]syntax.Pos{}
	}
	l.propTypeArgs[x] = p.taP
	if l.propTypeArgLists == nil {
		l.propTypeArgLists = map[syntax.Expr][]*syntax.TypeArg{}
	}
	l.propTypeArgLists[x] = p.targs
	u.changed()
}

// glued declines a literal that may be written against a name, a number
// or a keyword (lowerer.checkGlued): the bytes around it must be ones no
// such token starts or ends with.
func (u *bottomUp) glued(r *buEntry) {
	src := u.l.src
	if r.start > 0 {
		if c := src[r.start-1]; wordByte(c) || c == '?' { // as?
			u.decline()
		}
	}
	if int(r.end) < len(src) {
		c := src[r.end]
		if wordByte(c) || c == '!' || c == '.' && int(r.end)+1 < len(src) && '0' <= src[r.end+1] && src[r.end+1] <= '9' {
			u.decline()
		}
	}
}

// wordByte reports whether c may be in a name, a number or a keyword.
func wordByte(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c == '_' || c == '`' || c >= 0x80
}

func (u *bottomUp) constant(r *buEntry, kk []buEntry) {
	r.vk = buExpr
	switch r.kind {
	case psi.KindINTEGER_CONSTANT:
		u.glued(r)
		t := &kk[0]
		text := u.text(t)
		if syntax.IllegalUnderscore(text) || len(syntax.IntLiteralErrors(text)) > 0 {
			u.decline()
		}
		lit, ok := syntax.IntLiteral(u.pos(t), text, strings.ContainsAny(text, "uU"))
		if !ok {
			u.decline()
		}
		u.setX(r, lit)
	case psi.KindFLOAT_CONSTANT:
		u.glued(r)
		t := &kk[0]
		if syntax.IllegalUnderscore(u.text(t)) {
			u.decline()
		}
		lit, msg := syntax.FloatLiteral(u.pos(t), u.text(t))
		if msg != "" {
			u.decline()
		}
		u.setX(r, lit)
	case psi.KindCHARACTER_CONSTANT:
		u.glued(r)
		text := u.text(r)
		c, msg := syntax.CharValue(text)
		if msg != "" || len(text) < 2 || !strings.HasSuffix(text, "'") {
			u.decline()
		}
		x := &syntax.CharLit{Val: c}
		x.P = u.pos(r)
		u.setX(r, x)
	case psi.KindBOOLEAN_CONSTANT:
		b := &syntax.BoolLit{Val: hasKid(kk, psi.KindTRUE_KEYWORD)}
		b.P = u.pos(r)
		u.setX(r, b)
	case psi.KindNULL:
		x := &syntax.NullLit{}
		x.P = u.pos(r)
		u.setX(r, x)
	}
}

// stringLit is lowerer.stringLit. Its entries' expressions are lowered:
// those with annotations or anonymous functions, which kc parses apart,
// declined.
func (u *bottomUp) stringLit(r *buEntry, kk []buEntry) {
	u.glued(r)
	s := &syntax.StringLit{Src: u.text(r)}
	s.P = u.pos(r)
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
			sb.WriteString(u.text(e))
		case psi.KindESCAPE_STRING_TEMPLATE_ENTRY:
			seq := u.text(e)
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
			s.Parts = append(s.Parts, syntax.TmplPart{X: u.xOf(e)})
		}
	}
	flush()
	r.vk = buExpr
	u.setX(r, s)
}

// operands returns the indices in kk of its first two expressions, and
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

// opOf returns kk's OPERATION_REFERENCE, whose sub is the operator, or
// declines.
func (u *bottomUp) opOf(kk []buEntry) *buEntry {
	op := kid(kk, psi.KindOPERATION_REFERENCE)
	if op == nil || op.sub == 0 {
		u.decline()
	}
	return op
}

func (u *bottomUp) binary(r *buEntry, kk []buEntry) {
	op := u.opOf(kk)
	if assignOps[op.sub] != 0 {
		// A statement (see stmt).
		r.vk = buAssign
		u.deferKids(r, kk)
		return
	}
	x, y, n := operands(kk)
	if n != 2 {
		u.decline()
	}
	r.vk, r.b = buExpr, int32(op.sub)
	opPos := u.pos(op)
	if op.sub == psi.KindIDENTIFIER {
		var k syntax.Kind
		switch u.text(op) {
		case "until":
			k = syntax.UNTIL
		case "downTo":
			k = syntax.DOWN_TO
		case "step":
			k = syntax.STEP
		default:
			m := &syntax.Member{X: u.expr(&kk[x]), Name: u.ident(op)}
			m.P = opPos
			c := &syntax.Call{Fun: m, Args: []syntax.Expr{u.expr(&kk[y])}, Infix: true}
			_, lambda := c.Args[0].(*syntax.Lambda)
			c.P, c.ModifierForm = opPos, lambda && u.lambdaLike(&kk[y])
			syntax.LabelLambdas(c)
			u.setX(r, c)
			return
		}
		b := &syntax.Binary{Op: k, X: u.expr(&kk[x]), Y: u.expr(&kk[y])}
		b.P = opPos
		u.setX(r, b)
		return
	}
	k := binaryOps[op.sub]
	if k == 0 {
		u.decline()
	}
	b := &syntax.Binary{Op: k, X: u.expr(&kk[x]), Y: u.expr(&kk[y])}
	b.P = opPos
	u.setX(r, b)
}

// lambdaLike is lambdaLike.
func (u *bottomUp) lambdaLike(e *buEntry) bool {
	for e != nil {
		switch e.kind {
		case psi.KindLAMBDA_EXPRESSION, psi.KindFUN:
			return true
		case psi.KindANNOTATED_EXPRESSION, psi.KindLABELED_EXPRESSION:
			e = exprKid(u.kids(e))
		default:
			return false
		}
	}
	return false
}

func (u *bottomUp) isAs(r *buEntry, kk []buEntry) {
	op := u.opOf(kk)
	x, _, n := operands(kk)
	if n == 0 {
		u.decline()
	}
	if r.kind == psi.KindIS_EXPRESSION {
		is := &syntax.Is{X: u.expr(&kk[x]), Ref: u.typeRef(kid(kk, psi.KindTYPE_REFERENCE)), Not: op.sub == psi.KindNOT_IS}
		is.P = u.pos(op)
		r.vk = buExpr
		u.setX(r, is)
		return
	}
	if op.sub != psi.KindAS_KEYWORD && op.sub != psi.KindAS_SAFE {
		u.decline()
	}
	as := &syntax.As{X: u.expr(&kk[x]), Ref: u.typeRef(kid(kk, psi.KindTYPE_REFERENCE)), Safe: op.sub == psi.KindAS_SAFE}
	as.P = u.pos(op)
	r.vk = buExpr
	u.setX(r, as)
}

func (u *bottomUp) prefix(r *buEntry, kk []buEntry) {
	op := u.opOf(kk)
	k := prefixOps[op.sub]
	if k == 0 {
		u.decline()
	}
	operand := exprKid(kk)
	x := u.expr(operand)
	r.vk = buExpr
	if lit, ok := x.(*syntax.IntLit); ok && k == syntax.MINUS {
		// -1 is a literal, but not -(1).
		switch operand.kind {
		case psi.KindINTEGER_CONSTANT:
			if text := u.text(operand); !strings.ContainsAny(text, "uU") && syntax.NegateLiteral(lit, text, u.pos(op)) {
				u.setX(r, lit)
				return
			}
		case psi.KindPARENTHESIZED:
		default:
			u.decline() // a label or annotations before a literal
		}
	}
	un := &syntax.Unary{Op: k, X: x, Prefix: k == syntax.INC || k == syntax.DEC}
	un.P = u.pos(op)
	u.setX(r, un)
}

func (u *bottomUp) postfix(r *buEntry, kk []buEntry) {
	op := u.opOf(kk)
	x := u.expr(exprKid(kk))
	r.vk = buExpr
	switch op.sub {
	case psi.KindEXCLEXCL:
		nn := &syntax.NotNull{X: x}
		nn.P = u.pos(op)
		u.setX(r, nn)
	case psi.KindPLUSPLUS, psi.KindMINUSMINUS:
		un := &syntax.Unary{Op: prefixOps[op.sub], X: x}
		un.P = u.pos(op)
		u.setX(r, un)
	default:
		u.decline()
	}
}

// qualified is lowerer.qualified, for a DOT_QUALIFIED_EXPRESSION, a
// SAFE_ACCESS_EXPRESSION or an ERROR_SAFE_ACCESS_EXPRESSION.
func (u *bottomUp) qualified(r *buEntry, kk []buEntry) {
	x, y, n := operands(kk)
	if n != 2 {
		u.decline()
	}
	safe := r.kind == psi.KindSAFE_ACCESS_EXPRESSION
	errorSafe := r.kind == psi.KindERROR_SAFE_ACCESS_EXPRESSION
	var recv syntax.Expr
	if e := &kk[x]; e.vk == buCall {
		recv = u.finishCall(e, r.kind == psi.KindDOT_QUALIFIED_EXPRESSION)
	} else {
		recv = u.expr(e)
	}
	var dot syntax.Pos
	for i := x + 1; i < y; i++ {
		if k := kk[i].kind; k == psi.KindDOT || k == psi.KindSAFE_ACCESS || k == psi.KindERROR_SAFE_ACCESS {
			dot = u.pos(&kk[i])
		}
	}
	r.vk = buExpr
	sel := &kk[y]
	switch sel.vk {
	case buRef:
		m := u.member(recv, sel, safe, dot)
		m.ErrorSafe = errorSafe
		u.setX(r, m)
		return
	case buCall:
		p := &u.calls[sel.a]
		if p.callee.vk != buRef {
			// r.(f)(args) is (f)(r, args).
			if safe || errorSafe || p.callee.kind != psi.KindPARENTHESIZED || p.targsOnly || p.c.TypeArgs != nil {
				break
			}
			c := p.c
			c.Fun = u.expr(&p.callee)
			syntax.LabelLambdas(c)
			c.Args = append([]syntax.Expr{recv}, c.Args...)
			c.Recv = true
			if c.Names != nil {
				c.Names = append([]string{""}, c.Names...)
			}
			u.setX(r, c)
			return
		}
		m := u.member(recv, &p.callee, safe, dot)
		m.ErrorSafe = errorSafe
		if p.targsOnly {
			u.propTypeArg(m, p)
			u.setX(r, m)
			return
		}
		p.c.Fun = m
		syntax.LabelLambdas(p.c)
		u.setX(r, p.c)
		return
	}
	u.decline()
}

// member finishes a REFERENCE_EXPRESSION as the member x.name
// (lowerer.memberExpr).
func (u *bottomUp) member(x syntax.Expr, name *buEntry, safe bool, dot syntax.Pos) *syntax.Member {
	if name.sub != psi.KindIDENTIFIER {
		u.decline()
	}
	u.underscoreRef(name)
	m := &syntax.Member{X: x, Name: u.ident(name), Safe: safe, Written: true, Dot: dot}
	m.P = u.pos(name)
	return m
}

func (u *bottomUp) call(r *buEntry, kk []buEntry) {
	if len(kk) == 0 || !exprKinds[kk[0].kind] {
		u.decline()
	}
	callee := &kk[0]
	var ta, args *buEntry
	lambdas := 0
	for i := 1; i < len(kk); i++ {
		switch kk[i].kind {
		case psi.KindTYPE_ARGUMENT_LIST:
			ta = &kk[i]
		case psi.KindVALUE_ARGUMENT_LIST:
			args = &kk[i]
		case psi.KindLAMBDA_ARGUMENT:
			lambdas++
		default:
			u.decline()
		}
	}
	if callee.vk == buRef && ta == nil && args == nil && u.text(callee) == "suspend" {
		// suspend { ... }: a lambda with the suspend modifier (lowerer.call).
		la := &kk[len(kk)-1]
		if ak := u.kids(la); lambdas == 1 && la.kind == psi.KindLAMBDA_ARGUMENT && len(ak) > 0 && u.lambdaLike(&ak[0]) &&
			!strings.Contains(u.l.src[callee.end:la.start], "\n") {
			lam, ok := u.expr(&ak[0]).(*syntax.Lambda)
			if !ok {
				u.decline()
			}
			lam.P, lam.SuspendMod = u.pos(callee), true
			r.vk = buExpr
			u.setX(r, lam)
			return
		}
	}
	r.vk, r.a = buCall, int32(len(u.calls))
	if ta != nil && args == nil && lambdas == 0 {
		// x<Int>, as a value or a qualifier: see finishCall.
		r.fl |= flTargs
		u.calls = append(u.calls, buPending{callee: *callee, targsOnly: true, targs: u.typeArgs(ta), taP: u.pos(ta)})
		return
	}
	if args == nil && lambdas == 0 {
		u.decline()
	}
	c := &syntax.Call{}
	if ta != nil {
		c.TypeArgs = u.typeArgs(ta)
	}
	if args != nil {
		c.P = u.pos(args)
		u.valueArgs(c, u.kids(args))
	}
	trailing := false
	for i := 1; i < len(kk); i++ {
		a := &kk[i]
		if a.kind != psi.KindLAMBDA_ARGUMENT {
			continue
		}
		if trailing {
			u.decline() // f() {} {}
		}
		if args == nil {
			c.P = u.pos(a)
		}
		ak := u.kids(a)
		if len(ak) == 0 {
			u.decline()
		}
		c.Args = append(c.Args, u.expr(&ak[0]))
		c.TrailingNL = args != nil && newlineInTrivia(u.l.src[kk[i-1].end:a.start])
		trailing = true
	}
	if trailing {
		c.PassLast()
	}
	c.ModifierForm = trailing && args == nil && ta == nil
	u.calls = append(u.calls, buPending{c: c, callee: *callee})
}

// valueArgs adds the arguments of a VALUE_ARGUMENT_LIST to c (callOn).
func (u *bottomUp) valueArgs(c *syntax.Call, kk []buEntry) {
	for i := range kk {
		a := &kk[i]
		if a.kind != psi.KindVALUE_ARGUMENT {
			continue
		}
		if a.a < a.b {
			for len(c.Names) < len(c.Args) {
				c.Names = append(c.Names, "")
			}
			c.Names = append(c.Names, unquote(u.l.src[a.a:a.b]))
		}
		c.Args = append(c.Args, u.xOf(a))
	}
}

func (u *bottomUp) valueArg(r *buEntry, kk []buEntry) {
	r.vk = buArg
	if len(kk) == 0 {
		u.decline()
	}
	v := &kk[0]
	if v.kind == psi.KindVALUE_ARGUMENT_NAME {
		nk := u.kids(v)
		if len(nk) != 1 || nk[0].kind != psi.KindREFERENCE_EXPRESSION || len(kk) < 3 {
			u.decline()
		}
		r.a, r.b = nk[0].start, nk[0].end
		v = &kk[2]
	}
	r.c = v.start
	if v.kind == psi.KindMUL {
		s := &syntax.Spread{X: u.expr(nextKid(kk, v))}
		s.P = u.pos(v)
		u.setX(r, s)
		return
	}
	u.setX(r, u.expr(v))
}

func (u *bottomUp) indexExpr(r *buEntry, kk []buEntry) {
	ix := &syntax.Index{X: u.expr(exprKid(kk))}
	indices := kid(kk, psi.KindINDICES)
	ix.P = u.pos(indices)
	ik := u.kids(indices)
	for i := range ik {
		if exprKinds[ik[i].kind] {
			ix.Args = append(ix.Args, u.expr(&ik[i]))
		}
	}
	r.vk = buExpr
	u.setX(r, ix)
}

// label returns the label of kk's LABEL_QUALIFIER, or "" (lowerer.label);
// labeled is set for a LABELED_EXPRESSION's.
func (u *bottomUp) label(kk []buEntry, labeled bool) string {
	q := kid(kk, psi.KindLABEL_QUALIFIER)
	if q == nil {
		return ""
	}
	name := unquote(u.l.src[q.a:q.b])
	if labeled && strings.Trim(name, "_") == "" {
		u.decline()
	}
	return name
}

// innermostLabel returns the children of a LABELED_EXPRESSION, declining
// several labels (lowerer.innermostLabel).
func (u *bottomUp) innermostLabel(e *buEntry) []buEntry {
	kk := u.kids(e)
	if x := exprKid(kk); x == nil || x.kind == psi.KindLABELED_EXPRESSION {
		u.decline()
	}
	return kk
}

// labeledExpr lowers a LABELED_EXPRESSION as an expression.
func (u *bottomUp) labeledExpr(n *buEntry) syntax.Expr {
	start := u.pos(n)
	kk := u.innermostLabel(n)
	name := u.label(kk, true)
	x := exprKid(kk)
	switch x.kind {
	case psi.KindLAMBDA_EXPRESSION:
		lam := u.xOf(x).(*syntax.Lambda)
		lam.Label = name
		return lam
	case psi.KindFUN:
		return u.anonFun(x, name)
	}
	e := u.expr(x)
	if lam, ok := e.(*syntax.Lambda); ok && lam.Label == "" {
		lam.Label = name
	} else {
		u.l.deadLabel(e, name)
		u.changed()
		if _, ok := e.(*syntax.Lambda); !ok {
			syntax.SetLabelPos(e, start)
		}
	}
	return e
}

// colonColon lowers a CLASS_LITERAL_EXPRESSION or a
// CALLABLE_REFERENCE_EXPRESSION whose left side, if any, is an
// expression (colonColonLeft): one with type arguments or a ? before
// the :: declines.
func (u *bottomUp) colonColon(r *buEntry, kk []buEntry) {
	cc := kid(kk, psi.KindCOLONCOLON)
	if cc == nil {
		u.decline()
	}
	var x syntax.Expr
	var ref *syntax.TypeRef
	if left := prevKid(kk, cc); left != nil {
		switch {
		case left.kind == psi.KindQUEST:
			// A?::f, a.B?::class: lowerer.colonColonLeft, of a name.
			name, at := u.dottedName(prevKid(kk, left))
			ref = &syntax.TypeRef{P: at, Name: name, Nullable: true}
		case left.fl&flTargs != 0:
			// A<T>::f: lowerer.genericName, of a name.
			if left.kind != psi.KindCALL_EXPRESSION || left.vk != buCall {
				u.decline()
			}
			p := &u.calls[left.a]
			if !p.targsOnly || p.callee.vk != buRef || p.callee.sub != psi.KindIDENTIFIER {
				u.decline()
			}
			at := u.pos(&p.callee)
			ref = &syntax.TypeRef{P: at, Name: u.ident(&p.callee), Parts: []syntax.Pos{at}, ArgsP: p.taP, Args: p.targs}
		default:
			x = u.expr(left)
		}
	}
	r.vk = buExpr
	if r.kind == psi.KindCLASS_LITERAL_EXPRESSION {
		if x == nil && ref == nil {
			u.decline()
		}
		cl := &syntax.ClassLit{X: x, Ref: ref}
		cl.P = u.pos(cc)
		u.setX(r, cl)
		return
	}
	name := nextKid(kk, cc)
	if name == nil || name.kind != psi.KindREFERENCE_EXPRESSION || name.vk != buRef {
		u.decline()
	}
	u.underscoreRef(name)
	u.setX(r, syntax.CallableRefLambda(u.pos(cc), &syntax.CallableRef{X: x, Type: ref, Name: u.ident(name), NameP: u.pos(name)}))
}

// lambda lowers a LAMBDA_EXPRESSION (lowerer.lambda).
func (u *bottomUp) lambda(r *buEntry, kk []buEntry) *syntax.Lambda {
	fl := u.kids(kid(kk, psi.KindFUNCTION_LITERAL))
	lbrace := kid(fl, psi.KindLBRACE)
	lam := &syntax.Lambda{}
	lam.P = u.pos(lbrace)
	if ps := kid(fl, psi.KindVALUE_PARAMETER_LIST); ps != nil {
		pk := u.kids(ps)
		for i := range pk {
			if pk[i].kind != psi.KindVALUE_PARAMETER {
				continue
			}
			p := u.kids(&pk[i])
			var lp *syntax.LambdaParam
			if d := kid(p, psi.KindDESTRUCTURING_DECLARATION); d != nil {
				lp = &syntax.LambdaParam{P: u.pos(d)}
				lp.Names, lp.Types, lp.EntryAnnotations, lp.Form = u.destructuringEntries(d)
				lp.NamesP = u.l.destructPos
			} else {
				name := kid(p, psi.KindIDENTIFIER)
				u.reserved(name, true)
				lp = &syntax.LambdaParam{P: u.pos(name), Name: u.ident(name)}
			}
			if t := kid(p, psi.KindTYPE_REFERENCE); t != nil {
				lp.Type = u.typeRef(t)
			}
			lam.Params = append(lam.Params, lp)
		}
	}
	block := kid(fl, psi.KindBLOCK)
	rbrace := kid(fl, psi.KindRBRACE)
	if rbrace == nil || block == nil || block.vk != buBlock || block.b != 0 {
		u.decline()
	}
	body := u.vOf(block).(*syntax.Block)
	if arrow := kid(fl, psi.KindARROW); arrow != nil {
		lam.Arrow = true
		// The body starts at the token after the arrow, or at the end of
		// the line (afterToken): the block's start is that token's.
		if strings.Contains(u.l.src[arrow.end:block.start], "\n") {
			body.P = u.l.posAt(int(arrow.end))
		} else {
			body.P = u.pos(block)
		}
	} else {
		body.P = u.pos(block)
	}
	body.End = u.pos(rbrace)
	lam.Body = body
	return lam
}

// destructuringEntries is lowerer.destructuringEntries.
func (u *bottomUp) destructuringEntries(d *buEntry) ([]string, []*syntax.TypeRef, [][]syntax.Annotation, *syntax.DestructForm) {
	u.l.destructPos = nil
	var names []string
	var types []*syntax.TypeRef
	var annots [][]syntax.Annotation
	form := &syntax.DestructForm{}
	quoted := false
	dk := u.kids(d)
	if lb := kid(dk, psi.KindLBRACKET); lb != nil {
		form.Bracket = u.pos(lb)
	}
	for i := range dk {
		if dk[i].kind != psi.KindDESTRUCTURING_DECLARATION_ENTRY {
			continue
		}
		e := u.kids(&dk[i])
		name := kid(e, psi.KindIDENTIFIER)
		u.reserved(name, true)
		entry := syntax.DestructEntry{P: u.pos(name), Quoted: strings.HasPrefix(u.text(name), "`")}
		quoted = quoted || entry.Quoted
		u.l.destructPos = append(u.l.destructPos, u.pos(name))
		if kw := &e[0]; kw.kind == psi.KindVAL_KEYWORD || kw.kind == psi.KindVAR_KEYWORD {
			form.Full = true
			entry.Kw, entry.Var = u.pos(kw), kw.kind == psi.KindVAR_KEYWORD
		}
		if eq := kid(e, psi.KindEQ); eq != nil {
			entry.Eq = u.pos(eq)
			if entry.Kw.Line == 0 {
				form.Short = true
			}
			if r := kid(e, psi.KindREFERENCE_EXPRESSION); r != nil {
				entry.Prop, entry.PropP = u.ident(r), u.pos(r)
			}
		}
		form.Entries = append(form.Entries, entry)
		if m := kid(e, psi.KindMODIFIER_LIST); m != nil {
			mk := u.kids(m)
			for j := range mk {
				if k := mk[j].kind; k != psi.KindANNOTATION_ENTRY && k != psi.KindANNOTATION {
					u.decline()
				}
			}
			for len(annots) < len(names) {
				annots = append(annots, nil)
			}
			annots = append(annots, u.annotationsOf(mk))
		}
		names = append(names, u.ident(name))
		var t *syntax.TypeRef
		if tr := kid(e, psi.KindTYPE_REFERENCE); tr != nil {
			t = u.typeRef(tr)
		}
		types = append(types, t)
	}
	if !form.Full && !form.Short && form.Bracket.Line == 0 && !quoted {
		form = nil
	}
	if len(names) == 0 {
		u.decline()
	}
	if annots != nil {
		for len(annots) < len(names) {
			annots = append(annots, nil)
		}
	}
	return names, types, annots, form
}

func (u *bottomUp) ifExpr(r *buEntry, kk []buEntry) {
	cond := kid(kk, psi.KindCONDITION)
	if cond == nil {
		u.decline()
	}
	x := &syntax.If{Cond: u.xOf(cond)}
	x.P = u.pos(r)
	then := kid(kk, psi.KindTHEN)
	if then == nil {
		u.decline()
	}
	x.Then = u.vOf(then).(*syntax.Block)
	if e := kid(kk, psi.KindELSE); e != nil {
		x.Else = u.vOf(e).(*syntax.Block)
	} else if hasKid(kk, psi.KindELSE_KEYWORD) {
		u.decline()
	}
	r.vk = buExpr
	u.setX(r, x)
}

func (u *bottomUp) when(r *buEntry, kk []buEntry) {
	w := &syntax.When{}
	w.P = u.pos(r)
	if hasKid(kk, psi.KindLPAR) {
		if hasKid(kk, psi.KindDESTRUCTURING_DECLARATION) {
			u.decline()
		} else if pd := kid(kk, psi.KindPROPERTY); pd != nil {
			pk := u.kids(pd)
			noInit := !hasKid(pk, psi.KindEQ) && hasKid(pk, psi.KindIDENTIFIER)
			if hasKid(pk, psi.KindMODIFIER_LIST) || hasKid(pk, psi.KindVAR_KEYWORD) || noInit {
				u.decline()
			}
			id := kid(pk, psi.KindIDENTIFIER)
			if id == nil {
				u.decline()
			}
			w.SubjVar, w.SubjVarP, w.SubjUnnamed = u.ident(id), u.pos(id), u.text(id) == "_"
			if t := kid(pk, psi.KindTYPE_REFERENCE); t != nil {
				w.SubjType = u.typeRef(t)
			}
			w.Subject = u.expr(exprAfterKid(pk, psi.KindEQ))
		} else {
			w.Subject = u.expr(exprKid(kk))
		}
	}
	for i := range kk {
		if kk[i].kind == psi.KindWHEN_ENTRY {
			w.Branches = append(w.Branches, u.whenEntry(w, &kk[i]))
		}
	}
	if !hasKid(kk, psi.KindRBRACE) {
		u.decline()
	}
	r.vk = buExpr
	u.setX(r, w)
}

// whenEntry is lowerer.whenEntry.
func (u *bottomUp) whenEntry(w *syntax.When, e *buEntry) *syntax.WhenBranch {
	ek := u.kids(e)
	br := &syntax.WhenBranch{P: u.pos(e), Else: hasKid(ek, psi.KindELSE_KEYWORD)}
	for i := range ek {
		c := &ek[i]
		ck := u.kids(c)
		var wc syntax.WhenCond
		switch c.kind {
		case psi.KindWHEN_CONDITION_IN_RANGE:
			op := u.opOf(ck)
			wc.In = op.sub == psi.KindIN_KEYWORD
			wc.NotIn = !wc.In
			wc.P = u.pos(op)
			wc.X = u.confusingCond(w, exprKid(ck))
		case psi.KindWHEN_CONDITION_IS_PATTERN:
			kw := &ck[0]
			wc.Is, wc.NotIs = kw.kind == psi.KindIS_KEYWORD, kw.kind == psi.KindNOT_IS
			wc.P = u.pos(kw)
			wc.Type = u.typeRef(kid(ck, psi.KindTYPE_REFERENCE))
		case psi.KindWHEN_CONDITION_EXPRESSION:
			wc.X = u.confusingCond(w, exprKid(ck))
		case psi.KindWHEN_ENTRY_GUARD:
			br.Guard = u.expr(exprKid(ck))
			continue
		default:
			continue
		}
		if len(br.Conds) > 0 && w.Subject == nil && kindOf(prevKid(ek, c)) == psi.KindCOMMA {
			u.decline()
		}
		br.Conds = append(br.Conds, wc)
	}
	body := exprAfterKid(ek, psi.KindARROW)
	if body == nil {
		u.decline()
	}
	br.Body = u.bodyOf(body)
	return br
}

// confusingCond is lowerer.confusingCond.
func (u *bottomUp) confusingCond(w *syntax.When, x *buEntry) syntax.Expr {
	e := u.expr(x)
	if w.Subject != nil && (x.kind == psi.KindIS_EXPRESSION || x.kind == psi.KindBINARY_EXPRESSION && confusingOps[x.b]) {
		u.decline()
	}
	return e
}

func (u *bottomUp) try(r *buEntry, kk []buEntry) {
	t := &syntax.Try{Body: u.braced(kid(kk, psi.KindBLOCK))}
	t.P = u.pos(r)
	for i := range kk {
		c := &kk[i]
		switch c.kind {
		case psi.KindCATCH:
			ck := u.kids(c)
			var p *buEntry
			pk := u.kids(kid(ck, psi.KindVALUE_PARAMETER_LIST))
			for j := range pk {
				if pk[j].kind == psi.KindVALUE_PARAMETER {
					p = &pk[j]
					break
				}
			}
			if p == nil {
				u.decline()
			}
			vk := u.kids(p)
			ct := &syntax.Catch{P: u.pos(c), Name: u.ident(kid(vk, psi.KindIDENTIFIER))}
			if hasKid(vk, psi.KindVAL_KEYWORD) || hasKid(vk, psi.KindVAR_KEYWORD) || hasKid(vk, psi.KindEQ) {
				u.decline()
			}
			if m := kid(vk, psi.KindMODIFIER_LIST); m != nil {
				mk := u.kids(m)
				for j := range mk {
					switch mk[j].kind {
					case psi.KindANNOTATION_ENTRY:
						ct.Annotations = append(ct.Annotations, u.annotation(&mk[j]))
					case psi.KindANNOTATION:
						ct.Annotations = append(ct.Annotations, u.bracketAnnotations(&mk[j])...)
					default:
						u.decline()
					}
				}
			}
			ct.Type = u.typeRef(kid(vk, psi.KindTYPE_REFERENCE))
			ct.Body = u.braced(kid(ck, psi.KindBLOCK))
			t.Catches = append(t.Catches, ct)
		case psi.KindFINALLY:
			t.Finally = u.braced(kid(u.kids(c), psi.KindBLOCK))
		}
	}
	if len(t.Catches) == 0 && t.Finally == nil {
		u.decline()
	}
	r.vk = buExpr
	u.setX(r, t)
}

// anonFun is lowerer.anonFun. An anonymous function without a label is
// numbered when the file is finished (numberAnons), in source order as
// the top-down lowering numbers them: until then its label is a
// placeholder, which starts with fun$ as the label it is to be.
func (u *bottomUp) anonFun(n *buEntry, label string) *syntax.Lambda {
	nk := u.kids(n)
	if hasKid(nk, psi.KindIDENTIFIER) || hasKid(nk, psi.KindTYPE_PARAMETER_LIST) {
		u.decline()
	}
	lam := &syntax.Lambda{Arrow: true, Anon: true, Label: label}
	lam.P = u.pos(kid(nk, psi.KindFUN_KEYWORD))
	if label == "" {
		lam.Label = "fun$\x00" + strconv.Itoa(len(u.anons))
		u.anons = append(u.anons, buAnon{n.start, lam})
		u.changed()
	}
	if m := kid(nk, psi.KindMODIFIER_LIST); m != nil {
		mk := u.kids(m)
		as := u.annotationsOf(mk)
		for i := range mk {
			c := &mk[i]
			switch c.kind {
			case psi.KindANNOTATION_ENTRY, psi.KindANNOTATION:
			case psi.KindCONTEXT_PARAMETER_LIST:
				if label != "" || lam.AnonCtx != nil {
					u.decline()
				}
				lam.P, lam.AnonCtx = u.pos(c), u.contextParams(c)
			default:
				if !c.leaf {
					u.decline()
				}
				if lam.AnonMods == nil && lam.AnonCtx == nil {
					lam.P = u.pos(c)
				}
				lam.AnonMods = append(lam.AnonMods, syntax.Mod{Name: u.text(c), P: u.pos(c)})
				lam.SuspendMod = lam.SuspendMod || u.text(c) == "suspend"
			}
		}
		for _, a := range as {
			syntax.AnnotateLambda(lam, a)
		}
		if len(as) > 0 {
			syntax.Annotate(&u.l.annotated, lam, as)
			u.changed()
		}
	}
	ps := kid(nk, psi.KindVALUE_PARAMETER_LIST)
	if ps == nil {
		u.decline()
	}
	pi := index(nk, ps)
	for i := pi - 1; i >= 0; i-- {
		if nk[i].kind == psi.KindTYPE_REFERENCE {
			lam.AnonRecv = u.typeRef(&nk[i])
		}
	}
	pk := u.kids(ps)
	for i := range pk {
		p := &pk[i]
		if p.kind != psi.KindVALUE_PARAMETER {
			continue
		}
		vk := u.kids(p)
		m := u.modifiers(kid(vk, psi.KindMODIFIER_LIST))
		syntax.NoContexts(&m, "value parameters", u)
		name := kid(vk, psi.KindIDENTIFIER)
		u.reserved(name, true)
		lp := &syntax.LambdaParam{P: u.pos(name), Name: u.ident(name), Mods: m.Written, Annotations: m.Annotations}
		if t := kid(vk, psi.KindTYPE_REFERENCE); t != nil {
			lp.Type = u.typeRef(t)
		}
		if hasKid(vk, psi.KindEQ) {
			u.decline()
		}
		lam.Params = append(lam.Params, lp)
	}
	for i := pi + 1; i < len(nk); i++ {
		if nk[i].kind == psi.KindTYPE_REFERENCE {
			lam.AnonRet = u.typeRef(&nk[i])
			break
		}
	}
	switch {
	case hasKid(nk, psi.KindBLOCK):
		lam.Body = u.braced(kid(nk, psi.KindBLOCK))
		lam.AnonUnit = lam.AnonRet == nil
	case hasKid(nk, psi.KindEQ):
		x := u.expr(exprAfterKid(nk, psi.KindEQ))
		lam.Body = &syntax.Block{P: x.Pos(), Stmts: []syntax.Stmt{&syntax.ExprStmt{X: x}}}
		lam.AnonExpr = true
	default:
		u.decline()
	}
	syntax.LabelReturns(lam.Body, lam.Label)
	return lam
}

// buAnon is an anonymous function without a label, at start.
type buAnon struct {
	start int32
	lam   *syntax.Lambda
}

// numberAnons labels the anonymous functions without one fun$1, fun$2,
// ... in source order, which is the order the top-down lowering numbers
// them in, but those a call has labeled (syntax.LabelLambdas).
func (u *bottomUp) numberAnons() {
	slices.SortStableFunc(u.anons, func(a, b buAnon) int { return cmp.Compare(a.start, b.start) })
	for i, a := range u.anons {
		old := a.lam.Label
		if !strings.HasPrefix(old, "fun$\x00") {
			continue
		}
		label := "fun$" + strconv.Itoa(i+1)
		a.lam.Label = label
		syntax.Inspect(a.lam.Body, func(n any) bool {
			if j, ok := n.(*syntax.Jump); ok && j.Kind == syntax.RETURN && j.Label == old {
				j.Label = label
			}
			return true
		})
	}
}

// dottedName returns the name a.b.C that e, lowered, spells, and the
// position of its last name, or declines (lowerer.dottedName).
func (u *bottomUp) dottedName(e *buEntry) (string, syntax.Pos) {
	if e == nil {
		u.decline()
	}
	if e.vk == buRef {
		if e.sub != psi.KindIDENTIFIER {
			u.decline()
		}
		return u.ident(e), u.pos(e)
	}
	if e.kind != psi.KindDOT_QUALIFIED_EXPRESSION || e.vk != buExpr {
		u.decline()
	}
	var walk func(x syntax.Expr) string
	walk = func(x syntax.Expr) string {
		switch x := x.(type) {
		case *syntax.Ident:
			if x.Grouped {
				break
			}
			return x.Name
		case *syntax.Member:
			if x.Safe || x.Grouped || x.ErrorSafe {
				break
			}
			return walk(x.X) + "." + x.Name
		}
		u.decline()
		return ""
	}
	m, ok := u.xOf(e).(*syntax.Member)
	if !ok {
		u.decline()
	}
	return walk(m), m.P
}
