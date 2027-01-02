package codegen

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// Lambdas' names.
//
// As kotlinc's InventNamesForLocalFunctions, the methods of lambdas, of
// local functions and of local delegated properties' accessors are
// numbered in scopes: a member function, a property's initializer, the
// class's init blocks and constructors together (_init_), and the body
// of each lambda, inlined or not. A lambda in a function is f$lambda$N,
// and one in a lambda, inlined or not, is named after it: f$lambda$0$N.
// An inlined lambda takes its number where the call passes it, though
// its body is generated where the function invokes it, and its name
// numbers the lambdas in it. A local function takes no number, unless
// its scope has a function of its name already (f$g$2), and its lambdas
// are numbered in the scope around it, after it: f$g$lambda$1. An init
// block's lambdas and local functions are _init_$lambda$0 and _init_$g,
// but name theirs without _init_: lambda$0$0 and g$lambda$1.

// lprefix returns what the lambdas of the code being generated are
// named after.
func (g *gen) lprefix() string {
	if g.lambdaPrefix != "" {
		return g.lambdaPrefix
	}
	return g.prefix
}

// counterKey returns the key of the count that numbers the lambdas of
// the scope being generated.
func (g *gen) counterKey() string {
	if g.counter != "" {
		return g.counter
	}
	return g.cls.Name + "." + g.lprefix()
}

// nextLambdaName returns the name of the scope's next lambda, local
// delegated property's accessor or converting method: prefix$N.
func (g *gen) nextLambdaName() string {
	key := g.counterKey()
	n := g.shared.count[key]
	g.shared.count[key]++
	return g.lprefix() + "$" + strconv.Itoa(n)
}

// initScope reports whether the code being generated is an init
// block's own, not a lambda's or a local function's in it.
func (g *gen) initScope() bool {
	return g.initBlock && g.lambdaPrefix == "" && g.counter == "" && g.prefix == "_init_$lambda"
}

// bodyLambdaPrefix returns what the lambdas in the body of lambda name,
// of the code being generated, are named after: name, without the
// _init_ of an init block's.
func (g *gen) bodyLambdaPrefix(name string) string {
	if g.initScope() {
		return strings.TrimPrefix(name, "_init_$")
	}
	return name
}

// nameInlined gives inlined lambda l its name, where the call passes it,
// once: code generated more than once, the body of a lambda that an
// inline function invokes twice or a finally block, passes it again. A
// lambda of an inline function's body, which each copy has, keeps the
// names of the code around it (see ownInlined).
func (g *gen) nameInlined(l *syntax.Lambda) {
	if _, ok := g.shared.inlineNames[l]; ok || !g.ownInlined(l) {
		return
	}
	if g.shared.inlineNames == nil {
		g.shared.inlineNames = map[*syntax.Lambda]string{}
	}
	g.shared.inlineNames[l] = g.bodyLambdaPrefix(g.nextLambdaName())
}

// ownInlined reports whether inlined lambda l is the code's own, not
// that of a copy of one of the program's inline functions, whose syntax
// tree each copy shares.
func (g *gen) ownInlined(l *syntax.Lambda) bool {
	return g.copyDeclaring(l) == nil
}

// inlinedScope makes inlined lambda l's body, being generated, the scope
// of the lambdas in it, if l has a name, and returns the function that
// ends it.
func (g *gen) inlinedScope(l *syntax.Lambda) func() {
	name, ok := g.shared.inlineNames[l]
	if !ok || !g.ownInlined(l) {
		return func() {}
	}
	lp, counter, scope := g.lambdaPrefix, g.counter, g.lambdaScope
	g.lambdaPrefix, g.counter, g.lambdaScope = name, "", true
	return func() { g.lambdaPrefix, g.counter, g.lambdaScope = lp, counter, scope }
}

// initBlockBody generates init block b's code, whose lambdas number with
// the constructors' (see initScope).
func (g *gen) initBlockBody(b *syntax.InitBlock) {
	g.prefix, g.initBlock = "_init_$lambda", true
	g.block(b.Body, types.UnitType, false)
	g.initBlock = false
}

// initializersScope keeps the names of the lambdas of the code that the
// initializers of a class's properties and its init blocks are generated
// in, which name theirs after the properties, and returns the function
// that names them after it again: a secondary constructor's are
// _init_$lambda$N.
func (g *gen) initializersScope() func() {
	prefix := g.prefix
	return func() { g.prefix, g.initBlock = prefix, false }
}

