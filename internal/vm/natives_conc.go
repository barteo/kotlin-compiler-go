package vm

import (
	"strconv"
	"strings"
	"sync"
	"time"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// blockResult is how a blocking wait ended.
type blockResult int

const (
	signaled blockResult = iota
	timedOut
	interrupted
	stopped
)

// block waits until ch is closed or receives, for at most ns nanoseconds
// if ns >= 0; an interrupt ends the wait if interruptible.
func (t *Thread) block(ch <-chan struct{}, ns int64, interruptible bool) blockResult {
	if interruptible && t.interrupted.Load() {
		return interrupted
	}
	t.vm.flushOut()
	var timeout <-chan time.Time
	if ns >= 0 {
		timer := time.NewTimer(time.Duration(ns))
		defer timer.Stop()
		timeout = timer.C
	}
	var wake chan struct{}
	if interruptible {
		wake = t.wake
	}
	select {
	case <-ch:
		return signaled
	case <-timeout:
		return timedOut
	case <-wake:
		return interrupted
	case <-t.vm.stop:
		return stopped
	}
}

// interruptedExc clears the interrupt status and returns an
// InterruptedException.
func (t *Thread) interruptedExc() *Object {
	t.interrupted.Store(false)
	return t.throwNew("java/lang/InterruptedException", "")
}

// parkFor is LockSupport.parkNanos, or park if ns < 0.
func (t *Thread) parkFor(ns int64) {
	if t.interrupted.Load() {
		return
	}
	if ns == 0 {
		return
	}
	t.vm.flushOut()
	var timeout <-chan time.Time
	if ns > 0 {
		timer := time.NewTimer(time.Duration(ns))
		defer timer.Stop()
		timeout = timer.C
	}
	select {
	case <-t.park:
	case <-timeout:
	case <-t.wake:
		// The interrupt status stays set; wake has one token per
		// interrupt.
	case <-t.vm.stop:
	}
}

func (t *Thread) unpark(threadObj *Object) {
	if threadObj == nil {
		return
	}
	s, _ := threadObj.native.(*threadState)
	if s == nil || s.t == nil {
		return
	}
	select {
	case s.t.park <- struct{}{}:
	default:
	}
}

// signal is a broadcast: waiters wait for ch to close, and broadcast
// closes it and makes a new one.
type signal struct{ ch chan struct{} }

func (s *signal) wait() <-chan struct{} {
	if s.ch == nil {
		s.ch = make(chan struct{})
	}
	return s.ch
}

func (s *signal) broadcast() {
	if s.ch != nil {
		close(s.ch)
		s.ch = nil
	}
}

// rlock is the payload of a ReentrantLock.
type rlock struct {
	mu    sync.Mutex
	owner *Thread
	holds int
	free  signal
	fair  bool
}

// acquire takes the lock, waiting at most ns if ns >= 0; it reports
// whether it did.
func (t *Thread) acquire(l *rlock, n int, ns int64, interruptible bool) (bool, *Object) {
	var deadline time.Time
	if ns >= 0 {
		deadline = time.Now().Add(time.Duration(ns))
	}
	for {
		l.mu.Lock()
		if l.owner == nil || l.owner == t {
			l.owner = t
			l.holds += n
			l.mu.Unlock()
			return true, nil
		}
		ch := l.free.wait()
		l.mu.Unlock()
		left := int64(-1)
		if ns >= 0 {
			left = int64(time.Until(deadline))
			if left <= 0 {
				return false, nil
			}
		}
		switch t.block(ch, left, interruptible) {
		case interrupted:
			return false, t.interruptedExc()
		case stopped:
			return false, nil
		}
	}
}

func (t *Thread) releaseLock(l *rlock) *Object {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.owner != t {
		return t.throwNew("java/lang/IllegalMonitorStateException", "")
	}
	l.holds--
	if l.holds == 0 {
		l.owner = nil
		l.free.broadcast()
	}
	return nil
}

// rcond is the payload of a lock's Condition.
type rcond struct {
	l       *rlock
	waiters []chan struct{}
}

// await is Condition.await: it reports false if it timed out.
func (t *Thread) await(c *rcond, ns int64, interruptible bool) (bool, *Object) {
	l := c.l
	l.mu.Lock()
	if l.owner != t {
		l.mu.Unlock()
		return false, t.throwNew("java/lang/IllegalMonitorStateException", "")
	}
	if interruptible && t.interrupted.Load() {
		l.mu.Unlock()
		return false, t.interruptedExc()
	}
	w := make(chan struct{})
	c.waiters = append(c.waiters, w)
	holds := l.holds
	l.owner, l.holds = nil, 0
	l.free.broadcast()
	l.mu.Unlock()
	r := t.block(w, ns, interruptible)
	l.mu.Lock()
	for i, x := range c.waiters {
		if x == w {
			c.waiters = append(c.waiters[:i], c.waiters[i+1:]...)
			break
		}
	}
	l.mu.Unlock()
	if _, exc := t.acquire(l, holds, -1, false); exc != nil {
		return false, exc
	}
	if r == interrupted {
		return false, t.interruptedExc()
	}
	return r == signaled, nil
}

func (t *Thread) signalCond(c *rcond, all bool) *Object {
	l := c.l
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.owner != t {
		return t.throwNew("java/lang/IllegalMonitorStateException", "")
	}
	for len(c.waiters) > 0 {
		close(c.waiters[0])
		c.waiters = c.waiters[1:]
		if !all {
			break
		}
	}
	return nil
}

// rwlock is the payload of a ReentrantReadWriteLock.
type rwlock struct {
	mu      sync.Mutex
	writer  *Thread
	wholds  int
	readers map[*Thread]int
	free    signal
	fair    bool
}

// rwPart is the payload of a ReentrantReadWriteLock's read or write lock.
type rwPart struct {
	l     *rwlock
	write bool
}

func (t *Thread) rwAcquire(p *rwPart, ns int64, interruptible bool) (bool, *Object) {
	l := p.l
	var deadline time.Time
	if ns >= 0 {
		deadline = time.Now().Add(time.Duration(ns))
	}
	for {
		l.mu.Lock()
		if p.write {
			others := 0
			for r, n := range l.readers {
				if r != t {
					others += n
				}
			}
			if (l.writer == nil || l.writer == t) && others == 0 && l.readers[t] == 0 {
				l.writer = t
				l.wholds++
				l.mu.Unlock()
				return true, nil
			}
		} else if l.writer == nil || l.writer == t {
			l.readers[t]++
			l.mu.Unlock()
			return true, nil
		}
		ch := l.free.wait()
		l.mu.Unlock()
		left := int64(-1)
		if ns >= 0 {
			if left = int64(time.Until(deadline)); left <= 0 {
				return false, nil
			}
		}
		switch t.block(ch, left, interruptible) {
		case interrupted:
			return false, t.interruptedExc()
		case stopped:
			return false, nil
		}
	}
}

func (t *Thread) rwRelease(p *rwPart) *Object {
	l := p.l
	l.mu.Lock()
	defer l.mu.Unlock()
	if p.write {
		if l.writer != t {
			return t.throwNew("java/lang/IllegalMonitorStateException", "")
		}
		if l.wholds--; l.wholds == 0 {
			l.writer = nil
			l.free.broadcast()
		}
		return nil
	}
	if l.readers[t] == 0 {
		return t.throwNew("java/lang/IllegalMonitorStateException", "attempt to unlock read lock, not locked by current thread")
	}
	if l.readers[t]--; l.readers[t] == 0 {
		delete(l.readers, t)
		l.free.broadcast()
	}
	return nil
}

// latch is the payload of a CountDownLatch.
type latch struct {
	mu    sync.Mutex
	count int64
	zero  chan struct{}
}

// semaphore is the payload of a Semaphore.
type semaphore struct {
	mu      sync.Mutex
	permits int64
	more    signal
	fair    bool
}

func (t *Thread) semAcquire(s *semaphore, n int64, ns int64, interruptible bool) (bool, *Object) {
	if n < 0 {
		return false, t.throwNew("java/lang/IllegalArgumentException", "")
	}
	var deadline time.Time
	if ns >= 0 {
		deadline = time.Now().Add(time.Duration(ns))
	}
	for {
		s.mu.Lock()
		if s.permits >= n {
			s.permits -= n
			s.mu.Unlock()
			return true, nil
		}
		ch := s.more.wait()
		s.mu.Unlock()
		left := int64(-1)
		if ns >= 0 {
			if left = int64(time.Until(deadline)); left <= 0 {
				return false, nil
			}
		}
		switch t.block(ch, left, interruptible) {
		case interrupted:
			return false, t.interruptedExc()
		case stopped:
			return false, nil
		}
	}
}

// reference is the payload of a WeakReference or SoftReference: kc run
// has no collector that clears them, so they are strong.
type reference struct {
	mu sync.Mutex
	v  *Object
}

// timeoutNanos converts a timeout and a TimeUnit to nanoseconds.
func timeoutNanos(d int64, unit *Object) int64 {
	if unit == nil {
		return d
	}
	return convertTime(d, enumOf(unit).ordinal, 0)
}

func identityString(o *Object) string {
	return o.class.JavaName() + "@" + strconv.FormatInt(int64(uint32(o.IdentityHash())), 16)
}

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const (
		obj  = "Ljava/lang/Object;"
		unit = "Ljava/util/concurrent/TimeUnit;"
	)

	// LockSupport.
	ls := "java/util/concurrent/locks/LockSupport"
	reg(ls,
		"park()V", nat(func(t *Thread, a []Value) (Value, *Object) { t.parkFor(-1); return void, nil }),
		"park("+obj+")V", nat(func(t *Thread, a []Value) (Value, *Object) { t.parkFor(-1); return void, nil }),
		"parkNanos(J)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].J() > 0 {
				t.parkFor(a[0].J())
			}
			return void, nil
		}),
		"parkNanos("+obj+"J)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].J() > 0 {
				t.parkFor(a[1].J())
			}
			return void, nil
		}),
		"parkUntil(J)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if ns := (a[0].J() - time.Now().UnixMilli()) * 1e6; ns > 0 {
				t.parkFor(ns)
			}
			return void, nil
		}),
		"parkUntil("+obj+"J)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if ns := (a[1].J() - time.Now().UnixMilli()) * 1e6; ns > 0 {
				t.parkFor(ns)
			}
			return void, nil
		}),
		"unpark(Ljava/lang/Thread;)V", nat(func(t *Thread, a []Value) (Value, *Object) { t.unpark(a[0].R); return void, nil }),
		"getBlocker(Ljava/lang/Thread;)"+obj, nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
	)

	// ReentrantLock and its conditions.
	rl := func(a []Value) *rlock { return a[0].R.native.(*rlock) }
	lockState := func(l *rlock) (*Thread, int) {
		l.mu.Lock()
		defer l.mu.Unlock()
		return l.owner, l.holds
	}
	reg("java/util/concurrent/locks/ReentrantLock",
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { a[0].R.native = &rlock{}; return void, nil }),
		"<init>(Z)V", nat(func(t *Thread, a []Value) (Value, *Object) { a[0].R.native = &rlock{fair: a[1].Z()}; return void, nil }),
		"lock()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, exc := t.acquire(rl(a), 1, -1, false)
			return void, exc
		}),
		"lockInterruptibly()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, exc := t.acquire(rl(a), 1, -1, true)
			return void, exc
		}),
		"tryLock()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			ok, exc := t.acquire(rl(a), 1, 0, false)
			return Bool(ok), exc
		}),
		"tryLock(J"+unit+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			ok, exc := t.acquire(rl(a), 1, max(timeoutNanos(a[1].J(), a[2].R), 0), true)
			return Bool(ok), exc
		}),
		"unlock()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, t.releaseLock(rl(a)) }),
		"newCondition()Ljava/util/concurrent/locks/Condition;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.newGo("java/util/concurrent/locks/AbstractQueuedSynchronizer$ConditionObject", &rcond{l: rl(a)})), nil
		}),
		"getHoldCount()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			o, h := lockState(rl(a))
			if o != t {
				h = 0
			}
			return Int(int32(h)), nil
		}),
		"isHeldByCurrentThread()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			o, _ := lockState(rl(a))
			return Bool(o == t), nil
		}),
		"isLocked()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			o, _ := lockState(rl(a))
			return Bool(o != nil), nil
		}),
		"isFair()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(rl(a).fair), nil }),
		"hasQueuedThreads()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(false), nil }),
		"getQueueLength()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(0), nil }),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			o, _ := lockState(rl(a))
			s := "[Unlocked]"
			if o != nil {
				name := "?"
				if st, ok := o.obj.native.(*threadState); ok {
					name = st.name
				}
				s = "[Locked by thread " + name + "]"
			}
			return t.str(identityString(a[0].R) + s), nil
		}),
	)
	rc := func(a []Value) *rcond { return a[0].R.native.(*rcond) }
	defGoClass("java/util/concurrent/locks/AbstractQueuedSynchronizer$ConditionObject", "", []string{"java/util/concurrent/locks/Condition"},
		"await()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, exc := t.await(rc(a), -1, true)
			return void, exc
		}),
		"awaitUninterruptibly()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, exc := t.await(rc(a), -1, false)
			return void, exc
		}),
		"await(J"+unit+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			ok, exc := t.await(rc(a), max(timeoutNanos(a[1].J(), a[2].R), 0), true)
			return Bool(ok), exc
		}),
		"awaitNanos(J)J", nat(func(t *Thread, a []Value) (Value, *Object) {
			start := time.Now()
			_, exc := t.await(rc(a), max(a[1].J(), 0), true)
			return Long(a[1].J() - int64(time.Since(start))), exc
		}),
		"signal()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, t.signalCond(rc(a), false) }),
		"signalAll()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, t.signalCond(rc(a), true) }),
	)

	// ReentrantReadWriteLock.
	rw := "java/util/concurrent/locks/ReentrantReadWriteLock"
	part := func(t *Thread, o *Object, write bool) Value {
		l := o.native.(*rwlock)
		class := rw + "$ReadLock"
		if write {
			class = rw + "$WriteLock"
		}
		p := t.vm.alloc(t.vm.mustLoad(class))
		p.native = &rwPart{l, write}
		return Ref(p)
	}
	newRW := nat(func(t *Thread, a []Value) (Value, *Object) {
		l := &rwlock{readers: map[*Thread]int{}}
		if len(a) > 1 {
			l.fair = a[1].Z()
		}
		a[0].R.native = l
		return void, nil
	})
	rwl := func(a []Value) *rwlock { return a[0].R.native.(*rwlock) }
	reg(rw,
		"<init>()V", newRW,
		"<init>(Z)V", newRW,
		"isFair()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(rwl(a).fair), nil }),
		"getWriteHoldCount()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			l := rwl(a)
			l.mu.Lock()
			defer l.mu.Unlock()
			if l.writer != t {
				return Int(0), nil
			}
			return Int(int32(l.wholds)), nil
		}),
		"getReadHoldCount()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			l := rwl(a)
			l.mu.Lock()
			defer l.mu.Unlock()
			return Int(int32(l.readers[t])), nil
		}),
		"getOwner()Ljava/lang/Thread;", nat(func(t *Thread, a []Value) (Value, *Object) {
			l := rwl(a)
			l.mu.Lock()
			defer l.mu.Unlock()
			if l.writer == nil {
				return void, nil
			}
			return Ref(l.writer.obj), nil
		}),
		"hasQueuedThreads()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(false), nil }),
		"getQueueLength()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(0), nil }),
		"readLock()L"+rw+"$ReadLock;", nat(func(t *Thread, a []Value) (Value, *Object) { return part(t, a[0].R, false), nil }),
		"writeLock()L"+rw+"$WriteLock;", nat(func(t *Thread, a []Value) (Value, *Object) { return part(t, a[0].R, true), nil }),
		"readLock()Ljava/util/concurrent/locks/Lock;", nat(func(t *Thread, a []Value) (Value, *Object) { return part(t, a[0].R, false), nil }),
		"writeLock()Ljava/util/concurrent/locks/Lock;", nat(func(t *Thread, a []Value) (Value, *Object) { return part(t, a[0].R, true), nil }),
		"isWriteLocked()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			l := a[0].R.native.(*rwlock)
			l.mu.Lock()
			defer l.mu.Unlock()
			return Bool(l.writer != nil), nil
		}),
		"isWriteLockedByCurrentThread()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			l := a[0].R.native.(*rwlock)
			l.mu.Lock()
			defer l.mu.Unlock()
			return Bool(l.writer == t), nil
		}),
		"getReadLockCount()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			l := a[0].R.native.(*rwlock)
			l.mu.Lock()
			defer l.mu.Unlock()
			n := 0
			for _, c := range l.readers {
				n += c
			}
			return Int(int32(n)), nil
		}),
	)
	pp := func(a []Value) *rwPart { return a[0].R.native.(*rwPart) }
	reg(rw+"$WriteLock",
		"getHoldCount()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			l := pp(a).l
			l.mu.Lock()
			defer l.mu.Unlock()
			if l.writer != t {
				return Int(0), nil
			}
			return Int(int32(l.wholds)), nil
		}),
		"isHeldByCurrentThread()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			l := pp(a).l
			l.mu.Lock()
			defer l.mu.Unlock()
			return Bool(l.writer == t), nil
		}),
	)
	for _, class := range []string{rw + "$ReadLock", rw + "$WriteLock"} {
		reg(class,
			"lock()V", nat(func(t *Thread, a []Value) (Value, *Object) {
				_, exc := t.rwAcquire(pp(a), -1, false)
				return void, exc
			}),
			"lockInterruptibly()V", nat(func(t *Thread, a []Value) (Value, *Object) {
				_, exc := t.rwAcquire(pp(a), -1, true)
				return void, exc
			}),
			"tryLock()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
				ok, exc := t.rwAcquire(pp(a), 0, false)
				return Bool(ok), exc
			}),
			"tryLock(J"+unit+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
				ok, exc := t.rwAcquire(pp(a), max(timeoutNanos(a[1].J(), a[2].R), 0), true)
				return Bool(ok), exc
			}),
			"unlock()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, t.rwRelease(pp(a)) }),
			"newCondition()Ljava/util/concurrent/locks/Condition;", nat(func(t *Thread, a []Value) (Value, *Object) { return void, t.uoe() }),
			"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(identityString(a[0].R)), nil }),
		)
	}

	// CountDownLatch.
	cl := func(a []Value) *latch { return a[0].R.native.(*latch) }
	latchCount := func(l *latch) int64 {
		l.mu.Lock()
		defer l.mu.Unlock()
		return l.count
	}
	latchAwait := func(t *Thread, l *latch, ns int64) (bool, *Object) {
		switch t.block(l.zero, ns, true) {
		case interrupted:
			return false, t.interruptedExc()
		case signaled:
			return true, nil
		}
		return latchCount(l) == 0, nil
	}
	reg("java/util/concurrent/CountDownLatch",
		"<init>(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].I() < 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "count < 0")
			}
			l := &latch{count: int64(a[1].I()), zero: make(chan struct{})}
			if l.count == 0 {
				close(l.zero)
			}
			a[0].R.native = l
			return void, nil
		}),
		"await()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, exc := latchAwait(t, cl(a), -1)
			return void, exc
		}),
		"await(J"+unit+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			ok, exc := latchAwait(t, cl(a), max(timeoutNanos(a[1].J(), a[2].R), 0))
			return Bool(ok), exc
		}),
		"countDown()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			l := cl(a)
			l.mu.Lock()
			if l.count > 0 {
				if l.count--; l.count == 0 {
					close(l.zero)
				}
			}
			l.mu.Unlock()
			return void, nil
		}),
		"getCount()J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(latchCount(cl(a))), nil }),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.str(identityString(a[0].R) + "[Count = " + strconv.FormatInt(latchCount(cl(a)), 10) + "]"), nil
		}),
	)

	// Semaphore.
	sm := func(a []Value) *semaphore { return a[0].R.native.(*semaphore) }
	release := func(s *semaphore, n int64) {
		s.mu.Lock()
		s.permits += n
		s.more.broadcast()
		s.mu.Unlock()
	}
	reg("java/util/concurrent/Semaphore",
		"<init>(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			a[0].R.native = &semaphore{permits: int64(a[1].I())}
			return void, nil
		}),
		"<init>(IZ)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			a[0].R.native = &semaphore{permits: int64(a[1].I()), fair: a[2].Z()}
			return void, nil
		}),
		"acquire()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, exc := t.semAcquire(sm(a), 1, -1, true)
			return void, exc
		}),
		"acquire(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, exc := t.semAcquire(sm(a), int64(a[1].I()), -1, true)
			return void, exc
		}),
		"acquireUninterruptibly()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, exc := t.semAcquire(sm(a), 1, -1, false)
			return void, exc
		}),
		"acquireUninterruptibly(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, exc := t.semAcquire(sm(a), int64(a[1].I()), -1, false)
			return void, exc
		}),
		"tryAcquire()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			ok, exc := t.semAcquire(sm(a), 1, 0, false)
			return Bool(ok), exc
		}),
		"tryAcquire(I)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			ok, exc := t.semAcquire(sm(a), int64(a[1].I()), 0, false)
			return Bool(ok), exc
		}),
		"tryAcquire(J"+unit+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			ok, exc := t.semAcquire(sm(a), 1, max(timeoutNanos(a[1].J(), a[2].R), 0), true)
			return Bool(ok), exc
		}),
		"tryAcquire(IJ"+unit+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			ok, exc := t.semAcquire(sm(a), int64(a[1].I()), max(timeoutNanos(a[2].J(), a[3].R), 0), true)
			return Bool(ok), exc
		}),
		"release()V", nat(func(t *Thread, a []Value) (Value, *Object) { release(sm(a), 1); return void, nil }),
		"release(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].I() < 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "")
			}
			release(sm(a), int64(a[1].I()))
			return void, nil
		}),
		"availablePermits()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := sm(a)
			s.mu.Lock()
			defer s.mu.Unlock()
			return Int(int32(s.permits)), nil
		}),
		"drainPermits()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := sm(a)
			s.mu.Lock()
			defer s.mu.Unlock()
			n := s.permits
			s.permits = 0
			return Int(int32(n)), nil
		}),
		"isFair()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(sm(a).fair), nil }),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := sm(a)
			s.mu.Lock()
			n := s.permits
			s.mu.Unlock()
			return t.str(identityString(a[0].R) + "[Permits = " + strconv.FormatInt(n, 10) + "]"), nil
		}),
	)

	// References.
	ref := func(a []Value) *reference {
		r, ok := a[0].R.native.(*reference)
		if !ok {
			r = &reference{}
			a[0].R.native = r
		}
		return r
	}
	refInit := nat(func(t *Thread, a []Value) (Value, *Object) {
		a[0].R.native = &reference{v: a[1].R}
		return void, nil
	})
	for _, class := range []string{"java/lang/ref/WeakReference", "java/lang/ref/SoftReference"} {
		reg(class, "<init>("+obj+")V", refInit, "<init>("+obj+"Ljava/lang/ref/ReferenceQueue;)V", refInit)
	}
	reg("java/lang/ref/Reference",
		"get()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			r := ref(a)
			r.mu.Lock()
			defer r.mu.Unlock()
			return Ref(r.v), nil
		}),
		"refersTo("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			r := ref(a)
			r.mu.Lock()
			defer r.mu.Unlock()
			return Bool(r.v == a[1].R), nil
		}),
		"clear()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			r := ref(a)
			r.mu.Lock()
			r.v = nil
			r.mu.Unlock()
			return void, nil
		}),
		"enqueue()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(false), nil }),
		"isEnqueued()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(false), nil }),
		"reachabilityFence("+obj+")V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
	)
	reg("java/lang/ref/SoftReference", "get()"+obj, natives["java/lang/ref/Reference.get()"+obj])
	reg("java/lang/ref/ReferenceQueue",
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"poll()Ljava/lang/ref/Reference;", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"remove(J)Ljava/lang/ref/Reference;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if r := t.block(nil, max(a[1].J(), 1)*1e6, true); r == interrupted {
				return void, t.interruptedExc()
			}
			return void, nil
		}),
	)

	// ClassLoader: one system loader, which finds the VM's classes.
	reg("java/lang/ClassLoader",
		"getSystemClassLoader()Ljava/lang/ClassLoader;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.systemLoader()), nil
		}),
		"getPlatformClassLoader()Ljava/lang/ClassLoader;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.systemLoader()), nil
		}),
		"loadClass(Ljava/lang/String;)Ljava/lang/Class;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.forName(a[1].R, false)
		}),
		"getParent()Ljava/lang/ClassLoader;", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"getName()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.str("app"), nil }),
		"setDefaultAssertionStatus(Z)V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
	)
	defGoClass("java/lang/ClassLoader$App", "java/lang/ClassLoader", nil)
	reg("java/lang/Class", "getClassLoader()Ljava/lang/ClassLoader;", nat(func(t *Thread, a []Value) (Value, *Object) {
		if c := classOf(a[0].R); c.prim != 0 || t.vm.base[c.Name] != nil {
			return void, nil // the bootstrap loader
		}
		return Ref(t.vm.systemLoader()), nil
	}))
	reg("java/lang/Thread",
		"getContextClassLoader()Ljava/lang/ClassLoader;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.systemLoader()), nil
		}),
		"setContextClassLoader(Ljava/lang/ClassLoader;)V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
	)

	// ServiceLoader: the providers of META-INF/services on the class path.
	sl := "java/util/ServiceLoader"
	newSL := nat(func(t *Thread, a []Value) (Value, *Object) {
		if a[0].R == nil {
			return void, t.npe("")
		}
		return Ref(t.vm.newGoOf(sl, &serviceLoader{service: classOf(a[0].R)})), nil
	})
	slOf := func(a []Value) *serviceLoader {
		s, _ := a[0].R.native.(*serviceLoader)
		if s == nil {
			s = &serviceLoader{}
		}
		return s
	}
	reg(sl,
		"load(Ljava/lang/Class;)L"+sl+";", newSL,
		"load(Ljava/lang/Class;Ljava/lang/ClassLoader;)L"+sl+";", newSL,
		"loadInstalled(Ljava/lang/Class;)L"+sl+";", newSL,
		"iterator()Ljava/util/Iterator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			ps, exc := t.providers(slOf(a))
			if exc != nil {
				return void, exc
			}
			return t.vcall(t.newFixedList(ps, true), "iterator", "()Ljava/util/Iterator;")
		}),
		"findFirst()Ljava/util/Optional;", nat(func(t *Thread, a []Value) (Value, *Object) {
			ps, exc := t.providers(slOf(a))
			if exc != nil {
				return void, exc
			}
			o := t.vm.alloc(t.vm.mustLoad("java/util/Optional"))
			o.native = &optional{}
			if len(ps) > 0 {
				o.native = &optional{v: ps[0]}
			}
			return Ref(o), nil
		}),
		"reload()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := slOf(a)
			s.loaded, s.ps = false, nil
			return void, nil
		}),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			name := ""
			if s := slOf(a); s.service != nil {
				name = s.service.JavaName()
			}
			return t.str("java.util.ServiceLoader[" + name + "]"), nil
		}),
	)

	// Uncaught exception handlers.
	reg("java/lang/Thread",
		"setDefaultUncaughtExceptionHandler(Ljava/lang/Thread$UncaughtExceptionHandler;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			t.vm.mu.Lock()
			t.vm.defaultUEH = a[0].R
			t.vm.mu.Unlock()
			return void, nil
		}),
		"getDefaultUncaughtExceptionHandler()Ljava/lang/Thread$UncaughtExceptionHandler;", nat(func(t *Thread, a []Value) (Value, *Object) {
			t.vm.mu.Lock()
			defer t.vm.mu.Unlock()
			return Ref(t.vm.defaultUEH), nil
		}),
		"setUncaughtExceptionHandler(Ljava/lang/Thread$UncaughtExceptionHandler;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if s, ok := a[0].R.native.(*threadState); ok {
				s.ueh = a[1].R
			}
			return void, nil
		}),
		"getUncaughtExceptionHandler()Ljava/lang/Thread$UncaughtExceptionHandler;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if s, ok := a[0].R.native.(*threadState); ok && s.ueh != nil {
				return Ref(s.ueh), nil
			}
			return Ref(t.vm.newGo("java/lang/ThreadGroup$Handler", nil)), nil
		}),
	)
	// The thread group's handler: the default handler's, or the stack
	// trace.
	defGoClass("java/lang/ThreadGroup$Handler", "", []string{"java/lang/Thread$UncaughtExceptionHandler"},
		"uncaughtException(Ljava/lang/Thread;Ljava/lang/Throwable;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			t.vm.mu.Lock()
			d := t.vm.defaultUEH
			t.vm.mu.Unlock()
			if d != nil {
				return t.vcall(d, "uncaughtException", "(Ljava/lang/Thread;Ljava/lang/Throwable;)V", a[1], a[2])
			}
			name := "?"
			if s, ok := a[1].R.native.(*threadState); ok {
				name = s.name
			}
			t.vm.uncaughtIn(t, name, a[2].R)
			return void, nil
		}),
	)
}

