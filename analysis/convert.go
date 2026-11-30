package analysis

import (
	"strconv"
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/check"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// primitives are the names of kc's built-in kinds of types.
var primitives = func() (out [types.Any + 1]string) {
	for k := range out {
		if n := types.Kind(k).Name(); n != "" {
			out[k] = "kotlin." + n
		}
	}
	out[types.Null] = out[types.Nothing]
	return out
}()

// primitiveSupers are the supertypes of the built-in kinds.
var primitiveSupers = map[types.Kind][]string{
	types.Int:    {"kotlin.Number", "kotlin.Comparable", "java.io.Serializable", "kotlin.Any"},
	types.Long:   {"kotlin.Number", "kotlin.Comparable", "java.io.Serializable", "kotlin.Any"},
	types.Double: {"kotlin.Number", "kotlin.Comparable", "java.io.Serializable", "kotlin.Any"},
	types.Float:  {"kotlin.Number", "kotlin.Comparable", "java.io.Serializable", "kotlin.Any"},
	types.Byte:   {"kotlin.Number", "kotlin.Comparable", "java.io.Serializable", "kotlin.Any"},
	types.Short:  {"kotlin.Number", "kotlin.Comparable", "java.io.Serializable", "kotlin.Any"},
	types.Char:   {"kotlin.Comparable", "java.io.Serializable", "kotlin.Any"},
	types.Bool:   {"kotlin.Comparable", "java.io.Serializable", "kotlin.Any"},
	types.String: {"kotlin.CharSequence", "kotlin.Comparable", "java.io.Serializable", "kotlin.Any"},
	types.Unit:   {"kotlin.Any"},
}

// kotlinNames are the Kotlin classes that Java classes are, where kc
// doesn't map them itself.
var kotlinNames = map[string]string{
	"java.lang.Object":                "kotlin.Any",
	"java.lang.Enum":                  "kotlin.Enum",
	"java.lang.Comparable":            "kotlin.Comparable",
	"java.lang.CharSequence":          "kotlin.CharSequence",
	"java.lang.Number":                "kotlin.Number",
	"java.lang.Throwable":             "kotlin.Throwable",
	"java.lang.annotation.Annotation": "kotlin.Annotation",
	"java.lang.Cloneable":             "kotlin.Cloneable",
}

// classFQ returns the fully qualified name of class c: its Kotlin class
// id or JVM binary name, dotted, as Kotlin names the Java classes it maps
// to its own.
func classFQ(c *types.ClassSym) string {
	if c == nil {
		return ""
	}
	if id, ok := companionClassID(c.Name); ok {
		return strings.ReplaceAll(id, "/", ".")
	}
	c.Ensure()
	if c.KotlinName != "" {
		return strings.ReplaceAll(c.KotlinName, "/", ".")
	}
	n := javaFQ(c)
	if k, ok := kotlinNames[n]; ok {
		return k
	}
	return n
}

// classID returns the Kotlin class id of class c, as Type.ClassID: its
// own, or a Java class's, with the Java classes Kotlin maps named by
// Kotlin's.
func classID(c *types.ClassSym) string {
	if c == nil {
		return ""
	}
	if id, ok := companionClassID(c.Name); ok {
		return id
	}
	c.Ensure()
	if c.KotlinName != "" {
		return c.KotlinName
	}
	if k, ok := kotlinNames[javaFQ(c)]; ok {
		i := strings.LastIndexByte(k, '.')
		return k[:i] + "/" + k[i+1:]
	}
	i := strings.LastIndexByte(c.Name, '/')
	return c.Name[:i+1] + strings.ReplaceAll(c.Name[i+1:], "$", ".")
}

// builtinCompanionTypes are the built-in types whose companion objects
// are JVM classes of kotlin.jvm.internal: Int.Companion is
// IntCompanionObject.
var builtinCompanionTypes = map[string]bool{
	"Int": true, "Long": true, "Short": true, "Byte": true, "Char": true,
	"Float": true, "Double": true, "Boolean": true, "String": true, "Enum": true,
}

// companionClassID returns the Kotlin class id of the companion object
// whose JVM class is the internal name, kotlin/Int.Companion for
// kotlin/jvm/internal/IntCompanionObject, as the checker resolves
// Int.Companion and Int.MAX_VALUE's receiver.
func companionClassID(name string) (string, bool) {
	t, ok := strings.CutPrefix(name, "kotlin/jvm/internal/")
	if !ok {
		return "", false
	}
	t, ok = strings.CutSuffix(t, "CompanionObject")
	if !ok || !builtinCompanionTypes[t] {
		return "", false
	}
	return "kotlin/" + t + ".Companion", true
}

// fqClassID returns the class id of a top-level class named by the
// dotted fully qualified name fq, kotlin.Int.
func fqClassID(fq string) string {
	i := strings.LastIndexByte(fq, '.')
	if i < 0 {
		return fq
	}
	return strings.ReplaceAll(fq[:i], ".", "/") + "/" + fq[i+1:]
}

// binaryToDotted turns a JVM binary name, a/b/C$D, into a/b/C/D's dotted
// form. It is shared: building a Replacer costs more than using one.
var binaryToDotted = strings.NewReplacer("/", ".", "$", ".")

// javaFQ returns the JVM binary name of c, dotted.
func javaFQ(c *types.ClassSym) string {
	return binaryToDotted.Replace(c.Name)
}

// facadePackage returns the dotted package of a facade class's internal
// name, a/b/FooKt.
func facadePackage(facade string) string {
	i := strings.LastIndexByte(facade, '/')
	if i < 0 {
		return ""
	}
	return strings.ReplaceAll(facade[:i], "/", ".")
}

// kotlinPackage returns the Kotlin package of a top-level declaration of
// a facade: pkg if it is set, as the metadata of a facade with a
// @JvmPackageName gives it, or else the facade's package.
func kotlinPackage(pkg, facade string) string {
	if pkg != "" {
		return pkg
	}
	return facadePackage(facade)
}

func qualify(pkg, name string) string {
	if pkg == "" {
		return name
	}
	return pkg + "." + name
}

// funFQ returns a function's fully qualified name: its class's name and
// its own for a member, its package's and its own for a top-level one,
// and its class's and <init> for a constructor.
func funFQ(f *types.FunSym) string {
	switch {
	case f == nil:
		return ""
	case f.Owner != nil:
		return classFQ(f.Owner) + "." + f.Name
	case f.Facade != "":
		return qualify(kotlinPackage(f.Pkg, f.Facade), f.Name)
	}
	return f.Name
}

// varFQ returns the fully qualified name of a property; "" for a local
// or a parameter.
func varFQ(v *types.VarSym) string {
	switch v.Kind {
	case types.Global:
		return qualify(kotlinPackage(v.Pkg, v.Facade), v.Name)
	case types.Prop, types.Static:
		if v.Owner != nil {
			return classFQ(v.Owner) + "." + v.Name
		}
	}
	return ""
}

// supertypes returns the fully qualified names of c's supertypes, c
// excluded, with the Java classes of Kotlin's mapped types.
func supertypes(c *types.ClassSym) []string {
	var out []string
	seen := map[string]bool{}
	add := func(n string) {
		if n != "" && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	c.Supertypes(func(s *types.ClassSym) bool {
		if s != c {
			add(classFQ(s))
			// Java's name too, as rules match either.
			if j := javaFQ(s); s.KotlinName == "" && j != "java.lang.Object" {
				add(j)
			}
		}
		if s.Java != nil {
			add(javaFQ(s.Java))
		}
		for _, t := range s.Supers {
			if t.K == types.Class && t.C != c {
				add(classFQ(t.C))
			}
		}
		return true
	})
	if c.KotlinName != "kotlin/Any" {
		add("kotlin.Any")
	}
	return out
}

// converter converts kc's types, resolving declarations through decl.
// The types it returns are interned in types: shared, and never to be
// changed.
type converter struct {
	decl func(any) *ElementID
	// supers caches classes' supertypes.
	supers map[*types.ClassSym][]string
	types  *typeTable
	// names caches classes' names, class ids and SAM-ness.
	names map[*types.ClassSym]className
}

type className struct {
	fq, id string
	sam    bool
}

func (cv *converter) nameOf(c *types.ClassSym) className {
	if n, ok := cv.names[c]; ok {
		return n
	}
	// A library class's names and flags are read from its class file
	// when it is loaded, which analysis/ka's models, built alongside the
	// facts, may do meanwhile: Ensure orders that load before these reads.
	c.Ensure()
	n := className{fq: classFQ(c), id: classID(c), sam: c.Fun || (kotlinNames[javaFQ(c)] == "" && check.JavaSAM(c))}
	if cv.names == nil {
		cv.names = map[*types.ClassSym]className{}
	}
	cv.names[c] = n
	return n
}

func (cv *converter) supertypesOf(c *types.ClassSym) []string {
	if s, ok := cv.supers[c]; ok {
		return s
	}
	s := supertypes(c)
	cv.supers[c] = s
	return s
}

// typ converts t; nil for an invalid type or one only checking sees.
func (cv *converter) typ(t types.Type) *Type {
	if t.K == types.Invalid || t.K == types.TypeVar {
		return nil
	}
	return cv.value(t, 0, "")
}

// star is a star projection's type argument.
var star = Type{Name: "*", Projection: "*"}

func (cv *converter) value(t types.Type, depth int, projection string) *Type {
	out := Type{Projection: projection}
	var args []*Type
	switch t.K {
	case types.Class:
		c := t.C
		n := cv.nameOf(c)
		out.Name, out.ClassID, out.SAM = n.fq, n.id, n.sam
		out.Suspend = c.Suspend
		out.Receiver = t.E
		if c.Anonymous && cv.decl != nil {
			out.ParameterOwner = cv.decl(c.Decl)
		}
		if depth == 0 {
			out.Supertypes = cv.supertypesOf(c)
		}
		if t.IsFunc() {
			out.Name = functionName(t)
			out.ClassID = fqClassID(out.Name)
		}
		if t.A != nil && depth < 8 {
			for _, a := range t.A.List {
				if a.V == types.Star {
					args = append(args, cv.types.make(star, nil))
				} else {
					args = append(args, cv.value(a.T, depth+1, a.V.String()))
				}
			}
		}
	case types.Range:
		switch t.RangeElem().K {
		case types.Long:
			out.Name = "kotlin.ranges.LongRange"
		case types.Char:
			out.Name = "kotlin.ranges.CharRange"
		default:
			out.Name = "kotlin.ranges.IntRange"
		}
		out.ClassID = fqClassID(out.Name)
	case types.TypeParam, types.TypeVar:
		p := t.Param()
		out.Name = p.Name
		out.Parameter = true
		if cv.decl != nil {
			switch o := p.Owner.(type) {
			case *types.ClassSym:
				out.ParameterOwner = cv.decl(o.Decl)
			case *types.FunSym:
				out.ParameterOwner = cv.decl(o.Decl)
			}
		}
	default:
		if int(t.K) < len(primitives) {
			out.Name = primitives[t.K]
			if out.Name != "" {
				out.ClassID = fqClassID(out.Name)
			}
		}
		if depth == 0 {
			out.Supertypes = primitiveSupers[t.K]
		}
	}
	switch {
	case t.K == types.Null:
		out.Nullable, out.MarkedNullable = true, true
	case t.P:
		out.Nullable, out.Platform = true, true
	case t.N:
		out.Nullable, out.MarkedNullable = true, true
	case types.MayBeNull(t):
		// T, whose bound is nullable, holds null as Kotlin's
		// TypeUtils.isNullableType says.
		out.Nullable = true
	}
	return cv.types.make(out, args)
}

// functionName returns the name of a function type's interface as
// Kotlin names it, by its number of parameters, the receiver's included:
// kotlin.Function1, or kotlin.coroutines.SuspendFunction1 for a suspend
// one. On the JVM a suspend one is a Function of one more.
func functionName(t types.Type) string {
	n := strconv.Itoa(len(t.A.List) - 1)
	if t.C.Suspend {
		return "kotlin.coroutines.SuspendFunction" + n
	}
	return "kotlin.Function" + n
}
