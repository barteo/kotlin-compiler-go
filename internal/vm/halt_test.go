package vm

import (
	"io"
	"testing"
	"time"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// mainClass returns a class whose main's code body emits.
func mainClass(name string, body func(c *cf.Code)) map[string][]byte {
	c := cf.NewClass(cf.AccPublic|cf.AccSuper, name, "java/lang/Object")
	code := c.NewMethod(cf.AccPublic|cf.AccStatic, "main", "([Ljava/lang/String;)V")
	code.AllocLocal("[Ljava/lang/String;")
	body(code)
	if err := code.Err(); err != nil {
		panic(err)
	}
	return map[string][]byte{name: c.Bytes()}
}

// TestHaltBackwardBranches checks that a thread spinning in a loop that
// branches back with each kind of branch instruction stops when the VM
// halts.
func TestHaltBackwardBranches(t *testing.T) {
	loops := map[string]func(c *cf.Code){
		"ifne": func(c *cf.Code) {
			c.AllocLocal("I")
			c.Iconst(1)
			c.Local(cf.ISTORE, 1)
			l := cf.NewLabel()
			c.Place(l)
			c.Local(cf.ILOAD, 1)
			c.Jump(cf.IFNE, l)
			c.Op(cf.RETURN)
		},
		"if_icmplt on two locals": func(c *cf.Code) {
			c.AllocLocal("I")
			c.AllocLocal("I")
			c.Iconst(0)
			c.Local(cf.ISTORE, 1)
			c.Iconst(1)
			c.Local(cf.ISTORE, 2)
			l := cf.NewLabel()
			c.Place(l)
			c.Local(cf.ILOAD, 1)
			c.Local(cf.ILOAD, 2)
			c.Jump(cf.IF_ICMPLT, l)
			c.Op(cf.RETURN)
		},
		"if_icmplt on a constant": func(c *cf.Code) {
			c.AllocLocal("I")
			c.Iconst(0)
			c.Local(cf.ISTORE, 1)
			l := cf.NewLabel()
			c.Place(l)
			c.Local(cf.ILOAD, 1)
			c.Iconst(5)
			c.Jump(cf.IF_ICMPLT, l)
			c.Op(cf.RETURN)
		},
		"i2l lcmp ifle": func(c *cf.Code) {
			c.AllocLocal("J")
			c.AllocLocal("I")
			c.Lconst(0)
			c.Local(cf.LSTORE, 1)
			c.Iconst(0)
			c.Local(cf.ISTORE, 3)
			l := cf.NewLabel()
			c.Place(l)
			c.Local(cf.LLOAD, 1)
			c.Local(cf.ILOAD, 3)
			c.Op(cf.I2L)
			c.Op(cf.LCMP)
			c.Jump(cf.IFLE, l)
			c.Op(cf.RETURN)
		},
		"ifnonnull": func(c *cf.Code) {
			l := cf.NewLabel()
			c.Place(l)
			c.Local(cf.ALOAD, 0)
			c.Jump(cf.IFNONNULL, l)
			c.Op(cf.RETURN)
		},
		"tableswitch": func(c *cf.Code) {
			l, out := cf.NewLabel(), cf.NewLabel()
			c.Place(l)
			c.Iconst(5)
			c.TableSwitch(0, l, []*cf.Label{out})
			c.Place(out)
			c.Op(cf.RETURN)
		},
		"lookupswitch": func(c *cf.Code) {
			l, out := cf.NewLabel(), cf.NewLabel()
			c.Place(l)
			c.Iconst(5)
			c.LookupSwitch(l, []int32{0}, []*cf.Label{out})
			c.Place(out)
			c.Op(cf.RETURN)
		},
	}
	for name, body := range loops {
		t.Run(name, func(t *testing.T) {
			m, err := New(Config{Classes: mainClass("Loop", body), Stdout: io.Discard, Stderr: io.Discard})
			if err != nil {
				t.Fatal(err)
			}
			done := make(chan int, 1)
			go func() { done <- m.RunMain("Loop", nil) }()
			time.Sleep(50 * time.Millisecond)
			m.Halt(3)
			select {
			case code := <-done:
				if code != 3 {
					t.Errorf("exit code %d, want 3", code)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("the loop didn't stop")
			}
		})
	}
}
