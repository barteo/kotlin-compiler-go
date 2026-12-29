package check

import (
	"strconv"
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// platformMapped maps the Java classes that kotlinc maps to Kotlin ones,
// as its JavaToKotlinClassMap, to those: Kotlin code should use the
// Kotlin class, and kotlinc warns where it names the Java one
// (PLATFORM_CLASS_MAPPED_TO_KOTLIN).
var platformMapped = map[string]string{
	"java/lang/Object":                "kotlin.Any",
	"java/lang/String":                "kotlin.String",
	"java/lang/CharSequence":          "kotlin.CharSequence",
	"java/lang/Throwable":             "kotlin.Throwable",
	"java/lang/Cloneable":             "kotlin.Cloneable",
	"java/lang/Number":                "kotlin.Number",
	"java/lang/Comparable":            "kotlin.Comparable",
	"java/lang/Enum":                  "kotlin.Enum",
	"java/lang/annotation/Annotation": "kotlin.Annotation",
	"java/lang/Iterable":              "kotlin.collections.Iterable",
	"java/util/Iterator":              "kotlin.collections.Iterator",
	"java/util/Collection":            "kotlin.collections.Collection",
	"java/util/List":                  "kotlin.collections.List",
	"java/util/Set":                   "kotlin.collections.Set",
	"java/util/ListIterator":          "kotlin.collections.ListIterator",
	"java/util/Map":                   "kotlin.collections.Map",
	"java/util/Map$Entry":             "kotlin.collections.Map.Entry",
	"java/lang/Integer":               "kotlin.Int",
	"java/lang/Long":                  "kotlin.Long",
	"java/lang/Short":                 "kotlin.Short",
	"java/lang/Byte":                  "kotlin.Byte",
	"java/lang/Character":             "kotlin.Char",
	"java/lang/Boolean":               "kotlin.Boolean",
	"java/lang/Float":                 "kotlin.Float",
	"java/lang/Double":                "kotlin.Double",
}

// platformKotlin returns the Kotlin class that stands for Java class
// name, if kotlinc warns where code names the Java one: one of
// platformMapped, or one of the classes kotlin.jvm.functions.FunctionN,
// which are kotlin.FunctionN, kept out of platformMapped as kc's function
// types are those classes.
func platformKotlin(name string) (string, bool) {
	if k, ok := platformMapped[name]; ok {
		return k, true
	}
	if n, ok := functionArity(name, types.KotlinFunctionPackage); ok {
		return "kotlin.Function" + strconv.Itoa(n), true
	}
	return "", false
}

// platformClassRef warns where type reference ref, resolved to t, names
// a Java class that is a Kotlin one (see platformNamed).
func (c *Checker) platformClassRef(ref *syntax.TypeRef, t types.Type) {
	if c.classLitLHS {
		return
	}
	if k, ok := c.platformNamed(ref, t); ok {
		c.platformClass(ref.P, k)
	}
}

// platformNamed returns the Kotlin class that type reference ref,
// resolved to t, names as a Java class Kotlin maps to it. kc's Kotlin
// types are the Java classes, so it is the name as written that tells:
// the Java class's qualified name, a name an explicit import gives the
// class or one of its outer classes, Integer, Character or Object, which
// only the default import of java.lang has, or a typealias of the
// program whose right side names one, as kotlinc follows them, but not
// one in its type arguments.
func (c *Checker) platformNamed(ref *syntax.TypeRef, t types.Type) (string, bool) {
	if ref == nil || ref.Known != nil || ref.Name == "" {
		return "", false
	}
	if t.K == types.Class {
		if k, ok := platformKotlin(t.C.Name); ok && c.namesPlatformClass(ref.Name, t.C) {
			return k, true
		}
	}
	if t.K == types.Invalid {
		return "", false
	}
	if a := c.lookupAlias(ref.Name); a != nil && a.Resolved {
		return c.u.aliasPlatform.Load(a)
	}
	return "", false
}

// platformConstruct warns where call x, of a constructor of cls, names a
// Java class that is a Kotlin one, as platformClassRef.
func (c *Checker) platformConstruct(x *syntax.Call, cls *types.ClassSym, p syntax.Pos) {
	k, ok := platformMapped[cls.Name]
	if !ok {
		return
	}
	if name, ok := dotted(x.Fun); ok && c.namesPlatformClass(name, cls) {
		c.platformClass(p, k)
	}
}

// keptJavaClass returns the Java class itself that type reference ref
// names, resolved to cls, where K2 keeps it rather than the Kotlin class
// it is mapped to: a Java collection interface or one of the java.lang
// classes of javaLangOf, written by its qualified name or a name an
// explicit import gives it (see namesPlatformClass), as
// java.lang.Comparable<*> or java.util.List<Int>. Such a type isn't the
// Kotlin one, nor a supertype or subtype of it: K2 loads the Java class
// with its Java members and its supertypes mapped, so java.util.List<Int>
// is a MutableCollection<Int> but not a List<Int>, and String isn't a
// java.lang.Comparable<String>. Not java.lang.Object, which K2 maps
// all the same, nor java.lang.String, nor on a class literal's or a
// callable reference's left side.
func (c *Checker) keptJavaClass(ref *syntax.TypeRef, cls *types.ClassSym) *types.ClassSym {
	if c.classLitLHS || c.refLHS || c.refLHSOuter || !builtinJava[cls.Name] && mutableOf[cls.Name] == "" {
		return nil
	}
	if !c.namesPlatformClass(ref.Name, cls) {
		return nil
	}
	k := c.u.ext.rawClass(cls.Name)
	k.Ensure() // its type parameters, which a type reference reads
	return k
}

// namesPlatformClass reports whether name, as written, names Java class
// cls rather than the Kotlin class it is in kc: see platformClassRef.
func (c *Checker) namesPlatformClass(name string, cls *types.ClassSym) bool {
	fq := strings.ReplaceAll(strings.ReplaceAll(cls.Name, "/", "."), "$", ".")
	first, rest, _ := strings.Cut(name, ".")
	switch {
	case name == fq:
		return true
	case !strings.Contains(name, ".") && (name == "Integer" || name == "Character" || name == "Object") && fq == "java.lang."+name && !c.importsName(first):
		return true
	}
	path, ok := c.explicitImport(first)
	if !ok {
		return false
	}
	if rest != "" {
		path += "." + rest
	}
	return path == fq
}

// explicitImport returns the path of the file's import, not a star
// import, of the given name.
func (c *Checker) explicitImport(name string) (string, bool) {
	for _, imp := range c.file.Imports {
		if imp.Star {
			continue
		}
		as := imp.Alias
		if as == "" {
			as = imp.Path[strings.LastIndexByte(imp.Path, '.')+1:]
		}
		if as == name {
			return imp.Path, true
		}
	}
	return "", false
}

// importsName reports whether the file explicitly imports something of
// the given name.
func (c *Checker) importsName(name string) bool {
	_, ok := c.explicitImport(name)
	return ok
}

// platformClass warns of a use of a Java class at p, that Kotlin class k
// stands for.
func (c *Checker) platformClass(p syntax.Pos, k string) {
	c.warnf(p, "PLATFORM_CLASS_MAPPED_TO_KOTLIN", "this class is not recommended for use in Kotlin. Use '%s' instead", k)
}

// boxedPlatform are the Java classes of platformMapped that kc's types
// tell from the Kotlin ones: java.lang.Integer, which only code that
// names it gives a value, as java.lang.Integer::class, isn't Int.
var boxedPlatform = map[string]bool{
	"java/lang/Integer": true, "java/lang/Long": true, "java/lang/Short": true, "java/lang/Byte": true,
	"java/lang/Character": true, "java/lang/Boolean": true, "java/lang/Float": true, "java/lang/Double": true,
}

// notePlatformArgs records call or property read n if a type argument it
// infers, of type parameters tps with substitution sub in system s, is
// a Java class that is a Kotlin one, as T of java.lang.Integer::class.java,
// which kotlinc warns of at the callee. Not one in a type argument, as
// KClass<java.lang.Integer> of listOf(java.lang.Integer::class).
func (c *Checker) notePlatformArgs(n any, tps []*types.TypeParamSym, sub types.Subst, s *system) {
	lits := c.platformLits(n)
	for _, tp := range tps {
		t := s.final(sub.Apply(types.ParamType(tp)))
		k, ok := "", false
		if t.K == types.Class && boxedPlatform[t.C.Name] {
			k, ok = platformMapped[t.C.Name], true
		} else if cls := c.platformClassOf(t); cls != nil {
			k, ok = lits[cls]
		}
		if ok {
			if c.platformArgs == nil {
				c.platformArgs = map[any]string{}
			}
			c.platformArgs[n] = k
			return
		}
	}
	delete(c.platformArgs, n)
}

// platformLits returns the classes that the class literals among call or
// property read n's receiver and arguments name as Java classes Kotlin
// maps to its own, with the Kotlin classes: kc's java.lang.String::class
// is String's, so a type argument inferred from it is told by the
// literal, T of java.lang.String::class.java or of
// foo(java.util.List::class).
func (c *Checker) platformLits(n any) map[*types.ClassSym]string {
	var es []syntax.Expr
	switch n := n.(type) {
	case *syntax.Call:
		if m, ok := n.Fun.(*syntax.Member); ok {
			es = append(es, m.X)
		}
		es = append(es, n.Args...)
	case *syntax.Member:
		es = append(es, n.X)
	}
	var out map[*types.ClassSym]string
	for _, e := range es {
		lit, ok := e.(*syntax.ClassLit)
		if !ok {
			continue
		}
		if cls, k, ok := c.platformLit(lit); ok {
			if out == nil {
				out = map[*types.ClassSym]string{}
			}
			out[cls] = k
		}
	}
	return out
}

// platformLit returns the Java class that class literal lit names, as
// platformNamed tells, with the Kotlin class it maps to.
func (c *Checker) platformLit(lit *syntax.ClassLit) (*types.ClassSym, string, bool) {
	if lit.Bound {
		return nil, "", false
	}
	ref := lit.Ref
	if ref == nil {
		name, ok := c.typeName(lit.X)
		if !ok {
			return nil, "", false
		}
		ref = &syntax.TypeRef{P: lit.X.Pos(), Name: name}
	}
	cls := c.platformClassOf(lit.Class)
	if cls == nil {
		return nil, "", false
	}
	k, ok := c.platformNamed(ref, types.ClassType(cls))
	return cls, k, ok
}

// platformClassOf returns the Java class of type t that platformMapped
// may map, or nil.
func (c *Checker) platformClassOf(t types.Type) *types.ClassSym {
	switch t.K {
	case types.String:
		return c.u.ext.class("java/lang/String")
	case types.Any:
		return c.u.ext.class("java/lang/Object")
	case types.Class:
		return t.C
	}
	return nil
}

// platformArgWarning warns of call or property read n if notePlatformArgs
// recorded it.
func (c *Checker) platformArgWarning(n any) {
	k, ok := c.platformArgs[n]
	if !ok {
		return
	}
	switch n := n.(type) {
	case *syntax.Call:
		c.platformClass(calleePos(n), k)
	case *syntax.Member:
		c.platformClass(n.P, k)
	}
}

// platformClassImports warns of the file's imports of Java classes that
// are Kotlin ones, as kotlinc's PlatformClassMappedToKotlinImportsChecker
// does: in their order, up to the first import of a class's member or
// nested class, or of a class's members, which stops kotlinc's.
func (c *Checker) platformClassImports() {
	for _, imp := range c.file.Imports {
		if imp.Star {
			if c.importOwner(imp.Path) != nil {
				return
			}
			continue
		}
		if i := strings.LastIndexByte(imp.Path, '.'); i < 0 || c.importOwner(imp.Path[:i]) != nil {
			return
		}
		if k, ok := platformKotlin(strings.ReplaceAll(imp.Path, ".", "/")); ok {
			c.platformClass(imp.PathP, k)
		}
	}
}

// jvmFunctionInit reports a lambda, an anonymous function or a callable
// reference init that initializes a declaration of type ref written as
// one of the classes kotlin.jvm.functions.FunctionN, by its qualified
// name or an explicit import: K2 takes that for the class, not the
// function type, which a function value isn't (INITIALIZER_TYPE_MISMATCH).
// kc's function types are those classes, so only the name as written
// tells, here only of a property's or a variable's initializer.
func (c *Checker) jvmFunctionInit(ref *syntax.TypeRef, init syntax.Expr) {
	if ref == nil || ref.Known != nil {
		return
	}
	switch init.(type) {
	case *syntax.Lambda: // and a callable reference, a Lambda with Ref
	default:
		return
	}
	name := ref.Name
	first, rest, _ := strings.Cut(name, ".")
	if path, ok := c.explicitImport(first); ok {
		name = path
		if rest != "" {
			name += "." + rest
		}
	}
	n, ok := strings.CutPrefix(name, "kotlin.jvm.functions.Function")
	if !ok || n == "" || strings.Trim(n, "0123456789") != "" {
		return
	}
	c.errorf(init.Pos(), "INITIALIZER_TYPE_MISMATCH", "type mismatch: a function value isn't a %s, which names the class: use a function type", ref.Name)
}
