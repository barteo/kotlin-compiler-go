package codegen

import (
	"slices"
	"strings"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// Serializable SAM conversions.
//
// A lambda, callable reference or function value converted to an
// interface that extends java.io.Serializable, with invokedynamic, is
// made by LambdaMetafactory.altMetafactory with FLAG_SERIALIZABLE, as
// kotlinc and javac make it: the object's writeReplace returns a
// java.lang.invoke.SerializedLambda, which the class that holds the call
// site reads back with its $deserializeLambda$ method. A plain
// metafactory's object can't be serialized: the JDK gives it a
// writeObject that throws NotSerializableException.

// flagSerializable is LambdaMetafactory.FLAG_SERIALIZABLE.
const flagSerializable = 1

// serializableSAM reports whether interface iface extends
// java.io.Serializable.
func serializableSAM(iface *types.ClassSym) bool {
	if iface == nil {
		return false
	}
	found := false
	iface.Supertypes(func(s *types.ClassSym) bool {
		s.Ensure()
		found = s.Name == "java/io/Serializable"
		return !found
	})
	return found
}

// A serialCapture is a value a serializable call site captures: its
// descriptor, and the Kotlin type name that its null check names, or ""
// where it may be null.
type serialCapture struct {
	desc    string
	nonNull string
}

// A serialSite is a serializable invokedynamic call site of a class,
// which its $deserializeLambda$ makes again.
type serialSite struct {
	iface, samName, samDesc string
	impl, implDesc          string
	// implClass and implKind are the implementation method's class
	// and handle kind where they aren't the class's own static method,
	// as of a lambda that a library's inline function makes.
	implClass string
	implKind  byte
	captures  []serialCapture
	bsm       uint16
	line      int // the conversion's
}

// serialBootstrap returns the bootstrap method of a serializable call
// site in the class being generated: altMetafactory with the arguments
// of metafactory and FLAG_SERIALIZABLE.
func (g *gen) serialBootstrap(samDesc string, impl uint16, instDesc string) uint16 {
	p := &g.cls.Pool
	return p.Bootstrap(
		p.MethodHandle(cf.RefInvokeStatic, p.Method("java/lang/invoke/LambdaMetafactory", "altMetafactory", altMetafactory)),
		p.MethodType(samDesc),
		p.MethodHandle(cf.RefInvokeStatic, impl),
		p.MethodType(instDesc),
		p.Int(flagSerializable))
}

const altMetafactory = "(Ljava/lang/invoke/MethodHandles$Lookup;Ljava/lang/String;Ljava/lang/invoke/MethodType;[Ljava/lang/Object;)Ljava/lang/invoke/CallSite;"

// addSerialSite records site, of the class being generated, for its
// $deserializeLambda$.
func (g *gen) addSerialSite(site serialSite) {
	if g.shared.serialSites == nil {
		g.shared.serialSites = map[string][]serialSite{}
	}
	name := g.cls.Name
	if !slices.Contains(g.shared.serialOrder, name) {
		g.shared.serialOrder = append(g.shared.serialOrder, name)
	}
	g.shared.serialSites[name] = append(g.shared.serialSites[name], site)
}

// serialCaptureOf describes a captured value of Kotlin type t, held as
// descriptor d: a value of a non-null type is checked for null where
// it is read back, as kotlinc checks it.
func serialCaptureOf(d string, t types.Type) serialCapture {
	c := serialCapture{desc: d}
	switch {
	case t.K == types.Invalid:
		if strings.HasPrefix(d, "L") {
			c.nonNull = strings.NewReplacer("/", ".", "$", ".").Replace(d[1 : len(d)-1])
		} else if len(d) == 1 {
			c.nonNull = kotlinName(types.Type{K: types.DescKind(d[0])})
		}
	case !types.MayBeNull(t):
		c.nonNull = kotlinName(t)
	}
	return c
}

// deserializeLambdas writes the $deserializeLambda$ method of each of the
// file's classes that has serializable call sites, as kotlinc writes it:
// a switch on the hash of the implementation method's name, then checks
// that the SerializedLambda is the site's, then the site again with the
// captured arguments.
func (g *gen) deserializeLambdas() {
	for _, name := range g.shared.serialOrder {
		c := g.shared.classes[name]
		if c == nil {
			continue
		}
		g.deserializeLambda(c, g.shared.serialSites[name])
	}
}

const serializedLambda = "java/lang/invoke/SerializedLambda"

func (g *gen) deserializeLambda(c *cf.Class, sites []serialSite) {
	access := uint16(cf.AccPrivate | cf.AccStatic | cf.AccFinal) // as kotlinc's, not synthetic
	if c.Access&cf.AccInterface != 0 {
		access &^= cf.AccFinal // which an interface's method can't be
	}
	dg := &gen{file: g.file, cls: c, shared: g.shared, noLines: 1}
	code := c.NewMethod(access, "$deserializeLambda$", "(L"+serializedLambda+";)Ljava/lang/Object;")
	dg.code = code
	// The line of the first site, where kotlinc's is one of the code
	// generated before it.
	code.Line(sites[0].line)
	lam := code.AllocLocal("L" + serializedLambda + ";")
	implName := code.AllocLocal("Ljava/lang/String;")

	// The sites by their methods' names, in the order of their hashes.
	type group struct {
		hash  int32
		names []string
	}
	byName := map[string][]serialSite{}
	var names []string
	for _, s := range sites {
		if _, ok := byName[s.impl]; !ok {
			names = append(names, s.impl)
		}
		byName[s.impl] = append(byName[s.impl], s)
	}
	var groups []*group
	for _, n := range names {
		h := javaHash(n)
		i := slices.IndexFunc(groups, func(g *group) bool { return g.hash == h })
		if i < 0 {
			groups = append(groups, &group{hash: h})
			i = len(groups) - 1
		}
		groups[i].names = append(groups[i].names, n)
	}
	slices.SortFunc(groups, func(a, b *group) int {
		switch {
		case a.hash < b.hash:
			return -1
		case a.hash > b.hash:
			return 1
		}
		return 0
	})

	fail := cf.NewLabel()
	code.Local(cf.ALOAD, lam)
	code.Invoke(cf.INVOKEVIRTUAL, serializedLambda, "getImplMethodName", "()Ljava/lang/String;")
	code.Local(cf.ASTORE, implName)
	code.Local(cf.ALOAD, implName)
	code.Invoke(cf.INVOKEVIRTUAL, "java/lang/String", "hashCode", "()I")
	keys := make([]int32, len(groups))
	labels := make([]*cf.Label, len(groups))
	for i, gr := range groups {
		keys[i], labels[i] = gr.hash, cf.NewLabel()
	}
	code.LookupSwitch(fail, keys, labels)
	bodies := map[string]*cf.Label{}
	for _, n := range names {
		bodies[n] = cf.NewLabel()
	}
	for i, gr := range groups {
		code.Place(labels[i])
		for _, n := range gr.names {
			code.Local(cf.ALOAD, implName)
			code.Sconst(n)
			code.Invoke(cf.INVOKEVIRTUAL, "java/lang/String", "equals", "(Ljava/lang/Object;)Z")
			code.Jump(cf.IFNE, bodies[n])
		}
		code.Jump(cf.GOTO, fail)
	}
	check := func(getter, want string, next *cf.Label) {
		code.Local(cf.ALOAD, lam)
		code.Invoke(cf.INVOKEVIRTUAL, serializedLambda, getter, "()Ljava/lang/String;")
		code.Sconst(want)
		code.Invoke(cf.INVOKEVIRTUAL, "java/lang/Object", "equals", "(Ljava/lang/Object;)Z")
		code.Jump(cf.IFEQ, next)
	}
	for _, n := range names {
		code.Place(bodies[n])
		for i, s := range byName[n] {
			next := fail
			if i < len(byName[n])-1 {
				next = cf.NewLabel()
			}
			code.Local(cf.ALOAD, lam)
			code.Invoke(cf.INVOKEVIRTUAL, serializedLambda, "getImplMethodKind", "()I")
			kind, implClass := int32(cf.RefInvokeStatic), c.Name
			if s.implClass != "" {
				kind, implClass = int32(s.implKind), s.implClass
			}
			code.Iconst(kind)
			code.Jump(cf.IF_ICMPNE, next)
			check("getFunctionalInterfaceClass", s.iface, next)
			check("getFunctionalInterfaceMethodName", s.samName, next)
			check("getFunctionalInterfaceMethodSignature", s.samDesc, next)
			check("getImplClass", implClass, next)
			check("getImplMethodSignature", s.implDesc, next)
			site := "("
			for j, k := range s.captures {
				site += k.desc
				code.Local(cf.ALOAD, lam)
				code.Iconst(int32(j))
				code.Invoke(cf.INVOKEVIRTUAL, serializedLambda, "getCapturedArg", "(I)Ljava/lang/Object;")
				if k.nonNull != "" && g.shared.opts.Stdlib {
					code.Op(cf.DUP)
					code.Sconst("null cannot be cast to non-null type " + k.nonNull)
					code.Invoke(cf.INVOKESTATIC, intrinsics, "checkNotNull", "(Ljava/lang/Object;Ljava/lang/String;)V")
				}
				if len(k.desc) == 1 {
					t := types.Type{K: types.DescKind(k.desc[0])}
					code.Checkcast(boxClass(t.K))
					dg.unbox(t)
				} else if k.desc != objectDesc {
					code.Checkcast(className(k.desc))
				}
			}
			site += ")L" + s.iface + ";"
			code.InvokeDynamic(s.bsm, s.samName, site)
			code.Op(cf.ARETURN)
			if next != fail {
				code.Place(next)
			}
		}
	}
	code.Place(fail)
	code.New("java/lang/IllegalArgumentException")
	code.Op(cf.DUP)
	code.Sconst("Invalid lambda deserialization")
	code.Invoke(cf.INVOKESPECIAL, "java/lang/IllegalArgumentException", "<init>", "(Ljava/lang/String;)V")
	code.Checkcast("java/lang/Throwable")
	code.Op(cf.ATHROW)
	dg.check()
}
