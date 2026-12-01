// Command krtscan lists what jars use of the JDK that kc's runtime
// library (internal/krt) lacks, so that kc run can't run all their code:
// the JDK classes their class files refer to that the library doesn't
// have, the fields and methods of those it has that it doesn't declare,
// and the methods it declares that the VM has no native of. It reads the
// constant pools of every class in the jars, so it finds everything the
// jars could reach, where kc run -vm-trace-missing finds what a run did
// reach, up to its first failure.
//
//	go run ./tools/krtscan [-o report.md] [-top N] jars...
//
// Each gap is ranked by how many of the jars' classes refer to it.
package main

import (
	"archive/zip"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/krt"
	"github.com/barteo/kotlin-compiler-go/internal/vm"
)

// class is what resolving a member needs of a class: its supertypes and
// its members, by name and descriptor ("" for a field's).
type class struct {
	super   string
	ifaces  []string
	members map[string]uint16 // "name desc" (a field's as "name") -> access
}

func info(data []byte) (string, *class, error) {
	in, err := cf.Parse(data)
	if err != nil {
		return "", nil, err
	}
	c := &class{super: in.Super, ifaces: in.Interfaces, members: map[string]uint16{}}
	for _, f := range in.Fields {
		c.members[f.Name] = f.Access
	}
	for _, m := range in.Methods {
		c.members[m.Name+" "+m.Desc] = m.Access
	}
	return in.Name, c, nil
}

