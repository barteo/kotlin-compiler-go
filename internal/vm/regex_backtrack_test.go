package vm

import (
	"testing"
)

func TestBacktrack(t *testing.T) {
	cases := []struct {
		re, s string
		flags int32
		want  string // all matches, groups joined
	}{
		{`\$(?!default).*?(?=\$|$)`, "foo$bar$default$x", 0, "[$bar] [$x]"},
		{`(\w)\1`, "aabbcd", 0, "[aa a] [bb b]"},
		{`(?<=a)b`, "ab cb ab", 0, "[b] [b]"},
		{`(?<!a)b`, "ab cb ab", 0, "[b]"},
		{`(?<x>\d+)-\k<x>`, "12-12 3-4", 0, "[12-12 12]"},
		{`a++b`, "aaab", 0, "[aaab]"},
		{`a++a`, "aaaa", 0, ""},
		{`(?>a|ab)c`, "abc ac", 0, "[ac]"},
		{`(a)|b`, "ab", 0, "[a a] [b -]"},
		{`x*`, "axx", 0, "[] [xx] []"},
		{`(?i)(ab)\1`, "abAB", 0, "[abAB ab]"},
		{`[a-z&&[^aeiou]]+`, "hello", 0, "[h] [ll]"},
		{`^\w+(?=\.)`, "a.b\nc.d", reMultiline, "[a] [c]"},
		{`\Gab`, "ababxab", 0, "[ab] [ab]"},
	}
	for _, c := range cases {
		re, err := compileBacktrack(c.re, c.flags)
		if err != "" {
			t.Errorf("%s: %s", c.re, err)
			continue
		}
		got := ""
		for _, m := range re.FindAllStringSubmatchIndex(c.s, -1) {
			if got != "" {
				got += " "
			}
			got += "["
			for g := 0; g < len(m)/2; g++ {
				if g > 0 {
					got += " "
				}
				if m[2*g] < 0 {
					got += "-"
				} else {
					got += c.s[m[2*g]:m[2*g+1]]
				}
			}
			got += "]"
		}
		if got != c.want {
			t.Errorf("%s on %q: got %s, want %s", c.re, c.s, got, c.want)
		}
	}
	re, _ := compileBacktrack(`(?=a)\w+`, 0)
	if !re.anchoredFull().MatchString("abc") || re.anchoredFull().MatchString("bc") {
		t.Error("full match")
	}
}
