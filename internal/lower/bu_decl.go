package lower

import (
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/psi"
)

// The bottom-up lowering of declarations, annotations and modifiers:
// see bottomup.go. A declaration's node keeps its children, and the node
// around it lowers it with these functions, each the top-down one of the
// same name.

// fileOf lowers the FILE node (lowerer.file).
func (u *bottomUp) fileOf(kk []buEntry) *syntax.File {
	f := &syntax.File{}
	// The imports were lowered at their IMPORT_LIST (imports), for the
	// annotations in bodies, lowered with them; those before the
	// imports, as top-down, don't see the aliases.
	aliases := u.l.importAliases
	u.l.importAliases = nil
	for i := range kk {
		c := &kk[i]
		switch c.kind {
		case psi.KindFILE_ANNOTATION_LIST:
			ck := u.kids(c)
			for j := range ck {
				e := &ck[j]
				var as []syntax.Annotation
				switch e.kind {
				case psi.KindANNOTATION_ENTRY:
					as = []syntax.Annotation{u.annotation(e)}
				case psi.KindANNOTATION:
					as = u.bracketAnnotations(e)
				default:
					u.decline()
				}
				for _, a := range as {
					if a.Target == "file" && a.Is("JvmName") {
						if s, ok := a.Str(""); ok {
							f.JvmName = s
						}
					}
					if a.Target == "file" && a.Name != "" {
						f.Annotations = append(f.Annotations, a)
					}
				}
			}
		case psi.KindPACKAGE_DIRECTIVE:
			ck := u.kids(c)
			if len(ck) == 0 {
				break
			}
			if hasKid(ck, psi.KindMODIFIER_LIST) {
				u.decline()
			}
			kw := kid(ck, psi.KindPACKAGE_KEYWORD)
			name := nextKid(ck, kw)
			if name == nil {
				u.decline()
			}
			f.Package = u.dotted(name)
			f.PackageP = u.pos(name)
			if strings.Contains(u.text(c), "`") {
				u.decline() // a name in backticks may have a character the JVM doesn't allow
			}
		case psi.KindIMPORT_LIST:
			f.Imports = u.vOf(c).([]*syntax.Import)
			u.l.importAliases = aliases
		case psi.KindSEMICOLON:
		default:
			u.topLevel(f, c)
		}
	}
	return f
}

// dotted returns the dotted name a REFERENCE_EXPRESSION or a
// DOT_QUALIFIED_EXPRESSION of names spells (lowerer.dotted).
func (u *bottomUp) dotted(e *buEntry) string {
	switch e.vk {
	case buRef:
		if e.sub != psi.KindIDENTIFIER {
			u.decline()
		}
		return u.ident(e)
	case buExpr:
		if e.kind == psi.KindDOT_QUALIFIED_EXPRESSION {
			var b strings.Builder
			var walk func(x syntax.Expr)
			walk = func(x syntax.Expr) {
				switch x := x.(type) {
				case *syntax.Ident:
					b.WriteString(x.Name)
				case *syntax.Member:
					walk(x.X)
					b.WriteByte('.')
					b.WriteString(x.Name)
				default:
					u.decline()
				}
			}
			walk(u.xOf(e))
			return b.String()
		}
	}
	u.decline()
	return ""
}

// imports lowers an IMPORT_LIST of children kk, and notes the aliases.
func (u *bottomUp) imports(kk []buEntry) []*syntax.Import {
	var imps []*syntax.Import
	for i := range kk {
		imp := u.importDirective(&kk[i])
		imps = append(imps, imp)
		if imp.Alias != "" && !imp.Star {
			if u.l.importAliases == nil {
				u.l.importAliases = map[string]string{}
			}
			u.l.importAliases[imp.Alias] = imp.Path
		}
	}
	return imps
}

func (u *bottomUp) importDirective(n *buEntry) *syntax.Import {
	imp := &syntax.Import{P: u.pos(n)}
	nk := u.kids(n)
	for i := range nk {
		c := &nk[i]
		switch c.kind {
		case psi.KindDOT_QUALIFIED_EXPRESSION, psi.KindREFERENCE_EXPRESSION:
			imp.Path, imp.PathP = u.dotted(c), u.pos(c)
		case psi.KindMUL:
			imp.Star = true
		case psi.KindIMPORT_ALIAS:
			id := kid(u.kids(c), psi.KindIDENTIFIER)
			imp.Alias = u.ident(id)
			u.reserved(id, false)
		}
	}
	return imp
}

