package lower

import (
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
	"github.com/barteo/kotlin-compiler-go/psi"
)

// The bottom-up lowering of types: see bottomup.go. Each function is the
// top-down one of the same name, on deferred children.

// typeRef is lowerer.typeRef.
func (u *bottomUp) typeRef(n *buEntry) *syntax.TypeRef {
	if n == nil {
		u.decline()
	}
	t, as := u.typeWith(n, false)
	if len(as) > 0 {
		u.decline()
	}
	return t
}

// typeWith is lowerer.typeWith.
func (u *bottomUp) typeWith(n *buEntry, recv bool) (*syntax.TypeRef, []syntax.Annotation) {
	var (
		elem, quest, suspendAt *buEntry
		recvAs                 []syntax.Annotation
		leading                = true
	)
	nk := u.kids(n)
	nmods := 0
	for i := range nk {
		c := &nk[i]
		switch c.kind {
		case psi.KindMODIFIER_LIST:
			nmods++
		case psi.KindUSER_TYPE, psi.KindFUNCTION_TYPE, psi.KindNULLABLE_TYPE, psi.KindDYNAMIC_TYPE,
			psi.KindINTERSECTION_TYPE, psi.KindUNION_TYPE, psi.KindTYPE_REFERENCE:
			elem = c
		case psi.KindQUEST:
			quest = c
		case psi.KindLPAR, psi.KindRPAR:
		default:
			u.decline()
		}
	}
	if elem == nil {
		u.decline()
	}
	unsafe, composable, noInfer, exact := false, false, false, false
	var wild syntax.Wildcards
	var as []syntax.Annotation
	if nmods > 0 {
		for i := range nk {
			if nk[i].kind != psi.KindMODIFIER_LIST {
				continue
			}
			mk := u.kids(&nk[i])
			for j := range mk {
				c := &mk[j]
				switch c.kind {
				case psi.KindANNOTATION_ENTRY:
					a := u.annotation(c)
					if a.Target == "receiver" {
						if !recv || !leading {
							u.decline()
						}
						recvAs = append(recvAs, a)
						continue
					}
					leading = false
					as = append(as, a)
					unsafe = unsafe || a.Is("UnsafeVariance")
					noInfer = noInfer || a.Name == "NoInfer" || a.Is("internal.NoInfer")
					exact = exact || a.Is("internal.Exact")
					composable = composable || syntax.IsComposable(a)
					if w := syntax.WildcardsOf([]syntax.Annotation{a}); w != syntax.DefaultWildcards {
						wild = w
					}
				case psi.KindANNOTATION:
					leading = false
					as = append(as, u.bracketAnnotations(c)...)
				case psi.KindSUSPEND_KEYWORD:
					suspendAt = c
				default:
					u.decline()
				}
			}
		}
	}
	t := u.typeElem(elem, recv)
	if quest != nil {
		switch {
		case t.Quest == syntax.Pos{}:
			t.Quest = u.pos(quest)
		case &nk[0] == elem && elem.kind == psi.KindNULLABLE_TYPE && t.Redundant == syntax.Pos{}:
			t.Redundant = u.pos(quest)
		}
		t.Nullable = true
	}
	if suspendAt != nil {
		if t.Ret == nil || elem.kind != psi.KindFUNCTION_TYPE {
			u.decline()
		}
		t.P, t.Suspend = u.pos(suspendAt), true
	}
	if as != nil {
		t.Annotations = append(as, t.Annotations...)
	}
	t.UnsafeVariance = t.UnsafeVariance || unsafe
	t.NoInfer = t.NoInfer || noInfer
	t.Exact = t.Exact || exact
	t.Composable = t.Composable || composable
	if wild != syntax.DefaultWildcards {
		t.Wildcards = wild
	}
	return t, recvAs
}

