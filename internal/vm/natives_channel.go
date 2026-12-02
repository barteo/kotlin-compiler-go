package vm

import (
	"io"
	"os"
	"syscall"
)

// java.nio.channels: FileChannel over an *os.File, FileLock, and the
// Channels adapters between channels and streams.

const (
	fchanImpl = "sun/nio/ch/FileChannelImpl"
	flockImpl = "sun/nio/ch/FileLockImpl"
	chInImpl  = "sun/nio/ch/ChannelInputStream"
	chOutImpl = "java/nio/channels/Channels$1"
	rchImpl   = "java/nio/channels/Channels$ReadableByteChannelImpl"
	wchImpl   = "java/nio/channels/Channels$WritableByteChannelImpl"
	bbD       = "Ljava/nio/ByteBuffer;"
)

// fchan is a FileChannel's payload.
type fchan struct {
	f           *os.File
	read, write bool
	closed      bool
	stream      *fileStream // the stream it came from, if any
	locks       []*flock
	path        string
}

// flock is a FileLock's payload.
type flock struct {
	ch        *Object
	pos, size int64
	shared    bool
	valid     bool
}

// streamCh is the payload of a Channels adapter: a stream, or a
// channel, it wraps.
type streamCh struct {
	o      *Object
	closed bool
}

func (t *Thread) closedChannel() *Object {
	return t.throwNew("java/nio/channels/ClosedChannelException", "")
}

func (t *Thread) fchanOf(o *Object) (*fchan, *Object) {
	c := o.native.(*fchan)
	if c.stream != nil && c.stream.closed {
		c.closed = true
	}
	if c.closed {
		return nil, t.closedChannel()
	}
	return c, nil
}

func (t *Thread) newFileChannel(c *fchan) *Object { return t.vm.newGo(fchanImpl, c) }

// openChannel is Files.newByteChannel and FileChannel.open.
func (t *Thread) openChannel(p string, opts map[string]bool, attrs *Object) (Value, *Object) {
	f, exc := t.openPath(p, opts, false)
	if exc != nil {
		return void, exc
	}
	if exc := t.applyAttrs(p, attrs); exc != nil {
		f.Close()
		return void, exc
	}
	write := opts["WRITE"] || opts["APPEND"]
	return Ref(t.newFileChannel(&fchan{f: f, read: opts["READ"] || !write, write: write, path: p})), nil
}

