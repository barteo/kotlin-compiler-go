package ka

import (
	"slices"
	"strconv"
	"strings"

	"github.com/barteo/kotlin-compiler-go/analysis/internal/facts"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
)

// expectKey identifies a top-level expect or actual declaration: an actual
// typealias is the actual of an expect class, and a function or property
// is one of its name's overloads by sig.
type expectKey struct {
	pkg, name string
	kind      byte
	sig       string
}

// declKey returns the key of top-level declaration d, its position and
// whether it is an actual declaration.
func declKey(pkg string, d syntax.Decl) (k expectKey, p syntax.Pos, actual bool) {
	switch d := d.(type) {
	case *syntax.FunDecl:
		return expectKey{pkg, d.Name, 'f', signature(d.TypeParams, d.Recv, d.Params)}, d.P, d.Actual
	case *syntax.PropDecl:
		return expectKey{pkg, d.Name, 'p', signature(d.TypeParams, d.Recv, nil)}, d.P, d.Actual
	case *syntax.ClassDecl:
		return expectKey{pkg, d.Name, 'c', ""}, d.P, d.Actual
	case *syntax.TypeAliasDecl:
		return expectKey{pkg, d.Name, 'c', ""}, d.P, d.Actual
	}
	return expectKey{}, syntax.Pos{}, false
}

// signature returns what tells the overloads of a name apart, as the
// compiler matches an expect declaration with its actual one: the number
// of type parameters and the types of the receiver and the parameters, as
// written. A type parameter is its index, and a qualified name its last
// part, which the other file may import.
func signature(tps []*syntax.TypeParam, recv *syntax.TypeRef, ps []*syntax.Param) string {
	var b strings.Builder
	var write func(t *syntax.TypeRef)
	write = func(t *syntax.TypeRef) {
		if t == nil {
			return
		}
		if t.Recv != nil {
			write(t.Recv)
			b.WriteByte('.')
		}
		if t.Ret != nil {
			b.WriteByte('(')
			for _, p := range t.Params {
				write(p)
				b.WriteByte(',')
			}
			b.WriteString(")->")
			write(t.Ret)
		}
		name := t.Name[strings.LastIndexByte(t.Name, '.')+1:]
		if i := slices.IndexFunc(tps, func(tp *syntax.TypeParam) bool { return tp.Name == t.Name }); i >= 0 {
			name = "#" + strconv.Itoa(i)
		}
		b.WriteString(name)
		if t.Args != nil {
			b.WriteByte('<')
			for _, a := range t.Args {
				if a.Type == nil {
					b.WriteByte('*')
				}
				write(a.Type)
				b.WriteByte(',')
			}
			b.WriteByte('>')
		}
		if t.Nullable {
			b.WriteByte('?')
		}
	}
	b.WriteString(strconv.Itoa(len(tps)))
	b.WriteByte('(')
	write(recv)
	for _, p := range ps {
		b.WriteByte(',')
		if p.Vararg {
			b.WriteString("...")
		}
		write(p.Type)
	}
	b.WriteByte(')')
	return b.String()
}

// expects is what keepExpects found in the files of one lowering.
type expects struct {
	// paired is set if an expect declaration has an actual one in the
	// sources: the other view of the files has declarations that this
	// one leaves out.
	paired bool
	// other are the declarations that the second view has in place of
	// the first's.
	other map[syntax.Decl]bool
	// defaults are the default values of the parameters of the expect
	// declarations left out. The checker gives them to the actual
	// declarations' parameters, which don't declare them.
	defaults map[syntax.Expr]bool
	// hidden is set if an actual declaration was left out because its
	// file isn't visible (keepExpects).
	hidden bool
}