// typeElem is lowerer.typeElem.
func (u *bottomUp) typeElem(n *buEntry, recv bool) *syntax.TypeRef {
	switch n.kind {
	case psi.KindTYPE_REFERENCE, psi.KindNULLABLE_TYPE:
		t, _ := u.typeWith(n, false)
		return t
	case psi.KindUSER_TYPE:
		return u.userType(n)
	case psi.KindDYNAMIC_TYPE:
		return &syntax.TypeRef{P: u.pos(n), Name: "dynamic"}
	case psi.KindINTERSECTION_TYPE:
		nk := u.kids(n)
		var left, right *buEntry
		for i := range nk {
			if nk[i].kind == psi.KindTYPE_REFERENCE {
				if left == nil {
					left = &nk[i]
				} else {
					right = &nk[i]
				}
			}
		}
		t := u.typeRef(left)
		if t.And != nil {
			t = &syntax.TypeRef{P: u.pos(left), Left: t}
		}
		t.And = u.typeRef(right)
		return t
	case psi.KindUNION_TYPE:
		ut := &syntax.TypeRef{}
		nk := u.kids(n)
		for i := range nk {
			if nk[i].kind == psi.KindTYPE_REFERENCE {
				ut.Union = append(ut.Union, u.typeRef(&nk[i]))
			}
		}
		if len(ut.Union) == 0 {
			u.decline()
		}
		ut.P = ut.Union[0].P
		return ut
	case psi.KindFUNCTION_TYPE:
		ft := &syntax.TypeRef{P: u.pos(n)}
		var recvNode *buEntry
		nk := u.kids(n)
		for i := range nk {
			c := &nk[i]
			switch c.kind {
			case psi.KindCONTEXT_PARAMETER_LIST:
				ft.Contexts = []*syntax.TypeRef{}
				ck := u.kids(c)
				for j := range ck {
					switch ck[j].kind {
					case psi.KindCONTEXT_RECEIVER:
						ft.Contexts = append(ft.Contexts, u.typeRef(kid(u.kids(&ck[j]), psi.KindTYPE_REFERENCE)))
					case psi.KindVALUE_PARAMETER:
						u.decline() // a named context parameter, an error
					}
				}
				if len(ft.Contexts) == 0 {
					u.decline()
				}
			case psi.KindFUNCTION_TYPE_RECEIVER:
				recvNode = c
			case psi.KindVALUE_PARAMETER_LIST:
				ft.Params = []*syntax.TypeRef{}
				pk := u.kids(c)
				for j := range pk {
					p := &pk[j]
					if p.kind != psi.KindVALUE_PARAMETER {
						continue
					}
					vk := u.kids(p)
					u.functionTypeParamExtras(vk)
					name := ""
					if id := kid(vk, psi.KindIDENTIFIER); id != nil {
						ft.Named = append(ft.Named, u.pos(id))
						name = u.ident(id)
					}
					ft.Names = append(ft.Names, name)
					ft.Params = append(ft.Params, u.typeRef(kid(vk, psi.KindTYPE_REFERENCE)))
				}
				if len(ft.Params) == 0 {
					ft.Params, ft.Names = nil, nil
				}
			case psi.KindTYPE_REFERENCE:
				ft.Ret = u.typeRef(c)
			}
		}
		if recvNode != nil {
			ft.Recv = u.typeRef(kid(u.kids(recvNode), psi.KindTYPE_REFERENCE))
		}
		if ft.Ret == nil {
			u.decline()
		}
		return ft
	}
	u.decline()
	return nil
}

// functionTypeParamExtras declines what a function type's parameter
// can't have (lowerer.functionTypeParamExtras).
func (u *bottomUp) functionTypeParamExtras(vk []buEntry) {
	for i := range vk {
		switch vk[i].kind {
		case psi.KindMODIFIER_LIST:
			if len(u.kids(&vk[i])) > 0 {
				u.decline()
			}
		case psi.KindVAL_KEYWORD, psi.KindVAR_KEYWORD:
			u.decline()
		case psi.KindEQ:
			if i+1 < len(vk) {
				u.decline()
			}
		}
	}
}

