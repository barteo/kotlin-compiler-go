package check

import (
	"slices"
	"testing"
)

// TestOnlyInputTypesPosition checks where TYPE_INFERENCE_ONLY_INPUT_TYPES_ERROR
// is, against kotlinc 2.5.0: at the name of the function called, a
// member's too, not at its arguments, and at an operator.
func TestOnlyInputTypesPosition(t *testing.T) {
	const src = `fun f(l: List<String>, j: java.util.ArrayList<String>, m: Map<String, Int>) {
    l.contains(1)
    l.indexOf(1)
    j.contains(1)
    m.get(1)
    m.containsKey(1)
    1 in l
}
`
	got := checkErrors(t, src, true)
	want := []string{
		"2:7:TYPE_INFERENCE_ONLY_INPUT_TYPES_ERROR",
		"3:7:TYPE_INFERENCE_ONLY_INPUT_TYPES_ERROR",
		"4:7:TYPE_INFERENCE_ONLY_INPUT_TYPES_ERROR",
		"5:7:TYPE_INFERENCE_ONLY_INPUT_TYPES_ERROR",
		"6:7:TYPE_INFERENCE_ONLY_INPUT_TYPES_ERROR",
		"7:7:TYPE_INFERENCE_ONLY_INPUT_TYPES_ERROR",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}
