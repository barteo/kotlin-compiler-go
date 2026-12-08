package check

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/kmeta"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// The kotlinx.serialization plugin's superclasses from other modules.
//
// A class annotated @Serializable whose superclass, of the class path, is
// one too, which kotlinc's plugin gave a write$Self and a synthetic
// constructor, serializes the superclass's properties before its own, as
// kotlinc's plugin does (IrSerializableProperties.kt): those the
// superclass's metadata extension names, in its order, optional if they
// declare a default value, which the plugin tells from the metadata: a
// primary constructor parameter's default, or a body property's default
// getter. Their @SerialName, @Required and @SerialInfo annotations are
// those of their getX$annotations methods, as are the @Contextual,
// @Polymorphic and @Serializable(with = S::class) that name their
// serializers. write$Self calls the superclass's static one, and the
// synthetic constructor the superclass's, through the constructor that
// takes an unused marker last if it takes a value class, which kotlinc
// makes private.

// libSerial records what a class of the class path that the plugin gave a
// write$Self and a synthetic constructor tells its subclasses: its
// serializable properties and write$Self, a static method that takes the
// instance, a CompositeEncoder, a SerialDescriptor and a KSerializer for
// each type parameter.
func (t *classTable) libSerial(cls *types.ClassSym, kc *kmeta.Class, scope tscope) {
	const (
		encoder    = "kotlinx/serialization/encoding/CompositeEncoder"
		descriptor = "kotlinx/serialization/descriptors/SerialDescriptor"
		serializer = "kotlinx/serialization/KSerializer"
	)
	var d strings.Builder
	d.WriteString("(L" + encoder + ";L" + descriptor + ";")
	for range cls.TypeParams {
		d.WriteString("L" + serializer + ";")
	}
	d.WriteString(")V")
	self := "(L" + cls.Name + ";" + d.String()[1:]
	if acc, ok := cls.JVMMethods["write$Self"+self]; !ok || acc&classfile.AccStatic == 0 || acc&classfile.AccPublic == 0 {
		return
	}
	enc, desc, ser := t.class(encoder), t.class(descriptor), t.class(serializer)
	if enc == nil || desc == nil || ser == nil {
		return
	}
	ws := &types.FunSym{Name: "write$Self", Owner: cls, Ret: types.UnitType, Desc: d.String(), Resolved: true, SelfStatic: true,
		Params: []*types.VarSym{
			{Name: "output", Type: types.ClassType(enc), Kind: types.Param},
			{Name: "serialDesc", Type: types.ClassType(desc), Kind: types.Param},
		}}
	for i, tp := range cls.TypeParams {
		ws.Params = append(ws.Params, &types.VarSym{Name: fmt.Sprintf("typeSerial%d", i), Kind: types.Param,
			Type: types.GenericType(ser, []types.Arg{{T: types.ParamType(tp)}})})
	}
	cls.Methods["write$Self"] = append(cls.Methods["write$Self"], ws)

	// A primary constructor parameter's default.
	defaults := map[string]bool{}
	for _, k := range kc.Ctors {
		if k.Flags&kmeta.CtorSecondary == 0 {
			for _, p := range k.Params {
				defaults[p.Name] = p.Flags&kmeta.ParamDeclaresDefault != 0
			}
		}
	}
	ls := &types.LibSerial{Order: kc.SerialProps, Props: map[string]*types.LibSerialProp{}}
	for _, p := range kc.Props {
		if p.Recv != nil || p.Flags.MemberKind() != 0 || len(p.TypeParams) > 0 {
			continue
		}
		pt, ok := t.ktype(p.Type, scope)
		if !ok {
			pt = types.Type{}
		}
		lp := &types.LibSerialProp{Sym: &types.VarSym{Name: p.Name, Type: pt, Kind: types.Prop, Owner: cls, Resolved: true, Mutable: p.IsVar()}}
		if def, ok := defaults[p.Name]; ok {
			lp.Default = def
		} else {
			lp.Default = p.GetterFlags&kmeta.AccessorNotDefault == 0
		}
		if p.Synthetic != nil {
			lp.AnnotationsName, lp.AnnotationsDesc = p.Synthetic.Name, p.Synthetic.Desc
		}
		ls.Props[p.Name] = lp
	}
	cls.Serial = ls
}

