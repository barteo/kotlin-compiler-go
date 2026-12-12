package javasrc

import (
	"slices"
	"strings"
)

// impliedOuter returns javac's signature of t, a simple name of class n,
// if n is an inner class of a generic class that the enclosing classes
// are or extend: Inner in Outer<H> is Outer<H>.Inner, and BaseInner in a
// subclass of BaseOuter<H> is BaseOuter<H>.BaseInner.
func (r *resolver) impliedOuter(t *Type, n string) (string, bool) {
	if len(t.Segs) > 1 {
		return r.qualifiedOuter(t, n)
	}
	if len(t.Segs) != 1 || r.c == nil {
		return "", false
	}
	inner := r.s.classes[n]
	if inner == nil {
		return r.impliedOutside(t, n)
	}
	if static(inner) {
		return "", false
	}
	outer := internalName(inner.Outer)
	for e := r.c; e != nil; e = e.Outer {
		if internalName(e) == outer {
			if len(e.TypeParams) == 0 {
				return "", false
			}
			var b strings.Builder
			b.WriteString("L" + outer + "<")
			for _, tp := range e.TypeParams {
				b.WriteString("T" + tp.Name + ";")
			}
			b.WriteString(">")
			return r.innerOf(&b, t, inner), true
		}
		if sig, ok := r.outerVia(e, nil, outer, 0); ok {
			var b strings.Builder
			b.WriteString(sig)
			return r.innerOf(&b, t, inner), true
		}
		if static(e) {
			break
		}
	}
	return "", false
}

// outerVia returns the signature, without its final ';', of generic class
// outer as class c extends it, directly or through the program's other
// classes, with sub's type arguments for the type variables of c's
// supertypes: Outer<T> for Sub extends Mid<T>, where Mid<X> extends
// Outer<X>.
func (r *resolver) outerVia(c *Class, sub map[string]string, outer string, depth int) (string, bool) {
	if depth > 16 {
		return "", false
	}
	sr := superResolver(r.s, c)
	for _, st := range append(append([]*Type{}, c.Extends...), c.Implements...) {
		name, _ := sr.classType(st)
		if st.Dims != 0 || name == "" {
			continue
		}
		sig := substSig(strings.TrimSuffix(sr.sig(st), ";"), sub)
		if name == outer {
			if sr.generic(st) {
				return sig, true
			}
			continue
		}
		sc := r.s.classes[name]
		if sc == nil {
			if s, ok := r.outerOutside(name, sig, outer, depth+1); ok {
				return s, true
			}
			continue
		}
		if len(sc.TypeParams) == 0 {
			if sc != nil {
				if s, ok := r.outerVia(sc, nil, outer, depth+1); ok {
					return s, true
				}
			}
			continue
		}
		args, ok := sigArgs(sig)
		if !ok || len(args) != len(sc.TypeParams) {
			continue // raw
		}
		m := map[string]string{}
		for i, tp := range sc.TypeParams {
			m[tp.Name] = args[i]
		}
		if s, ok := r.outerVia(sc, m, outer, depth+1); ok {
			return s, true
		}
	}
	return "", false
}

// sigArgs returns the type arguments' signatures of class signature sig,
// La/B<TT;Ljava/lang/String;>, without its final ';' or an inner class.
func sigArgs(sig string) ([]string, bool) {
	i := strings.IndexByte(sig, '<')
	if i < 0 || !strings.HasSuffix(sig, ">") {
		return nil, false
	}
	var args []string
	for rest := sig[i+1 : len(sig)-1]; rest != ""; {
		n := sigLen(rest)
		if n <= 0 {
			return nil, false
		}
		args = append(args, rest[:n])
		rest = rest[n:]
	}
	return args, true
}

// sigLen returns the length of the type signature that s starts with, a
// type argument's, or 0.
func sigLen(s string) int {
	if s == "" {
		return 0
	}
	switch s[0] {
	case '*':
		return 1
	case '+', '-', '[':
		if n := sigLen(s[1:]); n > 0 {
			return n + 1
		}
		return 0
	case 'T':
		return strings.IndexByte(s, ';') + 1
	case 'L':
		depth := 0
		for i := 1; i < len(s); i++ {
			switch s[i] {
			case '<':
				depth++
			case '>':
				depth--
			case ';':
				if depth == 0 {
					return i + 1
				}
			}
		}
		return 0
	case 'B', 'C', 'D', 'F', 'I', 'J', 'S', 'Z':
		return 1
	}
	return 0
}

