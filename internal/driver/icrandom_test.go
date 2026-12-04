package driver

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// TestICRandom edits the files of corpora at random, and compiles each
// edit incrementally and clean, requiring the same classes (icModule's
// compile). An edit that breaks the module must break both compiles, and
// is then undone. $KC_IC_STEPS is the number of edits per corpus (default
// 12) and $KC_IC_SEED the seed.
func TestICRandom(t *testing.T) {
	opts := icOptions(t)
	steps := 12
	if s := os.Getenv("KC_IC_STEPS"); s != "" {
		steps, _ = strconv.Atoi(s)
	}
	seed := uint64(1)
	if s := os.Getenv("KC_IC_SEED"); s != "" {
		seed, _ = strconv.ParseUint(s, 10, 64)
	}
	corpora := determinismCorpora(t)
	for name, srcs := range corpora {
		if len(srcs) < 4 {
			continue
		}
		if os.Getenv("KC_CORPUS") != "" && !strings.HasPrefix(name, "corpus/") {
			continue
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			copts := corpusOptions(srcs, opts.ClassPath[0])
			copts.Jobs = 4
			icRandom(t, copts, srcs, steps, seed)
		})
	}
}

var (
	intLit    = regexp.MustCompile(`\b[0-9]+\b`)
	strLit    = regexp.MustCompile(`"[a-z ]+"`)
	typeRef   = regexp.MustCompile(`: (Int|String|Boolean|Long)\b`)
	modifier  = regexp.MustCompile(`\b(private|internal|protected|open|override|inline|data|const|abstract|public) `)
	valVar    = regexp.MustCompile(`\b(val|var) `)
	pkgClause = regexp.MustCompile(`(?m)^package ([\w.]+)`)
)

func icRandom(t *testing.T, opts Options, srcs []string, steps int, seed uint64) {
	m := newICModule(t, opts)
	// The corpus's files, copied, by their path relative to their root.
	root := commonDir(srcs)
	texts := map[string]string{}
	for _, p := range srcs {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		rel, _ := filepath.Rel(root, p)
		texts[rel] = string(b)
		m.write(rel, string(b))
	}
	if _, err := m.compile(); err != nil {
		t.Skipf("compile: %v", err)
	}
	rng := rand.New(rand.NewPCG(seed, 7))
	var added []string
	incremental, whole, broken := 0, 0, 0
	for step := range steps {
		names := make([]string, 0, len(texts))
		for n := range texts {
			names = append(names, n)
		}
		sortStrings(names)
		name := names[rng.IntN(len(names))]
		old := texts[name]
		text, what := randomEdit(rng, old, step)
		var undo func()
		switch {
		case what == "new file":
			pkg := ""
			if m := pkgClause.FindStringSubmatch(old); m != nil {
				pkg = "package " + m[1] + "\n\n"
			}
			n := filepath.Join(filepath.Dir(name), fmt.Sprintf("IcNew%d.kt", step))
			texts[n] = pkg + fmt.Sprintf("fun icNew%d() = %d\n\nclass IcNew%d { val v = %d }\n", step, step, step, step)
			m.write(n, texts[n])
			added = append(added, n)
			undo = func() { delete(texts, n); m.remove(n) }
		case what == "remove file" && len(added) > 0:
			n := added[len(added)-1]
			added = added[:len(added)-1]
			saved := texts[n]
			delete(texts, n)
			m.remove(n)
			undo = func() { texts[n] = saved; m.write(n, saved) }
		case text == old:
			continue
		default:
			texts[name] = text
			m.write(name, text)
			undo = func() { texts[name] = old; m.write(name, old) }
		}
		stats, err := m.compile()
		if t.Failed() {
			t.Fatalf("step %d: %s of %s: %s", step, what, name, m.describe(stats))
		}
		if err != nil {
			broken++
			undo()
			if _, err := m.compile(); err != nil {
				t.Fatalf("step %d: undoing %s of %s: %v", step, what, name, err)
			}
			if t.Failed() {
				t.Fatalf("step %d: undoing %s of %s", step, what, name)
			}
			continue
		}
		if stats.Whole != "" {
			whole++
		} else {
			incremental++
		}
	}
	t.Logf("%d edits: %d incremental, %d whole, %d broke the module", steps, incremental, whole, broken)
}

// randomEdit returns text edited at random, and what the edit was.
func randomEdit(rng *rand.Rand, text string, step int) (string, string) {
	replace := func(re *regexp.Regexp, f func(string) string) string {
		locs := re.FindAllStringIndex(text, -1)
		if len(locs) == 0 {
			return text
		}
		l := locs[rng.IntN(len(locs))]
		return text[:l[0]] + f(text[l[0]:l[1]]) + text[l[1]:]
	}
	switch rng.IntN(10) {
	case 0, 1:
		return replace(intLit, func(s string) string {
			n, _ := strconv.Atoi(s)
			return strconv.Itoa(n + 1 + rng.IntN(3))
		}), "int literal"
	case 2:
		return replace(strLit, func(s string) string { return s[:len(s)-1] + "x\"" }), "string literal"
	case 3:
		return text + fmt.Sprintf("\nfun icAdded%d(): Int = %d\n", step, step), "function added"
	case 4:
		return replace(typeRef, func(s string) string {
			types := []string{": Int", ": Long", ": Any", ": String", ": Int?"}
			return types[rng.IntN(len(types))]
		}), "type changed"
	case 5:
		return replace(modifier, func(s string) string {
			mods := []string{"", "private ", "internal ", "open ", "public "}
			return mods[rng.IntN(len(mods))]
		}), "modifier changed"
	case 6:
		return replace(valVar, func(s string) string {
			if s == "val " {
				return "var "
			}
			return "val "
		}), "val/var"
	case 7:
		lines := strings.Split(text, "\n")
		i := rng.IntN(len(lines))
		return strings.Join(append(lines[:i:i], lines[i+1:]...), "\n"), "line deleted"
	case 8:
		return text, "new file"
	default:
		return text, "remove file"
	}
}

// commonDir returns the longest directory that holds all paths.
func commonDir(paths []string) string {
	dir := filepath.Dir(paths[0])
	for _, p := range paths[1:] {
		for !strings.HasPrefix(p, dir+string(filepath.Separator)) {
			dir = filepath.Dir(dir)
		}
	}
	return dir
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
