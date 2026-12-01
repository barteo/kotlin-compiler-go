package vm

import "strings"

// This file has java.lang.Package, and the members of Class and
// ClassLoader that return Packages. A Package has only its name: kc's
// class path has no manifests to read the rest from.

// pkg is the payload of a Package.
type pkg struct{ name string }

// pkgOf returns the Package of a name, made once per VM.
func (t *Thread) pkgOf(name string) *Object {
	vm := t.vm
	vm.libMu.Lock()
	defer vm.libMu.Unlock()
	if p, ok := vm.packages[name]; ok {
		return p
	}
	if vm.packages == nil {
		vm.packages = map[string]*Object{}
	}
	p := vm.alloc(vm.mustLoad("java/lang/Package"))
	p.native = &pkg{name: name}
	vm.packages[name] = p
	return p
}

// knownPkg returns the Package of a name if a loaded class is in it.
func (t *Thread) knownPkg(name string) *Object {
	vm := t.vm
	vm.mu.Lock()
	found := false
	for n := range vm.classes {
		if n[0] != '[' && strings.ReplaceAll(packageOf(n), "/", ".") == name {
			found = true
			break
		}
	}
	vm.mu.Unlock()
	if !found {
		return nil
	}
	return t.pkgOf(name)
}

// packageOf returns the package part of a class's internal name.
func packageOf(name string) string {
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		return name[:i]
	}
	return ""
}

// allPkgs returns the Packages of the loaded classes.
func (t *Thread) allPkgs() Value {
	vm := t.vm
	vm.mu.Lock()
	names := map[string]bool{}
	for n, c := range vm.classes {
		if n[0] != '[' && c.prim == 0 {
			names[strings.ReplaceAll(packageOf(n), "/", ".")] = true
		}
	}
	vm.mu.Unlock()
	var out []*Object
	for n := range names {
		out = append(out, t.pkgOf(n))
	}
	return Ref(vm.NewObjectArray("java/lang/Package", out))
}

func init() {
	p := func(a []Value) *pkg { return a[0].R.native.(*pkg) }
	null := nat(func(t *Thread, a []Value) (Value, *Object) { return Value{}, nil })
	reg("java/lang/Package",
		"getName()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(p(a).name), nil }),
		"getSpecificationTitle()Ljava/lang/String;", null,
		"getSpecificationVersion()Ljava/lang/String;", null,
		"getSpecificationVendor()Ljava/lang/String;", null,
		"getImplementationTitle()Ljava/lang/String;", null,
		"getImplementationVersion()Ljava/lang/String;", null,
		"getImplementationVendor()Ljava/lang/String;", null,
		"isSealed()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(false), nil }),
		"isSealed(Ljava/net/URL;)Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(false), nil }),
		"isCompatibleWith(Ljava/lang/String;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Value{}, t.throwNew("java/lang/NumberFormatException", "Empty version string")
		}),
		"getPackage(Ljava/lang/String;)Ljava/lang/Package;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return Value{}, t.npe("")
			}
			return Ref(t.knownPkg(jstr(a[0]))), nil
		}),
		"getPackages()[Ljava/lang/Package;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.allPkgs(), nil }),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(javaStringHash(p(a).name)), nil }),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.str("package " + p(a).name), nil }),
		"getAnnotation(Ljava/lang/Class;)Ljava/lang/annotation/Annotation;", null,
		"getDeclaredAnnotation(Ljava/lang/Class;)Ljava/lang/annotation/Annotation;", null,
		"isAnnotationPresent(Ljava/lang/Class;)Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(false), nil }),
		"getAnnotations()[Ljava/lang/annotation/Annotation;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.NewObjectArray("java/lang/annotation/Annotation", nil)), nil
		}),
		"getDeclaredAnnotations()[Ljava/lang/annotation/Annotation;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.NewObjectArray("java/lang/annotation/Annotation", nil)), nil
		}),
		"getAnnotationsByType(Ljava/lang/Class;)[Ljava/lang/annotation/Annotation;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.NewObjectArray(classOf(a[1].R).Name, nil)), nil
		}),
		"getDeclaredAnnotationsByType(Ljava/lang/Class;)[Ljava/lang/annotation/Annotation;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.NewObjectArray(classOf(a[1].R).Name, nil)), nil
		}),
	)
	reg("java/lang/Class",
		"getPackage()Ljava/lang/Package;", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := classOf(a[0].R)
			if c.IsArray() || c.prim != 0 {
				return Value{}, nil
			}
			return Ref(t.pkgOf(strings.ReplaceAll(packageOf(c.Name), "/", "."))), nil
		}),
	)
	byName := nat(func(t *Thread, a []Value) (Value, *Object) {
		if a[1].R == nil {
			return Value{}, t.npe("")
		}
		return Ref(t.knownPkg(jstr(a[1]))), nil
	})
	all := nat(func(t *Thread, a []Value) (Value, *Object) { return t.allPkgs(), nil })
	reg("java/lang/ClassLoader",
		"getDefinedPackage(Ljava/lang/String;)Ljava/lang/Package;", byName,
		"getPackage(Ljava/lang/String;)Ljava/lang/Package;", byName,
		"getDefinedPackages()[Ljava/lang/Package;", all,
		"getPackages()[Ljava/lang/Package;", all,
		"definePackage(Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;Ljava/net/URL;)Ljava/lang/Package;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return Value{}, t.npe("")
			}
			name := jstr(a[1])
			t.vm.libMu.Lock()
			_, dup := t.vm.packages[name]
			t.vm.libMu.Unlock()
			if dup {
				return Value{}, t.throwNew("java/lang/IllegalArgumentException", name)
			}
			return Ref(t.pkgOf(name)), nil
		}),
	)
}
