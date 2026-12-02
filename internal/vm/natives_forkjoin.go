package vm

import "strings"

// ForkJoinTask, run on the calling thread: fork, invoke and join all run
// exec() at once, which a program can't tell from a pool with one
// worker. And java.util.zip.ZipEntry's fields, without archives.

// fjTask is a ForkJoinTask's state.
type fjTask struct {
	done  bool
	exc   *Object
	tag   int16
	value Value // RecursiveTask's result
}

func fjOf(o *Object) *fjTask {
	if s, ok := o.native.(*fjTask); ok {
		return s
	}
	s := &fjTask{}
	o.native = s
	return s
}

// zipEntry is a ZipEntry's payload.
type zipEntry struct {
	name, comment, extra   *Object
	mtime, atime, ctime    *Object // FileTimes
	size, csize, crc, time int64
	method                 int32
	flag                   int32   // the general purpose flags read from an archive
	attrs                  *Object // a JarEntry's Attributes, once known
	jar                    *Object // the JarFile a JarEntry is from, for its Attributes
}

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const fjt = "java/util/concurrent/ForkJoinTask"

	// run execs a task once and records how it ended.
	run := func(t *Thread, o *Object) *Object {
		s := fjOf(o)
		if s.done {
			return nil
		}
		_, exc := t.vcall(o, "exec", "()Z")
		s.done, s.exc = true, exc
		return nil
	}
	result := func(t *Thread, o *Object) (Value, *Object) {
		if exc := run(t, o); exc != nil {
			return void, exc
		}
		if s := fjOf(o); s.exc != nil {
			return void, s.exc
		}
		return t.vcall(o, "getRawResult", "()Ljava/lang/Object;")
	}
	quiet := nat(func(t *Thread, a []Value) (Value, *Object) { return void, run(t, a[0].R) })
	get := nat(func(t *Thread, a []Value) (Value, *Object) {
		if exc := run(t, a[0].R); exc != nil {
			return void, exc
		}
		if s := fjOf(a[0].R); s.exc != nil {
			e := t.newThrowable("java/util/concurrent/ExecutionException", nil, s.exc)
			return void, e
		}
		return t.vcall(a[0].R, "getRawResult", "()Ljava/lang/Object;")
	})
	reg(fjt,
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { fjOf(a[0].R); return void, nil }),
		"fork()Ljava/util/concurrent/ForkJoinTask;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return a[0], run(t, a[0].R)
		}),
		"join()Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) { return result(t, a[0].R) }),
		"invoke()Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) { return result(t, a[0].R) }),
		"invokeAll(Ljava/util/concurrent/ForkJoinTask;Ljava/util/concurrent/ForkJoinTask;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			for _, v := range a[:2] {
				if _, exc := result(t, v.R); exc != nil {
					return void, exc
				}
			}
			return void, nil
		}),
		"invokeAll([Ljava/util/concurrent/ForkJoinTask;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			for _, o := range a[0].R.native.([]*Object) {
				if _, exc := result(t, Ref(o).R); exc != nil {
					return void, exc
				}
			}
			return void, nil
		}),
		"invokeAll(Ljava/util/Collection;)Ljava/util/Collection;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return a[0], t.forEach(a[0].R, func(o *Object) *Object {
				_, exc := result(t, o)
				return exc
			})
		}),
		"cancel(Z)Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(false), nil }),
		"isDone()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(fjOf(a[0].R).done), nil }),
		"isCancelled()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(false), nil }),
		"isCompletedAbnormally()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(fjOf(a[0].R).exc != nil), nil }),
		"isCompletedNormally()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := fjOf(a[0].R)
			return Bool(s.done && s.exc == nil), nil
		}),
		"getException()Ljava/lang/Throwable;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(fjOf(a[0].R).exc), nil }),
		"completeExceptionally(Ljava/lang/Throwable;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := fjOf(a[0].R)
			s.done, s.exc = true, a[1].R
			return void, nil
		}),
		"complete(Ljava/lang/Object;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if _, exc := t.vcall(a[0].R, "setRawResult", "(Ljava/lang/Object;)V", a[1]); exc != nil {
				return void, exc
			}
			fjOf(a[0].R).done = true
			return void, nil
		}),
		"quietlyComplete()V", nat(func(t *Thread, a []Value) (Value, *Object) { fjOf(a[0].R).done = true; return void, nil }),
		"get()Ljava/lang/Object;", get,
		"get(JLjava/util/concurrent/TimeUnit;)Ljava/lang/Object;", get,
		"quietlyJoin()V", quiet,
		"quietlyInvoke()V", quiet,
		"reinitialize()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := fjOf(a[0].R)
			s.done, s.exc = false, nil
			return void, nil
		}),
		"inForkJoinPool()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(false), nil }),
		"getForkJoinTaskTag()S", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(fjOf(a[0].R).tag)), nil }),
		"setForkJoinTaskTag(S)S", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := fjOf(a[0].R)
			old := s.tag
			s.tag = int16(a[1].I())
			return Int(int32(old)), nil
		}),
		"compareAndSetForkJoinTaskTag(SS)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := fjOf(a[0].R)
			if s.tag != int16(a[1].I()) {
				return Bool(false), nil
			}
			s.tag = int16(a[2].I())
			return Bool(true), nil
		}),
	)
	reg("java/util/concurrent/RecursiveAction",
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { fjOf(a[0].R); return void, nil }),
		"getRawResult()Ljava/lang/Void;", nat(func(t *Thread, a []Value) (Value, *Object) { return Value{}, nil }),
		"getRawResult()Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) { return Value{}, nil }),
		"setRawResult(Ljava/lang/Void;)V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"setRawResult(Ljava/lang/Object;)V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"exec()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, exc := t.vcall(a[0].R, "compute", "()V")
			return Bool(true), exc
		}),
	)

	// ZipEntry.
	const ze = "java/util/zip/ZipEntry"
	zp := func(a []Value) *zipEntry { return a[0].R.native.(*zipEntry) }
	ftime := func(get func(z *zipEntry) **Object) (Native, Native) {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
				if a[1].R == nil {
					return void, t.npe("")
				}
				*get(zp(a)) = a[1].R
				return a[0], nil
			}), nat(func(t *Thread, a []Value) (Value, *Object) {
				return Ref(*get(zp(a))), nil
			})
	}
	setM, getM := ftime(func(z *zipEntry) **Object { return &z.mtime })
	setA, getA := ftime(func(z *zipEntry) **Object { return &z.atime })
	setC, getC := ftime(func(z *zipEntry) **Object { return &z.ctime })
	long := func(get func(z *zipEntry) *int64, check bool) (Native, Native) {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
				if check && a[1].J() < 0 {
					return void, t.throwNew("java/lang/IllegalArgumentException", "invalid entry size")
				}
				*get(zp(a)) = a[1].J()
				return void, nil
			}), nat(func(t *Thread, a []Value) (Value, *Object) {
				return Long(*get(zp(a))), nil
			})
	}
	setSize, getSize := long(func(z *zipEntry) *int64 { return &z.size }, true)
	setCSize, getCSize := long(func(z *zipEntry) *int64 { return &z.csize }, false)
	reg(ze,
		"<init>(Ljava/lang/String;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("name")
			}
			if len(chars(a[1].R)) > 0xFFFF {
				return void, t.throwNew("java/lang/IllegalArgumentException", "entry name too long")
			}
			a[0].R.native = &zipEntry{name: a[1].R, size: -1, csize: -1, crc: -1, time: -1, method: -1}
			return void, nil
		}),
		"<init>(Ljava/util/zip/ZipEntry;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("entry")
			}
			z := *a[1].R.native.(*zipEntry)
			a[0].R.native = &z
			return void, nil
		}),
		"getName()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(zp(a).name), nil }),
		"setTime(J)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			zp(a).time = a[1].J()
			zp(a).mtime = t.newFileTime(a[1].J(), "MILLISECONDS")
			return void, nil
		}),
		"getTime()J", nat(func(t *Thread, a []Value) (Value, *Object) {
			if m := zp(a).mtime; m != nil {
				f := m.native.(*fileTime)
				return Long(convertUnit(f.v, f.unit, "MILLISECONDS")), nil
			}
			return Long(-1), nil
		}),
		"setLastModifiedTime(Ljava/nio/file/attribute/FileTime;)Ljava/util/zip/ZipEntry;", setM,
		"getLastModifiedTime()Ljava/nio/file/attribute/FileTime;", getM,
		"setLastAccessTime(Ljava/nio/file/attribute/FileTime;)Ljava/util/zip/ZipEntry;", setA,
		"getLastAccessTime()Ljava/nio/file/attribute/FileTime;", getA,
		"setCreationTime(Ljava/nio/file/attribute/FileTime;)Ljava/util/zip/ZipEntry;", setC,
		"getCreationTime()Ljava/nio/file/attribute/FileTime;", getC,
		"setSize(J)V", setSize,
		"getSize()J", getSize,
		"setCompressedSize(J)V", setCSize,
		"getCompressedSize()J", getCSize,
		"setCrc(J)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].J() < 0 || a[1].J() > 0xFFFFFFFF {
				return void, t.throwNew("java/lang/IllegalArgumentException", "invalid entry crc-32")
			}
			zp(a).crc = a[1].J()
			return void, nil
		}),
		"getCrc()J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(zp(a).crc), nil }),
		"setMethod(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if m := a[1].I(); m != 0 && m != 8 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "invalid compression method")
			}
			zp(a).method = a[1].I()
			return void, nil
		}),
		"getMethod()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(zp(a).method), nil }),
		"setExtra([B)V", nat(func(t *Thread, a []Value) (Value, *Object) { zp(a).extra = a[1].R; return void, nil }),
		"getExtra()[B", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(zp(a).extra), nil }),
		"setComment(Ljava/lang/String;)V", nat(func(t *Thread, a []Value) (Value, *Object) { zp(a).comment = a[1].R; return void, nil }),
		"getComment()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(zp(a).comment), nil }),
		"isDirectory()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Bool(strings.HasSuffix(GoString(zp(a).name), "/")), nil
		}),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(zp(a).name), nil }),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(stringHash(chars(zp(a).name))), nil }),
		"clone()Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) {
			o := t.vm.alloc(a[0].R.class)
			copy(o.fields, a[0].R.fields)
			z := *zp(a)
			o.native = &z
			return Ref(o), nil
		}),
	)
}
