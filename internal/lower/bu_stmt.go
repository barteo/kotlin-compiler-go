package lower

import (
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/psi"
)

// The bottom-up lowering of statements: see bottomup.go.

// block lowers a BLOCK: in braces, with b set, or a lambda's body, whose
// lambda sets its positions.
func (u *bottomUp) block(r *buEntry, kk []buEntry) {
	b := &syntax.Block{}
	if lb := kid(kk, psi.KindLBRACE); lb != nil {
		rb := kid(kk, psi.KindRBRACE)
		if rb == nil {
			u.decline()
		}
		b.P, b.End = u.pos(lb), u.pos(rb)
		r.b = 1
	}
	for i := range kk {
		switch kk[i].kind {
		case psi.KindLBRACE, psi.KindRBRACE, psi.KindSEMICOLON:
			continue
		}
		b.Stmts = append(b.Stmts, u.stmt(&kk[i]))
	}
	r.vk = buBlock
	u.setV(r, b)
}

// braced returns the block in braces e (lowerer.block).
func (u *bottomUp) braced(e *buEntry) *syntax.Block {
	if e == nil || e.vk != buBlock || e.b == 0 {
		u.decline()
	}
	return u.vOf(e).(*syntax.Block)
}

// body lowers a THEN, ELSE or BODY (lowerer.body).
func (u *bottomUp) body(r *buEntry, kk []buEntry) *syntax.Block {
	if len(kk) == 0 || kk[0].kind == psi.KindSEMICOLON {
		return &syntax.Block{P: u.pos(r)}
	}
	return u.bodyOf(&kk[0])
}

// bodyOf is lowerer.bodyOf.
func (u *bottomUp) bodyOf(n *buEntry) *syntax.Block {
	switch n.kind {
	case psi.KindBLOCK:
		return u.braced(n)
	case psi.KindLABELED_EXPRESSION:
		kk := u.innermostLabel(n)
		if x := exprKid(kk); x.kind == psi.KindBLOCK {
			u.label(kk, true)
			return u.braced(x)
		}
	case psi.KindANNOTATED_EXPRESSION:
		// -> @Suppress("x") { ... }: lowerer.bodyOf.
		if x := exprKid(u.kids(n)); x.kind == psi.KindBLOCK {
			a := &u.pend[n.c-1]
			a.done = true
			b := u.braced(x)
			syntax.Annotate(&u.l.annotated, b, syntax.UseSiteAnnotations(a.as))
			u.changed()
			return b
		}
	}
	return &syntax.Block{P: u.pos(n), Stmts: []syntax.Stmt{u.stmt(n)}}
}

// stmt lowers a statement (lowerer.stmt): annotations to hoist decline
// before it, at their ANNOTATED_EXPRESSION.
func (u *bottomUp) stmt(n *buEntry) syntax.Stmt {
	switch n.kind {
	case psi.KindPROPERTY:
		return u.localVar(n)
	case psi.KindDESTRUCTURING_DECLARATION:
		return u.destructure(n)
	case psi.KindFUN:
		nk := u.kids(n)
		if !hasKid(nk, psi.KindIDENTIFIER) {
			break
		}
		as, m, _, _ := u.stmtModifiers(nk)
		syntax.ParamOnly(m, u)
		fd := u.fun(n)
		fd.Modifiers = m
		syntax.CheckLocalFun(fd, u)
		u.l.locals = true
		u.changed()
		lf := &syntax.LocalFun{Decl: fd}
		lf.Decl.Annotations = append(as, lf.Decl.Annotations...)
		return lf
	case psi.KindCLASS, psi.KindOBJECT_DECLARATION:
		as, m, _, _ := u.stmtModifiers(u.kids(n))
		lc := u.localClass(n, m)
		lc.Annotations = append(as, lc.Annotations...)
		return lc
	case psi.KindTYPEALIAS:
		u.decline()
	}
	as := u.hoist(n)
	s := u.stmt1(u.annotatedStmt(n))
	if len(as) > 0 {
		if es, ok := s.(*syntax.ExprStmt); ok {
			if lam, ok := es.X.(*syntax.Lambda); ok {
				for _, a := range as {
					syntax.AnnotateLambda(lam, a)
				}
			}
			syntax.Annotate(&u.l.annotated, es.X, as)
		} else {
			syntax.Annotate(&u.l.annotated, s, as)
		}
		u.changed()
	}
	return s
}

// annotatedStmt is lowerer.annotatedStmt: n's annotations are hoisted.
func (u *bottomUp) annotatedStmt(n *buEntry) *buEntry {
	x := n
	for x.kind == psi.KindANNOTATED_EXPRESSION {
		x = exprKid(u.kids(x))
	}
	switch x.kind {
	case psi.KindFOR, psi.KindWHILE, psi.KindDO_WHILE, psi.KindLABELED_EXPRESSION:
		return x
	case psi.KindBINARY_EXPRESSION:
		if x.vk == buAssign {
			return x
		}
	}
	return n
}

