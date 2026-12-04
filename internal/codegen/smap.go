package codegen

import (
	"path/filepath"
	"strings"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
)

// Inlined code's debug information, as kotlinc writes it: the lines of a
// copy of an inline function are mapped to lines past the end of the
// class's source file, which the class's SMAP (its SourceDebugExtension)
// maps back to the function's file and to the line of the call; the copy
// has a local $i$f$name and each inlined lambda one $i$a$-name-..., both
// 0, over their code, which debuggers read to show inlined frames; and the
// copy's locals have names that end with $iv.

// lineMap maps the lines of the copy of an inline function.
type lineMap struct {
	file cf.SMAPFile // the function's file
	call int         // the line of the outermost call in the class's file
	// depth is the number of copies the code is in: its locals' names
	// end with as many $iv.
	depth int
}

// inLambda returns the map of the method of a lambda in the code m maps:
// its lines are mapped as the code's, but its locals are its own.
func (m *lineMap) inLambda() *lineMap {
	if m == nil {
		return nil
	}
	l := *m
	l.depth = 0
	return &l
}

// InlineFiles returns the files of the program's top-level and member
// functions and accessors, by declaration.
func InlineFiles(files []*syntax.File) map[*syntax.FunDecl]*syntax.File {
	m := map[*syntax.FunDecl]*syntax.File{}
	var decls func(f *syntax.File, ds []syntax.Decl)
	decls = func(f *syntax.File, ds []syntax.Decl) {
		for _, d := range ds {
			switch d := d.(type) {
			case *syntax.FunDecl:
				m[d] = f
			case *syntax.PropDecl:
				if d.Getter != nil {
					m[d.Getter] = f
				}
				if d.Setter != nil {
					m[d.Setter] = f
				}
			case *syntax.ClassDecl:
				decls(f, d.Members)
				for _, e := range d.Entries {
					if e.Body != nil {
						decls(f, e.Body.Members)
					}
				}
			}
		}
	}
	for _, f := range files {
		decls(f, f.Decls)
	}
	return m
}

// LambdaNames returns the names kotlinc would give the classes of the
// program's lambdas and callable references, which the markers of
// inlined lambdas name: in the code of a function, property or local
// variable, its class's name (or the one of the code around it) and
// $name, and then $n, numbered in the order they are written among
// those of the same code. A lambda's own code is the code around those in
// it. The code of a class's constructors and init blocks is the class's.
func LambdaNames(files []*syntax.File) map[*syntax.Lambda]string {
	names := map[*syntax.Lambda]string{}
	counts := map[string]int{}
	var decls func(owner string, ds []syntax.Decl)
	var fun func(prefix string, d *syntax.FunDecl)
	var walk func(node any, prefix string)
	walk = func(node any, prefix string) {
		if node == nil {
			return
		}
		syntax.Inspect(node, func(n any) bool {
			switch n := n.(type) {
			case *syntax.VarStmt:
				p := prefix
				if !n.Unnamed && n.Name != "" {
					p += "$" + n.Name
				}
				if n.Init != nil {
					walk(n.Init, p)
				}
				if n.Delegate != nil {
					walk(n.Delegate, p)
				}
				return false
			case *syntax.LocalFun:
				fun(prefix+"$"+n.Decl.Name, n.Decl)
				return false
			case *syntax.LocalClass:
				if n.Decl.Sym != nil {
					decls(n.Decl.Sym.Name, n.Decl.Members)
				}
				return false
			case *syntax.ObjectExpr:
				counts[prefix]++
				if n.Decl.Sym != nil {
					decls(n.Decl.Sym.Name, n.Decl.Members)
				}
				return false
			case *syntax.Lambda:
				counts[prefix]++
				name := prefix + "$" + itoa(counts[prefix])
				names[n] = name
				if n.Ref != nil {
					if n.Ref.X != nil {
						walk(n.Ref.X, prefix)
					}
					if n.Ref.BoundExpr != nil {
						walk(n.Ref.BoundExpr, prefix)
					}
				}
				if n.Body != nil {
					walk(n.Body, name)
				}
				return false
			}
			return true
		})
	}
	fun = func(prefix string, d *syntax.FunDecl) {
		if d == nil {
			return
		}
		if d.Continuation != "" {
			counts[prefix]++ // a suspend function's continuation class
		}
		for _, p := range d.Params {
			if p.Default != nil {
				walk(p.Default, prefix)
			}
		}
		if d.Body != nil {
			walk(d.Body, prefix)
		}
		if d.ExprBody != nil {
			walk(d.ExprBody, prefix)
		}
	}
	decls = func(owner string, ds []syntax.Decl) {
		for _, d := range ds {
			switch d := d.(type) {
			case *syntax.FunDecl:
				fun(owner+"$"+d.Name, d)
			case *syntax.PropDecl:
				name := d.Name
				if d.DelegateOf != nil {
					name = d.DelegateOf.Name
				}
				p := owner + "$" + name
				if d.Init != nil {
					walk(d.Init, p)
				}
				fun(p, d.Getter)
				fun(p, d.Setter)
			case *syntax.InitBlock:
				walk(d.Body, owner)
			case *syntax.SecondaryCtor:
				if d.Delegation != nil {
					walk(d.Delegation, owner)
				}
				if d.Body != nil {
					walk(d.Body, owner)
				}
			case *syntax.ClassDecl:
				if d.Sym == nil {
					continue
				}
				decls(d.Sym.Name, d.Members)
				for _, e := range d.Entries {
					if e.Call != nil {
						walk(e.Call, d.Sym.Name)
					}
					if e.Body != nil && e.Body.Sym != nil {
						decls(e.Body.Sym.Name, e.Body.Members)
					}
				}
			}
		}
	}
	for _, f := range files {
		decls(f.Class(), f.Decls)
	}
	return names
}

