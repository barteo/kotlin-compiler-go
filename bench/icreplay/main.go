// Command icreplay replays a Kotlin project's git history through kc's
// incremental compilation, and checks it against clean builds: for each
// commit that changes the sources, oldest first, it compiles them
// incrementally (kc -ic-cache) into an output directory it keeps from
// commit to commit, and clean into a fresh one, and requires the same
// class files, byte for byte. It reports how many files each incremental
// build compiled, and its time against the clean build's.
//
//	go run ./bench/icreplay -repo /tmp/kotlinpoet -range v2.0.0..v2.4.0 \
//		-src kotlinpoet/src/commonMain,kotlinpoet/src/jvmMain \
//		-- -Xmulti-platform -opt-in=com.squareup.kotlinpoet.DelicateKotlinPoetApi \
//		-cp /path/to/kotlin-stdlib.jar:/path/to/kotlin-reflect.jar
//
// The arguments after -- are kc's, before the source directories. A
// commit both builds fail to compile, as one kc doesn't support yet, is
// reported and passed over: the next incremental build starts from the
// state of the last one that compiled. A commit only one fails, or whose
// output differs, fails the replay: its sources and both outputs are
// left in the work directory.
package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

func main() {
	repo := flag.String("repo", "", "the project's git repository")
	rng := flag.String("range", "HEAD~50..HEAD", "the commits to replay, as git rev-list takes them; only those of the first parents that change the sources")
	src := flag.String("src", "", "the source directories, comma-separated, relative to the repository")
	kc := flag.String("kc", "", "kc's binary (default: built from this module)")
	work := flag.String("work", "", "the work directory (default: a temporary one)")
	max := flag.Int("n", 0, "replay at most this many commits, the last ones (0: all)")
	keepGoing := flag.Bool("k", false, "go on after a commit whose output differs")
	flag.Parse()
	if *repo == "" || *src == "" {
		flag.Usage()
		os.Exit(2)
	}
	kcArgs := flag.Args()
	srcs := strings.Split(*src, ",")
	if *work == "" {
		d, err := os.MkdirTemp("", "icreplay")
		check(err)
		*work = d
	}
	if *kc == "" {
		*kc = filepath.Join(*work, "kc")
		run("", "go", "build", "-o", *kc, "./cmd/kc")
	}
	commits := strings.Fields(run(*repo, "git", append([]string{"rev-list", "--reverse", "--first-parent", *rng, "--"}, srcs...)...))
	// The commit before the first, which the first incremental build
	// starts from.
	if len(commits) == 0 {
		log.Fatalf("no commits in %s change %s", *rng, *src)
	}
	if *max > 0 && len(commits) > *max {
		commits = commits[len(commits)-*max:]
	}
	base := strings.TrimSpace(run(*repo, "git", "rev-parse", commits[0]+"^"))
	commits = append([]string{base}, commits...)

	tree := filepath.Join(*work, "src")    // the sources, as of the commit
	out := filepath.Join(*work, "out")     // the incremental build's output
	state := filepath.Join(*work, "ic")    // its state
	clean := filepath.Join(*work, "clean") // the clean build's output
	for _, d := range []string{tree, out, state} {
		check(os.RemoveAll(d))
	}
	var dirs []string
	for _, s := range srcs {
		dirs = append(dirs, filepath.Join(tree, s))
	}
	var icTotal, cleanTotal time.Duration
	var compiledTotal, filesTotal, replayed, skipped, failed int
	fmt.Printf("%-10s %6s %9s %9s %10s %10s  %s\n", "commit", "files", "changed", "compiled", "ic", "clean", "subject")
	for i, c := range commits {
		changed := checkout(*repo, c, srcs, tree)
		files := countKotlin(dirs)
		subject := strings.TrimSpace(run(*repo, "git", "log", "-1", "--format=%s", c))
		if len(subject) > 60 {
			subject = subject[:57] + "..."
		}
		args := append(slices.Clone(kcArgs), "-time", "-d", out, "-ic-cache", state)
		icTime, icLog, icErr := kcRun(*kc, append(args, dirs...))
		check(os.RemoveAll(clean))
		args = append(slices.Clone(kcArgs), "-d", clean)
		cleanTime, cleanLog, cleanErr := kcRun(*kc, append(args, dirs...))
		compiled := icLine(icLog)
		switch {
		case icErr != nil && cleanErr != nil:
			fmt.Printf("%-10.10s %6d %9d %9s %10s %10s  %s (does not compile)\n", c, files, changed, "-", "-", "-", subject)
			skipped++
			continue
		case (icErr == nil) != (cleanErr == nil):
			fmt.Printf("%-10.10s: the incremental build %s, the clean build %s\nincremental:\n%s\nclean:\n%s\n", c, outcome(icErr), outcome(cleanErr), tail(icLog), tail(cleanLog))
			failed++
			if !*keepGoing {
				os.Exit(1)
			}
			continue
		}
		note := ""
		if d := diffTrees(clean, out); d != "" {
			note = " DIFFERS: " + d
			failed++
		}
		fmt.Printf("%-10.10s %6d %9d %9s %10s %10s  %s%s\n", c, files, changed, compiled, ms(icTime), ms(cleanTime), subject, note)
		if note != "" && !*keepGoing {
			fmt.Printf("work directory: %s\n", *work)
			os.Exit(1)
		}
		if i == 0 {
			continue // the first build, which compiles everything
		}
		replayed++
		icTotal += icTime
		cleanTotal += cleanTime
		var n int
		if _, err := fmt.Sscanf(compiled, "%d", &n); err == nil {
			compiledTotal += n
		}
		filesTotal += files
	}
	fmt.Printf("\n%d commits replayed, %d not compiling, %d failed\n", replayed, skipped, failed)
	if replayed > 0 {
		fmt.Printf("incremental: %s per commit, %.1f%% of the files compiled; clean: %s per commit (%.1fx)\n",
			ms(icTotal/time.Duration(replayed)), 100*float64(compiledTotal)/float64(filesTotal),
			ms(cleanTotal/time.Duration(replayed)), float64(cleanTotal)/float64(icTotal))
	}
	if failed > 0 {
		os.Exit(1)
	}
}