// nameDefaults names the lambdas of the default values of params, which
// the function's name$default method creates, as kotlinc's: in its
// scope, before those of its body, which is generated first.
func (g *gen) nameDefaults(params []*syntax.Param) {
	for _, p := range params {
		if p.Default == nil {
			continue
		}
		syntax.Inspect(p.Default, func(n any) bool {
			switch x := n.(type) {
			case *syntax.Lambda:
				switch {
				case x.Inline && x.Ref == nil:
					g.nameInlined(x)
				case g.indyCandidate(x):
					if _, ok := g.shared.preNamed[x]; !ok {
						if g.shared.preNamed == nil {
							g.shared.preNamed = map[*syntax.Lambda]string{}
						}
						g.shared.preNamed[x] = g.nextLambdaName()
					}
				}
				return false // the lambdas in it are named after it
			case *syntax.ObjectExpr, *syntax.ClassDecl, *syntax.LocalFun:
				return false
			}
			return true
		})
	}
}

// indyCandidate reports whether lambda x, of the code of a function
// that isn't inline, is created by an invokedynamic call site, whose
// method takes a number (see newLambda).
func (g *gen) indyCandidate(x *syntax.Lambda) bool {
	return x.Class == "" && x.Ref == nil && !x.Suspend && !x.Composable && x.KProp == nil && x.KFun == nil &&
		!varArity(x) && !serialLambda(x) && !samImpls(x) && !g.classLambda(x) && !g.samClassLambda(x) && !indyConflict(x)
}

// nameLambdaRecv names the local of the receiver of inlined lambda l as
// kotlinc's: after the lambda's name (see recvName), whatever its label,
// $iv for each copy it is in.
func (g *gen) nameLambdaRecv(l *syntax.Lambda) {
	name, ok := g.shared.inlineNames[l]
	if !ok {
		if s := g.copyDeclaring(l); s != nil {
			name, ok = g.copyLambdaNames(s.d)[l]
		}
	}
	if !ok || g.noLines > 0 {
		return
	}
	g.code.NameLocal(g.slot(l.Recv), g.ivName(recvName(name)))
}

// recvName returns the name of the local of the receiver of the function
// or lambda that kotlinc's IR names name, as its codegen names it: $this$
// and name, whose characters but letters, digits and _ are written _u and
// their code in hex, $ as _u24 and - as _u2d.
func recvName(name string) string {
	var b strings.Builder
	b.WriteString("$this$")
	for _, r := range name {
		if r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		} else {
			b.WriteString("_u" + strconv.FormatInt(int64(r), 16))
		}
	}
	return b.String()
}

// copyLambdaNames returns the names of the lambdas of inline function d,
// for its copies made before its own code names them, which a later
// function, or another file, declares: in the order of the code, as
// nameInlined gives them. It gives none unless all are inlined lambdas,
// whose names nothing else's numbers change.
func (g *gen) copyLambdaNames(d *syntax.FunDecl) map[*syntax.Lambda]string {
	if names, ok := g.shared.copyNames[d]; ok {
		return names
	}
	if g.shared.copyNames == nil {
		g.shared.copyNames = map[*syntax.FunDecl]map[*syntax.Lambda]string{}
	}
	names := map[*syntax.Lambda]string{}
	count := map[string]int{}
	ok := true
	var visit func(prefix string) func(any) bool
	visit = func(prefix string) func(any) bool {
		return func(n any) bool {
			switch n := n.(type) {
			case *syntax.Lambda:
				if !n.Inline || n.Ref != nil {
					ok = false
					return false
				}
				name := prefix + "$" + strconv.Itoa(count[prefix])
				count[prefix]++
				names[n] = name
				if n.Body != nil {
					syntax.Inspect(n.Body, visit(name))
				}
				return false
			case *syntax.ObjectExpr, *syntax.LocalFun, *syntax.ClassDecl:
				ok = false
				return false
			}
			return ok
		}
	}
	for _, p := range d.Params {
		if p.Default != nil {
			ok = false // named in name$default's scope
		}
	}
	if ok {
		inspectFun(d, visit(funPrefix(d)+"$lambda"))
	}
	if !ok {
		names = nil
	}
	g.shared.copyNames[d] = names
	return names
}