// substSig replaces the type variables of signature sig that sub maps.
func substSig(sig string, sub map[string]string) string {
	if len(sub) == 0 {
		return sig
	}
	var b strings.Builder
	for i := 0; i < len(sig); i++ {
		// A type variable starts a type: after '<', ';', '+', '-', '['.
		if sig[i] == 'T' && i > 0 && strings.IndexByte("<;+-[", sig[i-1]) >= 0 {
			if j := strings.IndexByte(sig[i:], ';'); j > 0 {
				if v, ok := sub[sig[i+1:i+j]]; ok {
					b.WriteString(v)
					i += j
					continue
				}
			}
		}
		b.WriteByte(sig[i])
	}
	return b.String()
}

// innerOf finishes the signature of inner, the class of t, after its
// outer class's in b.
func (r *resolver) innerOf(b *strings.Builder, t *Type, inner *Class) string {
	b.WriteString("." + inner.Name)
	r.argsSig(b, t.Segs[0].Args)
	b.WriteByte(';')
	return b.String()
}

// qualifiedOuter returns javac's signature of t, a qualified name of
// class n without type arguments, Q.Inner, if n is an inner class of a
// generic class that Q, a class that isn't generic itself, extends: as
// the simple name in Q's code, Sub.Inner for a Sub that extends
// Outer<String> is Outer<String>.Inner, not raw. Outer.Inner is raw.
func (r *resolver) qualifiedOuter(t *Type, n string) (string, bool) {
	if slices.ContainsFunc(t.Segs, func(s Seg) bool { return len(s.Args) > 0 }) {
		return "", false
	}
	inner := r.s.classes[n]
	if inner == nil || static(inner) || inner.Outer == nil {
		return "", false
	}
	q, tp := r.classType(&Type{Segs: t.Segs[:len(t.Segs)-1]})
	qc := r.s.classes[q]
	if tp != nil || qc == nil || len(qc.TypeParams) > 0 {
		return "", false
	}
	outer := internalName(inner.Outer)
	if q == outer {
		return "", false
	}
	sr := superResolver(r.s, qc)
	for _, st := range append(append([]*Type{}, qc.Extends...), qc.Implements...) {
		if name, _ := sr.classType(st); name == outer && st.Dims == 0 && sr.generic(st) {
			var b strings.Builder
			b.WriteString(strings.TrimSuffix(sr.sig(st), ";"))
			b.WriteString("." + inner.Name + ";")
			return b.String(), true
		}
	}
	return "", false
}

// impliedOutside is impliedOuter for n, a class the sources don't have:
// an inner class of one of the module's Kotlin classes, which a Java
// class names as it extends a Kotlin class that extends the outer class
// with type arguments, NestedInSuperClass in J1 extends KFirst, where
// KFirst : SuperClass<String>(), is SuperClass<String>.NestedInSuperClass.
func (r *resolver) impliedOutside(t *Type, n string) (string, bool) {
	g, ok := r.s.Outside.(GenericClasses)
	if !ok {
		return "", false
	}
	outer := g.InnerOf(n)
	if outer == "" {
		return "", false
	}
	for e := r.c; e != nil; e = e.Outer {
		if sig, ok := r.outerVia(e, nil, outer, 0); ok {
			var b strings.Builder
			b.WriteString(sig + "." + n[len(outer)+1:])
			r.argsSig(&b, t.Segs[0].Args)
			b.WriteByte(';')
			return b.String(), true
		}
		if static(e) {
			break
		}
	}
	return "", false
}

// outerOutside is outerVia through name, a class the sources don't have,
// which a Java class extends as sig: through the Kotlin classes whose
// generic supertypes the Outside classes know.
func (r *resolver) outerOutside(name, sig, outer string, depth int) (string, bool) {
	g, ok := r.s.Outside.(GenericClasses)
	if !ok || depth > 16 {
		return "", false
	}
	tparams, sigs, ok := g.SuperSigs(name)
	if !ok {
		return "", false
	}
	var sub map[string]string
	if len(tparams) > 0 {
		args, ok := sigArgs(sig)
		if !ok || len(args) != len(tparams) {
			return "", false // raw
		}
		sub = map[string]string{}
		for i, tp := range tparams {
			sub[tp] = args[i]
		}
	}
	for _, st := range sigs {
		st = substSig(strings.TrimSuffix(st, ";"), sub)
		sname := strings.TrimPrefix(st, "L")
		if i := strings.IndexByte(sname, '<'); i >= 0 {
			sname = sname[:i]
		}
		if sname == outer {
			if strings.Contains(st, "<") {
				return st, true
			}
			continue
		}
		if s, ok := r.outerOutside(sname, st, outer, depth+1); ok {
			return s, true
		}
	}
	return "", false
}