// topLevel is lowerer.topLevel.
func (u *bottomUp) topLevel(f *syntax.File, n *buEntry) {
	nk := u.kids(n)
	m := u.modifiers(kid(nk, psi.KindMODIFIER_LIST))
	syntax.ParamOnly(m, u)
	add := func(d syntax.Decl) {
		if m.Expect {
			f.Expects = append(f.Expects, d)
		} else {
			f.Decls = append(f.Decls, d)
		}
	}
	switch n.kind {
	case psi.KindFUN:
		fd := u.fun(n)
		fd.Modifiers, fd.End = m, u.lastTok(n)
		add(fd)
	case psi.KindPROPERTY:
		pd := u.prop(n, m)
		for _, d := range syntax.DelegatedProp(pd, false, f.Decls) {
			add(d)
		}
	case psi.KindCLASS, psi.KindOBJECT_DECLARATION:
		syntax.NoContexts(&m, "classes", u)
		add(u.class(n, m))
	case psi.KindTYPEALIAS:
		syntax.NoContexts(&m, "type aliases", u)
		add(u.typeAlias(n, m))
	default:
		u.decline()
	}
}

// fun is lowerer.fun.
func (u *bottomUp) fun(n *buEntry) *syntax.FunDecl {
	nk := u.kids(n)
	if hasKid(nk, psi.KindINTERFACE_KEYWORD) {
		u.decline()
	}
	fd := &syntax.FunDecl{P: u.pos(kid(nk, psi.KindFUN_KEYWORD))}
	seenName, seenColon, seenTpl := false, false, false
	for i := range nk {
		c := &nk[i]
		switch c.kind {
		case psi.KindTYPE_PARAMETER_LIST:
			if seenName && !seenTpl {
				u.decline()
			}
			seenTpl = true
			fd.TypeParams = u.typeParams(c)
		case psi.KindTYPE_REFERENCE:
			switch {
			case !seenName:
				fd.Recv, fd.RecvAnnotations = u.typeWith(c, true)
			case seenColon:
				fd.Ret = u.typeRef(c)
			}
		case psi.KindIDENTIFIER:
			seenName = true
			fd.Name, fd.NameP = u.ident(c), u.pos(c)
			u.reserved(c, false)
		case psi.KindVALUE_PARAMETER_LIST:
			fd.Params = u.params(c, "function")
		case psi.KindCOLON:
			seenColon = true
		case psi.KindTYPE_CONSTRAINT_LIST:
			u.whereClause(c, fd.TypeParams)
		case psi.KindBLOCK:
			fd.Body = u.braced(c)
		case psi.KindEQ:
			fd.ExprBody = u.expr(exprAfterKid(nk, psi.KindEQ))
		}
	}
	if !seenName || fd.Params == nil && !hasKid(nk, psi.KindVALUE_PARAMETER_LIST) {
		u.decline()
	}
	return fd
}

// params is lowerer.params.
func (u *bottomUp) params(n *buEntry, of string) []*syntax.Param {
	var ps []*syntax.Param
	nk := u.kids(n)
	for i := range nk {
		if nk[i].kind != psi.KindVALUE_PARAMETER {
			continue
		}
		ck := u.kids(&nk[i])
		m := u.modifiers(kid(ck, psi.KindMODIFIER_LIST))
		syntax.NoContexts(&m, "value parameters", u)
		for j := range ck {
			if k := ck[j].kind; k == psi.KindVAL_KEYWORD || k == psi.KindVAR_KEYWORD {
				syntax.ValOnParam(u.text(&ck[j]), of, u.pos(&ck[j]), u)
			}
		}
		name := kid(ck, psi.KindIDENTIFIER)
		if name == nil || strings.Trim(u.text(name), "_") == "" {
			u.decline()
		}
		p := &syntax.Param{P: u.pos(name), Name: u.ident(name), Type: u.paramType(ck), Vararg: m.Vararg,
			Noinline: m.Noinline, Crossinline: m.Crossinline, Annotations: m.Annotations}
		p.External, p.ExternalP = m.External, m.ExternalP
		p.Mods = m.Written
		if d := exprAfterKid(ck, psi.KindEQ); d != nil {
			p.Default = u.expr(d)
		}
		ps = append(ps, p)
	}
	return ps
}

// paramType is lowerer.paramType: a parameter without a type declines.
func (u *bottomUp) paramType(ck []buEntry) *syntax.TypeRef {
	tr := kid(ck, psi.KindTYPE_REFERENCE)
	if tr == nil {
		u.decline()
	}
	return u.typeRef(tr)
}

