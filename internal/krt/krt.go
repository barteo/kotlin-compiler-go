// Package krt is kc's Java runtime library: the part of the JDK's class
// library that programs run by kc run can use, in place of a JDK.
//
// Its API is declared in Java source under java/, which tools/krtgen
// writes from the classes classes.txt lists. Classes builds class files
// of those declarations, without code: every method that isn't abstract
// is native, and internal/vm implements it in Go. kc compiles a program
// for kc run against these class files, so that it can use only what
// the runtime implements, and the interpreter loads them.
package krt

import (
	"embed"
	"fmt"
	"io/fs"
	"strings"
	"sync"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/javasrc"
)

//go:generate go run ../../tools/krtgen

//go:embed java
var sources embed.FS

// Classes returns the runtime library's class files, by internal name.
// The map is shared and must not be modified.
func Classes() (map[string][]byte, error) { return classes() }

var classes = sync.OnceValues(build)

func build() (map[string][]byte, error) {
	var files []*javasrc.File
	err := fs.WalkDir(sources, "java", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".java") {
			return err
		}
		src, err := sources.ReadFile(path)
		if err != nil {
			return err
		}
		f, err := javasrc.Parse(path, string(src))
		if err != nil {
			return fmt.Errorf("krt: %w", err)
		}
		files = append(files, f)
		return nil
	})
	if err != nil {
		return nil, err
	}
	set := javasrc.NewSet(files)
	set.Outside = none{}
	out := make(map[string][]byte, len(set.Names()))
	for _, name := range set.Names() {
		if strings.HasSuffix(name, "package-info") {
			continue
		}
		info, err := set.Info(name)
		if err != nil {
			return nil, fmt.Errorf("krt: %s: %w", name, err)
		}
		out[name] = classFile(set, info)
	}
	return out, nil
}

// none is the classes outside the library: there are none.
type none struct{}

func (none) Has(string) bool                       { return false }
func (none) Supers(string) ([]string, bool)        { return nil, false }
func (none) Constant(string, string) (any, string) { return nil, "" }

// classFile writes the class file of a declared class.
func classFile(set *javasrc.Set, info *cf.Info) []byte {
	super := info.Super
	if info.Name == "java/lang/Object" {
		super = ""
	} else if super == "" {
		super = "java/lang/Object"
	}
	access := info.Access
	if access&cf.AccInterface == 0 {
		access |= cf.AccSuper
	}
	c := cf.NewClass(access&^(cf.AccPrivate|cf.AccProtected|cf.AccStatic), info.Name, super)
	c.Interfaces = info.Interfaces
	c.Signature = info.Sig
	c.SourceFile = sourceFile(info.Name)
	c.Nested = func(name string) (cf.InnerClassEntry, bool) {
		if !set.Has(name) {
			return cf.InnerClassEntry{}, false
		}
		in, err := set.Info(name)
		if err != nil || in.Inner == nil {
			return cf.InnerClassEntry{}, false
		}
		return cf.InnerClassEntry{Inner: name, Outer: in.Inner.Outer, Simple: name[strings.LastIndexByte(name, '$')+1:], Access: in.Inner.Access}, true
	}
	if e, ok := c.Nested(info.Name); ok {
		c.InnerClasses = append(c.InnerClasses, e)
	}
	for _, n := range set.Names() {
		if rest, ok := strings.CutPrefix(n, info.Name+"$"); ok && !strings.Contains(rest, "$") {
			if e, ok := c.Nested(n); ok {
				c.InnerClasses = append(c.InnerClasses, e)
			}
		}
	}
	for _, f := range info.Fields {
		if f.Constant != nil {
			var v uint16
			switch x := f.Constant.(type) {
			case int32:
				v = c.Int(x)
			case int64:
				v = c.Long(x)
			case float32:
				v = c.Float(x)
			case float64:
				v = c.Double(x)
			case string:
				v = c.String(x)
			}
			c.AddConstField(f.Access, f.Name, f.Desc, v)
		} else {
			c.AddField(f.Access, f.Name, f.Desc)
		}
		if f.Sig != "" {
			c.LastField().SetSignature(f.Sig)
		}
	}
	for _, m := range info.Methods {
		access := m.Access
		if access&cf.AccAbstract == 0 {
			access |= cf.AccNative
		}
		c.AddAbstractMethod(access, m.Name, m.Desc)
		if m.Sig != "" {
			c.LastMethod().SetSignature(m.Sig)
		}
	}
	return c.Bytes()
}

func sourceFile(name string) string {
	name = name[strings.LastIndexByte(name, '/')+1:]
	if i := strings.IndexByte(name, '$'); i >= 0 {
		name = name[:i]
	}
	return name + ".java"
}
