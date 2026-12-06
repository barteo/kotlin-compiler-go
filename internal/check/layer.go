package check

import (
	"slices"
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/classpath"
	"github.com/barteo/kotlin-compiler-go/internal/kmeta"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// Layer returns a library of the classes of cp, a layer over l's class
// path (see classpath.Path.Layer), as a module's class path has the
// build's earlier modules' class directories after its jars. It shares
// l's classes and what checking computes from them, as Clone does, and
// keeps the classes of cp's own entries, and what is computed from
// them, to itself, so that the next compile over l, whose layer has
// other versions of those classes, doesn't see them. It has l's
// settings.
//
// l's classes are read as on a class path without the layer: one that
// names a class only the layer has finds none. That is what kotlinc
// sees if the layer's classes depend on l's and not the other way
// around, as a build's later modules depend on its libraries. To keep
// the two apart, the layer's classes must be in packages of their own:
// Layer returns false if one of its packages has a class, or Kotlin
// top-level declarations, on l's class path, and then the caller reads
// cp with a library of its own.
func (l *Library) Layer(cp *classpath.Path) (*Library, bool) {
	t := l.t
	if t.parent != nil || t.base != nil || t.cp == nil {
		return nil, false
	}
	own := map[string]bool{}
	for _, pkg := range cp.OwnPackages() {
		if t.cp.HasPackage(pkg) {
			return nil, false
		}
		own[strings.ReplaceAll(pkg, "/", ".")] = true
	}
	n := newClassTable(cp)
	n.serialization, n.hidden, n.javaTypes, n.api, n.jsr, n.jspecify = t.serialization, t.hidden, t.javaTypes, t.api, t.jsr, t.jspecify
	n.base = t
	if n.kotlin != t.kotlin {
		return nil, false
	}
	if t.kotlin {
		parts, err := ownModules(cp)
		if err != nil {
			return nil, false
		}
		base := t.modules()
		for pkg := range parts {
			if _, ok := base[pkg]; ok {
				return nil, false
			}
			own[pkg] = true
		}
		n.moduleOnce.Do(func() { n.setModules(parts) })
	}
	n.ownPkgs = own
	w := *l
	w.t = n
	return &w, true
}

// ownModules reads the .kotlin_module files of a layer's own entries:
// the parts of its packages, by package.
func ownModules(cp *classpath.Path) (map[string][]kmeta.Part, error) {
	files, err := cp.OwnResources(".kotlin_module")
	if err != nil {
		return nil, err
	}
	parts := map[string][]kmeta.Part{}
	seen := map[string]bool{}
	for _, name := range slices.Sorted(func(yield func(string) bool) {
		for n := range files {
			if !yield(n) {
				return
			}
		}
	}) {
		for _, data := range files[name] {
			m, err := kmeta.ReadModule(data)
			if err != nil {
				continue
			}
			for pkg, ps := range m.Packages {
				for _, part := range ps {
					if !seen[part.Class] {
						seen[part.Class] = true
						parts[pkg] = append(parts[pkg], part)
					}
				}
			}
		}
	}
	return parts, nil
}

// ownerOf returns the table that reads the class of an internal name:
// a layer's base, for a class that isn't one of the layer's own, and t
// otherwise.
func (t *classTable) ownerOf(name string) *classTable {
	if t.base != nil && !t.cp.Own(name) {
		return t.base
	}
	return t
}

// ownerOfPkg returns the table that reads a package's Kotlin
// declarations, by its dotted name, as ownerOf.
func (t *classTable) ownerOfPkg(pkg string) *classTable {
	if t.base != nil && !t.ownPkgs[strings.ReplaceAll(pkg, "/", ".")] {
		return t.base
	}
	return t
}

// layerType reports whether a type names a class of a layer's own
// entries, which t keeps to itself (see Library.Layer).
func (t *classTable) layerType(x types.Type) bool {
	return x.K == types.Class && x.C != nil && x.C.External && t.cp.Own(x.C.Name)
}
