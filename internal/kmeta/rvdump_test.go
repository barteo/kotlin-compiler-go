package kmeta

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// TestDumpReturnValues prints the return value statuses of the
// declarations of the class files under the directories named by
// $KMETA_RV_DUMP (separated by commas), for comparing kc's metadata with
// kotlinc's while developing. It is skipped without it.
func TestDumpReturnValues(t *testing.T) {
	dirs := os.Getenv("KMETA_RV_DUMP")
	if dirs == "" {
		t.Skip("set KMETA_RV_DUMP to directories of class files to dump")
	}
	for _, dir := range strings.Split(dirs, ",") {
		filepath.Walk(dir, func(path string, fi os.FileInfo, err error) error {
			if err != nil || !strings.HasSuffix(path, ".class") {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			info, err := classfile.Parse(data)
			if err != nil || info.Kotlin == nil {
				return nil
			}
			rel, _ := filepath.Rel(dir, path)
			fmt.Print(dumpReturnValues(rel, info.Kotlin))
			return nil
		})
	}
}

// dumpReturnValues lists the return value status of each function,
// property and constructor of m, one per line, prefixed with name.
func dumpReturnValues(name string, m *classfile.KotlinMeta) string {
	var b strings.Builder
	var funcs []*Function
	var props []*Property
	switch m.K {
	case KindClassFile:
		c, err := ReadClass(m)
		if err != nil {
			return ""
		}
		for i, k := range c.Ctors {
			fmt.Fprintf(&b, "%s: <init>#%d %d\n", name, i, k.ReturnValue())
		}
		funcs, props = c.Funcs, c.Props
	case KindFileFacade, KindMultiFilePart:
		p, err := ReadPackage(m)
		if err != nil {
			return ""
		}
		all, err := p.All()
		if err != nil {
			return ""
		}
		funcs, props = all.Funcs, all.Props
	}
	for _, f := range funcs {
		fmt.Fprintf(&b, "%s: fun %s %d\n", name, f.Name, f.ReturnValue())
		if len(f.ResultOf) > 0 || len(f.Returned) > 0 {
			fmt.Fprintf(&b, "%s: fun %s resultOf %v returned %v\n", name, f.Name, f.ResultOf, f.Returned)
		}
	}
	for _, p := range props {
		fmt.Fprintf(&b, "%s: val %s %d\n", name, p.Name, p.ReturnValue())
	}
	return b.String()
}
