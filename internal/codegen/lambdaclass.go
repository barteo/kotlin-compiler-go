package codegen

import (
	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"slices"
)

// With -Xlambdas=class (Options.LambdasClass), kotlinc compiles a lambda
// of a function type to a class of its own, as it did before
// invokedynamic: Owner$f$1, which extends kotlin.jvm.internal.Lambda and
// implements the function type's interface, as a @JvmSerializableLambda's
// (see lambdaClass). One that captures nothing is the class's INSTANCE.
// Lambdas and references converted to Java or fun interfaces are classes
// of their own with -Xsam-conversions=class (see samClassLambda).

// classLambda reports whether lambda x is an object of a class of its own
// because of -Xlambdas=class.
func (g *gen) classLambda(x *syntax.Lambda) bool {
	return g.shared.opts.LambdasClass && x.SAM == nil && x.KFun == nil && x.KProp == nil && x.Ref == nil &&
		!x.Suspend && !x.Composable && !x.Inline && !varArity(x)
}

// samClassLambda reports whether lambda x, converted to a Java or fun
// interface, is an object of a class of its own that implements it
// because of -Xsam-conversions=class, or because it is annotated
// @JvmSerializableLambda, as kotlinc's (or has a SerialClass for
// another reason: see samImpls). With -Xsam-conversions=class, so is a
// reference to a function converted to a Java interface (see samRefClass).
func (g *gen) samClassLambda(x *syntax.Lambda) bool {
	return (g.shared.opts.SAMClass && (x.Ref == nil || samRefClass(x)) || x.SerialClass != "" && x.Ref == nil) &&
		x.SAM != nil && x.KFun == nil && x.KProp == nil && !x.Suspend && !x.Composable && !x.Inline
}

// samRefClass reports whether lambda x is a reference to a function or
// constructor converted to a Java interface, rather than to a Kotlin fun
// interface, whose class implements FunctionAdapter (see lambdaClass): a
// class of its own with -Xsam-conversions=class, as kotlinc's, synthetic,
// whose method calls the function.
func samRefClass(x *syntax.Lambda) bool {
	return x.Ref != nil && x.Ref.Prop == nil && x.SAM != nil && x.KFun == nil && x.KProp == nil
}

// classLambdaName returns the name of the class of lambda x as kotlinc
// names it (see LambdaNames), or "" for lambdaClass to choose one: for a
// lambda of a copy of an inline function, and where kc's name for an
// object expression's class, or for another lambda's, is that name.
func (g *gen) classLambdaName(x *syntax.Lambda) string {
	if g.declaredInCopy(x) {
		return ""
	}
	name, ok := g.shared.opts.Lambdas[x]
	if !ok || g.file.Named[name] || g.lambdaNameUsed(name) {
		return ""
	}
	return name
}

// lambdaNameUsed reports whether a class of a lambda that lambdaClass
// generated in the file is named name.
func (g *gen) lambdaNameUsed(name string) bool { return g.shared.count["\x00class:"+name] > 0 }

// useLambdaName records that lambdaClass named a lambda's class name.
func (g *gen) useLambdaName(name string) { g.shared.count["\x00class:"+name]++ }

// inPrivateClass reports whether the code being generated is the method
// of a lambda's class that isn't public ABI (see lambdaCtx.private).
func (g *gen) inPrivateClass() bool { return g.lam != nil && g.lam.private }

// directInline reports whether the code being generated is an inline
// function's own, not that of a class in it: kotlinc writes an SMAP for
// each class it creates, even one of no inlined code, for the copies that
// regenerate it (see keepSMAP).
func (g *gen) directInline() bool {
	return (g.publicInline || g.privateInline) && g.lam == nil && (g.owner == nil || !g.owner.Anonymous)
}

// keepSMAP gives class c, created by the code of an inline function, the
// SMAP of its own lines that kotlinc writes for it.
func (g *gen) keepSMAP(c *cf.Class) {
	if c.SMAP == nil {
		c.SMAP = cf.NewSMAP(c.SourceFile, c.Name, g.file.Lines)
	}
	c.SMAP.Keep = true
}

// inlineScope reports whether the code being generated is in the body of
// an inline function, or of an object expression's class in one, whose
// lambdas are classes, as kotlinc's, which the function's copies create
// objects of or regenerate (see copyLambda), and whether that function
// isn't private, when the classes are public.
func (g *gen) inlineScope() (in, public bool) {
	switch {
	case g.privateInline:
		return true, false
	case g.publicInline:
		return true, true
	}
	if o := g.owner; o != nil && o.Anonymous {
		if cd, ok := o.Decl.(*syntax.ClassDecl); ok && cd.InlineFun != nil {
			return true, !cd.InlineFun.Private
		}
	}
	return false, false
}

// copyLambda creates, in a copy of the program's inline function that
// doesn't regenerate its class (see nameObjects), the object of lambda x
// of the function: one of the class that the function's own code creates,
// Owner$fn$1, as kotlinc's copies do, and reports whether it did. That
// class's constructor takes what x captures, as the copy has it: the
// receiver of an inline member is the enclosing object.
func (g *gen) copyLambda(x *syntax.Lambda) bool {
	name := g.shared.opts.Lambdas[x]
	switch {
	case x.KFunClass != "":
		name = x.KFunClass // a reference's
	case x.SerialClass != "":
		name = x.SerialClass // a @JvmSerializableLambda's: see serialShared
	}
	if name == "" {
		return false
	}
	iface := x.T.C.Name
	if x.SAM != nil {
		iface = samIface(x)
	}
	if x.This && g.objectFrame() {
		// As the function's own class, which reads the object's instance.
		if g.shared.objLambdas == nil {
			g.shared.objLambdas = map[*syntax.Lambda]bool{}
		}
		g.shared.objLambdas[x] = true
		defer delete(g.shared.objLambdas, x)
	}
	capThis := x.This && !g.shared.objLambdas[x]
	if !capThis && len(x.Captures) == 0 {
		g.code.FieldInsn(cf.GETSTATIC, name, "INSTANCE", "L"+name+";")
		g.code.Checkcast(iface)
		return true
	}
	g.code.New(name)
	g.code.Op(cf.DUP)
	g.loadFrame(x)
	g.code.Invoke(cf.INVOKESPECIAL, name, "<init>", "("+g.frameDesc(x)+")V")
	g.code.Checkcast(iface)
	return true
}

// serialShared reports whether lambda x, annotated @JvmSerializableLambda,
// in the program's inline function d, is, in d's copies, an object of the
// class of d's own code, as kotlinc's, whose $deserializeLambda$ then
// serves it too: unless its code uses d's reified type parameters or
// captures a parameter whose lambda the copy inlines, when kotlinc
// regenerates it.
func serialShared(x *syntax.Lambda, d *syntax.FunDecl) bool {
	if !serialLambda(x) || x.Inline || usesReified(x, d) {
		return false
	}
	for _, p := range d.Params {
		if p.Sym != nil && !p.Noinline && p.Sym.Type.IsFunc() && slices.Contains(x.Captures, p.Sym) {
			return false
		}
	}
	return true
}
