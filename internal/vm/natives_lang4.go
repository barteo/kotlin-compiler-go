package vm

import (
	"sync"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// ClassValue, Class.getRecordComponents and RecordComponent, and two
// javax enums whose constants carry state: NestingKind and
// JavaFileObject.Kind.

// classValues is a ClassValue's payload: its values, by Class object.
type classValues struct {
	mu sync.Mutex
	m  map[*Object]Value
}

// classValuesMu guards making a ClassValue's payload.
var classValuesMu sync.Mutex

// recordComponent is a RecordComponent's payload.
type recordComponent struct {
	c  *Class
	rc cf.RecordComponent
}

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const (
		obj = "Ljava/lang/Object;"
		cl  = "Ljava/lang/Class;"
		str = "Ljava/lang/String;"
	)

	// ClassValue: get computes a class's value once; when threads race,
	// the first value stored wins, as in the JDK.
	values := func(o *Object) *classValues {
		classValuesMu.Lock()
		defer classValuesMu.Unlock()
		v, _ := o.native.(*classValues)
		if v == nil {
			v = &classValues{m: map[*Object]Value{}}
			o.native = v
		}
		return v
	}
	reg("java/lang/ClassValue",
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"get("+cl+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			cv := values(a[0].R)
			cv.mu.Lock()
			v, ok := cv.m[a[1].R]
			cv.mu.Unlock()
			if ok {
				return v, nil
			}
			v, exc := t.vcall(a[0].R, "computeValue", "("+cl+")"+obj, a[1])
			if exc != nil {
				return void, exc
			}
			cv.mu.Lock()
			defer cv.mu.Unlock()
			if old, ok := cv.m[a[1].R]; ok {
				return old, nil
			}
			cv.m[a[1].R] = v
			return v, nil
		}),
		"remove("+cl+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			cv := values(a[0].R)
			cv.mu.Lock()
			delete(cv.m, a[1].R)
			cv.mu.Unlock()
			return void, nil
		}),
	)

	// Records.
	const rcClass = "java/lang/reflect/RecordComponent"
	reg("java/lang/Record", "<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }))
	reg("java/lang/Class",
		"getRecordComponents()[L"+rcClass+";", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := classOf(a[0].R)
			if c.Super == nil || c.Super.Name != "java/lang/Record" {
				return void, nil
			}
			rcs := c.reflectInfo().Record
			out := make([]*Object, len(rcs))
			for i, rc := range rcs {
				o := t.vm.alloc(t.vm.mustLoad(rcClass))
				o.native = &recordComponent{c: c, rc: rc}
				out[i] = o
			}
			return Ref(t.vm.NewObjectArray(rcClass, out)), nil
		}),
	)
	rcOf := func(a []Value) *recordComponent { return a[0].R.native.(*recordComponent) }
	annots := func(t *Thread, a []Value) ([]*Object, *Object) { return t.annotations(rcOf(a).rc.Annots) }
	methods := []any{
		"getName()" + str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(rcOf(a).rc.Name), nil }),
		"getType()" + cl, nat(func(t *Thread, a []Value) (Value, *Object) {
			m, exc := t.descMirror(rcOf(a).rc.Desc)
			return Ref(m), exc
		}),
		"getGenericSignature()" + str, nat(func(t *Thread, a []Value) (Value, *Object) {
			if s := rcOf(a).rc.Sig; s != "" {
				return t.str(s), nil
			}
			return void, nil
		}),
		"getGenericType()Ljava/lang/reflect/Type;", nat(func(t *Thread, a []Value) (Value, *Object) {
			r := rcOf(a)
			g := descType(r.rc.Desc)
			if r.rc.Sig != "" {
				if fg := parseFieldSig(r.rc.Sig); fg != nil {
					g = fg.field
				}
			}
			o, exc := t.typeObj(g, t.classScope(r.c))
			return Ref(o), exc
		}),
		"getAccessor()Ljava/lang/reflect/Method;", nat(func(t *Thread, a []Value) (Value, *Object) {
			r := rcOf(a)
			if m := r.c.methods[r.rc.Name+"()"+r.rc.Desc]; m != nil {
				return Ref(t.methodObj(m)), nil
			}
			return void, nil
		}),
		"toString()" + str, nat(func(t *Thread, a []Value) (Value, *Object) {
			r := rcOf(a)
			return t.str(descTypeName(t.vm, r.rc.Desc) + " " + r.rc.Name), nil
		}),
		"getDeclaringRecord()" + cl, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(rcOf(a).c.Mirror()), nil }),
	}
	reg(rcClass, append(methods, annotationNatives(annots, annots)...)...)

	// javax.lang.model.element.NestingKind and javax.tools.JavaFileObject.Kind.
	reg("javax/lang/model/element/NestingKind",
		"isNested()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(enumOf(a[0].R).ordinal != 0), nil }),
	)
	clinits["javax/tools/JavaFileObject$Kind"] = func(t *Thread, c *Class) *Object {
		t.initBaseEnum(c)
		ext := map[string]string{"SOURCE": ".java", "CLASS": ".class", "HTML": ".html", "OTHER": ""}
		for _, o := range baseEnumConstants(c) {
			setField(o, "extension", Ref(t.vm.Intern(ext[GoString(enumOf(o).name)])))
		}
		return nil
	}
}