// userType is lowerer.userType.
func (u *bottomUp) userType(n *buEntry) *syntax.TypeRef {
	type seg struct {
		name string
		pos  syntax.Pos
		args *buEntry
	}
	var buf [4]seg
	segs := buf[:0]
	placeholder := u.placeholderType(n)
	var flatten func(e *buEntry)
	flatten = func(e *buEntry) {
		var s seg
		ek := u.kids(e)
		for i := range ek {
			c := &ek[i]
			switch c.kind {
			case psi.KindUSER_TYPE:
				flatten(c)
			case psi.KindREFERENCE_EXPRESSION:
				if u.text(c) != "_" || !placeholder {
					u.underscoreRef(c)
				}
				s.name, s.pos = u.ident(c), u.pos(c)
			case psi.KindTYPE_ARGUMENT_LIST:
				s.args = c
			case psi.KindDOT:
			default:
				u.decline()
			}
		}
		segs = append(segs, s)
	}
	flatten(n)
	ref := &syntax.TypeRef{P: u.pos(n), Name: segs[0].name, Parts: []syntax.Pos{segs[0].pos}, Placeholder: placeholder}
	i := 0
	for segs[i].args == nil && i+1 < len(segs) {
		i++
		ref.Name += "." + segs[i].name
		ref.Parts = append(ref.Parts, segs[i].pos)
	}
	if segs[i].args != nil {
		ref.ArgsP = u.pos(segs[i].args)
		ref.Args = u.typeArgs(segs[i].args)
	}
	for ref.Args != nil && i+1 < len(segs) {
		outer := ref
		i++
		ref = &syntax.TypeRef{P: outer.P, Name: outer.Name + "." + segs[i].name, Outer: outer, Parts: []syntax.Pos{segs[i].pos}}
		for segs[i].args == nil && i+1 < len(segs) {
			i++
			ref.Name += "." + segs[i].name
			ref.Parts = append(ref.Parts, segs[i].pos)
		}
		if segs[i].args != nil {
			ref.ArgsP = u.pos(segs[i].args)
			ref.Args = u.typeArgs(segs[i].args)
		}
	}
	return ref
}

// placeholderType is lowerer.placeholderType.
func (u *bottomUp) placeholderType(n *buEntry) bool {
	ks := u.kids(n)
	return len(ks) >= 1 && ks[0].kind == psi.KindREFERENCE_EXPRESSION && u.text(&ks[0]) == "_" &&
		(len(ks) == 1 || len(ks) == 2 && ks[1].kind == psi.KindTYPE_ARGUMENT_LIST)
}

// typeArgs is lowerer.typeArgs, of TYPE_PROJECTIONs lowered already.
func (u *bottomUp) typeArgs(n *buEntry) []*syntax.TypeArg {
	nk := u.kids(n)
	cnt := 0
	for i := range nk {
		if nk[i].kind == psi.KindTYPE_PROJECTION {
			cnt++
		}
	}
	args := make([]*syntax.TypeArg, 0, cnt)
	for i := range nk {
		if nk[i].kind == psi.KindTYPE_PROJECTION {
			args = append(args, u.vOf(&nk[i]).(*syntax.TypeArg))
		}
	}
	return args
}