// keepExpects makes expect declarations among files declarations of the
// program, in the place they are written. The lowering leaves every expect
// declaration out (syntax.File.Expects), as the actual one stands for it.
//
// One without an actual declaration in the sources is the only
// declaration of its name: a symbol processor may be what generates the
// actual one, as Room does for the object a database's @ConstructedBy
// names.
//
// One with an actual declaration is a declaration next to it, which the
// checker can't have under one name. So the files have two views. The
// first has the actual declaration, and the second, lowered and checked
// apart for the model of the declarations it has instead, the expect one.
// An expect class whose actual declaration is a typealias is in both, as
// the class is what the name resolves to, and the typealias in the second
// only. But with bodies, for a check of the bodies too, the first has the
// typealias, as the actual declarations' bodies use what it names: a
// java.lang.Runnable's run, for actual typealias Runnable =
// java.lang.Runnable, which the expect class doesn't declare.
//
// With visible, the view of a multiplatform fragment (Fragment): an actual
// declaration in a file visible doesn't mark is left out, and its expect
// one put in its place, as in the second view, while the others stand for
// their expect ones, as in the first.
func keepExpects(files []*syntax.File, second, bodies bool, visible []bool) *expects {
	ex := &expects{other: map[syntax.Decl]bool{}, defaults: map[syntax.Expr]bool{}}
	some := false
	for _, f := range files {
		some = some || f != nil && len(f.Expects) > 0
	}
	if !some {
		return ex
	}
	actuals := map[expectKey]syntax.Decl{}
	actualIn := map[expectKey]int{}
	for i, f := range files {
		if f == nil {
			continue
		}
		for _, d := range f.Decls {
			k, _, actual := declKey(f.Package, d)
			if _, dup := actuals[k]; actual && !dup {
				actuals[k] = d
				actualIn[k] = i
			}
		}
	}
	drop := map[syntax.Decl]bool{}
	for _, f := range files {
		if f == nil {
			continue
		}
		var rest []syntax.Decl
		for _, d := range f.Expects {
			k, p, _ := declKey(f.Package, d)
			if a, ok := actuals[k]; ok {
				ex.paired = true
				_, alias := a.(*syntax.TypeAliasDecl)
				alias = alias && !bodies
				second := second
				if visible != nil && !visible[actualIn[k]] {
					second = true
					ex.hidden = true
				}
				switch {
				case alias && second:
					ex.other[a] = true
				case alias:
					drop[a] = true
				case second:
					drop[a] = true
					ex.other[d] = true
				default:
					rest = append(rest, d)
					continue
				}
			}
			i := slices.IndexFunc(f.Decls, func(o syntax.Decl) bool {
				_, q, _ := declKey("", o)
				return q.Line > p.Line || q.Line == p.Line && q.Col > p.Col
			})
			if i < 0 {
				i = len(f.Decls)
			}
			f.Decls = slices.Insert(f.Decls, i, d)
			switch d := d.(type) {
			case *syntax.ClassDecl:
				expectMembers(d)
			case *syntax.PropDecl:
				expectAccessors(d)
			}
		}
		f.Expects = rest
		for _, d := range rest {
			ex.addDefaults(d)
		}
	}
	if len(drop) > 0 {
		for _, f := range files {
			if f == nil {
				continue
			}
			f.Decls = slices.DeleteFunc(f.Decls, func(d syntax.Decl) bool {
				if p, ok := d.(*syntax.PropDecl); ok && p.DelegateOf != nil && drop[p.DelegateOf] {
					return true
				}
				return drop[d]
			})
		}
	}
	return ex
}

// addDefaults adds the default values of the parameters of expect
// declaration d, of its constructors and of its members to ex.defaults.
func (ex *expects) addDefaults(d syntax.Decl) {
	add := func(ps []*syntax.Param) {
		for _, p := range ps {
			if p.Default != nil {
				ex.defaults[p.Default] = true
			}
		}
	}
	switch d := d.(type) {
	case *syntax.FunDecl:
		add(d.Params)
	case *syntax.SecondaryCtor:
		add(d.Params)
	case *syntax.ClassDecl:
		for _, p := range d.CtorParams {
			if p.Default != nil {
				ex.defaults[p.Default] = true
			}
		}
		for _, m := range d.Members {
			ex.addDefaults(m)
		}
	}
}

// expectMembers marks the members of expect class d, its constructors and
// the members of its nested classes expect, as they are without the
// modifier.
func expectMembers(d *syntax.ClassDecl) {
	d.CtorMods.Expect = true
	for _, m := range d.Members {
		switch m := m.(type) {
		case *syntax.FunDecl:
			m.Expect = true
		case *syntax.PropDecl:
			m.Expect = true
			expectAccessors(m)
		case *syntax.SecondaryCtor:
			m.Expect = true
		case *syntax.ClassDecl:
			m.Expect = true
			expectMembers(m)
		}
	}
}

// expectAccessors gives expect extension property d the accessors it
// declares without bodies: an extension property has no field, so the
// checker resolves the types of one with a getter only.
func expectAccessors(d *syntax.PropDecl) {
	if d.Recv == nil || d.Getter != nil {
		return
	}
	d.Getter = &syntax.FunDecl{P: d.P, Name: "get", Property: d.Name, Ret: d.Type}
	if d.Mutable && d.Setter == nil {
		d.Setter = &syntax.FunDecl{P: d.P, Name: "set", Property: d.Name, Params: []*syntax.Param{{P: d.P, Name: "value"}}}
	}
}

