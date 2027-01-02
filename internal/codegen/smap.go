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
	// first is the line of the class's file that kotlinc gives the state
	// machines of the copy's suspend lambdas, as its regenerated classes
	// have it: the caller's line before the outermost call (see
	// lineBeforeCopy).
	first int
	// seen are the lines the outermost copy mapped, shared by the copies
	// nested in it: as kotlinc's SourceMapCopier, a copy maps a line the
	// same each time it reaches it, also after a nested copy, whose range
	// it doesn't widen. Nil where the code is in no copy (see inLambda).
	seen map[seenLine]int
}

// seenLine is a line of a file that a copy mapped, in the SMAP of a class.
type seenLine struct {
	smap *cf.SMAP
	file cf.SMAPFile
	line int
}

// inLambda returns the map of the method of a lambda in the code m maps:
// its lines are mapped as the code's, but its locals are its own.
func (m *lineMap) inLambda() *lineMap {
	if m == nil {
		return nil
	}
	l := *m
	l.depth, l.seen = 0, nil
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
// inlined lambdas name: those the checker found (see syntax.LocalNames).
func LambdaNames(files []*syntax.File) map[*syntax.Lambda]string {
	names := map[*syntax.Lambda]string{}
	for _, f := range files {
		namer := f.LocalNames
		if namer == nil {
			namer = syntax.NewLocalNamer(f)
		}
		for n, name := range namer.Names() {
			if l, ok := n.(*syntax.Lambda); ok {
				names[l] = name
			}
		}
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

// A copy of an inline function regenerates the classes of its object
// expressions and lambdas whose code its type arguments or inlined
// lambdas change (see nameObjects) from their templates, the classes the
// function's own code creates, as kotlinc's inliner copies them: of the
// function's file, whose lines the template's code keeps, and whose SMAP,
// the template's, maps the lines of the caller's code that it inlines,
// past the template's, to the caller's file.

// template is the class of an object expression or a lambda of an inline
// function that its copies regenerate.
type template struct {
	name string       // the class's name
	file *syntax.File // the function's file
	// direct is set for a class that the function's own code creates,
	// which kotlinc gives an SMAP of the file's lines (see keepSMAP); one
	// that another class's code creates has none, and a copy's SMAP maps
	// the lines up to the template's last.
	direct bool
	last   int // the last line of the class's code
}

// regenSrc is the source of a class that a copy regenerates: its
// template's file, and the caller's, whose code, not in a copy, the
// class's inlined lambdas are.
type regenSrc struct {
	t      template
	caller cf.SMAPFile
}

// regenOf returns the source of the class that the copy being generated
// regenerates for declaration n, an object expression's class or a
// lambda, of its template (see fileState.templates), or nil if it has
// none.
func (g *gen) regenOf(n any) *regenSrc {
	t, ok := g.shared.templates[n]
	if !ok || t.file == nil {
		return nil
	}
	caller := cf.SMAPFile{Name: filepath.Base(g.file.Path), Path: g.cls.Name}
	if g.regen != nil {
		// In a regenerated class's code: the caller's code is still
		// that of the copy's caller.
		caller = g.regen.caller
	}
	return &regenSrc{t: t, caller: caller}
}

// own returns the file of the class's own lines, as its SMAP names it.
func (r *regenSrc) own() cf.SMAPFile {
	return cf.SMAPFile{Name: filepath.Base(r.t.file.Path), Path: r.t.name}
}

// apply makes class c, just created, the regenerated class: of the
// template's file, with its SMAP.
func (r *regenSrc) apply(c *cf.Class) {
	if r == nil {
		return
	}
	f := r.own()
	c.SourceFile = f.Name
	lines := r.t.file.Lines
	if !r.t.direct {
		lines = r.t.last
	}
	c.SMAP = cf.NewSMAP(f.Name, f.Path, lines)
	c.SMAP.Keep = r.t.direct
}

// regenerated reports whether class c is one that a copy regenerates
// (see regenSrc.apply), whose SMAP's own file is the template's.
func regenerated(c *cf.Class) bool {
	return c.SMAP != nil && c.SMAP.Files[0].Path != c.Name
}

// callerLines returns the map of the lines of the caller's code that the
// class inlines, where the copy's caller's code has lines l: mapped
// through the class's SMAP, not for a call and in no copy (no $iv), as
// kotlinc's inliner maps them.
func (r *regenSrc) callerLines(l *lineMap) *lineMap {
	if l == nil {
		return &lineMap{file: r.caller}
	}
	m := *l
	m.call, m.depth, m.seen = 0, 0, nil // the class's code is in no copy
	return &m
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
		if l.seen == nil || p.Line <= 0 || g.cls == nil || g.cls.SourceFile == "" || g.file == nil || g.file.Lines == 0 {
			return g.mapLine(l.file, p.Line, l.call)
		}
		k := seenLine{g.smap(), l.file, p.Line}
		if out, ok := l.seen[k]; ok {
			return out
		}
		out := g.mapLine(l.file, p.Line, l.call)
		if out > 0 {
			l.seen[k] = out
		}
		return out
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

// lineBeforeCopy returns the line that kotlinc's copies of the suspend
// lambdas of a call at p of an inline function give their state machines:
// the last line of the file its codegen marked before the call's, not
// one of code it inlined, or in a suspend function with none, that of the
// function, which it marks on entry.
func (g *gen) lineBeforeCopy(p syntax.Pos) int {
	if l := g.code.LineBefore(g.lineOf(p), g.file.Lines); l > 0 {
		return l
	}
	if g.sm != nil && !g.sm.lambda {
		return g.sm.line
	}
	return 0
}
