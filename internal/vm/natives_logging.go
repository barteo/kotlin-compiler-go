package vm

import (
	"math"
	"strconv"
	"strings"
	"time"
)

// This file has java.util.logging's Logger and Level. There are no
// handlers to configure: a record that passes its loggers' levels is
// written to System.err as the JDK's default ConsoleHandler and
// SimpleFormatter write it, and the root logger's level is INFO.

// level is the payload of a Level.
type level struct {
	name, bundle string
	value        int32
}

// logger is the payload of a Logger.
type logger struct {
	name      string
	level     *Object // nil: inherit
	parent    *Object
	useParent bool
}

const (
	levelOff  = math.MaxInt32
	levelAll  = math.MinInt32
	levelInfo = 800
)

var standardLevels = []struct {
	name  string
	value int32
}{
	{"OFF", levelOff}, {"SEVERE", 1000}, {"WARNING", 900}, {"INFO", levelInfo},
	{"CONFIG", 700}, {"FINE", 500}, {"FINER", 400}, {"FINEST", 300}, {"ALL", levelAll},
}

// lvlOf returns a Level argument's payload.
func lvlOf(o *Object) *level { return o.native.(*level) }

// newLogger makes a Logger with a name, its parent the nearest named
// logger above it, or the root logger.
func (t *Thread) newLogger(name string, anon bool) *Object {
	vm := t.vm
	o := vm.alloc(vm.mustLoad("java/util/logging/Logger"))
	lg := &logger{name: name, useParent: true}
	o.native = lg
	if name == "" && !anon {
		lg.level = vm.mustLoad("java/util/logging/Level").GetStatic("INFO").R
		return o
	}
	lg.parent = vm.loggers[""]
	if !anon {
		for n := name; ; {
			i := strings.LastIndexByte(n, '.')
			if i < 0 {
				break
			}
			n = n[:i]
			if p, ok := vm.loggers[n]; ok {
				lg.parent = p
				break
			}
		}
		// Loggers below this one take it as their parent.
		for n, c := range vm.loggers {
			cl := c.native.(*logger)
			if strings.HasPrefix(n, name+".") && (cl.parent == lg.parent) {
				cl.parent = o
			}
		}
	}
	return o
}

// getLogger returns the named logger, making it once per VM.
func (t *Thread) getLogger(name string) *Object {
	vm := t.vm
	vm.libMu.Lock()
	defer vm.libMu.Unlock()
	if vm.loggers == nil {
		vm.loggers = map[string]*Object{}
	}
	if _, ok := vm.loggers[""]; !ok {
		vm.loggers[""] = t.newLogger("", false)
	}
	if l, ok := vm.loggers[name]; ok {
		return l
	}
	l := t.newLogger(name, false)
	vm.loggers[name] = l
	return l
}

// effectiveLevel is the value of a logger's level or its nearest
// ancestor's.
func effectiveLevel(o *Object) int32 {
	for o != nil {
		lg := o.native.(*logger)
		if lg.level != nil {
			return lvlOf(lg.level).value
		}
		o = lg.parent
	}
	return levelInfo
}

func isLoggable(o *Object, lv *Object) bool {
	e := effectiveLevel(o)
	return lvlOf(lv).value >= e && e != levelOff
}

// publishes reports whether a record reaches the root logger's console
// handler, whose level is INFO.
func publishes(o *Object, lv *Object) bool {
	if lvlOf(lv).value < levelInfo {
		return false
	}
	for o != nil {
		lg := o.native.(*logger)
		if lg.parent == nil {
			return lg.name == "" // the root logger's handler
		}
		if !lg.useParent {
			return false
		}
		o = lg.parent
	}
	return false
}

// logSource finds the class and method that called the logger.
func (t *Thread) logSource() (string, string) {
	for i := len(t.frames) - 1; i >= 0; i-- {
		m := t.frames[i].m
		if !strings.HasPrefix(m.Class.Name, "java/util/logging/") {
			return strings.ReplaceAll(m.Class.Name, "/", "."), m.Name
		}
	}
	return "", ""
}

