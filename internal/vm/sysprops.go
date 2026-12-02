package vm

import (
	"os"
	"os/user"
	"runtime"
	"sort"
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/classpath"
)

// hostProps returns the system properties that describe the host: the
// operating system, the user, the temporary directory. Libraries such as
// IntelliJ's read them in static initializers and expect them set.
func hostProps() map[string]string {
	p := map[string]string{
		"os.arch":              map[string]string{"amd64": "amd64", "arm64": "aarch64", "386": "x86"}[runtime.GOARCH],
		"os.version":           "unknown",
		"sun.arch.data.model":  "64",
		"java.io.tmpdir":       os.TempDir(),
		"java.home":            classpath.RuntimeHome, // no JDK: see classpath.RuntimeHome
		"java.vm.vendor":       "kc",
		"java.vm.version":      "21",
		"java.runtime.name":    "kc",
		"java.runtime.version": "21",
		"java.vendor.url":      "https://github.com/barteo/kotlin-compiler-go",
		"user.language":        "en",
		"user.country":         "US",
	}
	if p["os.arch"] == "" {
		p["os.arch"] = runtime.GOARCH
	}
	switch runtime.GOOS {
	case "darwin":
		p["os.name"] = "Mac OS X"
	case "windows":
		p["os.name"] = "Windows 10"
	case "linux":
		p["os.name"] = "Linux"
		if b, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
			p["os.version"] = strings.TrimSpace(string(b))
		}
	default:
		p["os.name"] = runtime.GOOS
	}
	if d, err := os.Getwd(); err == nil {
		p["user.dir"] = d // the JDK's is absolute: File and Path resolve against it
	}
	if h, err := os.UserHomeDir(); err == nil {
		p["user.home"] = h
	} else {
		p["user.home"] = "?"
	}
	if u, err := user.Current(); err == nil {
		p["user.name"] = u.Username
	} else {
		p["user.name"] = "?"
	}
	return p
}

// prop returns a system property.
func (vm *VM) prop(k string) (string, bool) {
	vm.propsMu.RLock()
	v, ok := vm.props[k]
	vm.propsMu.RUnlock()
	return v, ok
}

// setProp sets a system property, or clears it if v is nil, and returns
// its old value.
func (vm *VM) setProp(k string, v *string) (string, bool) {
	vm.propsMu.Lock()
	old, ok := vm.props[k]
	if v == nil {
		delete(vm.props, k)
	} else {
		vm.props[k] = *v
	}
	vm.propsMu.Unlock()
	return old, ok
}

