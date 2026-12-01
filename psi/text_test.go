package psi

import "testing"

func TestSourceText(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"", ""},
		{"package a\n\nfun f() = 1\n", "package a\n\nfun f() = 1\n"},
		{"package a\r\n\r\nfun f() = 1\r\n", "package a\n\nfun f() = 1\n"},
		{"package a\r\rfun f() = 1\r", "package a\n\nfun f() = 1\n"},
		{"val s = \"\"\"a\r\nb\"\"\"\n\r", "val s = \"\"\"a\nb\"\"\"\n\n"},
	} {
		if got := SourceText([]byte(tc.in)); got != tc.want {
			t.Errorf("SourceText(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
