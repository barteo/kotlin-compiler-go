package classfile

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// SMAP is the source map of a class, as kotlinc writes it to the class's
// SourceDebugExtension attribute (JSR-45): code that inlined functions
// copied into the class has line numbers past the end of the class's
// source file, which its Kotlin stratum maps to the lines of the files
// the functions are in, and its KotlinDebug stratum to the lines of the
// calls they were copied for.
type SMAP struct {
	// Files are the source files, by their name and the internal name of
	// the class they were compiled to; the first is the class's own.
	Files []SMAPFile
	// Ranges are the Kotlin stratum's line ranges, in the order they were
	// mapped. The first is the class's own file's lines, mapped to
	// themselves.
	Ranges []SMAPRange
	// Keep is set on the map of a class that kotlinc writes one for even
	// without inlined code: that of a class of an inline function's code,
	// which its copies regenerate.
	Keep bool
}

// SMAPFile is a source file of an SMAP.
type SMAPFile struct {
	Name string // the file's name, as Main.kt
	Path string // the internal name of the class of its code, as p/MainKt
}

// SMAPRange maps Count lines of a file, from Src, to the class's lines
// from Out. Call is the line of the call in the class's own file that the
// code was inlined for, or 0 for none (the class's own lines, and
// kotlinc's synthetic lines of fake.kt).
type SMAPRange struct {
	File       int // index in Files
	Src, Count int
	Out        int
	Call       int
}

// The synthetic file of kotlinc's SMAPs: kotlinc marks the start of an
// inlined lambda whose first line is the line before it with a line of
// this file, so that a debugger sees the line change.
const (
	FakeFile = "fake.kt"
	FakePath = "kotlin/jvm/internal/FakeKt"
)

// NewSMAP returns the source map of a class compiled from file, the class
// path, whose source has lines lines (as kotlinc counts them: one more
// than the newlines).
func NewSMAP(file, path string, lines int) *SMAP {
	return &SMAP{
		Files:  []SMAPFile{{file, path}},
		Ranges: []SMAPRange{{File: 0, Src: 1, Count: lines, Out: 1}},
	}
}

// Clone returns a copy of the map, which mapping lines doesn't change.
func (s *SMAP) Clone() *SMAP {
	c := *s
	c.Files = append([]SMAPFile(nil), s.Files...)
	c.Ranges = append([]SMAPRange(nil), s.Ranges...)
	return &c
}

// Inlined reports whether the map has lines of inlined code.
func (s *SMAP) Inlined() bool { return s != nil && len(s.Ranges) > 1 }

// Written reports whether the class's SourceDebugExtension is written:
// the map has lines of inlined code, or is to be kept.
func (s *SMAP) Written() bool { return s.Inlined() || s != nil && s.Keep }

// file returns the index of a source file, adding it.
func (s *SMAP) file(f SMAPFile) int {
	for i, g := range s.Files {
		if g == f {
			return i
		}
	}
	s.Files = append(s.Files, f)
	return len(s.Files) - 1
}

// maxOut returns the highest line mapped.
func (s *SMAP) maxOut() int {
	m := 0
	for _, r := range s.Ranges {
		m = max(m, r.Out+r.Count-1)
	}
	return m
}