func (u *bottomUp) stmt1(n *buEntry) syntax.Stmt {
	switch n.kind {
	case psi.KindLABELED_EXPRESSION:
		kk := u.innermostLabel(n)
		x := exprKid(kk)
		switch x.kind {
		case psi.KindFOR, psi.KindWHILE, psi.KindDO_WHILE:
			s := u.vOf(x).(syntax.Stmt)
			switch s := s.(type) {
			case *syntax.For:
				s.Label = u.label(kk, true)
			case *syntax.While:
				s.Label = u.label(kk, true)
			}
			return s
		}
	case psi.KindFOR, psi.KindWHILE, psi.KindDO_WHILE:
		return u.vOf(n).(syntax.Stmt)
	case psi.KindBINARY_EXPRESSION:
		if n.vk == buAssign {
			kk := u.kids(n)
			op := u.opOf(kk)
			x, y, cnt := operands(kk)
			if cnt != 2 {
				u.decline()
			}
			return &syntax.Assign{P: u.pos(op), Op: assignOps[op.sub], Target: u.expr(&kk[x]), Value: u.expr(&kk[y])}
		}
	}
	return &syntax.ExprStmt{X: u.expr(n)}
}

// loop lowers a FOR, WHILE or DO_WHILE, a statement.
func (u *bottomUp) loop(r *buEntry, kk []buEntry) {
	r.vk = buStmt
	switch r.kind {
	case psi.KindFOR:
		f := &syntax.For{P: u.pos(r)}
		vp := kid(kk, psi.KindVALUE_PARAMETER)
		if vp == nil {
			u.decline()
		}
		vk := u.kids(vp)
		if m := kid(vk, psi.KindMODIFIER_LIST); m != nil {
			mk := u.kids(m)
			for i := range mk {
				if k := mk[i].kind; k != psi.KindANNOTATION_ENTRY && k != psi.KindANNOTATION {
					u.decline()
				}
			}
			f.Annotations = u.annotationsOf(mk)
		}
		for i := range vk {
			if k := vk[i].kind; k == psi.KindVAL_KEYWORD || k == psi.KindVAR_KEYWORD {
				syntax.ValOnParam(u.text(&vk[i]), "loop", u.pos(&vk[i]), u)
			}
		}
		if d := kid(vk, psi.KindDESTRUCTURING_DECLARATION); d != nil {
			f.Names, f.Types, f.Entries, f.Form = u.destructuringEntries(d)
			f.NamesP = u.l.destructPos
		} else {
			id := kid(vk, psi.KindIDENTIFIER)
			f.Var, f.VarP, f.Unnamed = u.ident(id), u.pos(id), u.text(id) == "_"
			if t := kid(vk, psi.KindTYPE_REFERENCE); t != nil {
				f.Type = u.typeRef(t)
			}
		}
		rg := kid(kk, psi.KindLOOP_RANGE)
		if rg == nil {
			u.decline()
		}
		f.Range = u.xOf(rg)
		f.Body = u.loopBody(kk)
		u.setV(r, f)
	case psi.KindWHILE:
		c := kid(kk, psi.KindCONDITION)
		if c == nil {
			u.decline()
		}
		w := &syntax.While{P: u.pos(r), Cond: u.xOf(c)}
		w.Body = u.loopBody(kk)
		u.setV(r, w)
	case psi.KindDO_WHILE:
		w := &syntax.While{P: u.pos(r), Do: true}
		if b := kid(kk, psi.KindBODY); b != nil {
			w.Body = u.vOf(b).(*syntax.Block)
		} else {
			w.Body = &syntax.Block{P: u.pos(kid(kk, psi.KindWHILE_KEYWORD))}
		}
		c := kid(kk, psi.KindCONDITION)
		if c == nil {
			u.decline()
		}
		w.Cond = u.xOf(c)
		u.setV(r, w)
	}
}

func (u *bottomUp) loopBody(kk []buEntry) *syntax.Block {
	b := kid(kk, psi.KindBODY)
	if b == nil {
		u.decline()
	}
	return u.vOf(b).(*syntax.Block)
}

// stmtModifiers is lowerer.stmtModifiers, of a declaration's children.
func (u *bottomUp) stmtModifiers(nk []buEntry) (as []syntax.Annotation, m syntax.Modifiers, kw syntax.Pos, hasKw bool) {
	cs := u.kids(kid(nk, psi.KindMODIFIER_LIST))
	i := 0
	for ; i < len(cs); i++ {
		switch cs[i].kind {
		case psi.KindANNOTATION_ENTRY:
			as = append(as, u.annotation(&cs[i]))
			continue
		case psi.KindANNOTATION:
			as = append(as, u.bracketAnnotations(&cs[i])...)
			continue
		}
		break
	}
	if i < len(cs) {
		kw, hasKw = u.pos(&cs[i]), true
	}
	m = u.modifiersOf(cs[i:])
	return
}

// annotate is syntax.Annotate of the lowerer's annotations.
func (u *bottomUp) annotate(n any, as []syntax.Annotation) {
	if len(as) > 0 {
		syntax.Annotate(&u.l.annotated, n, as)
		u.changed()
	}
}

