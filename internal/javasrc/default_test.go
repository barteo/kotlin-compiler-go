package javasrc

import (
	"fmt"
	"testing"
)

const defaultsSrc = `package p;

public @interface A {
    enum E { X, Y }
    java.lang.String s() default "a\"b";
    boolean z() default true;
    int i() default -3;
    long j() default 0x10L;
    char c() default 'q';
    double d() default 1.5;
    float f() default -2f;
    E e() default E.Y;
    java.lang.String[] arr() default {"x", "y"};
    int[] one() default 7;
    E[] none() default {};
    java.lang.Class<?> k() default Object.class;
    int expr() default 1 + 2;
    java.lang.String plain();
}
`

// TestAnnotationDefaults checks that Info evaluates literal default
// values, and marks any other as there without a value.
func TestAnnotationDefaults(t *testing.T) {
	f, err := Parse("p/A.java", defaultsSrc)
	if err != nil {
		t.Fatal(err)
	}
	info, err := NewSet([]*File{f}).Info("p/A")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"s":     `{115 a"b [ ]  <nil> []}`,
		"z":     "{90 1 [ ]  <nil> []}",
		"i":     "{73 -3 [ ]  <nil> []}",
		"j":     "{74 16 [ ]  <nil> []}",
		"c":     "{67 113 [ ]  <nil> []}",
		"d":     "{68 1.5 [ ]  <nil> []}",
		"f":     "{70 -2 [ ]  <nil> []}",
		"e":     "{101 <nil> [Lp/A$E; Y]  <nil> []}",
		"arr":   `{91 <nil> [ ]  <nil> [{115 x [ ]  <nil> []} {115 y [ ]  <nil> []}]}`,
		"one":   "{91 <nil> [ ]  <nil> [{73 7 [ ]  <nil> []}]}",
		"none":  "{91 <nil> [ ]  <nil> []}",
		"k":     "{0 <nil> [ ]  <nil> []}",
		"expr":  "{0 <nil> [ ]  <nil> []}",
		"plain": "none",
	}
	for _, m := range info.Methods {
		w, ok := want[m.Name]
		if !ok {
			continue
		}
		got := "none"
		if m.Default != nil {
			got = fmt.Sprint(*m.Default)
		}
		if got != w {
			t.Errorf("%s: got %s, want %s", m.Name, got, w)
		}
	}
}