// prop is lowerer.prop.
func (u *bottomUp) prop(n *buEntry, m syntax.Modifiers) *syntax.PropDecl {
	nk := u.kids(n)
	var kw *buEntry
	for i := range nk {
		if nk[i].kind != psi.KindMODIFIER_LIST {
			kw = &nk[i]
			break
		}
	}
	pd := &syntax.PropDecl{Modifiers: m, P: u.pos(kw), Mutable: kw.kind == psi.KindVAR_KEYWORD}
	seenName, seenColon, delegate := false, false, false
	var accessors []*buEntry
	for i := range nk {
		c := &nk[i]
		switch c.kind {
		case psi.KindTYPE_PARAMETER_LIST:
			pd.TypeParams = u.typeParams(c)
		case psi.KindTYPE_REFERENCE:
			switch {
			case !seenName:
				pd.Recv, pd.RecvAnnotations = u.typeWith(c, true)
			case seenColon:
				pd.Type = u.typeRef(c)
			}
		case psi.KindIDENTIFIER:
			seenName = true
			pd.Name, pd.NameP = u.ident(c), u.pos(c)
			u.reserved(c, false)
		case psi.KindCOLON:
			seenColon = true
		case psi.KindTYPE_CONSTRAINT_LIST:
			u.whereClause(c, pd.TypeParams)
		case psi.KindEQ:
			pd.EqP = u.pos(c)
			pd.Init = u.expr(exprAfterKid(nk, psi.KindEQ))
		case psi.KindPROPERTY_DELEGATE:
			delegate = true
			ck := u.kids(c)
			by := kid(ck, psi.KindBY_KEYWORD)
			if pd.Contexts != nil {
				u.decline()
			}
			pd.Field = &syntax.PropDecl{P: u.pos(by), Name: pd.Name + "$delegate", DelegateOf: pd}
			pd.Field.Init = u.expr(exprAfterKid(ck, psi.KindBY_KEYWORD))
		case psi.KindPROPERTY_ACCESSOR, psi.KindBACKING_FIELD:
			accessors = append(accessors, c)
		}
	}
	if !seenName {
		u.decline()
	}
	for _, a := range accessors {
		if a.kind == psi.KindBACKING_FIELD {
			u.backingField(pd, a)
		} else {
			u.accessor(pd, a)
		}
	}
	if delegate {
		syntax.CheckDelegated(pd, u)
	}
	return pd
}

// backingField is lowerer.backingField.
func (u *bottomUp) backingField(pd *syntax.PropDecl, n *buEntry) {
	nk := u.kids(n)
	m := u.modifiers(kid(nk, psi.KindMODIFIER_LIST))
	kw := kid(nk, psi.KindFIELD_KEYWORD)
	if pd.BackingField != nil {
		u.decline()
	}
	f := &syntax.BackingField{P: u.pos(kw), Mods: m.Written}
	for _, a := range m.Annotations {
		if a.Target == "" {
			a.Target = "field"
		}
		a.OnField = true
		pd.Annotations = append(pd.Annotations, a)
	}
	if t := kid(nk, psi.KindTYPE_REFERENCE); t != nil {
		f.Type = u.typeRef(t)
	}
	if hasKid(nk, psi.KindEQ) {
		f.Init = u.expr(exprAfterKid(nk, psi.KindEQ))
	}
	pd.BackingField = f
}

// accessor is lowerer.accessor.
func (u *bottomUp) accessor(pd *syntax.PropDecl, n *buEntry) {
	nk := u.kids(n)
	m := u.modifiers(kid(nk, psi.KindMODIFIER_LIST))
	kw := kid(nk, psi.KindGET_KEYWORD)
	name := "get"
	if kw == nil {
		kw, name = kid(nk, psi.KindSET_KEYWORD), "set"
	}
	pos := u.pos(kw)
	syntax.AccessorMods(pd, name, pos, &m, u)
	ps := kid(nk, psi.KindVALUE_PARAMETER_LIST)
	if ps == nil {
		if hasKid(nk, psi.KindBLOCK) || hasKid(nk, psi.KindEQ) {
			u.decline()
		}
		if m.External {
			syntax.ExternalAccessor(pd, name, pos, m, u)
		}
		return
	}
	fd := &syntax.FunDecl{P: pos, Name: name, Property: pd.Name}
	fd.External, fd.ExternalP = m.External, m.ExternalP
	var ret *buEntry
	if c := kid(nk, psi.KindCOLON); c != nil {
		ret = nextKid(nk, c)
	}
	syntax.CheckAccessor(pd, name, pos, u)
	if name == "get" {
		if ret != nil {
			fd.Ret = u.typeRef(ret)
			if pd.Type == nil {
				pd.Type = fd.Ret
			}
		}
	} else {
		fd.Visibility = m.Visibility
		pk := u.kids(ps)
		vp := kid(pk, psi.KindVALUE_PARAMETER)
		if vp == nil {
			u.decline()
		}
		vk := u.kids(vp)
		pn := kid(vk, psi.KindIDENTIFIER)
		param := &syntax.Param{P: u.pos(pn), Name: u.ident(pn)}
		if t := kid(vk, psi.KindTYPE_REFERENCE); t != nil {
			param.Type = u.typeRef(t)
		}
		if mods := kid(vk, psi.KindMODIFIER_LIST); mods != nil {
			pm := u.modifiers(mods)
			syntax.NoContexts(&pm, "value parameters", u)
			param.Annotations, param.Vararg, param.Mods = pm.Annotations, pm.Vararg, pm.Written
			param.Noinline, param.Crossinline = pm.Noinline, pm.Crossinline
		}
		fd.Params = []*syntax.Param{param}
		if ret != nil {
			if t := u.typeRef(ret); t.Name != "Unit" || t.Nullable {
				u.decline()
			}
		}
	}
	switch {
	case hasKid(nk, psi.KindBLOCK):
		fd.Body = u.braced(kid(nk, psi.KindBLOCK))
	case hasKid(nk, psi.KindEQ):
		fd.ExprBody = u.expr(exprAfterKid(nk, psi.KindEQ))
	default:
		u.decline()
	}
	fd.End = u.lastTok(n)
	if name == "get" {
		pd.Getter = fd
	} else {
		pd.Setter = fd
	}
}