// formatLog substitutes {n} parameters as Formatter.formatMessage does
// for the plain cases.
func (t *Thread) formatLog(msg string, params []*Object) (string, *Object) {
	if len(params) == 0 || !strings.Contains(msg, "{0") && !strings.Contains(msg, "{1") &&
		!strings.Contains(msg, "{2") && !strings.Contains(msg, "{3") {
		return msg, nil
	}
	var b strings.Builder
	for i := 0; i < len(msg); i++ {
		if msg[i] == '{' {
			if j := strings.IndexByte(msg[i:], '}'); j > 0 {
				if n, err := strconv.Atoi(msg[i+1 : i+j]); err == nil {
					if n < len(params) {
						s, exc := t.toString(params[n])
						if exc != nil {
							return "", exc
						}
						b.WriteString(s)
					} else {
						b.WriteString(msg[i : i+j+1])
					}
					i += j
					continue
				}
			}
		}
		b.WriteByte(msg[i])
	}
	return b.String(), nil
}

// log writes a record if the logger's levels let it through. msg is a
// String or, if lazy, a Supplier.
func (t *Thread) log(lgr, lv *Object, src []string, msg *Object, lazy bool, params []*Object, thrown *Object) *Object {
	if lv == nil {
		return t.npe("")
	}
	if !isLoggable(lgr, lv) {
		return nil
	}
	if lazy {
		if msg == nil {
			return t.npe("")
		}
		v, exc := t.vcall(msg, "get", "()Ljava/lang/Object;")
		if exc != nil {
			return exc
		}
		msg = v.R
	}
	if !publishes(lgr, lv) {
		return nil
	}
	text, exc := t.formatLog(GoString(msg), params)
	if exc != nil {
		return exc
	}
	if msg == nil {
		text = "null"
	}
	var cls, meth string
	if src != nil {
		cls, meth = src[0], src[1]
	} else {
		cls, meth = t.logSource()
	}
	source := cls
	if cls == "" {
		source = lgr.native.(*logger).name
	} else if meth != "" {
		source += " " + meth
	}
	var b strings.Builder
	b.WriteString(time.Now().Format("Jan 02, 2006 3:04:05 PM"))
	b.WriteString(" " + source + "\n" + lvlOf(lv).name + ": " + text)
	if thrown != nil {
		b.WriteByte('\n')
		t.printStackTrace(thrown, &b)
	}
	b.WriteByte('\n')
	errs := t.vm.mustLoad("java/lang/System").GetStatic("err").R
	if errs == nil {
		t.vm.writeErr(b.String())
		return nil
	}
	_, exc = t.vcall(errs, "print", "(Ljava/lang/String;)V", t.str(b.String()))
	return exc
}