// libSerialSuper returns the superclass of the class path s of a class
// annotated @Serializable, which the plugin gave a write$Self and a
// synthetic constructor, with its serializable properties and its
// synthetic constructor, or nil, having reported why kc can't serialize
// it, with fail.
func (c *Checker) libSerialSuper(s *types.ClassSym, marker *types.ClassSym, fail func(format string, args ...any)) *syntax.SerialLib {
	lib := &syntax.SerialLib{Class: s}
	for _, name := range s.Serial.Order {
		var lp *types.LibSerialProp
		for o := s; o != nil && o.Serial != nil && lp == nil; o = o.Super {
			o.Ensure()
			lp = o.Serial.Props[name]
		}
		if lp == nil || lp.Sym.Type.K == types.Invalid {
			fail("serialization can't read the property %s of the superclass %s", name, s.DisplayName())
			return nil
		}
		p := &syntax.SerialProp{Name: name, Lib: lp.Sym, Optional: lp.Default}
		if lp.AnnotationsName != "" && lp.Sym.Owner.MethodAnnotations != nil {
			mas, err := lp.Sym.Owner.MethodAnnotations(lp.AnnotationsName, lp.AnnotationsDesc)
			if err != nil {
				fail("serialization can't read the annotations of the property %s of the superclass %s: %v", name, s.DisplayName(), err)
				return nil
			}
			if mas != nil {
				p.LibAnnotations = append(append(p.LibAnnotations, mas.Visible...), mas.Invisible...)
			}
		}
		for _, a := range p.LibAnnotations {
			switch a.Type {
			case "Lkotlinx/serialization/SerialName;":
				for _, v := range a.Values {
					if s, ok := v.Value.Const.(string); ok && v.Name == "value" {
						p.Name = s
					}
				}
			case "Lkotlinx/serialization/Required;":
				p.Optional = false
			case "Lkotlinx/serialization/Contextual;", "Lkotlinx/serialization/Polymorphic;":
				p.LibSerial = append(p.LibSerial, syntax.Annotation{Name: "kotlinx.serialization." + strings.TrimSuffix(a.Type[len("Lkotlinx/serialization/"):], ";")})
			case "Lkotlinx/serialization/Serializable;":
				sa, ok := c.libWithAnnotation(a)
				if !ok {
					fail("serialization can't read the serializer of the superclass's property %s", lp.Sym.Name)
					return nil
				}
				if sa != nil {
					p.LibSerial = append(p.LibSerial, *sa)
				}
			}
		}
		lib.Props = append(lib.Props, p)
	}

	// The synthetic constructor: a mask for each 32 properties, the
	// properties, null where they weren't read, and a marker.
	f := &types.FunSym{Name: "<init>", Owner: s, Ret: s.This(), Resolved: true}
	mangled := false
	for i := range serialMasks(len(lib.Props)) {
		f.Params = append(f.Params, &types.VarSym{Name: fmt.Sprintf("seen%d", i), Type: types.IntType, Kind: types.Param})
	}
	for _, p := range lib.Props {
		t := p.Lib.Type
		if types.Mangles(t) {
			// Private, called through the constructor that takes an
			// unused marker last, as codegen calls it (hasValueParam).
			mangled = true
		}
		if !t.IsPrimitive() {
			t = t.Nullable()
		}
		f.Params = append(f.Params, &types.VarSym{Name: p.Lib.Name, Type: t, Kind: types.Param})
	}
	f.Params = append(f.Params, &types.VarSym{Name: "serializationConstructorMarker", Type: types.ClassType(marker).Nullable(), Kind: types.Param})
	var d strings.Builder
	d.WriteString("(")
	for _, p := range f.Params {
		pd, ok := types.Desc(p.Type)
		if !ok {
			fail("serialization can't call the synthetic constructor of the superclass %s", s.DisplayName())
			return nil
		}
		d.WriteString(pd)
	}
	f.Desc = d.String() + ")V"
	if mangled {
		d.WriteString("Lkotlin/jvm/internal/DefaultConstructorMarker;")
	}
	d.WriteString(")V")
	if acc, ok := s.JVMMethods["<init>"+d.String()]; !ok || acc&classfile.AccPublic == 0 {
		fail("the superclass %s has no synthetic constructor %s", s.DisplayName(), d.String())
		return nil
	}
	lib.Ctor = f
	return lib
}

