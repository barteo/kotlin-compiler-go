package vm

import (
	"io"
	"os"
	"sort"
	"strings"
	"testing"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/krt"
)

// TestNativeCoverage lists the runtime library's native methods that have
// no Go implementation, with KC_NATIVES=1 (or KC_NATIVES=prefix).
func TestNativeCoverage(t *testing.T) {
	filter := os.Getenv("KC_NATIVES")
	classes, err := krt.Classes()
	if err != nil {
		t.Fatal(err)
	}
	machine, err := New(Config{Stdout: io.Discard, Stderr: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	var missing []string
	total := 0
	for name, data := range classes {
		info, err := cf.Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range info.Methods {
			if m.Access&cf.AccNative == 0 {
				continue
			}
			total++
			key := name + "." + m.Name + m.Desc
			found := machine.HasNative(name, m.Name, m.Desc)
			if !found {
				missing = append(missing, key)
			}
		}
	}
	sort.Strings(missing)
	t.Logf("%d of %d natives implemented", total-len(missing), total)
	if filter != "" {
		for _, m := range missing {
			if filter == "1" || strings.HasPrefix(m, filter) {
				t.Log(m)
			}
		}
	}
}