func init() {
	const (
		str   = "Ljava/lang/String;"
		props = "java/util/Properties"
	)
	// getProperties gives a copy of the properties, in a Properties
	// object of its own: changes to it don't reach System.getProperty
	// unless it's passed to setProperties.
	reg("java/lang/System",
		"getProperties()Ljava/util/Properties;", nat(func(t *Thread, a []Value) (Value, *Object) {
			p, exc := t.construct(props, "()V")
			if exc != nil {
				return void, exc
			}
			t.vm.propsMu.RLock()
			keys := make([]string, 0, len(t.vm.props))
			for k := range t.vm.props {
				keys = append(keys, k)
			}
			vals := make([]string, len(keys))
			sort.Strings(keys)
			for i, k := range keys {
				vals[i] = t.vm.props[k]
			}
			t.vm.propsMu.RUnlock()
			for i, k := range keys {
				if _, exc := t.vcall(p, "setProperty", "("+str+str+")Ljava/lang/Object;", t.str(k), t.str(vals[i])); exc != nil {
					return void, exc
				}
			}
			return Ref(p), nil
		}),
		"setProperties(Ljava/util/Properties;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			m := map[string]string{}
			if a[0].R == nil {
				for k, v := range defaultProps {
					m[k] = v
				}
				for k, v := range hostProps() {
					m[k] = v
				}
			} else {
				names, exc := t.vcall(a[0].R, "stringPropertyNames", "()Ljava/util/Set;")
				if exc != nil {
					return void, exc
				}
				arr, exc := t.vcall(names.R, "toArray", "()[Ljava/lang/Object;")
				if exc != nil {
					return void, exc
				}
				for _, k := range arr.R.native.([]*Object) {
					v, exc := t.vcall(a[0].R, "getProperty", "("+str+")"+str, Ref(k))
					if exc != nil {
						return void, exc
					}
					m[GoString(k)] = GoString(v.R)
				}
			}
			t.vm.propsMu.Lock()
			t.vm.props = m
			t.vm.propsMu.Unlock()
			return void, nil
		}),
		"clearProperty("+str+")"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("key can't be null")
			}
			k := GoString(a[0].R)
			if k == "" {
				return void, t.throwNew("java/lang/IllegalArgumentException", "key can't be empty")
			}
			if old, ok := t.vm.setProp(k, nil); ok {
				return t.str(old), nil
			}
			return void, nil
		}),
		"getenv()Ljava/util/Map;", nat(func(t *Thread, a []Value) (Value, *Object) {
			env := os.Environ()
			sort.Strings(env)
			m, exc := t.construct("java/util/HashMap", "()V")
			if exc != nil {
				return void, exc
			}
			for _, kv := range env {
				k, v, _ := strings.Cut(kv, "=")
				if _, exc := t.vcall(m, "put", "(Ljava/lang/Object;Ljava/lang/Object;)Ljava/lang/Object;", t.str(k), t.str(v)); exc != nil {
					return void, exc
				}
			}
			return t.InvokeStatic("java/util/Collections", "unmodifiableMap", "(Ljava/util/Map;)Ljava/util/Map;", Ref(m))
		}),
	)
	reg("java/lang/Boolean", "getBoolean("+str+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
		if a[0].R == nil {
			return Bool(false), nil
		}
		v, ok := t.vm.prop(GoString(a[0].R))
		return Bool(ok && strings.EqualFold(v, "true")), nil
	}))

	// Shutdown hooks run when the program ends normally or calls exit,
	// not on a halt: see runHooks.
	reg("java/lang/Runtime",
		"addShutdownHook(Ljava/lang/Thread;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			t.vm.propsMu.Lock()
			defer t.vm.propsMu.Unlock()
			if t.vm.hooksRun {
				return void, t.throwNew("java/lang/IllegalStateException", "Shutdown in progress")
			}
			for _, h := range t.vm.hooks {
				if h == a[1].R {
					return void, t.throwNew("java/lang/IllegalArgumentException", "Hook previously registered")
				}
			}
			t.vm.hooks = append(t.vm.hooks, a[1].R)
			return void, nil
		}),
		"removeShutdownHook(Ljava/lang/Thread;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			t.vm.propsMu.Lock()
			defer t.vm.propsMu.Unlock()
			if t.vm.hooksRun {
				return void, t.throwNew("java/lang/IllegalStateException", "Shutdown in progress")
			}
			for i, h := range t.vm.hooks {
				if h == a[1].R {
					t.vm.hooks = append(t.vm.hooks[:i], t.vm.hooks[i+1:]...)
					return Bool(true), nil
				}
			}
			return Bool(false), nil
		}),
	)
}

// runHooks starts the shutdown hooks and waits for them, once: when the
// program's last non-daemon thread ends, or at the first exit. An
// exception a hook throws goes to its thread's handler, as on a JVM.
func (vm *VM) runHooks(t *Thread) {
	vm.propsMu.Lock()
	if vm.hooksRun {
		vm.propsMu.Unlock()
		return
	}
	vm.hooksRun = true
	hooks := vm.hooks
	vm.propsMu.Unlock()
	for _, h := range hooks {
		if _, exc := t.InvokeVirtual(h, "start", "()V"); exc != nil {
			vm.uncaught(t, exc)
		}
	}
	for _, h := range hooks {
		if _, exc := t.InvokeVirtual(h, "join", "()V"); exc != nil {
			vm.uncaught(t, exc)
		}
	}
}