// systemLoader returns the system ClassLoader.
func (vm *VM) systemLoader() *Object {
	vm.loaderOnce.Do(func() { vm.sysLoader = vm.newGo("java/lang/ClassLoader$App", nil) })
	return vm.sysLoader
}

// dispatchUncaught hands an exception a thread didn't catch to its
// handler: its own, the default one, or the stack trace on stderr.
func (vm *VM) dispatchUncaught(t *Thread, s *threadState, exc *Object) {
	h := s.ueh
	if h == nil {
		vm.mu.Lock()
		h = vm.defaultUEH
		vm.mu.Unlock()
	}
	if h != nil && t.obj != nil {
		if _, e := t.vcall(h, "uncaughtException", "(Ljava/lang/Thread;Ljava/lang/Throwable;)V", Ref(t.obj), Ref(exc)); e == nil {
			return
		}
	}
	vm.uncaughtIn(t, s.name, exc)
}

// serviceLoader is the payload of a ServiceLoader.
type serviceLoader struct {
	service *Class
	loaded  bool
	ps      []*Object
}

// providers returns the instances of a service's providers, which it
// makes the first time.
func (t *Thread) providers(s *serviceLoader) ([]*Object, *Object) {
	if s.loaded || s.service == nil {
		return s.ps, nil
	}
	var files [][]byte
	name := "META-INF/services/" + s.service.JavaName()
	if data, ok := t.vm.mem[name]; ok {
		files = append(files, data)
	}
	if t.vm.cp != nil {
		all, _ := t.vm.cp.FileAll(name)
		files = append(files, all...)
	}
	seen := map[string]bool{}
	fail := func(msg string, cause *Object) *Object {
		return t.newThrowable("java/util/ServiceConfigurationError", t.vm.NewString(s.service.JavaName()+": "+msg), cause)
	}
	for _, f := range files {
		for _, line := range strings.Split(string(f), "\n") {
			if i := strings.IndexByte(line, '#'); i >= 0 {
				line = line[:i]
			}
			line = strings.TrimSpace(line)
			if line == "" || seen[line] {
				continue
			}
			seen[line] = true
			c, err := t.vm.Load(strings.ReplaceAll(line, ".", "/"))
			if err != nil {
				return nil, fail("Provider "+line+" not found", nil)
			}
			if !c.SubclassOf(s.service) {
				return nil, fail("Provider "+line+" not a subtype", nil)
			}
			init := c.methods["<init>()V"]
			if init == nil || c.Access&cf.AccAbstract != 0 {
				return nil, fail("Provider "+line+" could not be instantiated", nil)
			}
			if exc := t.initClass(c); exc != nil {
				return nil, exc
			}
			o := t.vm.alloc(c)
			if _, exc := t.Invoke(init, Ref(o)); exc != nil {
				return nil, fail("Provider "+line+" could not be instantiated", exc)
			}
			s.ps = append(s.ps, o)
		}
	}
	s.loaded = true
	return s.ps, nil
}
