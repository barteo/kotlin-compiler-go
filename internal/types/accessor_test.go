package types

import (
	"strings"
	"testing"
)

// TestAccessorNames holds GetterName and SetterName to the names that
// the plain concatenation gives, which they are made without.
func TestAccessorNames(t *testing.T) {
	for _, p := range []string{"a", "x1", "name", "Name", "URL", "isOpen", "isopen", "is", "iso", "_x", "$y", "1a", "élan", "ß", "zed"} {
		get, set := "get"+strings.ToUpper(p[:1])+p[1:], "set"+strings.ToUpper(p[:1])+p[1:]
		if isPrefixed(p) {
			get, set = p, "set"+p[2:]
		}
		if g := GetterName(p); g != get {
			t.Errorf("GetterName(%q) = %q, want %q", p, g, get)
		}
		if s := SetterName(p); s != set {
			t.Errorf("SetterName(%q) = %q, want %q", p, s, set)
		}
	}
}
