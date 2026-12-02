package vm

import (
	"crypto/hmac"
	"crypto/md5"
	crand "crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha3"
	"crypto/sha512"
	"crypto/subtle"
	"encoding"
	"hash"
	"hash/adler32"
	"hash/crc32"
	"strings"
)

// This file has java.security's MessageDigest and SecureRandom, javax
// .crypto's Mac and SecretKeySpec, and java.util.zip's checksums, on Go's
// crypto and hash packages.

// digests are the MessageDigest algorithms, by upper-case name, each with
// its standard name.
var digests = map[string]struct {
	name string
	make func() hash.Hash
}{
	"MD5":         {"MD5", md5.New},
	"SHA-1":       {"SHA-1", sha1.New},
	"SHA1":        {"SHA-1", sha1.New},
	"SHA":         {"SHA-1", sha1.New},
	"SHA-224":     {"SHA-224", sha256.New224},
	"SHA-256":     {"SHA-256", sha256.New},
	"SHA-384":     {"SHA-384", sha512.New384},
	"SHA-512":     {"SHA-512", sha512.New},
	"SHA-512/224": {"SHA-512/224", sha512.New512_224},
	"SHA-512/256": {"SHA-512/256", sha512.New512_256},
	"SHA3-224":    {"SHA3-224", func() hash.Hash { return sha3.New224() }},
	"SHA3-256":    {"SHA3-256", func() hash.Hash { return sha3.New256() }},
	"SHA3-384":    {"SHA3-384", func() hash.Hash { return sha3.New384() }},
	"SHA3-512":    {"SHA3-512", func() hash.Hash { return sha3.New512() }},
}

// digest is the payload of a MessageDigest.
type digest struct {
	name    string
	h       hash.Hash
	started bool // updated since the last digest or reset
}

// macs are the Mac algorithms, by upper-case name.
var macs = map[string]struct {
	name string
	make func() hash.Hash
}{
	"HMACMD5":        {"HmacMD5", md5.New},
	"HMACSHA1":       {"HmacSHA1", sha1.New},
	"HMACSHA224":     {"HmacSHA224", sha256.New224},
	"HMACSHA256":     {"HmacSHA256", sha256.New},
	"HMACSHA384":     {"HmacSHA384", sha512.New384},
	"HMACSHA512":     {"HmacSHA512", sha512.New},
	"HMACSHA512/224": {"HmacSHA512/224", sha512.New512_224},
	"HMACSHA512/256": {"HmacSHA512/256", sha512.New512_256},
	"HMACSHA3-224":   {"HmacSHA3-224", func() hash.Hash { return sha3.New224() }},
	"HMACSHA3-256":   {"HmacSHA3-256", func() hash.Hash { return sha3.New256() }},
	"HMACSHA3-384":   {"HmacSHA3-384", func() hash.Hash { return sha3.New384() }},
	"HMACSHA3-512":   {"HmacSHA3-512", func() hash.Hash { return sha3.New512() }},
}

// mac is the payload of a Mac: h is nil until init.
type mac struct {
	name string
	make func() hash.Hash
	h    hash.Hash
}

// secretKey is the payload of a SecretKeySpec.
type secretKey struct {
	key       []byte
	algorithm string
}