// typeAlias is lowerer.typeAlias.
func (u *bottomUp) typeAlias(n *buEntry, m syntax.Modifiers) *syntax.TypeAliasDecl {
	nk := u.kids(n)
	id := kid(nk, psi.KindIDENTIFIER)
	d := &syntax.TypeAliasDecl{Modifiers: m, P: u.pos(kid(nk, psi.KindTYPE_ALIAS_KEYWORD)), Name: u.ident(id)}
	u.reserved(id, false)
	d.TypeParams = u.typeParams(kid(nk, psi.KindTYPE_PARAMETER_LIST))
	t := kid(nk, psi.KindTYPE_REFERENCE)
	if t == nil {
		u.decline()
	}
	d.Type = u.typeRef(t)
	return d
}

// class is lowerer.class.
func (u *bottomUp) class(n *buEntry, m syntax.Modifiers) *syntax.ClassDecl {
	nk := u.kids(n)
	var kw *buEntry
	for i := range nk {
		switch nk[i].kind {
		case psi.KindCLASS_KEYWORD, psi.KindINTERFACE_KEYWORD, psi.KindOBJECT_KEYWORD:
			kw = &nk[i]
		}
		if kw != nil {
			break
		}
	}
	if kw == nil {
		u.decline()
	}
	kpos := u.pos(kw)
	isObject := kw.kind == psi.KindOBJECT_KEYWORD
	if m.Inline && kw.kind == psi.KindCLASS_KEYWORD {
		syntax.InlineClass(&m, kpos)
	}
	if kw.kind == psi.KindCLASS_KEYWORD {
		syntax.EnumAnnotation(&m)
	}
	cd := &syntax.ClassDecl{Modifiers: m, P: kpos, Interface: kw.kind == psi.KindINTERFACE_KEYWORD, Object: isObject}
	if mods := kid(nk, psi.KindMODIFIER_LIST); mods != nil && hasKid(u.kids(mods), psi.KindFUN_KEYWORD) {
		cd.Fun = true
	}
	name := kid(nk, psi.KindIDENTIFIER)
	u.reserved(name, false)
	if m.Companion && !isObject {
		cd.Companion = false
	}
	switch {
	case cd.Companion && name == nil:
		cd.Name = "Companion"
	case cd.Companion && strings.Contains(u.l.src[kw.end:name.start], "\n"):
		u.decline() // a name on the next line: detachName
	case name == nil:
		u.decline()
	default:
		cd.Name, cd.NameP = u.ident(name), u.pos(name)
	}
	cd.TypeParams = u.typeParams(kid(nk, psi.KindTYPE_PARAMETER_LIST))
	if pc := kid(nk, psi.KindPRIMARY_CONSTRUCTOR); pc != nil {
		pk := u.kids(pc)
		ml := kid(pk, psi.KindMODIFIER_LIST)
		cd.CtorMods = u.modifiers(ml)
		syntax.NoContexts(&cd.CtorMods, "primary constructors", u)
		ps := kid(pk, psi.KindVALUE_PARAMETER_LIST)
		if ml != nil && !hasKid(pk, psi.KindCONSTRUCTOR_KEYWORD) && ps != nil {
			u.decline()
		}
		if ps != nil {
			cd.HasPrimary, cd.WrittenPrimary = true, true
			cd.CtorParams = u.ctorParams(ps)
		}
	}
	if st := kid(nk, psi.KindSUPER_TYPE_LIST); st != nil {
		cd.Supers = u.supertypes(st)
	}
	u.whereClause(kid(nk, psi.KindTYPE_CONSTRAINT_LIST), cd.TypeParams)
	if body := kid(nk, psi.KindCLASS_BODY); body != nil {
		u.classBody(cd, body)
		cd.End = u.pos(kid(u.kids(body), psi.KindRBRACE))
	}
	if !cd.HasPrimary && cd.Secondaries() == nil {
		cd.HasPrimary = true
	}
	return cd
}

