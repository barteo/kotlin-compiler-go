package vm

import (
	"math"
	"sort"
	"strings"
	"time"
	"unicode/utf16"
)

// This file has Hashtable and Properties. They keep their entries as
// HashMap does, so they iterate in HashMap's order: the JDK's Properties
// does too (it is a ConcurrentHashMap inside), its Hashtable doesn't.

// regHashtable registers Hashtable's and Properties' own natives over
// the HashMap ones natives_map.go has registered for them.
func regHashtable() {
	const obj = "Ljava/lang/Object;"
	const s = "Ljava/lang/String;"
	hmNat := func(key string) Native { return natives["java/util/HashMap."+key] }
	// nonNull rejects null arguments among the first n, as Hashtable does.
	nonNull := func(key string, n int) Native {
		f := hmNat(key)
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			for i := 1; i <= n; i++ {
				if a[i].R == nil {
					return Value{}, t.npe("")
				}
			}
			return f(t, a)
		})
	}
	hm := func(a []Value) *hashMap { return a[0].R.native.(*hashMap) }
	enumeration := func(t *Thread, xs []*Object) Value {
		return Ref(t.vm.newGo("java/util/concurrent/ConcurrentHashMap$Enum", &arrayList{a: xs}))
	}
	common := []any{
		"put(" + obj + obj + ")" + obj, nonNull("put("+obj+obj+")"+obj, 2),
		"putIfAbsent(" + obj + obj + ")" + obj, nonNull("putIfAbsent("+obj+obj+")"+obj, 2),
		"get(" + obj + ")" + obj, nonNull("get("+obj+")"+obj, 1),
		"getOrDefault(" + obj + obj + ")" + obj, nonNull("getOrDefault("+obj+obj+")"+obj, 1),
		"containsKey(" + obj + ")Z", nonNull("containsKey("+obj+")Z", 1),
		"containsValue(" + obj + ")Z", nonNull("containsValue("+obj+")Z", 1),
		"contains(" + obj + ")Z", nonNull("containsValue("+obj+")Z", 1),
		"remove(" + obj + ")" + obj, nonNull("remove("+obj+")"+obj, 1),
		"keys()Ljava/util/Enumeration;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return enumeration(t, hm(a).keys()), nil
		}),
		"elements()Ljava/util/Enumeration;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return enumeration(t, hm(a).values()), nil
		}),
		"rehash()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
	}
	reg("java/util/Hashtable", common...)
	reg("java/util/Properties", common...)
	reg("java/util/Dictionary", "<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }))

	const props = "java/util/Properties"
	defaultsSlot := func(t *Thread) int { return t.vm.mustLoad(props).field("defaults", "").slot }
	defaults := func(t *Thread, o *Object) *Object { return o.fields[defaultsSlot(t)].R }
	getProperty := func(t *Thread, o, key *Object) (*Object, *Object) {
		if key == nil {
			return nil, t.npe("")
		}
		if m, ok := o.native.(*hashMap); ok {
			e, exc := t.mapGet(m, key)
			if exc != nil {
				return nil, exc
			}
			if e != nil && e.val != nil && e.val.class == t.vm.stringClass {
				return e.val, nil
			}
		}
		if d := defaults(t, o); d != nil {
			v, exc := t.vcall(d, "getProperty", "("+s+")"+s, Ref(key))
			return v.R, exc
		}
		return nil, nil
	}
	// enumerate puts a Properties' entries and its defaults' into m,
	// only string ones if strings.
	var enumerate func(t *Thread, o *Object, m *hashMap, strs bool) *Object
	enumerate = func(t *Thread, o *Object, m *hashMap, strs bool) *Object {
		if d := defaults(t, o); d != nil {
			if exc := enumerate(t, d, m, strs); exc != nil {
				return exc
			}
		}
		pm, ok := o.native.(*hashMap)
		if !ok {
			return nil
		}
		for _, n := range pm.nodes() {
			if n.key.class != t.vm.stringClass {
				if strs {
					continue
				}
				return t.throwNew("java/lang/ClassCastException", "class "+n.key.class.JavaName()+" cannot be cast to class java.lang.String")
			}
			if strs && (n.val == nil || n.val.class != t.vm.stringClass) {
				continue
			}
			if _, _, exc := t.mapPut(m, n.key, n.val, false); exc != nil {
				return exc
			}
		}
		return nil
	}
	initProps := func(t *Thread, o *Object, capacity int, d *Object) {
		m := newHashMap(capacity, 0.75, false)
		m.owner = o
		o.native = m
		o.fields[defaultsSlot(t)] = Ref(d)
	}
	load := func(t *Thread, o *Object, cs []uint16) *Object {
		return loadProperties(cs, func(k, v []uint16) *Object {
			_, exc := t.vcall(o, "put", "("+obj+obj+")"+obj, t.newString(k), t.newString(v))
			return exc
		}, t)
	}
	store := func(t *Thread, o *Object, comments *Object, escUnicode bool, write func(string) *Object) *Object {
		var sb strings.Builder
		if comments != nil {
			sb.WriteString(propsComment(chars(comments)))
		}
		sb.WriteString("#" + dateString(t.defaultZoneInfo(), time.Now().UnixMilli()) + "\n")
		m, ok := o.native.(*hashMap)
		if ok {
			nodes := m.nodes()
			type kv struct{ k, v []uint16 }
			var es []kv
			for _, n := range nodes {
				if n.key.class != t.vm.stringClass || n.val == nil || n.val.class != t.vm.stringClass {
					return t.throwNew("java/lang/ClassCastException", "class java.lang.Object cannot be cast to class java.lang.String")
				}
				es = append(es, kv{chars(n.key), chars(n.val)})
			}
			sort.SliceStable(es, func(i, j int) bool { return compareChars(es[i].k, es[j].k) < 0 })
			for _, e := range es {
				sb.WriteString(propsEscape(e.k, true, escUnicode) + "=" + propsEscape(e.v, false, escUnicode) + "\n")
			}
		}
		return write(sb.String())
	}
	writerOut := func(t *Thread, w *Object) func(string) *Object {
		return func(str string) *Object {
			if w == nil {
				return t.npe("")
			}
			if _, exc := t.vcall(w, "write", "("+s+")V", t.str(str)); exc != nil {
				return exc
			}
			_, exc := t.vcall(w, "flush", "()V")
			return exc
		}
	}
	streamOut := func(t *Thread, out *Object) func(string) *Object {
		return func(str string) *Object {
			if out == nil {
				return t.npe("")
			}
			cs := toUTF16(str)
			b := make([]int8, len(cs))
			for i, c := range cs {
				b[i] = int8(byte(c))
			}
			if _, exc := t.vcall(out, "write", "([B)V", t.newByteArray(b)); exc != nil {
				return exc
			}
			_, exc := t.vcall(out, "flush", "()V")
			return exc
		}
	}
	list := func(t *Thread, a []Value) (Value, *Object) {
		out := a[1].R
		if out == nil {
			return void, t.npe("")
		}
		println := func(str string) *Object {
			_, exc := t.vcall(out, "println", "("+s+")V", t.str(str))
			return exc
		}
		if exc := println("-- listing properties --"); exc != nil {
			return void, exc
		}
		m := newHashMap(-1, 0.75, false)
		if exc := enumerate(t, a[0].R, m, false); exc != nil {
			return void, exc
		}
		for _, n := range m.nodes() {
			v, exc := t.toString(n.val)
			if exc != nil {
				return void, exc
			}
			if r := []rune(v); len(toUTF16(v)) > 40 {
				v = string(r[:37]) + "..."
			}
			if exc := println(GoString(n.key) + "=" + v); exc != nil {
				return void, exc
			}
		}
		return void, nil
	}
	reg(props,
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { initProps(t, a[0].R, -1, nil); return void, nil }),
		"<init>(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].I() < 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "Illegal initial capacity: "+itoa(a[1].I()))
			}
			initProps(t, a[0].R, int(math.Max(float64(a[1].I()), 1)), nil)
			return void, nil
		}),
		"<init>(Ljava/util/Properties;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			initProps(t, a[0].R, -1, a[1].R)
			return void, nil
		}),
		"setProperty("+s+s+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.vcall(a[0].R, "put", "("+obj+obj+")"+obj, a[1], a[2])
		}),
		"getProperty("+s+")"+s, nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := getProperty(t, a[0].R, a[1].R)
			return Ref(v), exc
		}),
		"getProperty("+s+s+")"+s, nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := t.vcall(a[0].R, "getProperty", "("+s+")"+s, a[1])
			if exc != nil || v.R != nil {
				return v, exc
			}
			return a[2], nil
		}),
		"propertyNames()Ljava/util/Enumeration;", nat(func(t *Thread, a []Value) (Value, *Object) {
			m := newHashMap(-1, 0.75, false)
			if exc := enumerate(t, a[0].R, m, false); exc != nil {
				return Value{}, exc
			}
			return enumeration(t, m.keys()), nil
		}),
		"stringPropertyNames()Ljava/util/Set;", nat(func(t *Thread, a []Value) (Value, *Object) {
			m := newHashMap(-1, 0.75, false)
			if exc := enumerate(t, a[0].R, m, true); exc != nil {
				return Value{}, exc
			}
			set := t.vm.alloc(t.vm.mustLoad("java/util/LinkedHashSet"))
			set.native = newHashMap(-1, 0.75, true)
			for _, k := range m.keys() {
				if _, exc := t.vcall(set, "add", "("+obj+")Z", Ref(k)); exc != nil {
					return Value{}, exc
				}
			}
			return t.InvokeStatic("java/util/Collections", "unmodifiableSet", "(Ljava/util/Set;)Ljava/util/Set;", Ref(set))
		}),
		"load(Ljava/io/Reader;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			var cs []uint16
			buf := t.vm.newPrimArray('C', 8192)
			for {
				v, exc := t.vcall(a[1].R, "read", "([CII)I", Ref(buf), Int(0), Int(8192))
				if exc != nil {
					return void, exc
				}
				if v.I() < 0 {
					break
				}
				cs = append(cs, buf.native.([]uint16)[:v.I()]...)
			}
			return void, load(t, a[0].R, cs)
		}),
		"load(Ljava/io/InputStream;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			b, exc := t.readAll(a[1].R, math.MaxInt32)
			if exc != nil {
				return void, exc
			}
			cs := make([]uint16, len(b))
			for i, c := range b {
				cs[i] = uint16(c)
			}
			return void, load(t, a[0].R, cs)
		}),
		"store(Ljava/io/Writer;"+s+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, store(t, a[0].R, a[2].R, false, writerOut(t, a[1].R))
		}),
		"store(Ljava/io/OutputStream;"+s+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, store(t, a[0].R, a[2].R, true, streamOut(t, a[1].R))
		}),
		"save(Ljava/io/OutputStream;"+s+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			exc := store(t, a[0].R, a[2].R, true, streamOut(t, a[1].R))
			if exc != nil && exc.class.isSubclassOfName("java/io/IOException") {
				return void, nil
			}
			return void, exc
		}),
		"list(Ljava/io/PrintStream;)V", nat(list),
		"list(Ljava/io/PrintWriter;)V", nat(list),
	)
}

