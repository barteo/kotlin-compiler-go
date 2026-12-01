package vm

import (
	"strings"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// sun.misc.Unsafe has only allocateInstance in krt, which libraries
// such as gson use to make objects of classes without a no-arguments
// constructor.

func init() {
	const u = "sun/misc/Unsafe"
	clinits[u] = func(t *Thread, c *Class) *Object {
		setStatic(c, "theUnsafe", Ref(t.vm.alloc(c)))
		return nil
	}
	reg(u, "allocateInstance(Ljava/lang/Class;)Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) {
		if a[1].R == nil {
			return Value{}, t.npe("")
		}
		c := classOf(a[1].R)
		if c.prim != 0 || c.IsArray() || c.Access&(cf.AccAbstract|cf.AccInterface) != 0 || c.Name == "java/lang/Class" {
			return Value{}, t.throwNew("java/lang/InstantiationException", strings.ReplaceAll(c.Name, "/", "."))
		}
		if exc := t.initClass(c); exc != nil {
			return Value{}, exc
		}
		return Ref(t.vm.alloc(c)), nil
	}))
}