// plainView makes files, lowered to the first view with bodies
// (keepExpects), the view of a multiplatform module's sources as one
// module, as FIR has them when stock detekt-cli analyzes all of a
// module's fragments in one source module. There an expect declaration
// and its actual one are both declarations of the module, and for a
// classifier FIR finds the expect one:
//
//   - An actual typealias's expect class is what its name resolves to,
//     everywhere: the view has the expect class in its place.
//   - In an actual class's body, the implicit receiver is the expect
//     class, so a member that the expect class doesn't declare doesn't
//     resolve: the view keeps the actual class, whose members' bodies are
//     checked, but hides its members that aren't actual ones, by a name
//     no reference has (facts.Hidden). Its nested classes and companion
//     object's members still resolve.
//   - A call of an expect function declared at the top level, with an
//     actual one, is ambiguous between the two: those actual functions,
//     which the view has, are check.Options.Ambiguous.
//   - An expect property whose actual one is deprecated with level
//     HIDDEN, as kotlinx.coroutines' Dispatchers.IO extension, is what
//     its reads find: the view has both.
//
// It reports whether the view differs from the first, and the ambiguous
// functions.
func plainView(files []*syntax.File) (bool, map[syntax.Decl]bool) {
	type at struct {
		d    syntax.Decl
		file int
	}
	actuals := map[expectKey]at{}
	for i, f := range files {
		if f == nil {
			continue
		}
		for _, d := range f.Decls {
			if k, _, actual := declKey(f.Package, d); actual {
				if _, dup := actuals[k]; !dup {
					actuals[k] = at{d, i}
				}
			}
		}
	}
	changed := false
	drop := map[syntax.Decl]bool{}
	ambiguous := map[syntax.Decl]bool{}
	for _, f := range files {
		if f == nil {
			continue
		}
		var rest []syntax.Decl
		for _, d := range f.Expects {
			k, p, _ := declKey(f.Package, d)
			a, ok := actuals[k]
			if !ok {
				rest = append(rest, d)
				continue
			}
			switch ad := a.d.(type) {
			case *syntax.TypeAliasDecl:
				drop[ad] = true
				insertDecl(f, d, p)
				if cd, ok := d.(*syntax.ClassDecl); ok {
					expectMembers(cd)
				}
				changed = true
				continue
			case *syntax.ClassDecl:
				if _, ok := d.(*syntax.ClassDecl); ok && hideMembers(ad) {
					changed = true
				}
			case *syntax.FunDecl:
				ambiguous[ad] = true
				changed = true
			case *syntax.PropDecl:
				if pd, ok := d.(*syntax.PropDecl); ok && deprecatedHidden(ad.Annotations) {
					insertDecl(f, pd, p)
					expectAccessors(pd)
					changed = true
					continue
				}
			}
			rest = append(rest, d)
		}
		f.Expects = rest
	}
	if len(drop) > 0 {
		for _, f := range files {
			if f != nil {
				f.Decls = slices.DeleteFunc(f.Decls, func(d syntax.Decl) bool { return drop[d] })
			}
		}
	}
	return changed, ambiguous
}

// deprecatedHidden reports whether annotations as have
// @Deprecated(level = DeprecationLevel.HIDDEN).
func deprecatedHidden(as []syntax.Annotation) bool {
	for _, a := range as {
		if a.Name != "Deprecated" && a.Name != "kotlin.Deprecated" {
			continue
		}
		for i, arg := range a.Args {
			if arg.Name != "level" && (arg.Name != "" || i != 2) {
				continue
			}
			if n := len(arg.Toks); n > 0 && arg.Toks[n-1].Text == "HIDDEN" {
				return true
			}
		}
	}
	return false
}

// hideMembers gives the members of actual class d that aren't actual
// ones a name no reference has (plainView), and reports whether it hid
// any.
func hideMembers(d *syntax.ClassDecl) bool {
	hid := false
	for _, m := range d.Members {
		switch m := m.(type) {
		case *syntax.FunDecl:
			if !m.Actual {
				m.Name += facts.Hidden
				hid = true
			}
		case *syntax.PropDecl:
			if !m.Actual {
				m.Name += facts.Hidden
				hid = true
			}
		}
	}
	return hid
}

// insertDecl inserts d, written at p, among f's declarations in the place
// it is written.
func insertDecl(f *syntax.File, d syntax.Decl, p syntax.Pos) {
	i := slices.IndexFunc(f.Decls, func(o syntax.Decl) bool {
		_, q, _ := declKey("", o)
		return q.Line > p.Line || q.Line == p.Line && q.Col > p.Col
	})
	if i < 0 {
		i = len(f.Decls)
	}
	f.Decls = slices.Insert(f.Decls, i, d)
}
