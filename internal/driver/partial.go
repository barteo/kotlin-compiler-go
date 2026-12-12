package driver

import (
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
)

// A compile of some files of a module (hooks.only) checks the bodies of
// those files only and generates their classes: the other files are
// declared, and what code generation reads of them is worked out as a
// whole compile would (check.Options.ForCodegen), but a call of one of
// their inline functions copies its checked body, which they don't have.
// So the files to compile are closed over the inline functions they call
// (inlineClosure): then their classes are a whole compile's.

// inlineDecls are the inline functions and properties a module declares.
type inlineDecls struct {
	// byName are the files, by index, that declare an inline function or
	// property of each name.
	byName map[string][]int
	// operators are the files that declare an inline operator, which a
	// call needn't name (a + b, x(), for (e in c), by d).
	operators []int
}

// moduleInlines returns the inline declarations of files.
func moduleInlines(files []*syntax.File) *inlineDecls {
	m := &inlineDecls{byName: map[string][]int{}}
	for i, f := range files {
		names := map[string]bool{}
		operator := false
		var decls func(ds []syntax.Decl)
		decls = func(ds []syntax.Decl) {
			for _, d := range ds {
				switch d := d.(type) {
				case *syntax.FunDecl:
					if d.Inline {
						names[d.Name] = true
						operator = operator || d.Operator
					}
				case *syntax.PropDecl:
					if d.Inline || d.InlineGetter || d.InlineSetter {
						names[d.Name] = true
					}
				case *syntax.ClassDecl:
					decls(d.Members)
				}
			}
		}
		decls(f.Decls)
		for name := range names {
			m.byName[name] = append(m.byName[name], i)
		}
		if operator {
			m.operators = append(m.operators, i)
		}
	}
	return m
}

// inlineClosure returns the files to compile for the files set names, by
// index: those, the files that declare the inline functions they may
// call, by name or as operators, and so on, and all the parts of a
// multi-file class one of whose parts is compiled. idents returns the
// identifiers of a file's text.
func inlineClosure(files []*syntax.File, set map[int]bool, idents func(i int) map[string]bool) map[int]bool {
	m := moduleInlines(files)
	parts := map[string][]int{} // the parts of each multi-file class, by facade
	for i, f := range files {
		if f.Part != "" {
			parts[f.Facade] = append(parts[f.Facade], i)
		}
	}
	out := map[int]bool{}
	var work []int
	add := func(i int) {
		if !out[i] {
			out[i] = true
			work = append(work, i)
		}
	}
	for i := range set {
		add(i)
	}
	if len(m.byName) > 0 && len(set) > 0 {
		for _, i := range m.operators {
			add(i)
		}
	}
	for len(work) > 0 {
		i := work[len(work)-1]
		work = work[:len(work)-1]
		if f := files[i]; f.Part != "" {
			for _, j := range parts[f.Facade] {
				add(j)
			}
		}
		if len(m.byName) == 0 {
			continue
		}
		for name := range idents(i) {
			for _, j := range m.byName[name] {
				add(j)
			}
		}
	}
	return out
}

// identifiers returns the identifiers of a Kotlin text: its words that
// could be names, in comments and strings too, as names in backticks.
func identifiers(src string) map[string]bool {
	ids := map[string]bool{}
	isStart := func(c byte) bool { return c == '_' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || c >= 0x80 }
	isPart := func(c byte) bool { return isStart(c) || '0' <= c && c <= '9' }
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == '`':
			j := i + 1
			for j < len(src) && src[j] != '`' && src[j] != '\n' {
				j++
			}
			ids[src[i+1:j]] = true
			i = j + 1
		case isStart(c):
			j := i + 1
			for j < len(src) && isPart(src[j]) {
				j++
			}
			ids[src[i:j]] = true
			i = j
		case '0' <= c && c <= '9':
			j := i + 1
			for j < len(src) && isPart(src[j]) {
				j++
			}
			i = j
		default:
			i++
		}
	}
	return ids
}

// checkedInlines returns the inline functions and accessors of the files
// only names, for codegen.Options.Checked.
func checkedInlines(files []*syntax.File, only map[*syntax.File]bool) map[*syntax.FunDecl]bool {
	m := map[*syntax.FunDecl]bool{}
	var decls func(ds []syntax.Decl)
	decls = func(ds []syntax.Decl) {
		for _, d := range ds {
			switch d := d.(type) {
			case *syntax.FunDecl:
				m[d] = true
			case *syntax.PropDecl:
				if d.Getter != nil {
					m[d.Getter] = true
				}
				if d.Setter != nil {
					m[d.Setter] = true
				}
			case *syntax.ClassDecl:
				decls(d.Members)
			}
		}
	}
	for _, f := range files {
		if only[f] {
			decls(f.Decls)
		}
	}
	return m
}