func init() {
	md := func(o *Object) *digest { return o.native.(*digest) }
	// update writes b to a digest.
	update := func(o *Object, b []byte) {
		d := md(o)
		d.h.Write(b)
		d.started = true
	}
	// finish returns a digest's value and resets it.
	finish := func(o *Object) []byte {
		d := md(o)
		sum := d.h.Sum(nil)
		d.h.Reset()
		d.started = false
		return sum
	}
	getDigest := func(t *Thread, a []Value) (Value, *Object) {
		if a[0].R == nil {
			return Value{}, t.npe("null algorithm name")
		}
		name := jstr(a[0])
		alg, ok := digests[strings.ToUpper(name)]
		if !ok {
			return Value{}, t.throwNew("java/security/NoSuchAlgorithmException", name+" MessageDigest not available")
		}
		o := t.vm.alloc(t.vm.mustLoad("java/security/MessageDigest"))
		o.native = &digest{name: alg.name, h: alg.make()}
		return Ref(o), nil
	}
	reg("java/security/MessageDigest",
		"getInstance(Ljava/lang/String;)Ljava/security/MessageDigest;", nat(getDigest),
		"getInstance(Ljava/lang/String;Ljava/lang/String;)Ljava/security/MessageDigest;", nat(getDigest),
		"update(B)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			update(a[0].R, []byte{byte(a[1].I())})
			return void, nil
		}),
		"update([B)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			update(a[0].R, bytesOf8(a[1].R.native.([]int8)))
			return void, nil
		}),
		"update([BII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			b, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			update(a[0].R, bytesOf8(b))
			return void, nil
		}),
		"digest()[B", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.newByteArray(int8sOf(finish(a[0].R))), nil
		}),
		"digest([B)[B", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return Value{}, t.npe("")
			}
			update(a[0].R, bytesOf8(a[1].R.native.([]int8)))
			return t.newByteArray(int8sOf(finish(a[0].R))), nil
		}),
		"digest([BII)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return Value{}, t.throwNew("java/lang/IllegalArgumentException", "No output buffer given")
			}
			buf := a[1].R.native.([]int8)
			off, n := a[2].I(), a[3].I()
			size := md(a[0].R).h.Size()
			if off < 0 || n < 0 || int(off) > len(buf)-int(n) {
				return Value{}, t.throwNew("java/lang/IllegalArgumentException", "Output buffer too small for specified offset and length")
			}
			if int(n) < size {
				return Value{}, t.throwNew("java/security/DigestException", "partial digests not returned")
			}
			for i, b := range finish(a[0].R) {
				buf[int(off)+i] = int8(b)
			}
			return Int(int32(size)), nil
		}),
		"reset()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			d := md(a[0].R)
			d.h.Reset()
			d.started = false
			return void, nil
		}),
		"getAlgorithm()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.str(md(a[0].R).name), nil
		}),
		"getDigestLength()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Int(int32(md(a[0].R).h.Size())), nil
		}),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			d := md(a[0].R)
			state := "<initialized>"
			if d.started {
				state = "<in progress>"
			}
			return t.str(d.name + " Message Digest from SUN, " + state + "\n"), nil
		}),
		"isEqual([B[B)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			x, y := a[0].R, a[1].R
			if x == y {
				return Bool(true), nil
			}
			if x == nil || y == nil {
				return Bool(false), nil
			}
			return Bool(subtle.ConstantTimeCompare(bytesOf8(x.native.([]int8)), bytesOf8(y.native.([]int8))) == 1), nil
		}),
		"clone()Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) {
			d := md(a[0].R)
			h, ok := cloneHash(d.h, digests[strings.ToUpper(d.name)].make)
			if !ok {
				return Value{}, t.throwNew("java/lang/CloneNotSupportedException", "")
			}
			o := t.vm.alloc(a[0].R.class)
			o.native = &digest{name: d.name, h: h, started: d.started}
			return Ref(o), nil
		}),
	)

	m := func(t *Thread, o *Object) (*mac, *Object) {
		x := o.native.(*mac)
		if x.h == nil {
			return nil, t.throwNew("java/lang/IllegalStateException", "MAC not initialized")
		}
		return x, nil
	}
	getMac := func(t *Thread, a []Value) (Value, *Object) {
		if a[0].R == nil {
			return Value{}, t.npe("null algorithm name")
		}
		name := jstr(a[0])
		alg, ok := macs[strings.ToUpper(name)]
		if !ok {
			return Value{}, t.throwNew("java/security/NoSuchAlgorithmException", "Algorithm "+name+" not available")
		}
		o := t.vm.alloc(t.vm.mustLoad("javax/crypto/Mac"))
		o.native = &mac{name: alg.name, make: alg.make}
		return Ref(o), nil
	}
	macFinal := func(x *mac) []byte {
		sum := x.h.Sum(nil)
		x.h.Reset()
		return sum
	}
	reg("javax/crypto/Mac",
		"getInstance(Ljava/lang/String;)Ljavax/crypto/Mac;", nat(getMac),
		"getInstance(Ljava/lang/String;Ljava/lang/String;)Ljavax/crypto/Mac;", nat(getMac),
		"getAlgorithm()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.str(a[0].R.native.(*mac).name), nil
		}),
		"getMacLength()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Int(int32(a[0].R.native.(*mac).make().Size())), nil
		}),
		"init(Ljava/security/Key;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.throwNew("java/security/InvalidKeyException", "Missing key data")
			}
			enc, exc := t.vcall(a[1].R, "getEncoded", "()[B")
			if exc != nil {
				return void, exc
			}
			if enc.R == nil {
				return void, t.throwNew("java/security/InvalidKeyException", "Missing key data")
			}
			x := a[0].R.native.(*mac)
			x.h = hmac.New(x.make, bytesOf8(enc.R.native.([]int8)))
			return void, nil
		}),
		"update(B)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			x, exc := m(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			x.h.Write([]byte{byte(a[1].I())})
			return void, nil
		}),
		"update([B)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			x, exc := m(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			if a[1].R != nil {
				x.h.Write(bytesOf8(a[1].R.native.([]int8)))
			}
			return void, nil
		}),
		"update([BII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			x, exc := m(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			if a[1].R == nil {
				return void, nil
			}
			b, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, t.throwNew("java/lang/IllegalArgumentException", "Bad arguments")
			}
			x.h.Write(bytesOf8(b))
			return void, nil
		}),
		"doFinal()[B", nat(func(t *Thread, a []Value) (Value, *Object) {
			x, exc := m(t, a[0].R)
			if exc != nil {
				return Value{}, exc
			}
			return t.newByteArray(int8sOf(macFinal(x))), nil
		}),
		"doFinal([B)[B", nat(func(t *Thread, a []Value) (Value, *Object) {
			x, exc := m(t, a[0].R)
			if exc != nil {
				return Value{}, exc
			}
			if a[1].R != nil {
				x.h.Write(bytesOf8(a[1].R.native.([]int8)))
			}
			return t.newByteArray(int8sOf(macFinal(x))), nil
		}),
		"doFinal([BI)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			x, exc := m(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			if a[1].R == nil {
				return void, t.throwNew("javax/crypto/ShortBufferException", "Cannot store MAC in output buffer")
			}
			buf, off := a[1].R.native.([]int8), int(a[2].I())
			if off < 0 || len(buf)-off < x.h.Size() {
				return void, t.throwNew("javax/crypto/ShortBufferException", "Cannot store MAC in output buffer")
			}
			for i, b := range macFinal(x) {
				buf[off+i] = int8(b)
			}
			return void, nil
		}),
		"reset()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if x := a[0].R.native.(*mac); x.h != nil {
				x.h.Reset()
			}
			return void, nil
		}),
		"clone()Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Value{}, t.throwNew("java/lang/CloneNotSupportedException", "")
		}),
	)

	sk := func(o *Object) *secretKey { return o.native.(*secretKey) }
	newKey := func(t *Thread, o *Object, b []int8, alg *Object) *Object {
		if alg == nil {
			return t.throwNew("java/lang/IllegalArgumentException", "Missing argument")
		}
		if len(b) == 0 {
			return t.throwNew("java/lang/IllegalArgumentException", "Empty key")
		}
		o.native = &secretKey{key: bytesOf8(b), algorithm: GoString(alg)}
		return nil
	}
	reg("javax/crypto/spec/SecretKeySpec",
		"<init>([BLjava/lang/String;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.throwNew("java/lang/IllegalArgumentException", "Missing argument")
			}
			return void, newKey(t, a[0].R, a[1].R.native.([]int8), a[2].R)
		}),
		"<init>([BIILjava/lang/String;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.throwNew("java/lang/IllegalArgumentException", "Missing argument")
			}
			b, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, t.throwNew("java/lang/IllegalArgumentException", "Invalid offset/length combination")
			}
			return void, newKey(t, a[0].R, b, a[4].R)
		}),
		"getAlgorithm()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.str(sk(a[0].R).algorithm), nil
		}),
		"getFormat()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.str("RAW"), nil
		}),
		"getEncoded()[B", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.newByteArray(int8sOf(sk(a[0].R).key)), nil
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			// As the JDK's: the key's bytes, then the algorithm's name.
			k := sk(a[0].R)
			h := int32(0)
			for i := 1; i < len(k.key); i++ {
				h += int32(int8(k.key[i])) * int32(i)
			}
			alg := strings.ToLower(k.algorithm)
			if alg == "tripledes" {
				alg = "desede"
			}
			return Int(h ^ javaStringHash(alg)), nil
		}),
		"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == a[1].R {
				return Bool(true), nil
			}
			o, ok := a[1].R.nativeKey()
			if !ok {
				return Bool(false), nil
			}
			k := sk(a[0].R)
			return Bool(strings.EqualFold(k.algorithm, o.algorithm) && subtle.ConstantTimeCompare(k.key, o.key) == 1), nil
		}),
	)

	reg("java/security/SecureRandom",
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			a[0].R.native = &jrandom{secure: true}
			return void, nil
		}),
		"<init>([B)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			a[0].R.native = &jrandom{secure: true}
			return void, nil
		}),
		"getInstance(Ljava/lang/String;)Ljava/security/SecureRandom;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.newSecureRandom(a[0])
		}),
		"getInstance(Ljava/lang/String;Ljava/lang/String;)Ljava/security/SecureRandom;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.newSecureRandom(a[0])
		}),
		"getInstanceStrong()Ljava/security/SecureRandom;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.newSecureRandom(t.str("NativePRNGBlocking"))
		}),
		"getAlgorithm()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.str("NativePRNG"), nil
		}),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.str("NativePRNG"), nil
		}),
		"setSeed([B)V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"setSeed(J)V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"reseed()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"nextBytes([B)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			b := a[1].R.native.([]int8)
			r := make([]byte, len(b))
			crand.Read(r)
			for i, x := range r {
				b[i] = int8(x)
			}
			return void, nil
		}),
		"next(I)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			bits := a[1].I()
			if bits <= 0 {
				return Int(0), nil
			}
			return Int((&jrandom{secure: true}).next(uint(min(bits, 32)))), nil
		}),
		"getSeed(I)[B", nat(func(t *Thread, a []Value) (Value, *Object) {
			return secureBytes(t, a[0].I())
		}),
		"generateSeed(I)[B", nat(func(t *Thread, a []Value) (Value, *Object) {
			return secureBytes(t, a[1].I())
		}),
	)

	// Checksum's default update(byte[]) and the checksums.
	reg("java/util/zip/Checksum",
		"update([B)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			_, exc := t.vcall(a[0].R, "update", "([BII)V", a[1], Int(0), Int(int32(len(a[1].R.native.([]int8)))))
			return void, exc
		}),
	)
	checksum := func(class string, make func() hash.Hash32) {
		h := func(o *Object) hash.Hash32 {
			x, ok := o.native.(hash.Hash32)
			if !ok {
				x = make()
				o.native = x
			}
			return x
		}
		reg(class,
			"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) {
				a[0].R.native = make()
				return void, nil
			}),
			"update(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
				h(a[0].R).Write([]byte{byte(a[1].I())})
				return void, nil
			}),
			"update([BII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
				b, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
				if exc != nil {
					return void, exc
				}
				h(a[0].R).Write(bytesOf8(b))
				return void, nil
			}),
			"reset()V", nat(func(t *Thread, a []Value) (Value, *Object) {
				h(a[0].R).Reset()
				return void, nil
			}),
			"getValue()J", nat(func(t *Thread, a []Value) (Value, *Object) {
				return Long(int64(h(a[0].R).Sum32())), nil
			}),
		)
	}
	checksum("java/util/zip/CRC32", func() hash.Hash32 { return crc32.NewIEEE() })
	checksum("java/util/zip/Adler32", adler32.New)
}