// smap returns the SMAP of the class being generated.
func (g *gen) smap() *cf.SMAP {
	c := g.cls
	if c.SMAP == nil {
		c.SMAP = cf.NewSMAP(c.SourceFile, c.Name, g.file.Lines)
	}
	return c.SMAP
}

// mapLine returns the class's line for line of file f, copied for the
// call on line call of the class's file.
func (g *gen) mapLine(f cf.SMAPFile, line, call int) int {
	if line <= 0 || g.cls == nil || g.cls.SourceFile == "" || g.file == nil || g.file.Lines == 0 {
		return 0
	}
	return g.smap().Map(f, line, call)
}

// lineOf returns the class's line for a position of the code being
// generated: its own, or in the copy of an inline function, the mapped
// one.
func (g *gen) lineOf(p syntax.Pos) int {
	if l := g.lines; l != nil {
		return g.mapLine(l.file, p.Line, l.call)
	}
	return p.Line
}

// callLine returns the line of the class's file of a call at p: in the
// copy of an inline function, that of the copy's outermost call.
func (g *gen) callLine(p syntax.Pos) int {
	if g.lines != nil {
		return g.lines.call
	}
	if g.libLine > 0 {
		return g.libLine
	}
	return p.Line
}

// inlineFile returns the source of the program's inline function d, as
// the SMAP names it: its file, and the class of its code.
func (g *gen) inlineFile(d *syntax.FunDecl) (cf.SMAPFile, bool) {
	f := g.shared.opts.Inlines[d]
	if f == nil || d.Sym == nil {
		return cf.SMAPFile{}, false
	}
	path := f.Class()
	if o := d.Sym.Owner; o != nil {
		path = o.Name
	}
	return cf.SMAPFile{Name: filepath.Base(f.Path), Path: path}, true
}

// ivName returns the name of a local of the code being generated: in the
// copy of an inline function, with $iv for each copy it is in.
func (g *gen) ivName(name string) string {
	if g.lines == nil {
		return name
	}
	return name + strings.Repeat("$iv", g.lines.depth)
}

// markLocal stores 0 in a new local named name, as kotlinc marks the code of
// an inlined function or lambda, and returns the function that ends its
// range.
func (g *gen) markLocal(name string) func() {
	c := g.code
	if !c.Reachable() {
		return func() {}
	}
	scope := c.Scope()
	k := c.AllocLocal("I")
	c.Iconst(0)
	c.Local(cf.ISTORE, k)
	c.NameLocal(k, name)
	return func() { c.EndScope(scope) }
}

// lambdaMarker marks the code of a lambda that a copy of inline function
// fn inlines, after its parameters, as kotlinc does: $i$a$-fn- and the
// simple name kotlinc would give the lambda's class (see LambdaNames),
// which each copy of the lambda shares. If the lambda's code starts on
// the line before it, a line of kotlinc's fake.kt comes first, for a
// debugger to step into it.
func (g *gen) lambdaMarker(fn string, l *syntax.Lambda) func() {
	c := g.code
	if !c.Reachable() || g.noLines > 0 {
		return func() {}
	}
	first := l.P
	if l.Body != nil && len(l.Body.Stmts) > 0 {
		first = syntax.StmtPos(l.Body.Stmts[0])
	}
	if line := g.lineOf(first); line > 0 && line == c.LastLine() {
		// For the call of the copy the lambda is written in, if any.
		call := 0
		if g.lines != nil {
			call = g.lines.call
		}
		c.Line(g.mapLine(cf.SMAPFile{Name: cf.FakeFile, Path: cf.FakePath}, 1, call))
	}
	name, ok := g.shared.opts.Lambdas[l]
	if !ok {
		// Not the program's: named as the method's n-th inlined lambda.
		if g.shared.marks == nil {
			g.shared.marks = map[*cf.Code]map[*syntax.Lambda]int{}
		}
		ls := g.shared.marks[c]
		if ls == nil {
			ls = map[*syntax.Lambda]int{}
			g.shared.marks[c] = ls
		}
		n, ok := ls[l]
		if !ok {
			n = len(ls) + 1
			ls[l] = n
		}
		name = g.cls.Name
		if m := c.Name(); m != "<init>" && m != "<clinit>" {
			name += "$" + m
		}
		name += "$" + itoa(n)
	}
	// A lambda written in the copy of an inline function has its name
	// there, with $iv for each copy it is in.
	return g.markLocal("$i$a$-" + fn + "-" + g.ivName(name[strings.LastIndexByte(name, '/')+1:]))
}
