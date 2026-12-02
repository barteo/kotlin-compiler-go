package wtf8

import (
	"slices"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	for _, cs := range [][]uint16{
		{},
		{'a', 0xD800, 'b'},
		{0xD83D, 0xDE00},
		{0xDC00, 0xD800},
		{0xD800, 0xD800, 0xDC00},
		{0xDBFF},
		{0xE9, 0x20AC, 0xFFFD},
	} {
		s := FromUTF16(cs)
		if got := UTF16(s); !slices.Equal(got, cs) {
			t.Errorf("UTF16(FromUTF16(%x)) = %x", cs, got)
		}
		if Len(s) != len(cs) {
			t.Errorf("Len(FromUTF16(%x)) = %d", cs, Len(s))
		}
	}
}

func TestPairsAreCanonical(t *testing.T) {
	pair := FromUTF16([]uint16{0xD83D, 0xDE00})
	if pair != "\U0001F600" {
		t.Errorf("pair = %q", pair)
	}
	hi, lo := FromUTF16([]uint16{0xD83D}), FromUTF16([]uint16{0xDE00})
	if got := Concat(hi, lo); got != pair {
		t.Errorf("Concat = %q", got)
	}
	if got := Concat("a"+hi, lo+"b"); got != "a"+pair+"b" {
		t.Errorf("Concat = %q", got)
	}
	if got := Concat(lo, hi); got != lo+hi {
		t.Errorf("Concat(lo, hi) = %q", got)
	}
	if got := string(AppendRune(AppendRune(nil, 0xD83D), 0xDE00)); got != pair {
		t.Errorf("AppendRune = %q", got)
	}
}

func TestDecodeRune(t *testing.T) {
	s := FromUTF16([]uint16{0xDFFF})
	if r, n := DecodeRune(s); r != 0xDFFF || n != 3 {
		t.Errorf("DecodeRune = %x, %d", r, n)
	}
	if r, n := DecodeRune("\xff"); r != 0xFFFD || n != 1 {
		t.Errorf("DecodeRune(invalid) = %x, %d", r, n)
	}
}