// nativeKey returns a SecretKeySpec's payload.
func (o *Object) nativeKey() (*secretKey, bool) {
	if o == nil {
		return nil, false
	}
	k, ok := o.native.(*secretKey)
	return k, ok
}

// newSecureRandom returns a SecureRandom of a named algorithm: every
// algorithm is the system's random source.
func (t *Thread) newSecureRandom(alg Value) (Value, *Object) {
	if alg.R == nil {
		return Value{}, t.npe("null algorithm name")
	}
	switch name := strings.ToUpper(jstr(alg)); name {
	case "NATIVEPRNG", "NATIVEPRNGBLOCKING", "NATIVEPRNGNONBLOCKING", "SHA1PRNG", "DRBG":
	default:
		return Value{}, t.throwNew("java/security/NoSuchAlgorithmException", jstr(alg)+" SecureRandom not available")
	}
	o := t.vm.alloc(t.vm.mustLoad("java/security/SecureRandom"))
	o.native = &jrandom{secure: true}
	return Ref(o), nil
}

func secureBytes(t *Thread, n int32) (Value, *Object) {
	if n < 0 {
		return Value{}, t.throwNew("java/lang/IllegalArgumentException", "numBytes cannot be negative")
	}
	b := make([]byte, n)
	crand.Read(b)
	return t.newByteArray(int8sOf(b)), nil
}

