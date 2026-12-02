// Package krt is kc's Java runtime library: the part of the JDK's class
// library that programs run by kc run can use, in place of a JDK.
//
// Its API is declared in Java source under java/ and javax/, which tools/krtgen
// writes from the classes classes.txt lists. Build makes class files of
// those declarations, without code: every method that isn't abstract is
// native, and internal/vm implements it in Go. tools/krtarchive stores
// them in classes.bin, which Classes reads, so that kc doesn't parse the
// declarations each time it starts. kc compiles a program
// for kc run against these class files, so that it can use only what
// the runtime implements, and the interpreter loads them.
package krt

import (
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"sync"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/javasrc"
)

//go:generate go run ../../tools/krtgen -root .
//go:generate go run ../../tools/krtarchive -root .

// archive is the class files Build makes of the declarations, which
// tools/krtarchive writes: see Archive.
//
//go:embed classes.bin
var archive []byte

// Classes returns the runtime library's class files, by internal name.
// The map is shared and must not be modified, nor the class files.
func Classes() (map[string][]byte, error) { return classes() }

var classes = sync.OnceValues(func() (map[string][]byte, error) { return ReadArchive(archive) })

// Archive encodes class files as classes.bin holds them: a uvarint
// count, then for each class in name order its name and its bytes, each
// a uvarint length and the bytes.
func Archive(classes map[string][]byte) []byte {
	names := make([]string, 0, len(classes))
	for n := range classes {
		names = append(names, n)
	}
	slices.Sort(names)
	b := binary.AppendUvarint(nil, uint64(len(names)))
	for _, n := range names {
		b = binary.AppendUvarint(b, uint64(len(n)))
		b = append(b, n...)
		b = binary.AppendUvarint(b, uint64(len(classes[n])))
		b = append(b, classes[n]...)
	}
	return b
}

// ReadArchive decodes what Archive encodes. The class files share b's
// memory.
func ReadArchive(b []byte) (map[string][]byte, error) {
	bad := errors.New("krt: corrupt class archive")
	next := func() ([]byte, bool) {
		n, k := binary.Uvarint(b)
		if k <= 0 || uint64(len(b)-k) < n {
			return nil, false
		}
		v := b[k : k+int(n) : k+int(n)]
		b = b[k+int(n):]
		return v, true
	}
	count, k := binary.Uvarint(b)
	if k <= 0 {
		return nil, bad
	}
	b = b[k:]
	out := make(map[string][]byte, count)
	for range count {
		name, ok := next()
		if !ok {
			return nil, bad
		}
		data, ok := next()
		if !ok {
			return nil, bad
		}
		out[string(name)] = data
	}
	if len(b) != 0 {
		return nil, bad
	}
	return out, nil
}

// Build makes the class files of the declarations in fsys, the runtime
// library's directory, where krtgen writes each class's as
// <package path>/<class>.java (java/..., javax/...): what classes.bin
// holds.
func Build(fsys fs.FS) (map[string][]byte, error) {
	var files []*javasrc.File
	err := fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".java") {
			return err
		}
		src, err := fs.ReadFile(fsys, path)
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
	if info.Retention != "" {
		c.Annotate(cf.Annotation{Type: "Ljava/lang/annotation/Retention;", Values: []cf.ElementPair{{Name: "value",
			Value: cf.ElementValue{Tag: 'e', Enum: [2]string{"Ljava/lang/annotation/RetentionPolicy;", info.Retention}}}}}, true)
	}
	if len(info.JavaTargets) > 0 {
		ts := make([]cf.ElementValue, len(info.JavaTargets))
		for i, t := range info.JavaTargets {
			ts[i] = cf.ElementValue{Tag: 'e', Enum: [2]string{"Ljava/lang/annotation/ElementType;", t}}
		}
		c.Annotate(cf.Annotation{Type: "Ljava/lang/annotation/Target;", Values: []cf.ElementPair{{Name: "value", Value: cf.ElementValue{Tag: '[', Elems: ts}}}}, true)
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
		if m.Default != nil && m.Default.Tag != 0 {
			c.LastMethod().SetDefault(*m.Default)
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