func init() {
	const lv = "Ljava/util/logging/Level;"
	const lg = "java/util/logging/Logger"
	const str = "Ljava/lang/String;"
	const sup = "Ljava/util/function/Supplier;"
	const thr = "Ljava/lang/Throwable;"
	const obj = "Ljava/lang/Object;"

	initLevel := func(t *Thread, a []Value, bundle string) (Value, *Object) {
		if a[1].R == nil {
			return void, t.npe("")
		}
		a[0].R.native = &level{name: jstr(a[1]), value: a[2].I(), bundle: bundle}
		return void, nil
	}
	reg("java/util/logging/Level",
		"<init>(Ljava/lang/String;I)V", nat(func(t *Thread, a []Value) (Value, *Object) { return initLevel(t, a, "") }),
		"<init>(Ljava/lang/String;ILjava/lang/String;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			b := ""
			if a[3].R != nil {
				b = jstr(a[3])
			}
			return initLevel(t, a, b)
		}),
		"getResourceBundleName()"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			if b := lvlOf(a[0].R).bundle; b != "" {
				return t.str(b), nil
			}
			return Value{}, nil
		}),
		"getName()"+str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(lvlOf(a[0].R).name), nil }),
		"getLocalizedName()"+str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(lvlOf(a[0].R).name), nil }),
		"toString()"+str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(lvlOf(a[0].R).name), nil }),
		"intValue()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(lvlOf(a[0].R).value), nil }),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(lvlOf(a[0].R).value), nil }),
		"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return Bool(false), nil
			}
			o, ok := a[1].R.native.(*level)
			return Bool(ok && o.value == lvlOf(a[0].R).value), nil
		}),
		"parse("+str+")"+lv, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return Value{}, t.npe("")
			}
			s := jstr(a[0])
			c := t.vm.mustLoad("java/util/logging/Level")
			for _, l := range standardLevels {
				if l.name == s {
					return c.GetStatic(l.name), nil
				}
			}
			if n, err := strconv.ParseInt(s, 10, 32); err == nil {
				for _, l := range standardLevels {
					if l.value == int32(n) {
						return c.GetStatic(l.name), nil
					}
				}
				o := t.vm.alloc(c)
				o.native = &level{name: s, value: int32(n), bundle: "sun.util.logging.resources.logging"}
				return Ref(o), nil
			}
			return Value{}, t.throwNew("java/lang/IllegalArgumentException", `Bad level "`+s+`"`)
		}),
	)
	clinits["java/util/logging/Level"] = func(t *Thread, c *Class) *Object {
		for _, l := range standardLevels {
			o := t.vm.alloc(c)
			o.native = &level{name: l.name, value: l.value, bundle: "sun.util.logging.resources.logging"}
			setStatic(c, l.name, Ref(o))
		}
		return nil
	}
	clinits[lg] = func(t *Thread, c *Class) *Object {
		setStatic(c, "global", Ref(t.getLogger("global")))
		return nil
	}

	self := func(a []Value) *logger { return a[0].R.native.(*logger) }
	getLogger := nat(func(t *Thread, a []Value) (Value, *Object) {
		if a[0].R == nil {
			return Value{}, t.npe("")
		}
		return Ref(t.getLogger(jstr(a[0]))), nil
	})
	anon := nat(func(t *Thread, a []Value) (Value, *Object) {
		t.getLogger("") // the root logger
		t.vm.libMu.Lock()
		defer t.vm.libMu.Unlock()
		return Ref(t.newLogger("", true)), nil
	})
	objs := func(v Value) []*Object {
		if v.R == nil {
			return nil
		}
		return v.R.native.([]*Object)
	}
	lvlName := func(name string) func(t *Thread) *Object {
		return func(t *Thread) *Object { return t.vm.mustLoad("java/util/logging/Level").GetStatic(name).R }
	}
	src := func(a, b Value) []string { return []string{GoString(a.R), GoString(b.R)} }
	m := []any{
		"getGlobal()Ljava/util/logging/Logger;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(t.getLogger("global")), nil }),
		"<init>(" + str + str + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			a[0].R.native = &logger{name: GoString(a[1].R), useParent: true}
			return void, nil
		}),
		"getLogger(" + str + ")Ljava/util/logging/Logger;", getLogger,
		"getLogger(" + str + str + ")Ljava/util/logging/Logger;", getLogger,
		"getAnonymousLogger()Ljava/util/logging/Logger;", anon,
		"getAnonymousLogger(" + str + ")Ljava/util/logging/Logger;", anon,
		"getResourceBundleName()" + str, nat(func(t *Thread, a []Value) (Value, *Object) { return Value{}, nil }),
		"log(" + lv + str + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.log(a[0].R, a[1].R, nil, a[2].R, false, nil, nil)
		}),
		"log(" + lv + sup + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.log(a[0].R, a[1].R, nil, a[2].R, true, nil, nil)
		}),
		"log(" + lv + str + obj + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.log(a[0].R, a[1].R, nil, a[2].R, false, []*Object{a[3].R}, nil)
		}),
		"log(" + lv + str + "[" + obj + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.log(a[0].R, a[1].R, nil, a[2].R, false, objs(a[3]), nil)
		}),
		"log(" + lv + str + thr + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.log(a[0].R, a[1].R, nil, a[2].R, false, nil, a[3].R)
		}),
		"log(" + lv + thr + sup + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.log(a[0].R, a[1].R, nil, a[3].R, true, nil, a[2].R)
		}),
		"logp(" + lv + str + str + str + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.log(a[0].R, a[1].R, src(a[2], a[3]), a[4].R, false, nil, nil)
		}),
		"logp(" + lv + str + str + sup + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.log(a[0].R, a[1].R, src(a[2], a[3]), a[4].R, true, nil, nil)
		}),
		"logp(" + lv + str + str + str + obj + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.log(a[0].R, a[1].R, src(a[2], a[3]), a[4].R, false, []*Object{a[5].R}, nil)
		}),
		"logp(" + lv + str + str + str + "[" + obj + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.log(a[0].R, a[1].R, src(a[2], a[3]), a[4].R, false, objs(a[5]), nil)
		}),
		"logp(" + lv + str + str + str + thr + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.log(a[0].R, a[1].R, src(a[2], a[3]), a[4].R, false, nil, a[5].R)
		}),
		"logp(" + lv + str + str + thr + sup + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.log(a[0].R, a[1].R, src(a[2], a[3]), a[5].R, true, nil, a[4].R)
		}),
		"logrb(" + lv + str + str + str + str + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.log(a[0].R, a[1].R, src(a[2], a[3]), a[5].R, false, nil, nil)
		}),
		"logrb(" + lv + str + str + str + str + obj + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.log(a[0].R, a[1].R, src(a[2], a[3]), a[5].R, false, []*Object{a[6].R}, nil)
		}),
		"logrb(" + lv + str + str + str + str + "[" + obj + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.log(a[0].R, a[1].R, src(a[2], a[3]), a[5].R, false, objs(a[6]), nil)
		}),
		"logrb(" + lv + str + str + str + str + thr + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.log(a[0].R, a[1].R, src(a[2], a[3]), a[5].R, false, nil, a[6].R)
		}),
		// entering, exiting and throwing log at FINER, which the console
		// handler never writes.
		"entering(" + str + str + ")V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"entering(" + str + str + obj + ")V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"entering(" + str + str + "[" + obj + ")V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"exiting(" + str + str + ")V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"exiting(" + str + str + obj + ")V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"throwing(" + str + str + thr + ")V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"setLevel(" + lv + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			self(a).level = a[1].R
			return void, nil
		}),
		"getLevel()" + lv, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(self(a).level), nil }),
		"isLoggable(" + lv + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return Value{}, t.npe("")
			}
			return Bool(isLoggable(a[0].R, a[1].R)), nil
		}),
		"getName()" + str, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R.native.(*logger).name == "" && a[0].R != t.getLogger("") {
				return Value{}, nil // anonymous
			}
			return t.str(self(a).name), nil
		}),
		"setUseParentHandlers(Z)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			self(a).useParent = a[1].Z()
			return void, nil
		}),
		"getUseParentHandlers()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(self(a).useParent), nil }),
		"getParent()Ljava/util/logging/Logger;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(self(a).parent), nil }),
		"setParent(Ljava/util/logging/Logger;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			self(a).parent = a[1].R
			return void, nil
		}),
	}
	for _, l := range []string{"SEVERE", "WARNING", "INFO", "CONFIG", "FINE", "FINER", "FINEST"} {
		name := strings.ToLower(l)
		get := lvlName(l)
		m = append(m,
			name+"("+str+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
				return void, t.log(a[0].R, get(t), nil, a[1].R, false, nil, nil)
			}),
			name+"("+sup+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
				return void, t.log(a[0].R, get(t), nil, a[1].R, true, nil, nil)
			}),
		)
	}
	reg(lg, m...)
}