// loadProperties parses the .properties format, as Properties.load does.
func loadProperties(cs []uint16, put func(k, v []uint16) *Object, t *Thread) *Object {
	isWS := func(c uint16) bool { return c == ' ' || c == '\t' || c == '\f' }
	n := len(cs)
	i := 0
	for i < n {
		for i < n && (isWS(cs[i]) || cs[i] == '\n' || cs[i] == '\r') {
			i++
		}
		if i >= n {
			break
		}
		if cs[i] == '#' || cs[i] == '!' {
			for i < n && cs[i] != '\n' && cs[i] != '\r' {
				i++
			}
			continue
		}
		var line []uint16
		trailing := func() int {
			k := 0
			for j := len(line) - 1; j >= 0 && line[j] == '\\'; j-- {
				k++
			}
			return k
		}
		for i < n {
			c := cs[i]
			if c == '\n' || c == '\r' {
				i++
				if trailing()%2 == 1 {
					line = line[:len(line)-1]
					if c == '\r' && i < n && cs[i] == '\n' {
						i++
					}
					for i < n && isWS(cs[i]) {
						i++
					}
					continue
				}
				break
			}
			line = append(line, c)
			i++
		}
		if i >= n && trailing()%2 == 1 {
			line = line[:len(line)-1]
		}
		keyLen, valueStart := 0, len(line)
		hasSep, pb := false, false
		for keyLen < len(line) {
			c := line[keyLen]
			if (c == '=' || c == ':') && !pb {
				valueStart, hasSep = keyLen+1, true
				break
			}
			if isWS(c) && !pb {
				valueStart = keyLen + 1
				break
			}
			pb = c == '\\' && !pb
			keyLen++
		}
		for valueStart < len(line) {
			c := line[valueStart]
			if !isWS(c) {
				if !hasSep && (c == '=' || c == ':') {
					hasSep = true
				} else {
					break
				}
			}
			valueStart++
		}
		k, ok := propsUnescape(line[:keyLen])
		v, ok2 := propsUnescape(line[valueStart:])
		if !ok || !ok2 {
			return t.throwNew("java/lang/IllegalArgumentException", "Malformed \\uxxxx encoding.")
		}
		if exc := put(k, v); exc != nil {
			return exc
		}
	}
	return nil
}