// ctorParams is lowerer.ctorParams.
func (u *bottomUp) ctorParams(n *buEntry) []*syntax.CtorParam {
	var ps []*syntax.CtorParam
	nk := u.kids(n)
	for i := range nk {
		if nk[i].kind != psi.KindVALUE_PARAMETER {
			continue
		}
		ck := u.kids(&nk[i])
		m := u.modifiers(kid(ck, psi.KindMODIFIER_LIST))
		syntax.NoContexts(&m, "value parameters", u)
		cp := &syntax.CtorParam{Modifiers: m}
		if hasKid(ck, psi.KindVAL_KEYWORD) || hasKid(ck, psi.KindVAR_KEYWORD) {
			cp.IsProp = true
			cp.Mutable = hasKid(ck, psi.KindVAR_KEYWORD)
		}
		name := kid(ck, psi.KindIDENTIFIER)
		if name == nil {
			u.decline()
		}
		u.reserved(name, false)
		cp.P, cp.Name, cp.Type, cp.Param.Vararg = u.pos(name), u.ident(name), u.paramType(ck), m.Vararg
		if !cp.IsProp {
			cp.Param.External, cp.Param.ExternalP = m.External, m.ExternalP
		}
		if d := exprAfterKid(ck, psi.KindEQ); d != nil {
			cp.Default = u.expr(d)
		}
		ps = append(ps, cp)
	}
	return ps
}

// supertypes is lowerer.supertypes.
func (u *bottomUp) supertypes(n *buEntry) []*syntax.SuperType {
	var out []*syntax.SuperType
	nk := u.kids(n)
	for i := range nk {
		c := &nk[i]
		ck := u.kids(c)
		switch c.kind {
		case psi.KindSUPER_TYPE_ENTRY:
			out = append(out, &syntax.SuperType{Type: u.typeRef(kid(ck, psi.KindTYPE_REFERENCE))})
		case psi.KindSUPER_TYPE_CALL_ENTRY:
			st := &syntax.SuperType{Type: u.typeRef(kid(u.kids(kid(ck, psi.KindCONSTRUCTOR_CALLEE)), psi.KindTYPE_REFERENCE))}
			st.Call = u.callOn(syntax.TypeExpr(st.Type), st.Type.Args, ck)
			out = append(out, st)
		case psi.KindDELEGATED_SUPER_TYPE_ENTRY:
			st := &syntax.SuperType{Type: u.typeRef(kid(ck, psi.KindTYPE_REFERENCE))}
			st.Delegate = u.expr(exprAfterKid(ck, psi.KindBY_KEYWORD))
			out = append(out, st)
		case psi.KindCOMMA:
		default:
			u.decline()
		}
	}
	return out
}

