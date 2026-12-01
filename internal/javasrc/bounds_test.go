package javasrc

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// boundsSrc has nullability annotations on type parameters' bounds: on
// an Object, a class, an interface and a qualified bound, and on one of
// several bounds.
const boundsSrc = `package p;
import java.lang.annotation.*;
@Target(ElementType.TYPE_USE) @interface NotNull {}
@Target(ElementType.TYPE_USE) @interface Nullable {}
public class K<A, B extends @NotNull Object, C extends @Nullable Number> {
	public static <T extends @NotNull Comparable<T>> T cmp(T a) { return a; }
	public static <T, U extends Object & @NotNull Comparable<U>> U two(U a) { return a; }
	public static <T extends java.lang.@NotNull Object> T qual(T a) { return a; }
	public static <T> T none(T a) { return a; }
}
`

// TestBoundAnnotations checks that Info gives the nullability annotations
// on type parameters' bounds as class files do, by javac.
func TestBoundAnnotations(t *testing.T) {
	f, err := Parse("p/K.java", boundsSrc)
	if err != nil {
		t.Fatal(err)
	}
	src, err := NewSet([]*File{f}).Info("p/K")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"K": "[[] [Lp/NotNull;] [Lp/Nullable;]]", "cmp": "[[Lp/NotNull;]]",
		"two": "[[] [Lp/NotNull;]]", "qual": "[[Lp/NotNull;]]", "none": "[]"}
	check := func(what string, info *classfile.Info) {
		got := map[string]string{"K": fmt.Sprint(info.BoundAnnotations)}
		for _, m := range info.Methods {
			if _, ok := want[m.Name]; ok {
				got[m.Name] = fmt.Sprint(m.BoundAnnotations)
			}
		}
		for k, w := range want {
			if got[k] != w {
				t.Errorf("%s: %s: got %s, want %s", what, k, got[k], w)
			}
		}
	}
	check("source", src)

	javac, err := exec.LookPath("javac")
	if err != nil {
		t.Skip("javac not found on PATH")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "K.java")
	if err := os.WriteFile(path, []byte(boundsSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(javac, "-d", dir, path).CombinedOutput(); err != nil {
		t.Fatalf("javac: %v\n%s", err, out)
	}
	b, err := os.ReadFile(filepath.Join(dir, "p", "K.class"))
	if err != nil {
		t.Fatal(err)
	}
	cls, err := classfile.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	check("javac", cls)
}

// typeNullsSrc has nullability type annotations inside the types of
// fields, methods' results and parameters, and supertypes: on type
// arguments, wildcards and their bounds, array dimensions, qualified
// types, an inner class's arguments, and a vararg's element and array.
const typeNullsSrc = `package p;
import java.lang.annotation.*;
import java.util.*;
@Target(ElementType.TYPE_USE) @interface NotNull {}
@Target(ElementType.TYPE_USE) @interface Nullable {}
public abstract class T<E> extends AbstractList<@Nullable E> implements Comparable<T<@NotNull String>> {
	public class In<U> { public List<@Nullable U> u; }
	public static class St<U> {}
	public List<@NotNull String> args;
	public Map<@Nullable String, List<@NotNull E>> nested;
	public List<? extends @Nullable Number> ext;
	public List<@NotNull ?> wild;
	public List<? super @NotNull E> sup;
	public String @Nullable [] @NotNull [] dims;
	public String @Nullable [] elems;
	public java.lang.@Nullable String qual;
	public List<java.lang.@Nullable String @NotNull []> argArray;
	public T<E>.In<@Nullable String> inner;
	public St<@Nullable String> st;
	public abstract List<@Nullable E> ret();
	public abstract int @Nullable [] prim();
	public abstract void params(List<@NotNull E> a, int b, Map<String, @Nullable E> c);
	public abstract void varargs(List<@Nullable String> a, String @Nullable ... b);
}
`

// Not compared: an annotation before an array type, @NotNull String [] f,
// which javac writes on its element, as a type annotation where its class
// is one, but Info keeps as the declaration's, which the checker reads on
// the element where its class is a type annotation (check.typeUseOf).

// TestTypeNulls checks that Info gives the nullability type annotations
// inside members' and supertypes' types as javac's class files do.
func TestTypeNulls(t *testing.T) {
	f, err := Parse("p/T.java", typeNullsSrc)
	if err != nil {
		t.Fatal(err)
	}
	src, err := NewSet([]*File{f}).Info("p/T")
	if err != nil {
		t.Fatal(err)
	}
	javac, err := exec.LookPath("javac")
	if err != nil {
		t.Skip("javac not found on PATH")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "T.java")
	if err := os.WriteFile(path, []byte(typeNullsSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(javac, "-d", dir, path).CombinedOutput(); err != nil {
		t.Fatalf("javac: %v\n%s", err, out)
	}
	b, err := os.ReadFile(filepath.Join(dir, "p", "T.class"))
	if err != nil {
		t.Fatal(err)
	}
	cls, err := classfile.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	nulls := func(info *classfile.Info) map[string]string {
		m := map[string]string{"class": fmt.Sprint(info.TypeNulls)}
		for _, f := range info.Fields {
			m[f.Name] = fmt.Sprint(f.TypeNulls)
		}
		for _, f := range info.Methods {
			if f.Name != "<init>" {
				m[f.Name] = fmt.Sprint(f.TypeNulls)
			}
		}
		return m
	}
	got, want := nulls(src), nulls(cls)
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s: got %s, want %s", k, got[k], w)
		}
	}
	if want["args"] == "[]" || want["class"] == "[]" {
		t.Errorf("javac's class file has no type annotations: %v", want)
	}
}