// libWithAnnotation returns the annotation @Serializable(with = S::class)
// of a superclass's property, a, read from its class file, as if written
// in the program, with S's qualified name, or nil if it names none.
func (c *Checker) libWithAnnotation(a classfile.Annotation) (*syntax.Annotation, bool) {
	for _, v := range a.Values {
		if v.Name != "with" || v.Value.Tag != 'c' {
			continue
		}
		cls := c.u.ext.class(classDescName(v.Value.Class))
		if cls == nil {
			return nil, false
		}
		toks, errs := syntax.Tokenize(c.file.Path, fqName(cls)+"::class")
		if len(errs) > 0 {
			return nil, false
		}
		for len(toks) > 0 && toks[len(toks)-1].Kind == syntax.EOF {
			toks = toks[:len(toks)-1]
		}
		return &syntax.Annotation{Name: "kotlinx.serialization.Serializable", Args: []syntax.AnnotationArg{{Name: "with", Toks: toks}}}, true
	}
	return nil, true
}

// libSerialInfo returns the instances of the annotations as, of a property
// of a superclass from another module, that the plugin copies into its
// element of the descriptor. It leaves out those it can't write.
func (c *Checker) libSerialInfo(as []classfile.Annotation) []string {
	var out []string
	for _, a := range as {
		cls := c.u.ext.class(descClass(a.Type))
		if cls == nil || !isSerialInfo(cls) {
			continue
		}
		if s, ok := c.libAnnotationCall(cls, a); ok {
			out = append(out, s)
		}
	}
	return out
}

// libAnnotationCall returns the source of a call of the constructor of
// annotation class cls with the arguments of a, as a class file keeps them.
func (c *Checker) libAnnotationCall(cls *types.ClassSym, a classfile.Annotation) (string, bool) {
	cls.Ensure()
	params := c.annotationParams(cls)
	var args []string
	for _, v := range a.Values {
		var param *types.VarSym
		for _, p := range params {
			if p.Name == v.Name {
				param = p
			}
		}
		s, ok := c.libAnnotationArg(v.Value, param)
		if !ok {
			return "", false
		}
		args = append(args, "`"+v.Name+"` = "+s)
	}
	return fqName(cls) + "(" + strings.Join(args, ", ") + ")", true
}

// libAnnotationArg returns the source of an annotation's argument v, as a
// class file keeps it, for parameter param.
func (c *Checker) libAnnotationArg(v classfile.ElementValue, param *types.VarSym) (string, bool) {
	switch v.Tag {
	case 's':
		s, _ := v.Const.(string)
		return kotlinString(s), true
	case 'I', 'S', 'B':
		n, _ := v.Const.(int64)
		return strconv.FormatInt(n, 10), true
	case 'J':
		n, _ := v.Const.(int64)
		return strconv.FormatInt(n, 10) + "L", true
	case 'Z':
		n, _ := v.Const.(int64)
		return strconv.FormatBool(n != 0), true
	case 'C':
		n, _ := v.Const.(int64)
		return fmt.Sprintf("'\\u%04x'", n), true
	case 'D', 'F':
		f, suffix, typ := 0.0, "", "kotlin.Double"
		if v.Tag == 'F' {
			g, _ := v.Const.(float32)
			f, suffix, typ = float64(g), "f", "kotlin.Float"
		} else {
			f, _ = v.Const.(float64)
		}
		switch {
		case math.IsNaN(f):
			return typ + ".NaN", true
		case math.IsInf(f, 1):
			return typ + ".POSITIVE_INFINITY", true
		case math.IsInf(f, -1):
			return typ + ".NEGATIVE_INFINITY", true
		}
		bits := 64
		if v.Tag == 'F' {
			bits = 32
		}
		return strconv.FormatFloat(f, 'g', -1, bits) + metroFloatSuffix(f, suffix), true
	case 'e':
		cls := c.u.ext.class(descClass(v.Enum[0]))
		if cls == nil {
			return "", false
		}
		return fqName(cls) + ".`" + v.Enum[1] + "`", true
	case 'c':
		name := classDescName(v.Class)
		if len(name) == 1 || strings.HasPrefix(name, "[") {
			return "", false // a primitive's or an array's class
		}
		cls := c.u.ext.class(name)
		if cls == nil {
			return "", false
		}
		return fqName(cls) + "::class", true
	case '@':
		cls := c.u.ext.class(descClass(v.Ann.Type))
		if cls == nil {
			return "", false
		}
		return c.libAnnotationCall(cls, *v.Ann)
	case '[':
		fn, ok := arrayOfFun(param)
		if !ok {
			return "", false
		}
		var elems []string
		for _, e := range v.Elems {
			s, ok := c.libAnnotationArg(e, nil)
			if !ok {
				return "", false
			}
			elems = append(elems, s)
		}
		return fn + "(" + strings.Join(elems, ", ") + ")", true
	}
	return "", false
}