// callOn is lowerer.callOn, of a node with children kk that has
// arguments.
func (u *bottomUp) callOn(fn syntax.Expr, targs []*syntax.TypeArg, kk []buEntry) *syntax.Call {
	c := &syntax.Call{Fun: fn, TypeArgs: targs}
	args := kid(kk, psi.KindVALUE_ARGUMENT_LIST)
	if args != nil {
		c.P = u.pos(args)
		u.valueArgs(c, u.kids(args))
	}
	trailing := false
	for i := range kk {
		a := &kk[i]
		if a.kind != psi.KindLAMBDA_ARGUMENT {
			continue
		}
		if trailing || i == 0 {
			u.decline()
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
	if args == nil && !trailing {
		u.decline()
	}
	if trailing {
		c.PassLast()
	}
	c.ModifierForm = trailing && args == nil && !hasKid(kk, psi.KindTYPE_ARGUMENT_LIST)
	syntax.LabelLambdas(c)
	return c
}

// classBody is lowerer.classBody.
func (u *bottomUp) classBody(cd *syntax.ClassDecl, n *buEntry) {
	members := false
	nk := u.kids(n)
	for i := range nk {
		c := &nk[i]
		switch c.kind {
		case psi.KindLBRACE, psi.KindRBRACE, psi.KindSEMICOLON, psi.KindCOMMA:
		case psi.KindENUM_ENTRY:
			if !cd.Enum || members {
				u.decline()
			}
			u.enumEntry(cd, c)
		default:
			members = true
			u.classMember(cd, c)
		}
	}
}

// enumEntry is lowerer.enumEntry.
func (u *bottomUp) enumEntry(cd *syntax.ClassDecl, n *buEntry) {
	nk := u.kids(n)
	var anns []syntax.Annotation
	var external syntax.Pos
	if mods := kid(nk, psi.KindMODIFIER_LIST); mods != nil {
		mk := u.kids(mods)
		for i := range mk {
			c := &mk[i]
			switch c.kind {
			case psi.KindANNOTATION_ENTRY:
				anns = append(anns, u.annotation(c))
			case psi.KindANNOTATION:
				anns = append(anns, u.bracketAnnotations(c)...)
			case psi.KindEXTERNAL_KEYWORD:
				if external == (syntax.Pos{}) {
					external = u.pos(c)
				}
			default:
				u.decline()
			}
		}
	}
	name := kid(nk, psi.KindIDENTIFIER)
	e := &syntax.EnumEntry{P: u.pos(name), Name: u.ident(name), Annotations: anns, External: external}
	id := &syntax.Ident{Name: cd.Name}
	id.P = e.P
	e.Call = &syntax.Call{Fun: id}
	e.Call.P = e.P
	if il := kid(nk, psi.KindINITIALIZER_LIST); il != nil {
		if entry := kid(u.kids(il), psi.KindSUPER_TYPE_CALL_ENTRY); entry != nil && hasKid(u.kids(entry), psi.KindVALUE_ARGUMENT_LIST) {
			e.Call = u.callOn(id, nil, u.kids(entry))
		}
	}
	if body := kid(nk, psi.KindCLASS_BODY); body != nil {
		e.Body = syntax.EnumEntryClass(cd.Name, e)
		bk := u.kids(body)
		for i := range bk {
			switch bk[i].kind {
			case psi.KindLBRACE, psi.KindRBRACE, psi.KindSEMICOLON:
			default:
				u.classMember(e.Body, &bk[i])
			}
		}
		e.Body.End = u.pos(kid(bk, psi.KindRBRACE))
		cd.Members = append(cd.Members, e.Body)
	}
	cd.Entries = append(cd.Entries, e)
}

// classMember is lowerer.member.
func (u *bottomUp) classMember(cd *syntax.ClassDecl, n *buEntry) {
	nk := u.kids(n)
	m := u.modifiers(kid(nk, psi.KindMODIFIER_LIST))
	syntax.ParamOnly(m, u)
	switch n.kind {
	case psi.KindFUN:
		fd := u.fun(n)
		fd.Modifiers, fd.End = m, u.lastTok(n)
		cd.Members = append(cd.Members, fd)
	case psi.KindPROPERTY:
		pd := u.prop(n, m)
		cd.Members = append(cd.Members, syntax.DelegatedProp(pd, !cd.BlockBody, cd.Members)...)
	case psi.KindCLASS, psi.KindOBJECT_DECLARATION:
		syntax.NoContexts(&m, "classes", u)
		cd.Members = append(cd.Members, u.class(n, m))
	case psi.KindTYPEALIAS:
		syntax.NoContexts(&m, "type aliases", u)
		cd.Members = append(cd.Members, u.typeAlias(n, m))
	case psi.KindSECONDARY_CONSTRUCTOR:
		syntax.NoContexts(&m, "constructors", u)
		cd.Members = append(cd.Members, u.secondaryCtor(n, m))
	case psi.KindCLASS_INITIALIZER:
		syntax.NoContexts(&m, "initializers", u)
		syntax.NoInitModifiers(m, u)
		b := kid(nk, psi.KindBLOCK)
		if b == nil {
			u.decline()
		}
		cd.Members = append(cd.Members, &syntax.InitBlock{P: u.pos(kid(nk, psi.KindINIT_KEYWORD)), Body: u.braced(b),
			Annotations: m.Annotations})
	case psi.KindCOMPANION_BLOCK:
		pos := u.pos(n)
		mk := u.kids(kid(nk, psi.KindMODIFIER_LIST))
		for i := range mk {
			if mk[i].kind == psi.KindCOMPANION_KEYWORD {
				pos = u.pos(&mk[i])
			}
		}
		blk := &syntax.ClassDecl{BlockBody: true}
		var end syntax.Pos
		if body := kid(nk, psi.KindCLASS_BODY); body != nil {
			u.classBody(blk, body)
			end = u.pos(kid(u.kids(body), psi.KindRBRACE))
		}
		cd.Members = append(cd.Members, &syntax.CompanionBlock{P: pos, End: end, Members: blk.Members,
			Dangling: blk.Dangling, DanglingContexts: blk.DanglingContexts})
	default:
		u.decline()
	}
}

// secondaryCtor is lowerer.secondaryCtor.
func (u *bottomUp) secondaryCtor(n *buEntry, m syntax.Modifiers) *syntax.SecondaryCtor {
	nk := u.kids(n)
	sc := &syntax.SecondaryCtor{Modifiers: m, P: u.pos(kid(nk, psi.KindCONSTRUCTOR_KEYWORD))}
	sc.Params = u.params(kid(nk, psi.KindVALUE_PARAMETER_LIST), "secondary constructor")
	if dc := kid(nk, psi.KindCONSTRUCTOR_DELEGATION_CALL); dc != nil {
		dk := u.kids(dc)
		ref := u.kids(kid(dk, psi.KindCONSTRUCTOR_DELEGATION_REFERENCE))
		if len(ref) > 0 {
			kw := &ref[0]
			id := &syntax.Ident{Name: u.text(kw)}
			id.P = u.pos(kw)
			sc.Delegation = u.callOn(id, nil, dk)
			sc.ToThis = kw.kind == psi.KindTHIS_KEYWORD
		}
	}
	if b := kid(nk, psi.KindBLOCK); b != nil {
		sc.Body = u.braced(b)
	}
	return sc
}

// ---- annotations and modifiers ----

// annotation is lowerer.annotation, of an ANNOTATION_ENTRY.
func (u *bottomUp) annotation(n *buEntry) syntax.Annotation {
	nk := u.kids(n)
	a := syntax.Annotation{P: u.pos(n)}
	if t := kid(nk, psi.KindANNOTATION_TARGET); t != nil {
		a.Target = u.text(t)
	}
	callee := u.kids(kid(nk, psi.KindCONSTRUCTOR_CALLEE))
	ut := kid(u.kids(kid(callee, psi.KindTYPE_REFERENCE)), psi.KindUSER_TYPE)
	if ut == nil {
		u.decline()
	}
	a.Placeholder = u.placeholderType(ut)
	var segs []*buEntry
	var segments func(e *buEntry)
	segments = func(e *buEntry) {
		ek := u.kids(e)
		for i := range ek {
			switch ek[i].kind {
			case psi.KindUSER_TYPE:
				segments(&ek[i])
			case psi.KindREFERENCE_EXPRESSION:
				segs = append(segs, e) // the USER_TYPE: its name and type arguments
			}
		}
	}
	segments(ut)
	for i, s := range segs {
		sk := u.kids(s)
		if a.Name != "" {
			a.Name += "."
		}
		a.Name += u.ident(kid(sk, psi.KindREFERENCE_EXPRESSION))
		if ta := kid(sk, psi.KindTYPE_ARGUMENT_LIST); ta != nil {
			a.TypeArgs = u.typeArgs(ta)
			if i < len(segs)-1 {
				a.SegmentArgs = append(a.SegmentArgs, syntax.SegmentArg{Name: a.Name, P: u.pos(ta), Args: a.TypeArgs})
			}
		}
	}
	if args := kid(nk, psi.KindVALUE_ARGUMENT_LIST); args != nil {
		a.Args = u.annotationArgs(args)
	}
	inv, sh, dsl := syntax.Suppressions(&a)
	l := &u.l
	l.suppressInvisible = l.suppressInvisible || inv
	l.suppressShadowed = l.suppressShadowed || sh
	l.suppressDSL = l.suppressDSL || dsl
	l.introducedAt = l.introducedAt || a.Is("IntroducedAt")
	u.changed()
	return a
}

// annotationArgs is lowerer.annotationArgs: the arguments' tokens. An
// argument whose lowering, which the top-down lowering doesn't do,
// changed the lowerer's state declines.
func (u *bottomUp) annotationArgs(n *buEntry) []syntax.AnnotationArg {
	var args []syntax.AnnotationArg
	nk := u.kids(n)
	for i := range nk {
		c := &nk[i]
		if c.kind != psi.KindVALUE_ARGUMENT {
			continue
		}
		if c.fl&flSide != 0 || c.vk != buArg {
			u.decline()
		}
		var arg syntax.AnnotationArg
		if c.a < c.b {
			arg.Name = unquote(u.l.src[c.a:c.b])
		}
		from := int(c.c)
		toks, _ := syntax.TokenizeArgAt(u.l.path, u.l.src[from:c.end], u.l.posAt(from))
		arg.Toks = syntax.AnnotationArgToks(toks)
		if len(arg.Toks) == 1 && arg.Toks[0].Kind == syntax.IDENT {
			arg.Imported = u.l.importAliases[arg.Toks[0].Text]
		}
		args = append(args, arg)
	}
	return args
}

// bracketAnnotations is lowerer.bracketAnnotations.
func (u *bottomUp) bracketAnnotations(n *buEntry) []syntax.Annotation {
	nk := u.kids(n)
	target := ""
	if t := kid(nk, psi.KindANNOTATION_TARGET); t != nil {
		target = u.text(t)
	}
	var out []syntax.Annotation
	for i := range nk {
		if nk[i].kind == psi.KindANNOTATION_ENTRY {
			a := u.annotation(&nk[i])
			if a.Target == "" {
				a.Target = target
			}
			out = append(out, a)
		}
	}
	if out == nil {
		out = []syntax.Annotation{{P: u.pos(n), Target: target}}
	}
	return out
}

// annotationsOf is lowerer.annotationsOf, of a node's children.
func (u *bottomUp) annotationsOf(kk []buEntry) []syntax.Annotation {
	var as []syntax.Annotation
	for i := range kk {
		switch kk[i].kind {
		case psi.KindANNOTATION_ENTRY:
			as = append(as, u.annotation(&kk[i]))
		case psi.KindANNOTATION:
			as = append(as, u.bracketAnnotations(&kk[i])...)
		}
	}
	return as
}

// modifiers is lowerer.modifiers.
func (u *bottomUp) modifiers(n *buEntry) syntax.Modifiers {
	if n == nil {
		return syntax.Modifiers{}
	}
	return u.modifiersOf(u.kids(n))
}

// modifiersOf is lowerer.modifiersOf.
func (u *bottomUp) modifiersOf(cs []buEntry) syntax.Modifiers {
	var m syntax.Modifiers
	for i := range cs {
		c := &cs[i]
		switch c.kind {
		case psi.KindANNOTATION_ENTRY:
			a := u.annotation(c)
			if a.Target == "" && a.Is("JvmInline") {
				m.JvmInline = true
			}
			m.Annotations = append(m.Annotations, a)
		case psi.KindANNOTATION:
			m.Annotations = append(m.Annotations, u.bracketAnnotations(c)...)
		case psi.KindCONTEXT_PARAMETER_LIST:
			if m.Contexts != nil {
				u.decline()
			}
			m.Contexts, m.ContextP = u.contextParams(c), u.pos(c)
		case psi.KindFUN_KEYWORD:
		default:
			if !c.leaf || !m.Set(u.text(c), u.pos(c)) {
				u.decline()
			}
		}
	}
	return m
}

// contextParams is lowerer.contextParams: only named ones.
func (u *bottomUp) contextParams(n *buEntry) []*syntax.Param {
	ps := []*syntax.Param{}
	nk := u.kids(n)
	for i := range nk {
		c := &nk[i]
		switch c.kind {
		case psi.KindCONTEXT_RECEIVER:
			u.decline()
		case psi.KindVALUE_PARAMETER:
		default:
			continue
		}
		ck := u.kids(c)
		p := &syntax.Param{}
		if mods := kid(ck, psi.KindMODIFIER_LIST); mods != nil {
			mk := u.kids(mods)
			for j := range mk {
				switch mk[j].kind {
				case psi.KindANNOTATION_ENTRY:
					p.Annotations = append(p.Annotations, u.annotation(&mk[j]))
				case psi.KindANNOTATION:
					p.Annotations = append(p.Annotations, u.bracketAnnotations(&mk[j])...)
				case psi.KindNOINLINE_KEYWORD:
					p.Noinline = true
				case psi.KindCROSSINLINE_KEYWORD:
					p.Crossinline = true
				default:
					u.decline()
				}
			}
		}
		name := kid(ck, psi.KindIDENTIFIER)
		if name == nil {
			u.decline()
		}
		if k := prevKid(ck, name); k != nil && (k.kind == psi.KindVAL_KEYWORD || k.kind == psi.KindVAR_KEYWORD) {
			syntax.ValOnParam(u.text(k), "function", u.pos(k), u)
		}
		tr := kid(ck, psi.KindTYPE_REFERENCE)
		if tr == nil || hasKid(ck, psi.KindEQ) {
			u.decline()
		}
		p.P, p.Name, p.Type = u.pos(name), u.ident(name), u.typeRef(tr)
		ps = append(ps, p)
	}
	if len(ps) == 0 {
		u.decline()
	}
	return ps
}