// checkout makes tree's source directories srcs those of commit c, and
// returns how many Kotlin files it changed, added or removed. It writes
// only the files that changed, as an editor would.
func checkout(repo, c string, srcs []string, tree string) int {
	want := map[string][]byte{}
	listing := run(repo, "git", append([]string{"ls-tree", "-r", "--name-only", c, "--"}, srcs...)...)
	var names []string
	for _, n := range strings.Split(listing, "\n") {
		if strings.HasSuffix(n, ".kt") || strings.HasSuffix(n, ".java") {
			names = append(names, n)
		}
	}
	// One git cat-file for all the files.
	cmd := exec.Command("git", "cat-file", "--batch")
	cmd.Dir = repo
	var in bytes.Buffer
	for _, n := range names {
		fmt.Fprintf(&in, "%s:%s\n", c, n)
	}
	cmd.Stdin = &in
	outb, err := cmd.Output()
	check(err)
	r := bufio.NewReader(bytes.NewReader(outb))
	for _, n := range names {
		var sha, typ string
		var size int
		hdr, err := r.ReadString('\n')
		check(err)
		if _, err := fmt.Sscanf(hdr, "%s %s %d", &sha, &typ, &size); err != nil {
			log.Fatalf("git cat-file: %q", hdr)
		}
		data := make([]byte, size)
		_, err = io.ReadFull(r, data)
		check(err)
		r.ReadByte() // the newline after the contents
		want[filepath.FromSlash(n)] = data
	}
	changed := 0
	for _, s := range srcs {
		root := filepath.Join(tree, s)
		filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			rel, _ := filepath.Rel(tree, p)
			if _, ok := want[rel]; !ok {
				check(os.Remove(p))
				changed++
			}
			return nil
		})
	}
	for rel, data := range want {
		p := filepath.Join(tree, rel)
		if old, err := os.ReadFile(p); err == nil && bytes.Equal(old, data) {
			continue
		}
		check(os.MkdirAll(filepath.Dir(p), 0o755))
		check(os.WriteFile(p, data, 0o644))
		changed++
	}
	return changed
}

func countKotlin(dirs []string) int {
	n := 0
	for _, d := range dirs {
		filepath.WalkDir(d, func(p string, e fs.DirEntry, err error) error {
			if err == nil && !e.IsDir() && strings.HasSuffix(p, ".kt") {
				n++
			}
			return nil
		})
	}
	return n
}

func kcRun(kc string, args []string) (time.Duration, string, error) {
	cmd := exec.Command(kc, args...)
	var b bytes.Buffer
	cmd.Stdout, cmd.Stderr = &b, &b
	start := time.Now()
	err := cmd.Run()
	return time.Since(start), b.String(), err
}

// icLine returns what kc -time says the incremental build compiled: a
// count of files, "all" or "none".
func icLine(log string) string {
	for _, l := range strings.Split(log, "\n") {
		f := strings.Fields(l)
		if len(f) < 2 || f[0] != "ic" {
			continue
		}
		switch {
		case f[1] == "nothing":
			return "0"
		case f[1] == "compiled" && len(f) > 2 && f[2] == "all":
			return "all"
		case f[1] == "compiled" && len(f) > 2:
			return f[2]
		}
	}
	return "?"
}

func outcome(err error) string {
	if err != nil {
		return "failed"
	}
	return "succeeded"
}

func tail(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > 20 {
		lines = append(lines[:20], "...")
	}
	return strings.Join(lines, "\n")
}

func ms(d time.Duration) string { return fmt.Sprintf("%dms", d.Milliseconds()) }

// diffTrees returns how the files under two directories differ, or "".
func diffTrees(want, got string) string {
	read := func(dir string) map[string][]byte {
		m := map[string][]byte{}
		filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			b, err := os.ReadFile(p)
			check(err)
			rel, _ := filepath.Rel(dir, p)
			m[filepath.ToSlash(rel)] = b
			return nil
		})
		return m
	}
	w, g := read(want), read(got)
	var diffs []string
	for n, b := range w {
		switch o, ok := g[n]; {
		case !ok:
			diffs = append(diffs, "missing "+n)
		case !bytes.Equal(o, b):
			diffs = append(diffs, "differs "+n)
		}
	}
	for n := range g {
		if _, ok := w[n]; !ok {
			diffs = append(diffs, "extra "+n)
		}
	}
	slices.Sort(diffs)
	if len(diffs) > 5 {
		diffs = append(diffs[:5], "...")
	}
	return strings.Join(diffs, "; ")
}

func run(dir, name string, args ...string) string {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		log.Fatalf("%s %s: %v", name, strings.Join(args, " "), err)
	}
	return string(out)
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