// cloneHash copies a hash's state, if its type can save it.
func cloneHash(h hash.Hash, make func() hash.Hash) (hash.Hash, bool) {
	m, ok := h.(encoding.BinaryMarshaler)
	if !ok || make == nil {
		return nil, false
	}
	state, err := m.MarshalBinary()
	if err != nil {
		return nil, false
	}
	c := make()
	u, ok := c.(encoding.BinaryUnmarshaler)
	if !ok || u.UnmarshalBinary(state) != nil {
		return nil, false
	}
	return c, true
}

// AccessController: kc run has no security manager, so a privileged
// action just runs. An exception action's checked exception comes back
// wrapped in a PrivilegedActionException, as on a JVM.
func init() {
	const ac = "java/security/AccessController"
	run := nat(func(t *Thread, a []Value) (Value, *Object) {
		if a[0].R == nil {
			return void, t.npe("")
		}
		return t.vcall(a[0].R, "run", "()Ljava/lang/Object;")
	})
	runExc := nat(func(t *Thread, a []Value) (Value, *Object) {
		if a[0].R == nil {
			return void, t.npe("")
		}
		v, exc := t.vcall(a[0].R, "run", "()Ljava/lang/Object;")
		if exc != nil && !exc.class.SubclassOf(t.vm.mustLoad("java/lang/RuntimeException")) && !exc.class.SubclassOf(t.vm.mustLoad("java/lang/Error")) {
			w, e := t.construct("java/security/PrivilegedActionException", "(Ljava/lang/Exception;)V", Ref(exc))
			if e != nil {
				return void, e
			}
			return void, w
		}
		return v, exc
	})
	reg(ac,
		"doPrivileged(Ljava/security/PrivilegedAction;)Ljava/lang/Object;", run,
		"doPrivilegedWithCombiner(Ljava/security/PrivilegedAction;)Ljava/lang/Object;", run,
		"doPrivileged(Ljava/security/PrivilegedExceptionAction;)Ljava/lang/Object;", runExc,
		"doPrivilegedWithCombiner(Ljava/security/PrivilegedExceptionAction;)Ljava/lang/Object;", runExc,
	)
}

func init() {
	const pae = "java/security/PrivilegedActionException"
	reg(pae,
		"getException()Ljava/lang/Exception;", Native(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(throwableOf(a[0].R).cause), nil
		}),
		"toString()Ljava/lang/String;", Native(func(t *Thread, a []Value) (Value, *Object) {
			s := a[0].R.class.JavaName()
			if c := throwableOf(a[0].R).cause; c != nil {
				cs, exc := t.toString(c)
				if exc != nil {
					return void, exc
				}
				s += ": " + cs
			}
			return t.str(s), nil
		}),
	)
}