// typeProjection lowers a TYPE_PROJECTION of children kk, as
// lowerer.typeArgs does each.
func (u *bottomUp) typeProjection(r *buEntry, kk []buEntry) *syntax.TypeArg {
	a := &syntax.TypeArg{P: u.pos(r)}
	m := kid(kk, psi.KindMODIFIER_LIST)
	mk := u.kids(m)
	if hasKid(kk, psi.KindMUL) {
		a.Variance = types.Star
		for i := range mk {
			if mk[i].leaf {
				u.decline()
			}
		}
		return a
	}
	var vp syntax.Pos
	for i := range mk {
		switch mk[i].kind {
		case psi.KindIN_KEYWORD:
			syntax.VarianceMod(&a.Variance, &vp, types.In, u.pos(&mk[i]), u)
		case psi.KindOUT_KEYWORD:
			syntax.VarianceMod(&a.Variance, &vp, types.Out, u.pos(&mk[i]), u)
		}
	}
	tr := kid(kk, psi.KindTYPE_REFERENCE)
	a.Type = u.typeRef(tr)
	if a.Variance == types.Inv {
		s := u.text(tr)
		if syntax.UnderscoreType(a.Type, strings.HasSuffix(s, "_") && !strings.HasSuffix(s, "`_")) {
			a.Underscore = true
		}
	}
	if m != nil {
		for i := range mk {
			if mk[i].kind != psi.KindANNOTATION_ENTRY {
				continue
			}
			an := u.annotation(&mk[i])
			t := a.Type
			t.UnsafeVariance = t.UnsafeVariance || an.Is("UnsafeVariance")
			t.NoInfer = t.NoInfer || an.Name == "NoInfer" || an.Is("internal.NoInfer")
			t.Exact = t.Exact || an.Is("internal.Exact")
			t.Composable = t.Composable || syntax.IsComposable(an)
			if w := syntax.WildcardsOf([]syntax.Annotation{an}); w != syntax.DefaultWildcards {
				t.Wildcards = w
			}
		}
	}
	return a
}

// typeParams is lowerer.typeParams.
func (u *bottomUp) typeParams(n *buEntry) []*syntax.TypeParam {
	if n == nil {
		return nil
	}
	var ps []*syntax.TypeParam
	nk := u.kids(n)
	for i := range nk {
		if nk[i].kind != psi.KindTYPE_PARAMETER {
			continue
		}
		ck := u.kids(&nk[i])
		name := kid(ck, psi.KindIDENTIFIER)
		if name == nil {
			u.decline()
		}
		tp := &syntax.TypeParam{P: u.pos(name), Name: u.ident(name)}
		if s := u.text(name); s != "" && strings.Trim(s, "_") == "" {
			u.decline()
		}
		if m := kid(ck, psi.KindMODIFIER_LIST); m != nil {
			var vp syntax.Pos
			mk := u.kids(m)
			for j := range mk {
				k := &mk[j]
				switch k.kind {
				case psi.KindREIFIED_KEYWORD:
					tp.Reified = true
				case psi.KindIN_KEYWORD:
					syntax.VarianceMod(&tp.Variance, &vp, types.In, u.pos(k), u)
				case psi.KindOUT_KEYWORD:
					syntax.VarianceMod(&tp.Variance, &vp, types.Out, u.pos(k), u)
				case psi.KindANNOTATION_ENTRY:
					a := u.annotation(k)
					tp.Annotations = append(tp.Annotations, a)
					tp.OnlyInput = tp.OnlyInput || a.Is("internal.OnlyInputTypes")
				case psi.KindANNOTATION:
					tp.Annotations = append(tp.Annotations, u.bracketAnnotations(k)...)
				case psi.KindCONTEXT_PARAMETER_LIST:
					u.decline()
				}
			}
		}
		if b := kid(ck, psi.KindTYPE_REFERENCE); b != nil {
			tp.Bounds = []*syntax.TypeRef{u.typeRef(b)}
			tp.DeclBound = true
		}
		ps = append(ps, tp)
	}
	return ps
}

// whereClause is lowerer.whereClause.
func (u *bottomUp) whereClause(n *buEntry, tps []*syntax.TypeParam) {
	if n == nil {
		return
	}
	nk := u.kids(n)
	for i := range nk {
		if nk[i].kind != psi.KindTYPE_CONSTRAINT {
			continue
		}
		ck := u.kids(&nk[i])
		if hasKid(ck, psi.KindANNOTATION_ENTRY) {
			u.decline()
		}
		ref := kid(ck, psi.KindREFERENCE_EXPRESSION)
		if ref == nil {
			u.decline()
		}
		name := u.ident(ref)
		var tp *syntax.TypeParam
		for _, q := range tps {
			if q.Name == name {
				tp = q
			}
		}
		if tp == nil {
			u.decline()
		}
		tp.Bounds = append(tp.Bounds, u.typeRef(kid(ck, psi.KindTYPE_REFERENCE)))
		tp.WhereBound = true
	}
}
