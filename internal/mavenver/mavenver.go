// Package mavenver orders versions as Maven's ComparableVersion does, as
// kotlinc orders the versions of @IntroducedAt (version overloading).
package mavenver

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// Version is a version as Maven's ComparableVersion orders them:
// numbers numerically, and qualifiers, as alpha and rc, before the
// release, which is 1, 1.0 and 1-final alike.
type Version struct {
	S     string // as written
	items []item
}

type item struct {
	num  int
	qual string // "" for a number
	isQ  bool
}

// Parse parses version s.
func Parse(s string) Version {
	v := Version{S: s}
	t := strings.ToLower(s)
	for len(t) > 0 {
		r := rune(t[0])
		switch {
		case r == '.' || r == '-' || r == '_':
			t = t[1:]
		case unicode.IsDigit(r):
			j := 0
			for j < len(t) && unicode.IsDigit(rune(t[j])) {
				j++
			}
			n, _ := strconv.Atoi(t[:j])
			v.items = append(v.items, item{num: n})
			t = t[j:]
		default:
			j := 0
			for j < len(t) && !unicode.IsDigit(rune(t[j])) && !strings.ContainsRune(".-_", rune(t[j])) {
				j++
			}
			v.items = append(v.items, item{qual: t[:j], isQ: true})
			t = t[j:]
		}
	}
	// 1.0.0 and 1-final are 1.
	for len(v.items) > 0 && v.items[len(v.items)-1].isNull() {
		v.items = v.items[:len(v.items)-1]
	}
	return v
}

func (it item) isNull() bool {
	if !it.isQ {
		return it.num == 0
	}
	return qualRank(it.qual) == qualRank("")
}

// qualRank orders Maven's qualifiers; unknown ones come after them all,
// alphabetically.
func qualRank(q string) string {
	switch q {
	case "a", "alpha":
		return "0"
	case "b", "beta":
		return "1"
	case "m", "milestone":
		return "2"
	case "rc", "cr":
		return "3"
	case "snapshot":
		return "4"
	case "", "ga", "final", "release":
		return "5"
	case "sp":
		return "6"
	}
	return "7-" + q
}

// compare returns -1, 0 or 1 as item it is before, the same as or after
// item o, nil for an item that isn't there.
func (it *item) compare(o *item) int {
	switch {
	case it == nil && o == nil:
		return 0
	case it == nil:
		return -o.compare(nil)
	case o == nil:
		if !it.isQ {
			if it.num == 0 {
				return 0
			}
			return 1
		}
		return strings.Compare(qualRank(it.qual), qualRank(""))
	case !it.isQ && !o.isQ:
		switch {
		case it.num < o.num:
			return -1
		case it.num > o.num:
			return 1
		}
		return 0
	case !it.isQ:
		return 1 // a number is after a qualifier
	case !o.isQ:
		return -1
	}
	return strings.Compare(qualRank(it.qual), qualRank(o.qual))
}

func (v Version) Compare(o Version) int {
	for i := 0; i < len(v.items) || i < len(o.items); i++ {
		var a, b *item
		if i < len(v.items) {
			a = &v.items[i]
		}
		if i < len(o.items) {
			b = &o.items[i]
		}
		if r := a.compare(b); r != 0 {
			return r
		}
	}
	return 0
}

// Level is an older version of a version-overloaded function, which
// kotlinc keeps an overload for: the function without the parameters of
// the newer versions.
type Level struct {
	Version string // as written, "" for the parameters without a version
	Omitted []bool // by parameter: whether it is of a newer version
}

// Levels returns the older versions of a function whose parameters have
// versions, nil for a parameter without one, the newest first, as
// kotlinc writes their overloads: each version below the newest, and
// the initial one, of the parameters without a version.
func Levels(versions []*string) []Level {
	vs := make([]*Version, len(versions))
	var levels []Version
	for i, s := range versions {
		if s == nil {
			continue
		}
		v := Parse(*s)
		vs[i] = &v
		known := false
		for _, l := range levels {
			known = known || l.Compare(v) == 0
		}
		if !known {
			levels = append(levels, v)
		}
	}
	if len(levels) == 0 {
		return nil
	}
	slices.SortStableFunc(levels, Version.Compare)
	var out []Level
	for k := len(levels) - 2; k >= -1; k-- {
		l := Level{Omitted: make([]bool, len(vs))}
		if k >= 0 {
			l.Version = levels[k].S
		}
		for i, v := range vs {
			l.Omitted[i] = v != nil && (k < 0 || v.Compare(levels[k]) > 0)
		}
		out = append(out, l)
	}
	return out
}
