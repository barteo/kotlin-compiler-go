package ic

import "strings"

// Diff returns the keys whose hashes differ between two ABIs, those only
// one has included.
func Diff(old, cur map[Key]uint64) []Key {
	var out []Key
	for k, v := range old {
		if w, ok := cur[k]; !ok || w != v {
			out = append(out, k)
		}
	}
	for k := range cur {
		if _, ok := old[k]; !ok {
			out = append(out, k)
		}
	}
	return out
}

// Index finds the files a change affects (Affected), over the files of a
// state as an incremental compile updates them.
type Index struct {
	files map[string]*File
	// lookups are the files that looked up each key, and scopes those
	// that looked up a name in each scope.
	lookups map[Key][]string
	scopes  map[string][]string
	// declares are the files whose ABI has each key.
	declares map[Key][]string
	// classes are the files that declare each named class, subclasses
	// the classes that extend each, and sealed says which are sealed.
	classes    map[string]string
	subclasses map[string][]string
	sealed     map[string]bool
	// all are the classes of the files, before and after the updates.
	all []Class
}

// NewIndex indexes files, by path.
func NewIndex(files map[string]*File) *Index {
	x := &Index{files: files, lookups: map[Key][]string{}, scopes: map[string][]string{}, declares: map[Key][]string{},
		classes: map[string]string{}, subclasses: map[string][]string{}, sealed: map[string]bool{}}
	for path, f := range files {
		x.add(path, f)
	}
	return x
}

func (x *Index) add(path string, f *File) {
	seen := map[string]bool{}
	for _, k := range f.Lookups {
		x.lookups[k] = append(x.lookups[k], path)
		if !seen[k.Scope] {
			seen[k.Scope] = true
			x.scopes[k.Scope] = append(x.scopes[k.Scope], path)
		}
	}
	for k := range f.ABI {
		x.declares[k] = append(x.declares[k], path)
	}
	x.all = append(x.all, f.Classes...)
	for _, c := range f.Classes {
		x.classes[c.Name] = path
		x.sealed[c.Name] = c.Sealed
		for _, s := range c.Supers {
			x.subclasses[s] = append(x.subclasses[s], c.Name)
		}
	}
}

// Update adds what a file compiled to, which it may also have before:
// the old entries stay, so what depended on either is found.
func (x *Index) Update(path string, f *File) { x.add(path, f) }

// Affected returns the files, by path, whose classes or diagnostics a
// change to the declarations touched names may change: those that looked
// one up, those that declare one too (overloads and conflicts), and those
// of the subclasses of a class whose members changed, which inherit
// them. A class that changed itself, or was added or removed, also
// affects the files that looked up anything in it, and the files of its
// sealed supertypes, which list it. old are the classes of the files
// compiled, before, whose supertypes may have been others.
func (x *Index) Affected(touched []Key, old []Class) map[string]bool {
	out := map[string]bool{}
	addAll := func(paths []string) {
		for _, p := range paths {
			out[p] = true
		}
	}
	changed := map[string]bool{} // the classes that changed themselves
	members := map[string]bool{} // the classes whose members changed
	for _, k := range touched {
		addAll(x.lookups[k])
		addAll(x.declares[k])
		if _, ok := x.classes[k.Scope]; ok {
			members[k.Scope] = true
		}
		fq := k.Name
		if k.Scope != "" {
			fq = k.Scope + "." + k.Name
		}
		if _, ok := x.classes[fq]; ok {
			changed[fq] = true
		}
	}
	// Subclasses inherit what changed.
	var work []string
	for c := range members {
		work = append(work, c)
	}
	for c := range changed {
		work = append(work, c)
	}
	seen := map[string]bool{}
	for len(work) > 0 {
		c := work[len(work)-1]
		work = work[:len(work)-1]
		if seen[c] {
			continue
		}
		seen[c] = true
		for _, sub := range x.subclasses[c] {
			if p, ok := x.classes[sub]; ok {
				out[p] = true
			}
			work = append(work, sub)
		}
	}
	for c := range changed {
		// Files that looked up a name in the class, or in a class nested
		// in it, may resolve it to another declaration now.
		addAll(x.scopes[c])
		for s, paths := range x.scopes {
			if strings.HasPrefix(s, c+".") {
				addAll(paths)
			}
		}
	}
	// The files of the sealed supertypes of the classes that changed,
	// before and after, which list their subclasses.
	supers := func(cs []Class) {
		for _, c := range cs {
			if !changed[c.Name] {
				continue
			}
			for _, s := range c.Supers {
				if p, ok := x.classes[s]; ok && x.sealed[s] {
					out[p] = true
				}
			}
		}
	}
	supers(x.all)
	supers(old)
	return out
}