func propsUnescape(in []uint16) ([]uint16, bool) {
	out := make([]uint16, 0, len(in))
	for i := 0; i < len(in); i++ {
		c := in[i]
		if c != '\\' || i+1 >= len(in) {
			if c != '\\' {
				out = append(out, c)
			}
			continue
		}
		i++
		c = in[i]
		switch c {
		case 'u':
			if i+4 >= len(in) {
				return nil, false
			}
			v := uint16(0)
			for k := 1; k <= 4; k++ {
				d := in[i+k]
				switch {
				case d >= '0' && d <= '9':
					v = v<<4 + d - '0'
				case d >= 'a' && d <= 'f':
					v = v<<4 + d - 'a' + 10
				case d >= 'A' && d <= 'F':
					v = v<<4 + d - 'A' + 10
				default:
					return nil, false
				}
			}
			out = append(out, v)
			i += 4
		case 't':
			out = append(out, '\t')
		case 'r':
			out = append(out, '\r')
		case 'n':
			out = append(out, '\n')
		case 'f':
			out = append(out, '\f')
		default:
			out = append(out, c)
		}
	}
	return out, true
}

const upperHex = "0123456789ABCDEF"

// propsEscape is Properties.saveConvert.
func propsEscape(cs []uint16, escapeSpace, escapeUnicode bool) string {
	var b []uint16
	for x, c := range cs {
		if c > 61 && c < 127 {
			if c == '\\' {
				b = append(b, '\\', '\\')
			} else {
				b = append(b, c)
			}
			continue
		}
		switch c {
		case ' ':
			if x == 0 || escapeSpace {
				b = append(b, '\\')
			}
			b = append(b, ' ')
		case '\t':
			b = append(b, '\\', 't')
		case '\n':
			b = append(b, '\\', 'n')
		case '\r':
			b = append(b, '\\', 'r')
		case '\f':
			b = append(b, '\\', 'f')
		case '=', ':', '#', '!':
			b = append(b, '\\', c)
		default:
			if (c < 0x20 || c > 0x7e) && escapeUnicode {
				b = append(b, '\\', 'u', uint16(upperHex[c>>12]), uint16(upperHex[c>>8&15]), uint16(upperHex[c>>4&15]), uint16(upperHex[c&15]))
			} else {
				b = append(b, c)
			}
		}
	}
	return string(utf16.Decode(b))
}

// propsComment is Properties.writeComments, with its line separator.
func propsComment(cs []uint16) string {
	var b []uint16
	b = append(b, '#')
	for i := 0; i < len(cs); i++ {
		c := cs[i]
		switch {
		case c == '\n' || c == '\r':
			if c == '\r' && i+1 < len(cs) && cs[i+1] == '\n' {
				i++
			}
			b = append(b, '\n')
			if i+1 >= len(cs) || cs[i+1] != '#' && cs[i+1] != '!' {
				b = append(b, '#')
			}
		case c > 0xff:
			b = append(b, '\\', 'u', uint16(upperHex[c>>12]), uint16(upperHex[c>>8&15]), uint16(upperHex[c>>4&15]), uint16(upperHex[c&15]))
		default:
			b = append(b, c)
		}
	}
	b = append(b, '\n')
	return string(utf16.Decode(b))
}