// readInto reads from r into a ByteBuffer's remaining space.
func (t *Thread) readIntoBuf(r func([]byte) (int, error), b *nbuf) (int, *Object) {
	if b.ro {
		return 0, t.readOnly()
	}
	if b.rem() == 0 {
		return 0, nil
	}
	buf := make([]byte, b.rem())
	n, err := r(buf)
	for i := 0; i < n; i++ {
		b.set(b.pos+i, Int(int32(int8(buf[i]))))
	}
	b.pos += n
	if n > 0 {
		return n, nil
	}
	if err == io.EOF {
		return -1, nil
	}
	if err != nil {
		return 0, t.ioFail(err)
	}
	return 0, nil
}

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	fc := func(t *Thread, a []Value) (*fchan, *Object) { return t.fchanOf(a[0].R) }
	nonReadable := func(t *Thread) *Object { return t.throwNew("java/nio/channels/NonReadableChannelException", "") }
	nonWritable := func(t *Thread) *Object { return t.throwNew("java/nio/channels/NonWritableChannelException", "") }

	read := func(t *Thread, a []Value, at int64) (Value, *Object) {
		c, exc := fc(t, a)
		if exc != nil {
			return void, exc
		}
		b, exc := t.bufArg(a[1])
		if exc != nil {
			return void, exc
		}
		if !c.read {
			return void, nonReadable(t)
		}
		r := c.f.Read
		if at >= 0 {
			r = func(p []byte) (int, error) { return c.f.ReadAt(p, at) }
		}
		n, exc := t.readIntoBuf(r, b)
		return Int(int32(n)), exc
	}
	write := func(t *Thread, a []Value, at int64) (Value, *Object) {
		c, exc := fc(t, a)
		if exc != nil {
			return void, exc
		}
		b, exc := t.bufArg(a[1])
		if exc != nil {
			return void, exc
		}
		if !c.write {
			return void, nonWritable(t)
		}
		data := bytesOf8(b.remainingBytes(true))
		var err error
		if at >= 0 {
			_, err = c.f.WriteAt(data, at)
		} else {
			_, err = c.f.Write(data)
		}
		if err != nil {
			return void, t.ioFail(err)
		}
		return Int(int32(len(data))), nil
	}
	// vector calls read or write on each buffer of an array range.
	vector := func(t *Thread, a []Value, off, n int, f func(t *Thread, a []Value, at int64) (Value, *Object)) (Value, *Object) {
		if a[1].R == nil {
			return void, t.npe("")
		}
		bufs := a[1].R.native.([]*Object)
		if off < 0 || n < 0 || off > len(bufs)-n {
			return void, t.bufIndex()
		}
		var total int64
		for _, b := range bufs[off : off+n] {
			r, exc := f(t, []Value{a[0], Ref(b)}, -1)
			if exc != nil {
				return void, exc
			}
			if r.I() < 0 {
				if total == 0 {
					return Long(-1), nil
				}
				break
			}
			total += int64(r.I())
			if nb := b.native.(*nbuf); nb.rem() > 0 {
				break
			}
		}
		return Long(total), nil
	}
	size := func(t *Thread, a []Value) (int64, *Object) {
		c, exc := fc(t, a)
		if exc != nil {
			return 0, exc
		}
		st, err := c.f.Stat()
		if err != nil {
			return 0, t.ioFail(err)
		}
		return st.Size(), nil
	}
	setPos := nat(func(t *Thread, a []Value) (Value, *Object) {
		c, exc := fc(t, a)
		if exc != nil {
			return void, exc
		}
		if a[1].J() < 0 {
			return void, t.throwNew("java/lang/IllegalArgumentException", "")
		}
		if _, err := c.f.Seek(a[1].J(), io.SeekStart); err != nil {
			return void, t.ioFail(err)
		}
		return a[0], nil
	})
	truncate := nat(func(t *Thread, a []Value) (Value, *Object) {
		c, exc := fc(t, a)
		if exc != nil {
			return void, exc
		}
		if a[1].J() < 0 {
			return void, t.throwNew("java/lang/IllegalArgumentException", "Negative size")
		}
		if !c.write {
			return void, nonWritable(t)
		}
		n, exc := size(t, a)
		if exc != nil {
			return void, exc
		}
		pos, _ := c.f.Seek(0, io.SeekCurrent)
		if a[1].J() < n {
			if err := c.f.Truncate(a[1].J()); err != nil {
				return void, t.ioFail(err)
			}
		}
		if pos > a[1].J() {
			c.f.Seek(a[1].J(), io.SeekStart)
		}
		return a[0], nil
	})
	lock := func(t *Thread, a []Value, pos, n int64, shared bool) (Value, *Object) {
		c, exc := fc(t, a)
		if exc != nil {
			return void, exc
		}
		if pos < 0 || n < 0 {
			return void, t.throwNew("java/lang/IllegalArgumentException", "Negative position or size")
		}
		if shared && !c.read {
			return void, nonReadable(t)
		}
		if !shared && !c.write {
			return void, nonWritable(t)
		}
		for _, l := range c.locks {
			if l.valid && pos < l.pos+l.size && l.pos < pos+n {
				return void, t.throwNew("java/nio/channels/OverlappingFileLockException", "")
			}
		}
		l := &flock{ch: a[0].R, pos: pos, size: n, shared: shared, valid: true}
		c.locks = append(c.locks, l)
		return Ref(t.vm.newGo(flockImpl, l)), nil
	}
	lockAll := nat(func(t *Thread, a []Value) (Value, *Object) {
		return lock(t, a, a[1].J(), a[2].J(), a[3].Z())
	})
	readM := nat(func(t *Thread, a []Value) (Value, *Object) { return read(t, a, -1) })
	writeM := nat(func(t *Thread, a []Value) (Value, *Object) { return write(t, a, -1) })
	defGoClass(fchanImpl, "java/nio/channels/FileChannel", nil,
		"read("+bbD+")I", readM,
		"write("+bbD+")I", writeM,
		"read("+bbD+"J)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[2].J() < 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "Negative position")
			}
			return read(t, a, a[2].J())
		}),
		"write("+bbD+"J)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[2].J() < 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "Negative position")
			}
			return write(t, a, a[2].J())
		}),
		"read([Ljava/nio/ByteBuffer;II)J", nat(func(t *Thread, a []Value) (Value, *Object) {
			return vector(t, a, int(a[2].I()), int(a[3].I()), read)
		}),
		"write([Ljava/nio/ByteBuffer;II)J", nat(func(t *Thread, a []Value) (Value, *Object) {
			return vector(t, a, int(a[2].I()), int(a[3].I()), write)
		}),
		"position()J", nat(func(t *Thread, a []Value) (Value, *Object) {
			c, exc := fc(t, a)
			if exc != nil {
				return void, exc
			}
			p, err := c.f.Seek(0, io.SeekCurrent)
			if err != nil {
				return void, t.ioFail(err)
			}
			return Long(p), nil
		}),
		"position(J)Ljava/nio/channels/FileChannel;", setPos,
		"position(J)Ljava/nio/channels/SeekableByteChannel;", setPos,
		"size()J", nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := size(t, a)
			return Long(n), exc
		}),
		"truncate(J)Ljava/nio/channels/FileChannel;", truncate,
		"truncate(J)Ljava/nio/channels/SeekableByteChannel;", truncate,
		"force(Z)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			c, exc := fc(t, a)
			if exc != nil {
				return void, exc
			}
			c.f.Sync()
			return void, nil
		}),
		"transferTo(JJLjava/nio/channels/WritableByteChannel;)J", nat(func(t *Thread, a []Value) (Value, *Object) {
			c, exc := fc(t, a)
			if exc != nil {
				return void, exc
			}
			if a[3].R == nil {
				return void, t.npe("")
			}
			if a[1].J() < 0 || a[2].J() < 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "")
			}
			if !c.read {
				return void, nonReadable(t)
			}
			n, exc := size(t, a)
			if exc != nil {
				return void, exc
			}
			cnt := min(a[2].J(), max(n-a[1].J(), 0))
			if cnt > 1<<30 {
				cnt = 1 << 30
			}
			data := make([]byte, cnt)
			k, err := c.f.ReadAt(data, a[1].J())
			if err != nil && err != io.EOF {
				return void, t.ioFail(err)
			}
			b := &nbuf{kind: 'B', arr: t.newByteArray(int8sOf(data[:k])).R, lim: k, cap: k, mark: -1, big: true}
			var total int64
			for b.rem() > 0 {
				r, exc := t.vcall(a[3].R, "write", "("+bbD+")I", t.newBuf(b))
				if exc != nil {
					return void, exc
				}
				if r.I() <= 0 {
					break
				}
				total += int64(r.I())
			}
			return Long(total), nil
		}),
		"transferFrom(Ljava/nio/channels/ReadableByteChannel;JJ)J", nat(func(t *Thread, a []Value) (Value, *Object) {
			c, exc := fc(t, a)
			if exc != nil {
				return void, exc
			}
			if a[1].R == nil {
				return void, t.npe("")
			}
			if a[2].J() < 0 || a[3].J() < 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "")
			}
			if !c.write {
				return void, nonWritable(t)
			}
			n, exc := size(t, a)
			if exc != nil {
				return void, exc
			}
			if a[2].J() > n {
				return Long(0), nil
			}
			pos, cnt := a[2].J(), a[3].J()
			var total int64
			for total < cnt {
				chunk := int(min(cnt-total, 8192))
				b := t.allocBuf('B', chunk)
				r, exc := t.vcall(a[1].R, "read", "("+bbD+")I", t.newBuf(b))
				if exc != nil {
					return void, exc
				}
				if r.I() <= 0 {
					break
				}
				data := bytesOf8(b.arr.native.([]int8)[:r.I()])
				if _, err := c.f.WriteAt(data, pos+total); err != nil {
					return void, t.ioFail(err)
				}
				total += int64(r.I())
			}
			return Long(total), nil
		}),
		"lock(JJZ)Ljava/nio/channels/FileLock;", lockAll,
		"tryLock(JJZ)Ljava/nio/channels/FileLock;", lockAll,
		"map(Ljava/nio/channels/FileChannel$MapMode;JJ)Ljava/nio/MappedByteBuffer;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.throwNew("java/lang/UnsupportedOperationException", "kc run: FileChannel.map")
		}),
		"implCloseChannel()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := a[0].R.native.(*fchan)
			for _, l := range c.locks {
				l.valid = false
			}
			if c.stream != nil {
				c.stream.closed = true
			}
			if err := c.f.Close(); err != nil {
				return void, t.ioFail(err)
			}
			return void, nil
		}),
	)
	vecAll := func(name string) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return t.vcall(a[0].R, name, "([Ljava/nio/ByteBuffer;II)J", a[1], Int(0), Int(int32(a[1].R.ArrayLength())))
		})
	}
	reg("java/nio/channels/FileChannel",
		"open("+pathD+"Ljava/util/Set;[Ljava/nio/file/attribute/FileAttribute;)Ljava/nio/channels/FileChannel;", nat(func(t *Thread, a []Value) (Value, *Object) {
			p, exc := t.pathOf(a[0])
			if exc != nil {
				return void, exc
			}
			opts, exc := t.setOptions(a[1].R)
			if exc != nil {
				return void, exc
			}
			return t.openChannel(p, opts, a[2].R)
		}),
		"open("+pathD+"[Ljava/nio/file/OpenOption;)Ljava/nio/channels/FileChannel;", nat(func(t *Thread, a []Value) (Value, *Object) {
			p, exc := t.pathOf(a[0])
			if exc != nil {
				return void, exc
			}
			opts, exc := t.options(a[1].R)
			if exc != nil {
				return void, exc
			}
			return t.openChannel(p, opts, nil)
		}),
		"read([Ljava/nio/ByteBuffer;)J", vecAll("read"),
		"write([Ljava/nio/ByteBuffer;)J", vecAll("write"),
		"lock()Ljava/nio/channels/FileLock;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.vcall(a[0].R, "lock", "(JJZ)Ljava/nio/channels/FileLock;", Long(0), Long(1<<63-1), Bool(false))
		}),
		"tryLock()Ljava/nio/channels/FileLock;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.vcall(a[0].R, "tryLock", "(JJZ)Ljava/nio/channels/FileLock;", Long(0), Long(1<<63-1), Bool(false))
		}),
	)

	// AbstractInterruptibleChannel: the open flag lives in the Go
	// channels' payloads; a program's own channel only gets
	// implCloseChannel called.
	reg("java/nio/channels/spi/AbstractInterruptibleChannel",
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"close()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if c, ok := a[0].R.native.(*fchan); ok {
				if c.closed {
					return void, nil
				}
				c.closed = true
			}
			_, exc := t.vcall(a[0].R, "implCloseChannel", "()V")
			return void, exc
		}),
		"isOpen()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if c, ok := a[0].R.native.(*fchan); ok {
				return Bool(!c.closed && (c.stream == nil || !c.stream.closed)), nil
			}
			return Bool(true), nil
		}),
		"begin()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"end(Z)V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
	)

	// FileLock.
	fl := func(a []Value) *flock { return a[0].R.native.(*flock) }
	release := nat(func(t *Thread, a []Value) (Value, *Object) {
		l := fl(a)
		if l.valid && l.ch.native.(*fchan).closed {
			return void, t.closedChannel()
		}
		l.valid = false
		return void, nil
	})
	defGoClass(flockImpl, "java/nio/channels/FileLock", nil,
		"isValid()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			l := fl(a)
			return Bool(l.valid && !l.ch.native.(*fchan).closed), nil
		}),
		"release()V", release,
	)
	reg("java/nio/channels/FileLock",
		"channel()Ljava/nio/channels/FileChannel;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(fl(a).ch), nil }),
		"acquiredBy()Ljava/nio/channels/Channel;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(fl(a).ch), nil }),
		"position()J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(fl(a).pos), nil }),
		"size()J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(fl(a).size), nil }),
		"isShared()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(fl(a).shared), nil }),
		"overlaps(JJ)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			l := fl(a)
			p, n := a[1].J(), a[2].J()
			return Bool(!(p+n <= l.pos || l.pos+l.size <= p)), nil
		}),
		"close()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, exc := t.vcall(a[0].R, "release", "()V")
			return void, exc
		}),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			l := fl(a)
			kind, valid := "exclusive", "invalid"
			if l.shared {
				kind = "shared"
			}
			if r, exc := t.vcall(a[0].R, "isValid", "()Z"); exc != nil {
				return void, exc
			} else if r.Z() {
				valid = "valid"
			}
			return t.str(flockImpl[len("sun/nio/ch/"):] + "[" + itoa(l.pos) + ":" + itoa(l.size) + " " + kind + " " + valid + "]"), nil
		}),
	)

	// getChannel on the file streams.
	getChannel := func(read, write bool) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			s, ok := a[0].R.native.(*fileStream)
			if !ok || s.f == nil {
				return void, t.throwNew("java/lang/UnsupportedOperationException", "kc run: getChannel on a standard stream")
			}
			if s.ch == nil {
				s.ch = t.newFileChannel(&fchan{f: s.f, read: read, write: write, stream: s, closed: s.closed})
			}
			return Ref(s.ch), nil
		})
	}
	reg("java/io/FileInputStream", "getChannel()Ljava/nio/channels/FileChannel;", getChannel(true, false))
	reg("java/io/FileOutputStream", "getChannel()Ljava/nio/channels/FileChannel;", getChannel(false, true))
	reg("java/io/RandomAccessFile", "getChannel()Ljava/nio/channels/FileChannel;", nat(func(t *Thread, a []Value) (Value, *Object) {
		s, ok := a[0].R.native.(*fileStream)
		if !ok {
			return void, t.streamClosed()
		}
		if s.ch == nil {
			fl, _, _ := syscall.Syscall(syscall.SYS_FCNTL, s.f.Fd(), syscall.F_GETFL, 0)
			write := fl&syscall.O_ACCMODE != syscall.O_RDONLY
			s.ch = t.newFileChannel(&fchan{f: s.f, read: true, write: write, stream: s, closed: s.closed})
		}
		return Ref(s.ch), nil
	}))
	reg("java/lang/System", "inheritedChannel()Ljava/nio/channels/Channel;", nat(func(t *Thread, a []Value) (Value, *Object) {
		return Value{}, nil
	}))

	// Channels: streams over channels and channels over streams.
	sc := func(a []Value) *streamCh { return a[0].R.native.(*streamCh) }
	defGoClass(chInImpl, "java/io/InputStream", nil,
		"read()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			b := t.allocBuf('B', 1)
			for {
				r, exc := t.vcall(sc(a).o, "read", "("+bbD+")I", t.newBuf(b))
				if exc != nil || r.I() < 0 {
					return Int(-1), exc
				}
				if r.I() > 0 {
					return Int(int32(uint8(b.arr.native.([]int8)[0]))), nil
				}
			}
		}),
		"read([BII)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if _, exc := t.byteRange(a[1].R, a[2].I(), a[3].I()); exc != nil {
				return void, exc
			}
			if a[3].I() == 0 {
				return Int(0), nil
			}
			off, n := int(a[2].I()), int(a[3].I())
			b := &nbuf{kind: 'B', arr: a[1].R, off: 0, pos: off, lim: off + n, cap: a[1].R.ArrayLength(), mark: -1, big: true}
			for {
				r, exc := t.vcall(sc(a).o, "read", "("+bbD+")I", t.newBuf(b))
				if exc != nil || r.I() != 0 {
					return r, exc
				}
			}
		}),
		"available()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if c, ok := sc(a).o.native.(*fchan); ok && !c.closed {
				st, err := c.f.Stat()
				p, _ := c.f.Seek(0, io.SeekCurrent)
				if err == nil && st.Size() > p {
					return Int(int32(min(st.Size()-p, 1<<31-1))), nil
				}
			}
			return Int(0), nil
		}),
		"close()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, exc := t.vcall(sc(a).o, "close", "()V")
			return void, exc
		}),
	)
	defGoClass(chOutImpl, "java/io/OutputStream", nil,
		"write(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			arr := t.newByteArray([]int8{int8(a[1].I())}).R
			b := &nbuf{kind: 'B', arr: arr, lim: 1, cap: 1, mark: -1, big: true}
			for b.rem() > 0 {
				if _, exc := t.vcall(sc(a).o, "write", "("+bbD+")I", t.newBuf(b)); exc != nil {
					return void, exc
				}
			}
			return void, nil
		}),
		"write([BII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if _, exc := t.byteRange(a[1].R, a[2].I(), a[3].I()); exc != nil {
				return void, exc
			}
			off, n := int(a[2].I()), int(a[3].I())
			b := &nbuf{kind: 'B', arr: a[1].R, pos: off, lim: off + n, cap: a[1].R.ArrayLength(), mark: -1, big: true}
			for b.rem() > 0 {
				if _, exc := t.vcall(sc(a).o, "write", "("+bbD+")I", t.newBuf(b)); exc != nil {
					return void, exc
				}
			}
			return void, nil
		}),
		"close()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, exc := t.vcall(sc(a).o, "close", "()V")
			return void, exc
		}),
	)
	chClose := nat(func(t *Thread, a []Value) (Value, *Object) {
		s := sc(a)
		if s.closed {
			return void, nil
		}
		s.closed = true
		_, exc := t.vcall(s.o, "close", "()V")
		return void, exc
	})
	chOpen := nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(!sc(a).closed), nil })
	defGoClass(rchImpl, "", []string{"java/nio/channels/ReadableByteChannel"},
		"read("+bbD+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := sc(a)
			if s.closed {
				return void, t.closedChannel()
			}
			b, exc := t.bufArg(a[1])
			if exc != nil {
				return void, exc
			}
			if b.rem() == 0 {
				return Int(0), nil
			}
			n := min(b.rem(), 8192)
			arr := t.vm.newPrimArray('B', n)
			r, exc := t.vcall(s.o, "read", "([BII)I", Ref(arr), Int(0), Int(int32(n)))
			if exc != nil || r.I() <= 0 {
				return r, exc
			}
			bs := arr.native.([]int8)
			for i := 0; i < int(r.I()); i++ {
				b.set(b.pos+i, Int(int32(bs[i])))
			}
			b.pos += int(r.I())
			return r, nil
		}),
		"isOpen()Z", chOpen,
		"close()V", chClose,
	)
	defGoClass(wchImpl, "", []string{"java/nio/channels/WritableByteChannel"},
		"write("+bbD+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := sc(a)
			if s.closed {
				return void, t.closedChannel()
			}
			b, exc := t.bufArg(a[1])
			if exc != nil {
				return void, exc
			}
			bs := b.remainingBytes(true)
			if _, exc := t.vcall(s.o, "write", "([BII)V", t.newByteArray(bs), Int(0), Int(int32(len(bs)))); exc != nil {
				return void, exc
			}
			return Int(int32(len(bs))), nil
		}),
		"isOpen()Z", chOpen,
		"close()V", chClose,
	)
	nonNull := func(t *Thread, v Value) *Object {
		if v.R == nil {
			return t.npe("")
		}
		return nil
	}
	newIn := func(t *Thread, ch Value) (*Object, *Object) {
		if exc := nonNull(t, ch); exc != nil {
			return nil, exc
		}
		return t.vm.newGo(chInImpl, &streamCh{o: ch.R}), nil
	}
	newOut := func(t *Thread, ch Value) (*Object, *Object) {
		if exc := nonNull(t, ch); exc != nil {
			return nil, exc
		}
		return t.vm.newGo(chOutImpl, &streamCh{o: ch.R}), nil
	}
	reader := func(t *Thread, ch Value, cs Value) (Value, *Object) {
		in, exc := newIn(t, ch)
		if exc != nil {
			return void, exc
		}
		r, exc := t.construct("java/io/InputStreamReader", "(Ljava/io/InputStream;Ljava/nio/charset/Charset;)V", Ref(in), cs)
		return Ref(r), exc
	}
	writer := func(t *Thread, ch Value, cs Value) (Value, *Object) {
		out, exc := newOut(t, ch)
		if exc != nil {
			return void, exc
		}
		w, exc := t.construct("java/io/OutputStreamWriter", "(Ljava/io/OutputStream;Ljava/nio/charset/Charset;)V", Ref(out), cs)
		return Ref(w), exc
	}
	csByName := func(t *Thread, v Value) (Value, *Object) {
		if v.R == nil {
			return void, t.npe("")
		}
		return t.InvokeStatic("java/nio/charset/Charset", "forName", "(Ljava/lang/String;)Ljava/nio/charset/Charset;", v)
	}
	csOfCoder := func(t *Thread, v Value) (Value, *Object) {
		if v.R == nil {
			return void, t.npe("")
		}
		return t.vcall(v.R, "charset", "()Ljava/nio/charset/Charset;")
	}
	reg("java/nio/channels/Channels",
		"newInputStream(Ljava/nio/channels/ReadableByteChannel;)Ljava/io/InputStream;", nat(func(t *Thread, a []Value) (Value, *Object) {
			o, exc := newIn(t, a[0])
			return Ref(o), exc
		}),
		"newOutputStream(Ljava/nio/channels/WritableByteChannel;)Ljava/io/OutputStream;", nat(func(t *Thread, a []Value) (Value, *Object) {
			o, exc := newOut(t, a[0])
			return Ref(o), exc
		}),
		"newChannel(Ljava/io/InputStream;)Ljava/nio/channels/ReadableByteChannel;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if exc := nonNull(t, a[0]); exc != nil {
				return void, exc
			}
			if s, ok := a[0].R.native.(*streamCh); ok && a[0].R.class.Name == chInImpl {
				return Ref(s.o), nil
			}
			return Ref(t.vm.newGo(rchImpl, &streamCh{o: a[0].R})), nil
		}),
		"newChannel(Ljava/io/OutputStream;)Ljava/nio/channels/WritableByteChannel;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if exc := nonNull(t, a[0]); exc != nil {
				return void, exc
			}
			return Ref(t.vm.newGo(wchImpl, &streamCh{o: a[0].R})), nil
		}),
		"newReader(Ljava/nio/channels/ReadableByteChannel;Ljava/nio/charset/CharsetDecoder;I)Ljava/io/Reader;", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := csOfCoder(t, a[1])
			if exc != nil {
				return void, exc
			}
			return reader(t, a[0], cs)
		}),
		"newReader(Ljava/nio/channels/ReadableByteChannel;Ljava/lang/String;)Ljava/io/Reader;", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := csByName(t, a[1])
			if exc != nil {
				return void, exc
			}
			return reader(t, a[0], cs)
		}),
		"newReader(Ljava/nio/channels/ReadableByteChannel;Ljava/nio/charset/Charset;)Ljava/io/Reader;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if exc := nonNull(t, a[1]); exc != nil {
				return void, exc
			}
			return reader(t, a[0], a[1])
		}),
		"newWriter(Ljava/nio/channels/WritableByteChannel;Ljava/nio/charset/CharsetEncoder;I)Ljava/io/Writer;", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := csOfCoder(t, a[1])
			if exc != nil {
				return void, exc
			}
			return writer(t, a[0], cs)
		}),
		"newWriter(Ljava/nio/channels/WritableByteChannel;Ljava/lang/String;)Ljava/io/Writer;", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := csByName(t, a[1])
			if exc != nil {
				return void, exc
			}
			return writer(t, a[0], cs)
		}),
		"newWriter(Ljava/nio/channels/WritableByteChannel;Ljava/nio/charset/Charset;)Ljava/io/Writer;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if exc := nonNull(t, a[1]); exc != nil {
				return void, exc
			}
			return writer(t, a[0], a[1])
		}),
	)
}
