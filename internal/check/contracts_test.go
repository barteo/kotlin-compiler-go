package check

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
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

// TestContractStatementErrors checks the statements of a contract's
// lambda that describe no effect against kotlinc 2.5.0's errors: a
// condition or a value is resolved as code but not reported, and the
// error of another is at a qualified call's or property's selector, else
// at the statement's start.
func TestContractStatementErrors(t *testing.T) {
	const src = `@file:OptIn(kotlin.contracts.ExperimentalContracts::class)
import kotlin.contracts.*

fun a(x: String?, l: List<Int>, b: Boolean): Boolean {
    contract {
        x?.length
        l[0]
        x.hashCode()
        x is String
        "s$x"
        returns(true)
        l.size
        x?.toString()?.trim()
        (x)
        x + 1
        b && x == null
        null
        returns(true) implies (b == true)
        (returns(true) implies (x == "a"))
        x is Unresolved
        1
    }
    return true
}
`
	got := checkErrors(t, src, true)
	want := []string{
		"6:12:ERROR_IN_CONTRACT_DESCRIPTION",
		"7:9:ERROR_IN_CONTRACT_DESCRIPTION",
		"8:11:ERROR_IN_CONTRACT_DESCRIPTION",
		"10:9:ERROR_IN_CONTRACT_DESCRIPTION",
		"12:11:ERROR_IN_CONTRACT_DESCRIPTION",
		"13:24:ERROR_IN_CONTRACT_DESCRIPTION",
		"15:9:ERROR_IN_CONTRACT_DESCRIPTION",
		"18:9:ERROR_IN_CONTRACT_DESCRIPTION",
		"19:10:ERROR_IN_CONTRACT_DESCRIPTION",
		"20:14:UNRESOLVED_REFERENCE",
		"21:9:ERROR_IN_CONTRACT_DESCRIPTION",
	}
	slices.Sort(want) // as checkErrors sorts them
	if !slices.Equal(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}
