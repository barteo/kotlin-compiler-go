package vm

import "time"

// threadState is the state of a java.lang.Thread.
type threadState struct {
	t        *Thread // nil until started
	name     string
	priority int32
	daemon   bool
	target   *Object // the Runnable
	started  bool
	main     bool // the main thread
	id       int64
	done     chan struct{}
	ueh      *Object // setUncaughtExceptionHandler's
	group    *Object // its ThreadGroup, or nil for main
	// ctxLoader is setContextClassLoader's loader, if ctxSet; a new
	// thread starts with its creator's.
	ctxLoader *Object
	ctxSet    bool
}

// wait is Object.wait: it waits for a notify, or ms milliseconds if ms
// is positive.
func (t *Thread) wait(o *Object, ms int64) *Object {
	if ms < 0 {
		return t.throwNew("java/lang/IllegalArgumentException", "timeout value is negative")
	}
	m := o.monitor()
	m.mu.Lock()
	if m.owner != t {
		m.mu.Unlock()
		return t.throwNew("java/lang/IllegalMonitorStateException", "current thread is not owner")
	}
	ch := make(chan struct{})
	m.waiters = append(m.waiters, ch)
	count := m.count
	m.owner, m.count = nil, 0
	m.cond.Broadcast()
	m.mu.Unlock()
	interrupted := false
	if t.interrupted.Load() {
		interrupted = true
	} else {
		var timeout <-chan time.Time
		if ms > 0 {
			timer := time.NewTimer(time.Duration(ms) * time.Millisecond)
			defer timer.Stop()
			timeout = timer.C
		}
		select {
		case <-ch:
		case <-timeout:
		case <-t.wake:
			interrupted = true
		}
	}
	m.mu.Lock()
	for i, w := range m.waiters {
		if w == ch {
			m.waiters = append(m.waiters[:i], m.waiters[i+1:]...)
			break
		}
	}
	for m.owner != nil {
		m.cond.Wait()
	}
	m.owner, m.count = t, count
	m.mu.Unlock()
	if interrupted && t.interrupted.Swap(false) {
		return t.throwNew("java/lang/InterruptedException", "")
	}
	return nil
}

// notify is Object.notify, or notifyAll if all is set.
func (t *Thread) notify(o *Object, all bool) *Object {
	m := o.monitor()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.owner != t {
		return t.throwNew("java/lang/IllegalMonitorStateException", "current thread is not owner")
	}
	for len(m.waiters) > 0 {
		close(m.waiters[0])
		m.waiters = m.waiters[1:]
		if !all {
			break
		}
	}
	return nil
}
