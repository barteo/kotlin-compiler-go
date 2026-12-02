package check

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestContracts checks the contract kinds that Kotlin 2.3 turned on, in
// testdata/contracts, against the errors kotlinc 2.5 reports of them,
// which a line names in a comment at its end: holdsIn and its smart
// casts in the lambda (holds.kt), cond implies returnsNotNull() and !is
// conditions (condret.kt), contracts of accessors, of extensions, of
// members, of context properties, and of erased types (accessors.kt), of
// operators (ops.kt), where they aren't allowed (notallowed.kt,
// CONTRACT_NOT_ALLOWED), and the descriptions kotlinc rejects, whose
// effects are dropped (desc.kt, ERROR_IN_CONTRACT_DESCRIPTION).
func TestContracts(t *testing.T) {
	files, _ := filepath.Glob("testdata/contracts/*.kt")
	if len(files) == 0 {
		t.Fatal("no testdata/contracts/*.kt")
	}
	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			b, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			var want []string
			for i, line := range strings.Split(string(b), "\n") {
				if _, names, ok := strings.Cut(line, " // "); ok {
					for _, n := range strings.Fields(names) {
						want = append(want, fmt.Sprintf("%d:%s", i+1, n))
					}
				}
			}
			sort.Strings(want)
			if got := checkErrorNames(t, string(b)); strings.Join(got, " ") != strings.Join(want, " ") {
				t.Errorf("got  %v\nwant %v", got, want)
			}
		})
	}
}
