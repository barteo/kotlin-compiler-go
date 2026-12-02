package vm

import (
	"strings"
	"testing"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// runClasses runs class Main's main among classes and returns its exit
// code and what it wrote to System.err.
func runClasses(t *testing.T, classes map[string][]byte) (int, string) {
	t.Helper()
	var out, errs strings.Builder
	m, err := New(Config{Classes: classes, Stdout: &out, Stderr: &errs})
	if err != nil {
		t.Fatal(err)
	}
	code := m.RunMain("Main", nil)
	return code, errs.String()
}

// newPoint emits new java/awt/Point; pop, which the runtime library
// can't link.
func newPoint(c *cf.Code) {
	c.New("java/awt/Point")
	c.Op(cf.POP)
}

const hintEnd = " is not in kc's runtime library yet (see docs/vm.md)\n"

// TestMissingAPIHint checks that an uncaught linkage error for a JDK API
// the runtime library lacks ends with a line naming the API, and that
// other linkage errors, and caught ones, don't.
func TestMissingAPIHint(t *testing.T) {
	tests := []struct {
		name    string
		classes func() map[string][]byte
		want    string // the hint's API, or "" for none
		errs    string // in stderr
	}{
		{"class", func() map[string][]byte {
			return mainClass("Main", func(c *cf.Code) { newPoint(c); c.Op(cf.RETURN) })
		}, "java.awt.Point", "java.lang.NoClassDefFoundError: java/awt/Point"},
		{"method", func() map[string][]byte {
			return mainClass("Main", func(c *cf.Code) {
				c.Sconst("x")
				c.Iconst(1)
				c.Invoke(cf.INVOKEVIRTUAL, "java/lang/String", "noSuch", "(I)V")
				c.Op(cf.RETURN)
			})
		}, "java.lang.String.noSuch(int)", "java.lang.NoSuchMethodError"},
		{"field", func() map[string][]byte {
			return mainClass("Main", func(c *cf.Code) {
				c.FieldInsn(cf.GETSTATIC, "java/lang/System", "noSuch", "I")
				c.Op(cf.POP)
				c.Op(cf.RETURN)
			})
		}, "java.lang.System.noSuch", "java.lang.NoSuchFieldError"},
		{"static initializer", func() map[string][]byte {
			cs := mainClass("Main", func(c *cf.Code) {
				c.FieldInsn(cf.GETSTATIC, "Init", "x", "I")
				c.Op(cf.POP)
				c.Op(cf.RETURN)
			})
			init := cf.NewClass(cf.AccPublic|cf.AccSuper, "Init", "java/lang/Object")
			init.AddField(cf.AccPublic|cf.AccStatic, "x", "I")
			// try { new Point } catch (Throwable e) { throw new RuntimeException(e) }
			code := init.NewMethod(cf.AccStatic, "<clinit>", "()V")
			s := code.Snapshot()
			start := code.Pos()
			newPoint(code)
			end := code.Pos()
			handler := cf.NewLabel()
			code.Op(cf.RETURN)
			code.Catch(s, [][2]int{{start, end}}, handler, "java/lang/Throwable")
			code.Place(handler)
			e := code.AllocLocal("Ljava/lang/Throwable;")
			code.Local(cf.ASTORE, e)
			code.New("java/lang/RuntimeException")
			code.Op(cf.DUP)
			code.Local(cf.ALOAD, e)
			code.Invoke(cf.INVOKESPECIAL, "java/lang/RuntimeException", "<init>", "(Ljava/lang/Throwable;)V")
			code.Op(cf.ATHROW)
			cs["Init"] = init.Bytes()
			return cs
		}, "java.awt.Point", "java.lang.ExceptionInInitializerError"},
		{"thread", func() map[string][]byte {
			cs := mainClass("Main", func(c *cf.Code) {
				c.New("java/lang/Thread")
				c.Op(cf.DUP)
				c.New("R")
				c.Op(cf.DUP)
				c.Invoke(cf.INVOKESPECIAL, "R", "<init>", "()V")
				c.Invoke(cf.INVOKESPECIAL, "java/lang/Thread", "<init>", "(Ljava/lang/Runnable;)V")
				c.Op(cf.DUP)
				c.Invoke(cf.INVOKEVIRTUAL, "java/lang/Thread", "start", "()V")
				c.Invoke(cf.INVOKEVIRTUAL, "java/lang/Thread", "join", "()V")
				c.Op(cf.RETURN)
			})
			r := cf.NewClass(cf.AccPublic|cf.AccSuper, "R", "java/lang/Object")
			r.Interfaces = []string{"java/lang/Runnable"}
			ctor := r.NewMethod(cf.AccPublic, "<init>", "()V")
			ctor.AllocLocal("LR;")
			ctor.Local(cf.ALOAD, 0)
			ctor.Invoke(cf.INVOKESPECIAL, "java/lang/Object", "<init>", "()V")
			ctor.Op(cf.RETURN)
			run := r.NewMethod(cf.AccPublic, "run", "()V")
			run.AllocLocal("LR;")
			newPoint(run)
			run.Op(cf.RETURN)
			cs["R"] = r.Bytes()
			return cs
		}, "java.awt.Point", "Exception in thread \"Thread-0\""},
		{"caught", func() map[string][]byte {
			return mainClass("Main", func(c *cf.Code) {
				s := c.Snapshot()
				start := c.Pos()
				newPoint(c)
				end := c.Pos()
				done, handler := cf.NewLabel(), cf.NewLabel()
				c.Jump(cf.GOTO, done)
				c.Catch(s, [][2]int{{start, end}}, handler, "java/lang/Throwable")
				c.Place(handler)
				c.Op(cf.POP)
				c.Place(done)
				c.Op(cf.RETURN)
			})
		}, "", ""},
		{"program class", func() map[string][]byte {
			return mainClass("Main", func(c *cf.Code) {
				c.New("com/example/Gone")
				c.Op(cf.POP)
				c.Op(cf.RETURN)
			})
		}, "", "java.lang.NoClassDefFoundError: com/example/Gone"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, errs := runClasses(t, tt.classes())
			if !strings.Contains(errs, tt.errs) {
				t.Errorf("stderr doesn't have %q:\n%s", tt.errs, errs)
			}
			if tt.want == "" {
				if strings.Contains(errs, "kc run:") {
					t.Errorf("unexpected hint:\n%s", errs)
				}
				return
			}
			want := "kc run: " + tt.want + hintEnd
			if !strings.HasSuffix(errs, want) || strings.Count(errs, "kc run:") != 1 {
				t.Errorf("stderr doesn't end with one %q:\n%s", want, errs)
			}
		})
	}
}