// Map returns the class's line for line of source file f, copied for the
// call at line call of the class's own file (0 for a synthetic line), as
// kotlinc's SourceMapper maps it: within the last or the first range of
// the file mapped for the same call that covers it, or extends to it by
// up to 10 lines if it is the last range of the class; else a new range
// after the class's last line.
func (s *SMAP) Map(f SMAPFile, line, call int) int {
	if line <= 0 {
		return 0
	}
	fi := s.file(f)
	top := s.maxOut()
	last, first := -1, -1
	for i, r := range s.Ranges {
		if r.File == fi && i > 0 {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	reuse := func(i int) bool {
		if i < 0 {
			return false
		}
		r := s.Ranges[i]
		limit := r.Count
		if top >= r.Out && top < r.Out+r.Count {
			limit += 10
		}
		return r.Call == call && line-r.Src >= 0 && line-r.Src < limit
	}
	i := -1
	switch {
	case reuse(last):
		i = last
	case reuse(first):
		i = first
	default:
		s.Ranges = append(s.Ranges, SMAPRange{File: fi, Src: line, Count: 1, Out: top + 1, Call: call})
		i = len(s.Ranges) - 1
	}
	r := &s.Ranges[i]
	r.Count = max(r.Count, line-r.Src+1)
	return r.Out + line - r.Src
}

// Resolve returns the source file and line of a line of the class: one in
// a range of the Kotlin stratum, or else the line of the class's own file.
func (s *SMAP) Resolve(out int) (SMAPFile, int) {
	for i := len(s.Ranges) - 1; i >= 0; i-- {
		r := s.Ranges[i]
		if out >= r.Out && out < r.Out+r.Count {
			return s.Files[r.File], r.Src + out - r.Out
		}
	}
	return s.Files[0], out
}

// ResolveCall returns the source file and line of a line of the class, as
// Resolve, and the line of the call in the class's own file that its
// range was inlined for, or 0.
func (s *SMAP) ResolveCall(out int) (SMAPFile, int, int) {
	for i := len(s.Ranges) - 1; i >= 0; i-- {
		r := s.Ranges[i]
		if out >= r.Out && out < r.Out+r.Count {
			return s.Files[r.File], r.Src + out - r.Out, r.Call
		}
	}
	return s.Files[0], out, 0
}

// Lines returns the number of lines of the class's own file.
func (s *SMAP) Lines() int {
	if len(s.Ranges) == 0 {
		return 0
	}
	return s.Ranges[0].Count
}

// String renders the map as kotlinc writes it: the Kotlin stratum's files
// and ranges, each file's in the order they were mapped, then the
// KotlinDebug stratum's calls of the ranges inlined for one.
func (s *SMAP) String() string {
	var b strings.Builder
	file := s.Files[0]
	fmt.Fprintf(&b, "SMAP\n%s\nKotlin\n*S Kotlin\n*F\n", file.Name)
	for i, f := range s.Files {
		fmt.Fprintf(&b, "+ %d %s\n%s\n", i+1, f.Name, f.Path)
	}
	b.WriteString("*L\n")
	var order []SMAPRange
	for fi := range s.Files {
		for _, r := range s.Ranges {
			if r.File == fi {
				order = append(order, r)
			}
		}
	}
	for _, r := range order {
		b.WriteString(strconv.Itoa(r.Src))
		b.WriteByte('#')
		b.WriteString(strconv.Itoa(r.File + 1))
		if r.Count != 1 {
			b.WriteByte(',')
			b.WriteString(strconv.Itoa(r.Count))
		}
		b.WriteByte(':')
		b.WriteString(strconv.Itoa(r.Out))
		b.WriteByte('\n')
	}
	debug := false
	for _, r := range order {
		debug = debug || r.Call > 0
	}
	if debug {
		fmt.Fprintf(&b, "*S KotlinDebug\n*F\n+ 1 %s\n%s\n*L\n", file.Name, file.Path)
		for _, r := range order {
			if r.Call <= 0 {
				continue
			}
			fmt.Fprintf(&b, "%d#1:%d", r.Call, r.Out)
			if r.Count != 1 {
				fmt.Fprintf(&b, ",%d", r.Count)
			}
			b.WriteByte('\n')
		}
	}
	b.WriteString("*E\n")
	return b.String()
}

// ParseSMAP reads the Kotlin stratum of an SMAP, and the call lines of its
// KotlinDebug stratum. A range's lines that the KotlinDebug stratum maps
// get its call; the class's own range is the first.
func ParseSMAP(text string) (*SMAP, error) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if len(lines) < 3 || lines[0] != "SMAP" {
		return nil, fmt.Errorf("SMAP: no header")
	}
	s := &SMAP{}
	stratum := ""
	section := ""
	ids := map[int]int{} // the stratum's file ids to indexes in Files
	debugIDs := map[int]bool{}
	var calls []SMAPRange // KotlinDebug: Call, Out, Count
	for i := 3; i < len(lines); i++ {
		l := lines[i]
		switch {
		case strings.HasPrefix(l, "*S "):
			stratum, section = strings.TrimSpace(l[3:]), ""
			continue
		case l == "*F" || l == "*L":
			section = l
			continue
		case l == "*E":
			stratum, section = "", ""
			continue
		case strings.HasPrefix(l, "*"), l == "":
			section = ""
			continue
		}
		switch {
		case section == "*F" && strings.HasPrefix(l, "+ "):
			rest := strings.TrimPrefix(l, "+ ")
			sp := strings.IndexByte(rest, ' ')
			if sp < 0 || i+1 >= len(lines) {
				return nil, fmt.Errorf("SMAP: bad file entry %q", l)
			}
			id, err := strconv.Atoi(rest[:sp])
			if err != nil {
				return nil, fmt.Errorf("SMAP: bad file entry %q", l)
			}
			f := SMAPFile{Name: rest[sp+1:], Path: lines[i+1]}
			i++
			if stratum == "Kotlin" {
				ids[id] = len(s.Files)
				s.Files = append(s.Files, f)
			} else if stratum == "KotlinDebug" {
				debugIDs[id] = true
			}
		case section == "*F":
			// A file entry without a path: "id name".
			sp := strings.IndexByte(l, ' ')
			id, err := strconv.Atoi(l[:max(sp, 0)])
			if sp < 0 || err != nil {
				return nil, fmt.Errorf("SMAP: bad file entry %q", l)
			}
			if stratum == "Kotlin" {
				ids[id] = len(s.Files)
				s.Files = append(s.Files, SMAPFile{Name: l[sp+1:]})
			}
		case section == "*L":
			r, err := parseRange(l)
			if err != nil {
				return nil, err
			}
			switch stratum {
			case "Kotlin":
				fi, ok := ids[r.File]
				if !ok {
					return nil, fmt.Errorf("SMAP: unknown file in %q", l)
				}
				r.File = fi
				s.Ranges = append(s.Ranges, r)
			case "KotlinDebug":
				// call#1:out[,count]: the range's Src is the call, and
				// its output lines are Out and Count.
				calls = append(calls, SMAPRange{Call: r.Src, Out: r.Out, Count: r.Count})
			}
		}
	}
	if len(s.Files) == 0 || len(s.Ranges) == 0 {
		return nil, fmt.Errorf("SMAP: no Kotlin stratum")
	}
	for _, c := range calls {
		for i := range s.Ranges {
			if r := &s.Ranges[i]; r.Out == c.Out {
				r.Call = c.Call
			}
		}
	}
	return s, nil
}

// parseRange reads a line section entry: src[#file][,count]:out[,inc].
func parseRange(l string) (SMAPRange, error) {
	bad := func() (SMAPRange, error) { return SMAPRange{}, fmt.Errorf("SMAP: bad line entry %q", l) }
	in, out, ok := strings.Cut(l, ":")
	if !ok {
		return bad()
	}
	r := SMAPRange{File: 1, Count: 1}
	if c := strings.IndexByte(in, ','); c >= 0 {
		n, err := strconv.Atoi(in[c+1:])
		if err != nil {
			return bad()
		}
		r.Count = n
		in = in[:c]
	}
	if h := strings.IndexByte(in, '#'); h >= 0 {
		n, err := strconv.Atoi(in[h+1:])
		if err != nil {
			return bad()
		}
		r.File = n
		in = in[:h]
	}
	n, err := strconv.Atoi(in)
	if err != nil {
		return bad()
	}
	r.Src = n
	if c := strings.IndexByte(out, ','); c >= 0 {
		// KotlinDebug's count is after the output line.
		k, err := strconv.Atoi(out[c+1:])
		if err != nil {
			return bad()
		}
		r.Count = k
		out = out[:c]
	}
	n, err = strconv.Atoi(out)
	if err != nil {
		return bad()
	}
	r.Out = n
	return r, nil
}

// smapChunks splits an SMAP into the strings of the
// @SourceDebugExtension annotation: each at most 65535 bytes, the
// longest a constant can be, cut between characters.
func smapChunks(s string) []string {
	const limit = 65535
	var out []string
	for len(s) > limit {
		k := limit
		for k > 0 && !utf8.RuneStart(s[k]) {
			k--
		}
		out = append(out, s[:k])
		s = s[k:]
	}
	return append(out, s)
}
