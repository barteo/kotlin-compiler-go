// Package wtf8 holds Java strings in Go strings. A Java string is a
// sequence of UTF-16 code units, and one may hold a surrogate that isn't
// half of a pair ("\uD800"), which UTF-8 can't encode. These strings are
// WTF-8: UTF-8, except that a lone surrogate is encoded as UTF-8 encodes
// any other code point below U+10000, in three bytes (ED A0..BF 80..BF).
// A surrogate pair is always encoded as its supplementary character, in
// four bytes, so a Java string has one encoding and Go's == and map keys
// compare Java strings correctly.
package wtf8

import (
	"unicode/utf16"
	"unicode/utf8"
)

// DecodeRune is utf8.DecodeRuneInString, except that it decodes a lone
// surrogate's three bytes as the surrogate.
func DecodeRune(s string) (rune, int) {
	r, n := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError && n == 1 && isSurrogateAt(s) {
		return rune(s[0]&0x0F)<<12 | rune(s[1]&0x3F)<<6 | rune(s[2]&0x3F), 3
	}
	return r, n
}

// isSurrogateAt reports whether s starts with a surrogate's three bytes.
func isSurrogateAt(s string) bool {
	return len(s) >= 3 && s[0] == 0xED && s[1] >= 0xA0 && s[1] <= 0xBF && s[2] >= 0x80 && s[2] <= 0xBF
}

// AppendRune appends a code point, or a UTF-16 code unit, to b. A low
// surrogate after a high one at b's end joins it into their pair.
func AppendRune(b []byte, r rune) []byte {
	if !utf16.IsSurrogate(r) {
		return utf8.AppendRune(b, r)
	}
	if r >= 0xDC00 && len(b) >= 3 {
		if h, n := DecodeRune(string(b[len(b)-3:])); n == 3 && h >= 0xD800 && h < 0xDC00 {
			return utf8.AppendRune(b[:len(b)-3], utf16.DecodeRune(h, r))
		}
	}
	return append(b, byte(0xE0|r>>12), byte(0x80|(r>>6)&0x3F), byte(0x80|r&0x3F))
}

// Concat returns a+b, joining a high surrogate at a's end and a low one at
// b's start into their pair.
func Concat(a, b string) string {
	if len(a) >= 3 && len(b) >= 3 && isSurrogateAt(a[len(a)-3:]) && isSurrogateAt(b) {
		h, _ := DecodeRune(a[len(a)-3:])
		l, _ := DecodeRune(b)
		if h < 0xDC00 && l >= 0xDC00 {
			return a[:len(a)-3] + string(utf16.DecodeRune(h, l)) + b[3:]
		}
	}
	return a + b
}

// UTF16 returns s's UTF-16 code units.
func UTF16(s string) []uint16 {
	cs := make([]uint16, 0, len(s))
	for i := 0; i < len(s); {
		if c := s[i]; c < utf8.RuneSelf {
			cs = append(cs, uint16(c))
			i++
			continue
		}
		r, n := DecodeRune(s[i:])
		if r >= 0x10000 {
			a, b := utf16.EncodeRune(r)
			cs = append(cs, uint16(a), uint16(b))
		} else {
			cs = append(cs, uint16(r))
		}
		i += n
	}
	return cs
}

// Len returns the number of UTF-16 code units of s, Java's length().
func Len(s string) int {
	n := 0
	for i := 0; i < len(s); {
		if s[i] < utf8.RuneSelf {
			n++
			i++
			continue
		}
		r, w := DecodeRune(s[i:])
		if r >= 0x10000 {
			n++
		}
		n++
		i += w
	}
	return n
}

// FromUTF16 returns the string of UTF-16 code units.
func FromUTF16(cs []uint16) string {
	b := make([]byte, 0, len(cs))
	for _, c := range cs {
		b = AppendRune(b, rune(c))
	}
	return string(b)
}