// localVar is lowerer.localVar.
func (u *bottomUp) localVar(n *buEntry) *syntax.VarStmt {
	nk := u.kids(n)
	as, m, kwPos, hasKw := u.stmtModifiers(nk)
	if m.Contexts != nil {
		u.decline()
	}
	kw := kid(nk, psi.KindVAL_KEYWORD)
	if kw == nil {
		kw = kid(nk, psi.KindVAR_KEYWORD)
	}
	name := kid(nk, psi.KindIDENTIFIER)
	if name == nil || kw == nil {
		u.decline()
	}
	u.reserved(name, true)
	if hasKid(nk, psi.KindTYPE_PARAMETER_LIST) || hasKid(nk, psi.KindPROPERTY_ACCESSOR) || hasKid(nk, psi.KindTYPE_CONSTRAINT_LIST) {
		u.decline()
	}
	if kindOf(prevKid(nk, name)) == psi.KindDOT {
		u.decline() // a local extension property
	}
	vs := &syntax.VarStmt{P: u.pos(kw), NameP: u.pos(name), Name: u.ident(name), Unnamed: u.text(name) == "_", Mutable: kw.kind == psi.KindVAR_KEYWORD}
	if t := kid(nk, psi.KindTYPE_REFERENCE); t != nil {
		vs.Type = u.typeRef(t)
	}
	switch {
	case hasKid(nk, psi.KindPROPERTY_DELEGATE):
		dk := u.kids(kid(nk, psi.KindPROPERTY_DELEGATE))
		vs.ByP = u.pos(kid(dk, psi.KindBY_KEYWORD))
		vs.Delegate = u.expr(exprAfterKid(dk, psi.KindBY_KEYWORD))
	case hasKid(nk, psi.KindEQ):
		vs.EqP = u.pos(kid(nk, psi.KindEQ))
		vs.Init = u.expr(exprAfterKid(nk, psi.KindEQ))
	case vs.Type == nil:
		u.decline()
	}
	if hasKw {
		vs.Lateinit, vs.LateinitP = m.Lateinit, kwPos
		vs.Mods = m.Written
		u.annotate(vs, m.Annotations)
	}
	u.annotate(vs, as)
	return vs
}

// destructure lowers a local DESTRUCTURING_DECLARATION (lowerer.stmt).
func (u *bottomUp) destructure(n *buEntry) syntax.Stmt {
	nk := u.kids(n)
	as, m, _, hasKw := u.stmtModifiers(nk)
	if m.Contexts != nil || len(m.Written) > 0 || !hasKid(nk, psi.KindEQ) {
		u.decline()
	}
	kw := kid(nk, psi.KindVAL_KEYWORD)
	if kw == nil {
		kw = kid(nk, psi.KindVAR_KEYWORD)
	}
	if kw == nil {
		if kw = kid(nk, psi.KindLPAR); kw == nil {
			kw = kid(nk, psi.KindLBRACKET)
		}
	}
	d := &syntax.Destructure{P: u.pos(kw), Mutable: kw.kind == psi.KindVAR_KEYWORD}
	d.Names, d.Types, d.Annotations, d.Form = u.destructuringEntries(n)
	d.NamesP = u.l.destructPos
	d.Init = u.expr(exprAfterKid(nk, psi.KindEQ))
	if hasKw {
		u.annotate(d, m.Annotations)
	}
	u.annotate(d, as)
	return d
}

// localClass is lowerer.localClass.
func (u *bottomUp) localClass(n *buEntry, m syntax.Modifiers) *syntax.LocalClass {
	syntax.NoContexts(&m, "classes", u)
	if m.Enum {
		u.decline()
	}
	cd := u.class(n, m)
	cd.Local = true
	u.l.locals = true
	u.changed()
	return &syntax.LocalClass{Decl: cd}
}

// objectExpr lowers an OBJECT_LITERAL (lowerer.objectExpr).
func (u *bottomUp) objectExpr(r *buEntry, kk []buEntry) {
	od := u.kids(kid(kk, psi.KindOBJECT_DECLARATION))
	cd := &syntax.ClassDecl{P: u.pos(kid(od, psi.KindOBJECT_KEYWORD)), Anonymous: true, HasPrimary: true}
	if hasKid(od, psi.KindMODIFIER_LIST) || hasKid(od, psi.KindTYPE_PARAMETER_LIST) || hasKid(od, psi.KindPRIMARY_CONSTRUCTOR) {
		u.decline()
	}
	if st := kid(od, psi.KindSUPER_TYPE_LIST); st != nil {
		cd.Supers = u.supertypes(st)
	}
	if body := kid(od, psi.KindCLASS_BODY); body != nil {
		bk := u.kids(body)
		for i := range bk {
			switch bk[i].kind {
			case psi.KindLBRACE, psi.KindRBRACE, psi.KindSEMICOLON:
			default:
				u.classMember(cd, &bk[i])
			}
		}
		cd.End = u.pos(kid(bk, psi.KindRBRACE))
	}
	u.l.locals = true
	u.changed()
	x := &syntax.ObjectExpr{Decl: cd}
	x.P = cd.P
	r.vk = buExpr
	u.setX(r, x)
}