// jdk reports whether a class is the JDK's, which the library stands in for.
func jdk(name string) bool {
	for _, p := range []string{"java/", "javax/", "jdk/", "sun/", "com/sun/"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// intrinsic are the JDK classes whose class entries every class with a
// lambda or a string template has, for invokedynamic, which the VM
// implements itself (internal/vm/indy.go): the bootstrap methods'
// classes, and MethodHandles.Lookup, their parameter, which javac also
// names in the InnerClasses attribute. Their members other than the
// bootstrap methods are still checked.
var intrinsic = map[string]bool{
	"java/lang/invoke/LambdaMetafactory":    true,
	"java/lang/invoke/StringConcatFactory":  true,
	"java/lang/invoke/MethodHandles":        true,
	"java/lang/invoke/MethodHandles$Lookup": true,
}

// bootstraps are the bootstrap methods the VM implements.
var bootstraps = map[string]bool{
	"java/lang/invoke/LambdaMetafactory.metafactory":               true,
	"java/lang/invoke/LambdaMetafactory.altMetafactory":            true,
	"java/lang/invoke/StringConcatFactory.makeConcat":              true,
	"java/lang/invoke/StringConcatFactory.makeConcatWithConstants": true,
}

// gap is one thing the library lacks, and who refers to it.
type gap struct {
	key     string
	kind    string // "class", "member" or "native"
	classes map[string]bool
	jars    map[string]bool
}

func main() {
	out := flag.String("o", "", "write the report to this file, not stdout")
	top := flag.Int("top", 200, "list at most this many gaps of each kind (0: all)")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: krtscan [-o report.md] [-top N] jars...")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() == 0 {
		flag.Usage()
		os.Exit(2)
	}
	base, err := krt.Classes()
	if err != nil {
		fail(err)
	}
	machine, err := vm.New(vm.Config{Stdout: io.Discard, Stderr: io.Discard})
	if err != nil {
		fail(err)
	}
	lib := map[string]*class{}
	for name, data := range base {
		_, c, err := info(data)
		if err != nil {
			fail(fmt.Errorf("krt %s: %w", name, err))
		}
		lib[name] = c
	}
	type file struct {
		jar, class string
		refs       []cf.Ref
	}
	var files []file
	jarClasses := map[string]*class{}
	jarCount := map[string]int{}
	for _, path := range flag.Args() {
		jar := filepath.Base(path)
		z, err := zip.OpenReader(path)
		if err != nil {
			fail(err)
		}
		for _, f := range z.File {
			if !strings.HasSuffix(f.Name, ".class") || strings.HasPrefix(f.Name, "META-INF/") || strings.HasSuffix(f.Name, "module-info.class") {
				continue
			}
			r, err := f.Open()
			if err != nil {
				fail(err)
			}
			data, err := io.ReadAll(r)
			r.Close()
			if err != nil {
				fail(err)
			}
			name, c, err := info(data)
			if err != nil {
				fmt.Fprintf(os.Stderr, "krtscan: %s: %s: %v\n", jar, f.Name, err)
				continue
			}
			_, refs, err := cf.Refs(data)
			if err != nil {
				fmt.Fprintf(os.Stderr, "krtscan: %s: %s: %v\n", jar, f.Name, err)
				continue
			}
			jarClasses[name] = c
			jarCount[jar]++
			files = append(files, file{jar, name, refs})
		}
		z.Close()
	}
	lookup := func(name string) (*class, bool) {
		if c, ok := jarClasses[name]; ok {
			return c, false
		}
		c := lib[name]
		return c, c != nil
	}
	gaps := map[string]*gap{}
	add := func(kind, key, jar, from string) {
		g := gaps[kind+" "+key]
		if g == nil {
			g = &gap{key: key, kind: kind, classes: map[string]bool{}, jars: map[string]bool{}}
			gaps[kind+" "+key] = g
		}
		g.classes[from] = true
		g.jars[jar] = true
	}
	// resolve finds a member in a class and its supertypes, as the JVM
	// does: it returns the class that declares it and its access, or the
	// first JDK class the library lacks on the way.
	var resolve func(owner, member string, seen map[string]bool) (decl string, access uint16, missing string)
	resolve = func(owner, member string, seen map[string]bool) (string, uint16, string) {
		if seen[owner] {
			return "", 0, ""
		}
		seen[owner] = true
		c, _ := lookup(owner)
		if c == nil {
			if jdk(owner) {
				return "", 0, owner
			}
			return "", 0, "" // a class of a jar not scanned: not the library's gap
		}
		if a, ok := c.members[member]; ok {
			return owner, a, ""
		}
		var missing string
		for _, s := range append([]string{c.super}, c.ifaces...) {
			if s == "" {
				continue
			}
			d, a, m := resolve(s, member, seen)
			if d != "" {
				return d, a, ""
			}
			if missing == "" {
				missing = m
			}
		}
		return "", 0, missing
	}
	// firstJDK is the first JDK class among a class and its superclasses.
	firstJDK := func(name string) string {
		for name != "" {
			if jdk(name) {
				return name
			}
			c, _ := lookup(name)
			if c == nil {
				return ""
			}
			name = c.super
		}
		return ""
	}
	for _, f := range files {
		for _, r := range f.refs {
			if r.Kind == 'C' {
				if jdk(r.Owner) && lib[r.Owner] == nil && !intrinsic[r.Owner] {
					add("class", r.Owner, f.jar, f.class)
				}
				continue
			}
			if bootstraps[r.Owner+"."+r.Name] {
				continue
			}
			member := r.Name
			if r.Kind == 'M' {
				member += " " + r.Desc
			}
			decl, access, missing := resolve(r.Owner, member, map[string]bool{})
			switch {
			case missing != "":
				add("class", missing, f.jar, f.class)
			case decl == "":
				// Not declared anywhere: the library's gap if a JDK class
				// should declare it. MethodHandle's and VarHandle's
				// signature polymorphic methods match any descriptor.
				at := firstJDK(r.Owner)
				if at == "" || (at == "java/lang/invoke/MethodHandle" || at == "java/lang/invoke/VarHandle") && r.Kind == 'M' {
					continue
				}
				add("member", at+"."+strings.Replace(member, " ", "", 1), f.jar, f.class)
			case r.Kind == 'M' && lib[decl] != nil && access&cf.AccNative != 0 && jarClasses[decl] == nil:
				name, desc, _ := strings.Cut(member, " ")
				if !machine.HasNative(decl, name, desc) {
					add("native", decl+"."+name+desc, f.jar, f.class)
				}
			}
		}
	}
	w := io.Writer(os.Stdout)
	if *out != "" {
		fh, err := os.Create(*out)
		if err != nil {
			fail(err)
		}
		defer fh.Close()
		w = fh
	}
	report(w, gaps, jarCount, *top)
}

func report(w io.Writer, gaps map[string]*gap, jarCount map[string]int, top int) {
	jars := make([]string, 0, len(jarCount))
	for j := range jarCount {
		jars = append(jars, j)
	}
	slices.Sort(jars)
	fmt.Fprintln(w, "# What jars use of the JDK that kc's runtime library lacks")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "`go run ./tools/krtscan` writes this report from the constant pools of the jars' classes. Each gap is ranked by how many of the jars' classes refer to it. A class that refers to a gap may never run that reference, so this is everything the jars could reach, not what a program does reach. A method reference resolves as the JVM resolves it, to the class that declares the method, but a virtual call runs the receiver's override, so a missing native of a method that subclasses override (`Number.shortValue()`) may never run. `bench/interp-jars.sh scan` refreshes this file.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "| Jar | Classes | Missing classes | Missing members | Missing natives |")
	fmt.Fprintln(w, "|:---|---:|---:|---:|---:|")
	for _, j := range jars {
		n := map[string]int{}
		for _, g := range gaps {
			if g.jars[j] {
				n[g.kind]++
			}
		}
		fmt.Fprintf(w, "| %s | %d | %d | %d | %d |\n", j, jarCount[j], n["class"], n["member"], n["native"])
	}
	for _, k := range []struct{ kind, title string }{
		{"class", "JDK classes the library doesn't have"},
		{"member", "Fields and methods the library's classes don't declare"},
		{"native", "Methods the library declares that the VM has no native of"},
	} {
		var list []*gap
		for _, g := range gaps {
			if g.kind == k.kind {
				list = append(list, g)
			}
		}
		slices.SortFunc(list, func(a, b *gap) int {
			if len(a.classes) != len(b.classes) {
				return len(b.classes) - len(a.classes)
			}
			return strings.Compare(a.key, b.key)
		})
		fmt.Fprintf(w, "\n## %s (%d)\n\n", k.title, len(list))
		if len(list) == 0 {
			continue
		}
		fmt.Fprintln(w, "| Referring classes | Gap | Jars |")
		fmt.Fprintln(w, "|---:|:---|:---|")
		for i, g := range list {
			if top > 0 && i == top {
				fmt.Fprintf(w, "\n%d more not listed.\n", len(list)-top)
				break
			}
			js := make([]string, 0, len(g.jars))
			for j := range g.jars {
				js = append(js, strings.TrimSuffix(j, ".jar"))
			}
			slices.Sort(js)
			fmt.Fprintf(w, "| %d | `%s` | %s |\n", len(g.classes), g.key, strings.Join(js, ", "))
		}
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "krtscan:", err)
	os.Exit(1)
}
