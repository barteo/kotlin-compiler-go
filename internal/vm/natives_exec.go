package vm

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// This file has java.util.concurrent's executors, FutureTask,
// CompletableFuture and concurrent collections.

// goRunnable is the payload of a java/lang/Runnable$Go: a Go function
// run as a Runnable.
type goRunnable func(t *Thread) *Object

func (vm *VM) newRunnable(f func(t *Thread) *Object) *Object {
	return vm.newGo("java/lang/Runnable$Go", goRunnable(f))
}

// newJavaThread returns a new, unstarted java.lang.Thread.
func (t *Thread) newJavaThread(name string, target *Object, daemon bool) *Object {
	o := t.vm.alloc(t.vm.mustLoad("java/lang/Thread"))
	s := &threadState{name: name, priority: 5, target: target, daemon: daemon, done: make(chan struct{})}
	s.id = threadIDs.Add(1) + 1
	o.native = s
	return o
}

// spawn starts a thread running f.
func (t *Thread) spawn(name string, daemon bool, f func(t *Thread) *Object) *Object {
	return t.startThread(t.newJavaThread(name, t.vm.newRunnable(f), daemon))
}

// allocInit returns a new object of a class, initializing the class.
func (t *Thread) allocInit(class string) (*Object, *Object) {
	c := t.vm.mustLoad(class)
	if c.state.Load() != stateInitialized {
		if exc := t.initClass(c); exc != nil {
			return nil, exc
		}
	}
	return t.vm.alloc(c), nil
}

// ---- FutureTask ----

const (
	ftNew = iota
	ftNormal
	ftExceptional
	ftCancelled
	ftInterrupted
)

// ftask is the payload of a FutureTask.
type ftask struct {
	mu       sync.Mutex
	self     *Object
	callable *Object
	runnable *Object
	result   *Object
	state    int
	running  bool
	runner   *Thread
	done     chan struct{}
	val, exc *Object

	// A ScheduledFutureTask's.
	p      *pool
	period int64 // > 0 fixed rate, < 0 fixed delay, in ns
	at     time.Time
	seq    int64
}

func futureOf(o *Object) *ftask {
	f, _ := o.native.(*ftask)
	return f
}

func newFtask(self *Object) *ftask {
	f := &ftask{self: self, done: make(chan struct{})}
	self.native = f
	return f
}

// finish completes a task once, and calls its done() hook.
func (t *Thread) finish(f *ftask, state int, val, exc *Object) bool {
	f.mu.Lock()
	if f.state != ftNew {
		f.mu.Unlock()
		return false
	}
	f.state, f.val, f.exc = state, val, exc
	close(f.done)
	f.mu.Unlock()
	if f.p != nil {
		f.p.unschedule(t, f)
	}
	if !f.self.class.isGo() {
		t.vcall(f.self, "done", "()V")
	}
	return true
}

func (c *Class) isGo() bool {
	return c.vm.goDef(c.Name) != nil
}

// runTask is FutureTask.run, or runAndReset if reset: it reports
// whether the task ran and may run again.
func (t *Thread) runTask(f *ftask, reset bool) bool {
	f.mu.Lock()
	if f.state != ftNew || f.running {
		f.mu.Unlock()
		return false
	}
	f.running, f.runner = true, t
	f.mu.Unlock()
	var v Value
	var exc *Object
	if f.callable != nil {
		v, exc = t.vcall(f.callable, "call", "()Ljava/lang/Object;")
	} else {
		_, exc = t.vcall(f.runnable, "run", "()V")
		v = Ref(f.result)
	}
	f.mu.Lock()
	f.running, f.runner = false, nil
	f.mu.Unlock()
	if exc != nil {
		t.finish(f, ftExceptional, nil, exc)
		return false
	}
	if reset {
		f.mu.Lock()
		defer f.mu.Unlock()
		return f.state == ftNew
	}
	t.finish(f, ftNormal, v.R, nil)
	return false
}

// report is FutureTask.get's result.
func (t *Thread) report(f *ftask) (Value, *Object) {
	switch f.state {
	case ftNormal:
		return Ref(f.val), nil
	case ftExceptional:
		return void, t.newThrowable("java/util/concurrent/ExecutionException", nil, f.exc)
	}
	return void, t.throwNew("java/util/concurrent/CancellationException", "")
}

func (t *Thread) awaitTask(f *ftask, ns int64) (Value, *Object) {
	switch t.block(f.done, ns, true) {
	case timedOut:
		return void, t.throwNew("java/util/concurrent/TimeoutException", "")
	case interrupted:
		return void, t.interruptedExc()
	case stopped:
		return void, nil
	}
	return t.report(f)
}

func (t *Thread) cancelTask(f *ftask, interrupt bool) bool {
	f.mu.Lock()
	runner := f.runner
	f.mu.Unlock()
	state := ftCancelled
	if interrupt {
		state = ftInterrupted
	}
	if !t.finish(f, state, nil, nil) {
		return false
	}
	if interrupt && runner != nil && runner.obj != nil {
		t.vcall(runner.obj, "interrupt", "()V")
	}
	return true
}

func (t *Thread) taskString(f *ftask) (Value, *Object) {
	s := identityString(f.self)
	f.mu.Lock()
	state, exc, task := f.state, f.exc, f.callable
	f.mu.Unlock()
	if task == nil {
		task = f.runnable
	}
	switch state {
	case ftNormal:
		s += "[Completed normally]"
	case ftExceptional:
		es, e := t.toStringObj(exc)
		if e != nil {
			return void, e
		}
		s += "[Completed exceptionally: " + GoString(es) + "]"
	case ftCancelled, ftInterrupted:
		s += "[Cancelled]"
	default:
		ts, e := t.toStringObj(task)
		if e != nil {
			return void, e
		}
		s += "[Not completed, task = " + GoString(ts) + "]"
	}
	return t.str(s), nil
}

// ---- ThreadPoolExecutor ----

const (
	poolRunning = iota
	poolShutdown
	poolStop
)

// pool is the payload of a ThreadPoolExecutor.
type pool struct {
	mu          sync.Mutex
	self        *Object
	core, max   int
	keepAlive   int64 // ns
	coreTimeout bool
	cached      bool // a SynchronousQueue: it starts threads rather than queue
	factory     *Object
	queueObj    *Object
	queue       []*Object
	threads     []*Object
	nworkers    int
	idle        int
	avail       signal
	state       int
	term        chan struct{}
	terminated  bool
	active      int
	completed   int64
	largest     int

	// A ScheduledThreadPoolExecutor's delayed tasks, by time and then
	// sequence.
	pending        []*ftask
	timer          *time.Timer
	seq            int64
	contPeriodic   bool
	execDelayed    bool
	removeOnCancel bool
}

func poolOf(o *Object) *pool {
	p, _ := o.native.(*pool)
	return p
}

// worker is the payload of a ThreadPoolExecutor$Worker, the Runnable of
// a pool's thread.
type worker struct {
	p     *pool
	first *Object
}

// threadFactory is the payload of Executors$DefaultThreadFactory.
type threadFactory struct {
	prefix string
	n      atomic.Int64
	daemon bool
}

func (t *Thread) newPool(core, max int, keepAlive int64, factory, queue *Object) (*pool, *Object) {
	if core < 0 || max <= 0 || max < core || keepAlive < 0 {
		return nil, t.throwNew("java/lang/IllegalArgumentException", "")
	}
	if factory == nil {
		factory = t.vm.defaultFactory(false, "")
	}
	return &pool{core: core, max: max, keepAlive: keepAlive, factory: factory, queueObj: queue, term: make(chan struct{}), execDelayed: true}, nil
}

func (vm *VM) defaultFactory(daemon bool, prefix string) *Object {
	if prefix == "" {
		prefix = "pool-" + strconv.FormatInt(vm.poolNumber.Add(1), 10) + "-thread-"
	}
	return vm.newGo("java/util/concurrent/Executors$DefaultThreadFactory", &threadFactory{prefix: prefix, daemon: daemon})
}

// poolObject returns a new executor of a class with a pool.
func (t *Thread) poolObject(class string, p *pool) (*Object, *Object) {
	o, exc := t.allocInit(class)
	if exc != nil {
		return nil, exc
	}
	o.native = p
	p.self = o
	return o, nil
}

func (t *Thread) reject(p *pool, task *Object) *Object {
	ts, exc := t.toStringObj(task)
	if exc != nil {
		return exc
	}
	ps, exc := t.toStringObj(p.self)
	if exc != nil {
		return exc
	}
	return t.throwNew("java/util/concurrent/RejectedExecutionException", "Task "+GoString(ts)+" rejected from "+GoString(ps))
}

// execute is ThreadPoolExecutor.execute.
func (t *Thread) execute(p *pool, r *Object) *Object {
	if r == nil {
		return t.npe("")
	}
	p.mu.Lock()
	if p.state != poolRunning {
		p.mu.Unlock()
		return t.reject(p, r)
	}
	switch {
	case p.nworkers < p.core,
		p.cached && p.idle <= len(p.queue) && p.nworkers < p.max:
		p.nworkers++
		p.mu.Unlock()
		return t.startWorker(p, r)
	}
	p.queue = append(p.queue, r)
	p.avail.broadcast()
	if p.nworkers == 0 {
		p.nworkers++
		p.mu.Unlock()
		return t.startWorker(p, nil)
	}
	p.mu.Unlock()
	return nil
}

// startWorker starts a thread of a pool, which has counted it.
func (t *Thread) startWorker(p *pool, first *Object) *Object {
	r := t.vm.newGo("java/util/concurrent/ThreadPoolExecutor$Worker", &worker{p: p, first: first})
	th, exc := t.vcall(p.factory, "newThread", "(Ljava/lang/Runnable;)Ljava/lang/Thread;", Ref(r))
	if exc == nil && th.R == nil {
		exc = t.throwNew("java/lang/IllegalStateException", "the thread factory returned null")
	}
	if exc != nil {
		p.mu.Lock()
		p.nworkers--
		p.mu.Unlock()
		t.tryTerminate(p)
		return exc
	}
	p.mu.Lock()
	p.threads = append(p.threads, th.R)
	p.largest = max(p.largest, p.nworkers)
	p.mu.Unlock()
	_, exc = t.vcall(th.R, "start", "()V")
	return exc
}

// getTask waits for a pool's next task, or returns nil when the worker
// should exit.
func (t *Thread) getTask(p *pool) *Object {
	p.mu.Lock()
	defer p.mu.Unlock()
	for {
		if p.state >= poolStop || p.state == poolShutdown && len(p.queue) == 0 && len(p.pending) == 0 {
			return nil
		}
		if len(p.queue) > 0 {
			r := p.queue[0]
			p.queue = p.queue[1:]
			p.active++
			return r
		}
		timed := p.coreTimeout || p.nworkers > p.core
		if timed && p.keepAlive == 0 && p.nworkers > p.core {
			return nil
		}
		ch := p.avail.wait()
		p.idle++
		p.mu.Unlock()
		ns := int64(-1)
		if timed {
			ns = p.keepAlive
		}
		r := t.block(ch, ns, true)
		p.mu.Lock()
		p.idle--
		switch r {
		case interrupted:
			t.interrupted.Store(false)
		case stopped:
			return nil
		case timedOut:
			if len(p.queue) == 0 && (p.coreTimeout || p.nworkers > p.core) {
				return nil
			}
		}
	}
}

func (t *Thread) runWorker(w *worker) *Object {
	p := w.p
	task := w.first
	w.first = nil
	if task != nil {
		p.mu.Lock()
		p.active++
		p.mu.Unlock()
	}
	for {
		if task == nil {
			if task = t.getTask(p); task == nil {
				t.workerExit(p, false)
				return nil
			}
		}
		t.interrupted.Store(false)
		_, exc := t.vcall(p.self, "beforeExecute", "(Ljava/lang/Thread;Ljava/lang/Runnable;)V", Ref(t.obj), Ref(task))
		if exc == nil {
			_, exc = t.vcall(task, "run", "()V")
			if _, e := t.vcall(p.self, "afterExecute", "(Ljava/lang/Runnable;Ljava/lang/Throwable;)V", Ref(task), Ref(exc)); e != nil {
				exc = e
			}
		}
		p.mu.Lock()
		p.active--
		p.completed++
		p.mu.Unlock()
		if exc != nil {
			t.workerExit(p, true)
			return exc
		}
		task = nil
	}
}

// workerExit is a worker's end: abrupt if its task threw, when the pool
// replaces it.
func (t *Thread) workerExit(p *pool, abrupt bool) {
	p.mu.Lock()
	p.nworkers--
	if i := slices.Index(p.threads, t.obj); i >= 0 {
		p.threads = slices.Delete(p.threads, i, i+1)
	}
	replace := false
	if p.state < poolStop {
		need := p.core
		if p.coreTimeout {
			need = 0
		}
		if need == 0 && (len(p.queue) > 0 || len(p.pending) > 0) {
			need = 1
		}
		// As the JDK's addWorker, a shut-down pool with no work left
		// starts no thread.
		idle := p.state == poolShutdown && len(p.queue) == 0 && len(p.pending) == 0
		replace = !idle && (abrupt || p.nworkers < need)
		if replace {
			p.nworkers++
		}
	}
	p.mu.Unlock()
	if replace {
		t.startWorker(p, nil)
	}
	t.tryTerminate(p)
}

// tryTerminate ends a pool that is shut down and has no work or
// workers left.
func (t *Thread) tryTerminate(p *pool) {
	p.mu.Lock()
	if p.state == poolRunning || p.terminated {
		p.mu.Unlock()
		return
	}
	if p.state == poolShutdown && (len(p.queue) > 0 || len(p.pending) > 0) {
		p.mu.Unlock()
		return
	}
	if p.nworkers > 0 {
		p.avail.broadcast()
		p.mu.Unlock()
		return
	}
	p.terminated = true
	p.mu.Unlock()
	t.vcall(p.self, "terminated", "()V")
	close(p.term)
}

func (t *Thread) shutdown(p *pool, now bool) []*Object {
	p.mu.Lock()
	var drained []*Object
	var cancel []*ftask
	if now {
		p.state = max(p.state, poolStop)
		drained = p.queue
		p.queue = nil
		for _, f := range p.pending {
			drained = append(drained, f.self)
		}
		p.pending = nil
	} else {
		p.state = max(p.state, poolShutdown)
		keep := p.pending[:0]
		for _, f := range p.pending {
			if f.period != 0 && !p.contPeriodic || f.period == 0 && !p.execDelayed {
				cancel = append(cancel, f)
			} else {
				keep = append(keep, f)
			}
		}
		p.pending = keep
		q := p.queue[:0]
		for _, r := range p.queue {
			if f := futureOf(r); f != nil && f.period != 0 && !p.contPeriodic {
				cancel = append(cancel, f)
			} else {
				q = append(q, r)
			}
		}
		p.queue = q
	}
	if len(p.pending) == 0 && p.timer != nil {
		p.timer.Stop()
	}
	threads := slices.Clone(p.threads)
	p.avail.broadcast()
	p.mu.Unlock()
	for _, f := range cancel {
		t.cancelTask(f, false)
	}
	if now {
		for _, th := range threads {
			t.vcall(th, "interrupt", "()V")
		}
	}
	t.tryTerminate(p)
	return drained
}

func (t *Thread) poolString(p *pool) Value {
	p.mu.Lock()
	defer p.mu.Unlock()
	state := "Running"
	switch {
	case p.terminated:
		state = "Terminated"
	case p.state >= poolShutdown:
		state = "Shutting down"
	}
	return t.str(identityString(p.self) + "[" + state + ", pool size = " + strconv.Itoa(p.nworkers) +
		", active threads = " + strconv.Itoa(p.active) + ", queued tasks = " + strconv.Itoa(len(p.queue)+len(p.pending)) +
		", completed tasks = " + strconv.FormatInt(p.completed, 10) + "]")
}

// ---- ScheduledThreadPoolExecutor ----

// schedule queues a delayed task, and starts a thread if the pool has
// fewer than its core.
func (t *Thread) schedule(p *pool, f *ftask, delay int64) *Object {
	p.mu.Lock()
	if p.state != poolRunning {
		p.mu.Unlock()
		return t.reject(p, f.self)
	}
	f.p = p
	f.at = time.Now().Add(time.Duration(delay))
	p.seq++
	f.seq = p.seq
	p.insertPending(f)
	start := p.nworkers < p.core || p.nworkers == 0
	if start {
		p.nworkers++
	}
	p.mu.Unlock()
	if start {
		return t.startWorker(p, nil)
	}
	return nil
}

// insertPending adds a task to the pending ones, and moves the due ones
// to the queue; p.mu is held.
func (p *pool) insertPending(f *ftask) {
	i, _ := slices.BinarySearchFunc(p.pending, f, func(x, y *ftask) int {
		if c := x.at.Compare(y.at); c != 0 {
			return c
		}
		return int(x.seq - y.seq)
	})
	p.pending = slices.Insert(p.pending, i, f)
	p.fire()
}

// fire moves the due tasks to the queue and sets the timer for the next
// one; p.mu is held.
func (p *pool) fire() {
	now := time.Now()
	n := 0
	for n < len(p.pending) && !p.pending[n].at.After(now) {
		p.queue = append(p.queue, p.pending[n].self)
		n++
	}
	if n > 0 {
		p.pending = slices.Delete(p.pending, 0, n)
		p.avail.broadcast()
	}
	if p.timer != nil {
		p.timer.Stop()
	}
	if len(p.pending) > 0 {
		p.timer = time.AfterFunc(time.Until(p.pending[0].at), func() {
			p.mu.Lock()
			p.fire()
			p.mu.Unlock()
		})
	}
}

// unschedule drops a completed or cancelled task from the pending ones.
func (p *pool) unschedule(t *Thread, f *ftask) {
	p.mu.Lock()
	i := slices.Index(p.pending, f)
	if i >= 0 {
		p.pending = slices.Delete(p.pending, i, i+1)
	}
	p.mu.Unlock()
	if i >= 0 {
		t.tryTerminate(p)
	}
}

// runScheduled is a ScheduledFutureTask's run.
func (t *Thread) runScheduled(f *ftask) {
	p := f.p
	if f.period == 0 {
		t.runTask(f, false)
		return
	}
	p.mu.Lock()
	ok := p.state == poolRunning || p.state == poolShutdown && p.contPeriodic
	p.mu.Unlock()
	if !ok {
		t.cancelTask(f, false)
		return
	}
	if !t.runTask(f, true) {
		return
	}
	p.mu.Lock()
	if f.period > 0 {
		f.at = f.at.Add(time.Duration(f.period))
	} else {
		f.at = time.Now().Add(time.Duration(-f.period))
	}
	ok = p.state == poolRunning || p.state == poolShutdown && p.contPeriodic
	if ok {
		p.insertPending(f)
	}
	p.mu.Unlock()
	if !ok {
		t.cancelTask(f, false)
	}
}

// ---- CompletableFuture ----

// cfut is the payload of a CompletableFuture.
type cfut struct {
	mu       sync.Mutex
	self     *Object
	done     bool
	val, exc *Object
	ch       chan struct{}
	deps     []func(t *Thread)
}

func (t *Thread) cfOf(o *Object) *cfut {
	f, _ := o.native.(*cfut)
	if f == nil {
		l := atomicLock(o)
		l.Lock()
		if f, _ = o.native.(*cfut); f == nil {
			f = &cfut{self: o, ch: make(chan struct{})}
			o.native = f
		}
		l.Unlock()
	}
	return f
}

func (t *Thread) newCF() *cfut {
	o := t.vm.alloc(t.vm.mustLoad("java/util/concurrent/CompletableFuture"))
	return t.cfOf(o)
}

// stageCF returns the CompletableFuture of a CompletionStage.
func (t *Thread) stageCF(o *Object) (*cfut, *Object) {
	if o == nil {
		return nil, t.npe("")
	}
	if f, ok := o.native.(*cfut); ok {
		return f, nil
	}
	v, exc := t.vcall(o, "toCompletableFuture", "()Ljava/util/concurrent/CompletableFuture;")
	if exc != nil {
		return nil, exc
	}
	if v.R == nil {
		return nil, t.npe("")
	}
	return t.cfOf(v.R), nil
}

// complete completes a future, unless it is done and not force, and runs
// its dependents, the last added first.
func (t *Thread) complete(f *cfut, val, exc *Object, force bool) bool {
	f.mu.Lock()
	if f.done && !force {
		f.mu.Unlock()
		return false
	}
	if !f.done {
		close(f.ch)
	}
	f.done, f.val, f.exc = true, val, exc
	deps := f.deps
	f.deps = nil
	f.mu.Unlock()
	for i := len(deps) - 1; i >= 0; i-- {
		deps[i](t)
	}
	return true
}

// whenDone runs fn when f completes, now if it is done.
func (t *Thread) whenDone(f *cfut, fn func(t *Thread)) {
	f.mu.Lock()
	if !f.done {
		f.deps = append(f.deps, fn)
		f.mu.Unlock()
		return
	}
	f.mu.Unlock()
	fn(t)
}

func (f *cfut) result() (*Object, *Object) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.val, f.exc
}

// wrap is a dependent's exception: x in a CompletionException.
func (t *Thread) wrap(x *Object) *Object {
	if x == nil || x.class.isSubclassOfName("java/util/concurrent/CompletionException") {
		return x
	}
	return t.newThrowable("java/util/concurrent/CompletionException", nil, x)
}

// asyncPool is the payload of CompletableFuture$AsyncPool, the default
// executor: a daemon thread per task.
type asyncPool struct{ n atomic.Int64 }

func (vm *VM) asyncExecutor() *Object {
	vm.asyncOnce.Do(func() {
		vm.asyncPool = vm.newGo("java/util/concurrent/CompletableFuture$AsyncPool", &asyncPool{})
	})
	return vm.asyncPool
}

// then makes a dependent of src: body runs with src's result when src
// completes, on exec if async (the default executor if exec is nil).
func (t *Thread) then(src *cfut, async bool, exec *Object, body func(t *Thread, val, exc *Object, d *cfut)) (Value, *Object) {
	if async && exec == nil {
		exec = t.vm.asyncExecutor()
	}
	d := t.newCF()
	t.whenDone(src, func(t *Thread) {
		val, exc := src.result()
		if !async {
			body(t, val, exc, d)
			return
		}
		task := t.vm.newRunnable(func(t *Thread) *Object { body(t, val, exc, d); return nil })
		if _, e := t.vcall(exec, "execute", "(Ljava/lang/Runnable;)V", Ref(task)); e != nil {
			t.complete(d, nil, t.wrap(e), false)
		}
	})
	return Ref(d.self), nil
}

// settle completes d with a function's result or exception.
func (t *Thread) settle(d *cfut, v Value, exc *Object) {
	if exc != nil {
		t.complete(d, nil, t.wrap(exc), false)
	} else {
		t.complete(d, v.R, nil, false)
	}
}

// relay completes d with another future's result.
func (t *Thread) relay(d *cfut, val, exc *Object) {
	if exc != nil {
		t.complete(d, nil, t.wrap(exc), false)
	} else {
		t.complete(d, val, nil, false)
	}
}

// both runs fn when a and b are done.
func (t *Thread) both(a, b *cfut, fn func(t *Thread)) {
	t.whenDone(a, func(t *Thread) { t.whenDone(b, fn) })
}

// either runs fn with the first of a and b to complete.
func (t *Thread) either(a, b *cfut, fn func(t *Thread, f *cfut)) {
	var once atomic.Bool
	g := func(f *cfut) func(t *Thread) {
		return func(t *Thread) {
			if once.CompareAndSwap(false, true) {
				fn(t, f)
			}
		}
	}
	t.whenDone(a, g(a))
	t.whenDone(b, g(b))
}

func (t *Thread) joinCF(f *cfut, get bool, ns int64) (Value, *Object) {
	if ns != 0 {
		switch t.block(f.ch, ns, get) {
		case timedOut:
			return void, t.throwNew("java/util/concurrent/TimeoutException", "")
		case interrupted:
			return void, t.interruptedExc()
		case stopped:
			return void, nil
		}
	}
	val, x := f.result()
	if x == nil {
		return Ref(val), nil
	}
	if x.class.isSubclassOfName("java/util/concurrent/CancellationException") {
		return void, x
	}
	if !get {
		return void, t.wrap(x)
	}
	if x.class.isSubclassOfName("java/util/concurrent/CompletionException") {
		if cause := t.cause(x); cause != nil {
			x = cause
		}
	}
	return void, t.newThrowable("java/util/concurrent/ExecutionException", nil, x)
}

func (t *Thread) cause(x *Object) *Object {
	v, exc := t.vcall(x, "getCause", "()Ljava/lang/Throwable;")
	if exc != nil {
		return nil
	}
	return v.R
}

// timeout completes f with what if it isn't done after ns.
func (t *Thread) timeout(f *cfut, ns int64, val func(t *Thread) (*Object, *Object)) {
	t.spawn("CompletableFutureDelayScheduler", true, func(t *Thread) *Object {
		if t.block(f.ch, ns, false) == timedOut {
			v, x := val(t)
			t.complete(f, v, x, false)
		}
		return nil
	})
}

// ---- Concurrent collections ----

// syncWrap makes a native hold the monitor of its receiver, and notify
// its waiters after.
func syncWrap(n Native) Native {
	return func(t *Thread, a []Value) (Value, *Object) {
		m := a[0].R.monitor()
		m.enter(t)
		v, exc := n(t, a)
		t.notify(a[0].R, true)
		m.exit(t)
		return v, exc
	}
}

// copyNatives registers the natives of from on to, wrapped.
func copyNatives(from, to string, wrap func(key string, n Native) Native) {
	prefix := from + "."
	var keys []string
	for k := range natives {
		if strings.HasPrefix(k, prefix) {
			keys = append(keys, k)
		}
	}
	for _, k := range keys {
		key := k[len(prefix):]
		natives[to+"."+key] = wrap(key, natives[k])
	}
}

func syncAll(key string, n Native) Native {
	if strings.HasPrefix(key, "<init>") {
		return n
	}
	return syncWrap(n)
}

// takeWait is a blocking queue's take or timed poll: it waits, holding
// the monitor, until the queue has an element.
func (t *Thread) takeWait(o *Object, ns int64) (Value, *Object) {
	m := o.monitor()
	m.enter(t)
	defer m.exit(t)
	var deadline time.Time
	if ns > 0 {
		deadline = time.Now().Add(time.Duration(ns))
	}
	for {
		if l := o.native.(*arrayList); len(l.a) > 0 {
			x := l.a[0]
			l.a = slices.Delete(l.a, 0, 1)
			t.notify(o, true)
			return Ref(x), nil
		}
		ms := int64(0)
		if ns >= 0 {
			left := time.Until(deadline)
			if ns == 0 || left <= 0 {
				return void, nil
			}
			ms = max(int64(left/time.Millisecond), 1)
		}
		if exc := t.wait(o, ms); exc != nil {
			return void, exc
		}
	}
}

func regConcurrentHashMap(mapNatives []any) {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const (
		obj = "Ljava/lang/Object;"
		bif = "Ljava/util/function/BiFunction;"
		fn  = "Ljava/util/function/Function;"
		con = "Ljava/util/function/Consumer;"
	)
	// The arguments that must not be null, by method.
	nonNull := map[string][]int{
		"get(" + obj + ")" + obj:                    {1},
		"getOrDefault(" + obj + obj + ")" + obj:     {1},
		"containsKey(" + obj + ")Z":                 {1},
		"containsValue(" + obj + ")Z":               {1},
		"remove(" + obj + ")" + obj:                 {1},
		"put(" + obj + obj + ")" + obj:              {1, 2},
		"putIfAbsent(" + obj + obj + ")" + obj:      {1, 2},
		"replace(" + obj + obj + ")" + obj:          {1, 2},
		"replace(" + obj + obj + obj + ")Z":         {1, 2, 3},
		"computeIfAbsent(" + obj + fn + ")" + obj:   {1, 2},
		"computeIfPresent(" + obj + bif + ")" + obj: {1, 2},
		"compute(" + obj + bif + ")" + obj:          {1, 2},
		"merge(" + obj + obj + bif + ")" + obj:      {1, 2, 3},
		"forEach(Ljava/util/function/BiConsumer;)V": {1},
		"replaceAll(" + bif + ")V":                  {1},
		"remove(" + obj + obj + ")Z":                {1},
	}
	const chm = "java/util/concurrent/ConcurrentHashMap"
	for i := 0; i < len(mapNatives); i += 2 {
		key, n := mapNatives[i].(string), mapNatives[i+1].(Native)
		if key == "clone()"+obj {
			continue
		}
		idx := nonNull[key]
		natives[chm+"."+key] = syncWrap(func(t *Thread, a []Value) (Value, *Object) {
			for _, j := range idx {
				if a[j].R == nil {
					return void, t.npe("")
				}
			}
			return n(t, a)
		})
	}
	hm := func(a []Value) *hashMap { return a[0].R.native.(*hashMap) }
	newCHM := func(a []Value, capacity int) *hashMap {
		m := newHashMap(capacity, 0.75, false)
		m.chm = true
		m.owner = a[0].R
		a[0].R.native = m
		return m
	}
	sized := func(t *Thread, a []Value, c int, lf float32, level int) (Value, *Object) {
		if !(lf > 0) || c < 0 || level <= 0 {
			return void, t.throwNew("java/lang/IllegalArgumentException", "")
		}
		c = max(c, level)
		size := int64(1.0 + float64(c)/float64(lf))
		capacity := 1 << 30
		if size < 1<<30 {
			capacity = tableSizeFor(int(size))
		}
		newCHM(a, capacity)
		return void, nil
	}
	// each calls f with a snapshot of the entries.
	each := func(t *Thread, a []Value, f func(k, v *Object) (bool, *Object)) *Object {
		m := hm(a)
		mon := a[0].R.monitor()
		mon.enter(t)
		ns := m.nodes()
		mon.exit(t)
		for _, e := range ns {
			if more, exc := f(e.key, e.val); exc != nil || !more {
				return exc
			}
		}
		return nil
	}
	enum := func(kind byte) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			var xs []*Object
			each(t, a, func(k, v *Object) (bool, *Object) {
				if kind == 'k' {
					xs = append(xs, k)
				} else {
					xs = append(xs, v)
				}
				return true, nil
			})
			return Ref(t.vm.newGo("java/util/concurrent/ConcurrentHashMap$Enum", &arrayList{a: xs})), nil
		})
	}
	reduce := func(get func(k, v *Object, t *Thread, f *Object) (*Object, *Object)) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			var acc *Object
			exc := each(t, a, func(k, v *Object) (bool, *Object) {
				x, exc := get(k, v, t, a[2].R)
				if exc != nil || x == nil {
					return true, exc
				}
				if acc == nil {
					acc = x
					return true, nil
				}
				r, exc := t.vcall(a[len(a)-1].R, "apply", "("+obj+obj+")"+obj, Ref(acc), Ref(x))
				acc = r.R
				return true, exc
			})
			return Ref(acc), exc
		})
	}
	key := func(k, v *Object, t *Thread, f *Object) (*Object, *Object) { return k, nil }
	val := func(k, v *Object, t *Thread, f *Object) (*Object, *Object) { return v, nil }
	apply1 := func(pick func(k, v *Object) *Object) func(k, v *Object, t *Thread, f *Object) (*Object, *Object) {
		return func(k, v *Object, t *Thread, f *Object) (*Object, *Object) {
			r, exc := t.vcall(f, "apply", "("+obj+")"+obj, Ref(pick(k, v)))
			return r.R, exc
		}
	}
	apply2 := func(k, v *Object, t *Thread, f *Object) (*Object, *Object) {
		r, exc := t.vcall(f, "apply", "("+obj+obj+")"+obj, Ref(k), Ref(v))
		return r.R, exc
	}
	search := func(get func(k, v *Object, t *Thread, f *Object) (*Object, *Object)) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			var found *Object
			exc := each(t, a, func(k, v *Object) (bool, *Object) {
				x, exc := get(k, v, t, a[2].R)
				if x != nil {
					found = x
					return false, exc
				}
				return true, exc
			})
			return Ref(found), exc
		})
	}
	forEach1 := func(pick func(t *Thread, k, v *Object) *Object) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, each(t, a, func(k, v *Object) (bool, *Object) {
				_, exc := t.vcall(a[2].R, "accept", "("+obj+")V", Ref(pick(t, k, v)))
				return true, exc
			})
		})
	}
	reg(chm,
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { newCHM(a, -1); return void, nil }),
		"<init>(I)V", nat(func(t *Thread, a []Value) (Value, *Object) { return sized(t, a, int(a[1].I()), 0.75, 1) }),
		"<init>(IF)V", nat(func(t *Thread, a []Value) (Value, *Object) { return sized(t, a, int(a[1].I()), a[2].F(), 1) }),
		"<init>(IFI)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return sized(t, a, int(a[1].I()), a[2].F(), int(a[3].I()))
		}),
		"<init>(Ljava/util/Map;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			ks, vs, exc := t.mapEntries(a[1].R)
			if exc != nil {
				return void, exc
			}
			s := len(ks)
			m := newCHM(a, max(16, tableSizeFor(s+s>>1+1)))
			for i, k := range ks {
				if k == nil || vs[i] == nil {
					return void, t.npe("")
				}
				if _, _, exc := t.mapPut(m, k, vs[i], false); exc != nil {
					return void, exc
				}
			}
			return void, nil
		}),
		"contains("+obj+")Z", natives[chm+".containsValue("+obj+")Z"],
		"keys()Ljava/util/Enumeration;", enum('k'),
		"elements()Ljava/util/Enumeration;", enum('v'),
		"mappingCount()J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(int64(hm(a).size)), nil }),
		"forEach(JLjava/util/function/BiConsumer;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, each(t, a, func(k, v *Object) (bool, *Object) {
				_, exc := t.vcall(a[2].R, "accept", "("+obj+obj+")V", Ref(k), Ref(v))
				return true, exc
			})
		}),
		"forEachKey(J"+con+")V", forEach1(func(t *Thread, k, v *Object) *Object { return k }),
		"forEachValue(J"+con+")V", forEach1(func(t *Thread, k, v *Object) *Object { return v }),
		"forEachEntry(J"+con+")V", forEach1(func(t *Thread, k, v *Object) *Object {
			return t.entryObj(&hnode{key: k, val: v})
		}),
		"search(J"+bif+")"+obj, search(apply2),
		"searchKeys(J"+fn+")"+obj, search(apply1(func(k, v *Object) *Object { return k })),
		"searchValues(J"+fn+")"+obj, search(apply1(func(k, v *Object) *Object { return v })),
		"reduce(J"+bif+bif+")"+obj, reduce(apply2),
		"reduceKeys(J"+bif+")"+obj, reduce(key),
		"reduceKeys(J"+fn+bif+")"+obj, reduce(apply1(func(k, v *Object) *Object { return k })),
		"reduceValues(J"+bif+")"+obj, reduce(val),
		"reduceValues(J"+fn+bif+")"+obj, reduce(apply1(func(k, v *Object) *Object { return v })),
	)
	defGoClass("java/util/concurrent/ConcurrentHashMap$Enum", "", []string{"java/util/Enumeration"},
		"hasMoreElements()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Bool(len(a[0].R.native.(*arrayList).a) > 0), nil
		}),
		"nextElement()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			l := a[0].R.native.(*arrayList)
			if len(l.a) == 0 {
				return void, t.throwNew("java/util/NoSuchElementException", "")
			}
			x := l.a[0]
			l.a = l.a[1:]
			return Ref(x), nil
		}),
	)
}

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const (
		obj  = "Ljava/lang/Object;"
		run  = "Ljava/lang/Runnable;"
		call = "Ljava/util/concurrent/Callable;"
		unit = "Ljava/util/concurrent/TimeUnit;"
		fut  = "Ljava/util/concurrent/Future;"
		sfut = "Ljava/util/concurrent/ScheduledFuture;"
		tf   = "Ljava/util/concurrent/ThreadFactory;"
		bq   = "Ljava/util/concurrent/BlockingQueue;"
		cf   = "Ljava/util/concurrent/CompletableFuture;"
		cs   = "Ljava/util/concurrent/CompletionStage;"
		exe  = "Ljava/util/concurrent/Executor;"
		coll = "Ljava/util/Collection;"
	)
	const maxInt = 1<<31 - 1

	defGoClass("java/lang/Runnable$Go", "", []string{"java/lang/Runnable"},
		"run()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, a[0].R.native.(goRunnable)(t)
		}),
	)

	// FutureTask.
	ft := func(a []Value) *ftask { return futureOf(a[0].R) }
	futureNatives := []any{
		"isCancelled()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			f := ft(a)
			f.mu.Lock()
			defer f.mu.Unlock()
			return Bool(f.state >= ftCancelled), nil
		}),
		"isDone()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			f := ft(a)
			f.mu.Lock()
			defer f.mu.Unlock()
			return Bool(f.state != ftNew), nil
		}),
		"cancel(Z)Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(t.cancelTask(ft(a), a[1].Z())), nil }),
		"get()" + obj, nat(func(t *Thread, a []Value) (Value, *Object) { return t.awaitTask(ft(a), -1) }),
		"get(J" + unit + ")" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.awaitTask(ft(a), max(timeoutNanos(a[1].J(), a[2].R), 0))
		}),
		"resultNow()" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			f := ft(a)
			f.mu.Lock()
			defer f.mu.Unlock()
			switch f.state {
			case ftNormal:
				return Ref(f.val), nil
			case ftExceptional:
				return void, t.throwNew("java/lang/IllegalStateException", "Task completed with exception")
			case ftNew:
				return void, t.throwNew("java/lang/IllegalStateException", "Task has not completed")
			}
			return void, t.throwNew("java/lang/IllegalStateException", "Task was cancelled")
		}),
		"exceptionNow()Ljava/lang/Throwable;", nat(func(t *Thread, a []Value) (Value, *Object) {
			f := ft(a)
			f.mu.Lock()
			defer f.mu.Unlock()
			switch f.state {
			case ftExceptional:
				return Ref(f.exc), nil
			case ftNormal:
				return void, t.throwNew("java/lang/IllegalStateException", "Task completed with a result")
			case ftNew:
				return void, t.throwNew("java/lang/IllegalStateException", "Task has not completed")
			}
			return void, t.throwNew("java/lang/IllegalStateException", "Task was cancelled")
		}),
		"done()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"set(" + obj + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			t.finish(ft(a), ftNormal, a[1].R, nil)
			return void, nil
		}),
		"setException(Ljava/lang/Throwable;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			t.finish(ft(a), ftExceptional, nil, a[1].R)
			return void, nil
		}),
		"run()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			t.runTask(ft(a), false)
			return void, nil
		}),
		"runAndReset()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(t.runTask(ft(a), true)), nil }),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.taskString(ft(a)) }),
	}
	reg("java/util/concurrent/FutureTask", futureNatives...)
	reg("java/util/concurrent/FutureTask",
		"<init>("+call+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			newFtask(a[0].R).callable = a[1].R
			return void, nil
		}),
		"<init>("+run+obj+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			f := newFtask(a[0].R)
			f.runnable, f.result = a[1].R, a[2].R
			return void, nil
		}),
	)
	newTask := func(t *Thread, callable, runnable, result *Object) (*Object, *Object) {
		if callable == nil && runnable == nil {
			return nil, t.npe("")
		}
		o, exc := t.allocInit("java/util/concurrent/FutureTask")
		if exc != nil {
			return nil, exc
		}
		f := newFtask(o)
		f.callable, f.runnable, f.result = callable, runnable, result
		return o, nil
	}
	scheduledTask := func(t *Thread, callable, runnable *Object, period int64) (*ftask, *Object) {
		if callable == nil && runnable == nil {
			return nil, t.npe("")
		}
		o := t.vm.newGo("java/util/concurrent/ScheduledThreadPoolExecutor$ScheduledFutureTask", nil)
		f := newFtask(o)
		f.callable, f.runnable, f.period = callable, runnable, period
		return f, nil
	}
	defGoClass("java/util/concurrent/ScheduledThreadPoolExecutor$ScheduledFutureTask", "java/util/concurrent/FutureTask",
		[]string{"java/util/concurrent/ScheduledFuture"},
		"run()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			t.runScheduled(ft(a))
			return void, nil
		}),
		"isPeriodic()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(ft(a).period != 0), nil }),
		"getDelay("+unit+")J", nat(func(t *Thread, a []Value) (Value, *Object) {
			f := ft(a)
			f.mu.Lock()
			d := int64(time.Until(f.at))
			f.mu.Unlock()
			return Long(convertTime(d, 0, enumOf(a[1].R).ordinal)), nil
		}),
		"compareTo(Ljava/util/concurrent/Delayed;)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			f := ft(a)
			if g := futureOf(a[1].R); g != nil {
				if c := f.at.Compare(g.at); c != 0 {
					return Int(int32(c)), nil
				}
				return Int(int32(min(max(f.seq-g.seq, -1), 1))), nil
			}
			units, exc := t.enumConstants(t.vm.mustLoad("java/util/concurrent/TimeUnit"))
			if exc != nil {
				return void, exc
			}
			d, exc := t.vcall(a[1].R, "getDelay", "("+unit+")J", Ref(units[0]))
			if exc != nil {
				return void, exc
			}
			c := time.Until(f.at).Nanoseconds() - d.J()
			return Int(int32(min(max(c, -1), 1))), nil
		}),
		"compareTo("+obj+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.vcall(a[0].R, "compareTo", "(Ljava/util/concurrent/Delayed;)I", a[1])
		}),
	)

	// AbstractExecutorService.
	submit := func(t *Thread, self, callable, runnable, result *Object) (Value, *Object) {
		var task Value
		var exc *Object
		if callable != nil {
			task, exc = t.vcall(self, "newTaskFor", "("+call+")Ljava/util/concurrent/RunnableFuture;", Ref(callable))
		} else {
			if runnable == nil {
				return void, t.npe("")
			}
			task, exc = t.vcall(self, "newTaskFor", "("+run+obj+")Ljava/util/concurrent/RunnableFuture;", Ref(runnable), Ref(result))
		}
		if exc != nil {
			return void, exc
		}
		if _, exc := t.vcall(self, "execute", "("+run+")V", task); exc != nil {
			return void, exc
		}
		return task, nil
	}
	invokeAll := func(t *Thread, a []Value, ns int64) (Value, *Object) {
		xs, exc := t.elems(a[1].R)
		if exc != nil {
			return void, exc
		}
		var deadline time.Time
		if ns >= 0 {
			deadline = time.Now().Add(time.Duration(ns))
		}
		fs := make([]*Object, len(xs))
		for i, x := range xs {
			if x == nil {
				return void, t.npe("")
			}
			f, exc := submit(t, a[0].R, x, nil, nil)
			if exc != nil {
				return void, exc
			}
			fs[i] = f.R
		}
		for _, f := range fs {
			left := int64(-1)
			if ns >= 0 {
				left = max(int64(time.Until(deadline)), 0)
			}
			if ff := futureOf(f); ff != nil {
				switch t.block(ff.done, left, true) {
				case interrupted:
					return void, t.interruptedExc()
				case timedOut:
					for _, g := range fs {
						t.cancelTask(futureOf(g), true)
					}
				}
			} else if _, exc := t.vcall(f, "get", "()"+obj); exc != nil &&
				exc.class.isSubclassOfName("java/lang/InterruptedException") {
				return void, exc
			}
		}
		return Ref(t.newArrayList(fs)), nil
	}
	invokeAny := func(t *Thread, a []Value, ns int64) (Value, *Object) {
		xs, exc := t.elems(a[1].R)
		if exc != nil {
			return void, exc
		}
		if len(xs) == 0 {
			return void, t.throwNew("java/lang/IllegalArgumentException", "")
		}
		var deadline time.Time
		if ns >= 0 {
			deadline = time.Now().Add(time.Duration(ns))
		}
		var last *Object
		var fs []*Object
		defer func() {
			for _, f := range fs {
				if f := futureOf(f); f != nil {
					t.cancelTask(f, true)
				}
			}
		}()
		for _, x := range xs {
			f, exc := submit(t, a[0].R, x, nil, nil)
			if exc != nil {
				return void, exc
			}
			fs = append(fs, f.R)
		}
		for _, o := range fs {
			f := futureOf(o)
			left := int64(-1)
			if ns >= 0 {
				left = max(int64(time.Until(deadline)), 0)
			}
			switch t.block(f.done, left, true) {
			case interrupted:
				return void, t.interruptedExc()
			case timedOut:
				return void, t.throwNew("java/util/concurrent/TimeoutException", "")
			}
			if f.state == ftNormal {
				return Ref(f.val), nil
			}
			last = f.exc
		}
		return void, t.newThrowable("java/util/concurrent/ExecutionException", nil, last)
	}
	reg("java/util/concurrent/AbstractExecutorService",
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"newTaskFor("+run+obj+")Ljava/util/concurrent/RunnableFuture;", nat(func(t *Thread, a []Value) (Value, *Object) {
			o, exc := newTask(t, nil, a[1].R, a[2].R)
			return Ref(o), exc
		}),
		"newTaskFor("+call+")Ljava/util/concurrent/RunnableFuture;", nat(func(t *Thread, a []Value) (Value, *Object) {
			o, exc := newTask(t, a[1].R, nil, nil)
			return Ref(o), exc
		}),
		"submit("+run+")"+fut, nat(func(t *Thread, a []Value) (Value, *Object) { return submit(t, a[0].R, nil, a[1].R, nil) }),
		"submit("+run+obj+")"+fut, nat(func(t *Thread, a []Value) (Value, *Object) {
			return submit(t, a[0].R, nil, a[1].R, a[2].R)
		}),
		"submit("+call+")"+fut, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return submit(t, a[0].R, a[1].R, nil, nil)
		}),
		"invokeAll("+coll+")Ljava/util/List;", nat(func(t *Thread, a []Value) (Value, *Object) { return invokeAll(t, a, -1) }),
		"invokeAll("+coll+"J"+unit+")Ljava/util/List;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return invokeAll(t, a, max(timeoutNanos(a[2].J(), a[3].R), 0))
		}),
		"invokeAny("+coll+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) { return invokeAny(t, a, -1) }),
		"invokeAny("+coll+"J"+unit+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			return invokeAny(t, a, max(timeoutNanos(a[2].J(), a[3].R), 0))
		}),
	)

	// ThreadPoolExecutor.
	pp := func(a []Value) *pool { return poolOf(a[0].R) }
	tpeInit := func(t *Thread, a []Value, factory *Object) (Value, *Object) {
		if a[5].R == nil || len(a) > 6 && factory == nil {
			return void, t.npe("")
		}
		p, exc := t.newPool(int(a[1].I()), int(a[2].I()), timeoutNanos(a[3].J(), a[4].R), factory, a[5].R)
		if exc != nil {
			return void, exc
		}
		p.self = a[0].R
		a[0].R.native = p
		return void, nil
	}
	reg("java/util/concurrent/ThreadPoolExecutor",
		"<init>(IIJ"+unit+bq+")V", nat(func(t *Thread, a []Value) (Value, *Object) { return tpeInit(t, a, nil) }),
		"<init>(IIJ"+unit+bq+tf+")V", nat(func(t *Thread, a []Value) (Value, *Object) { return tpeInit(t, a, a[6].R) }),
		"execute("+run+")V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, t.execute(pp(a), a[1].R) }),
		"shutdown()V", nat(func(t *Thread, a []Value) (Value, *Object) { t.shutdown(pp(a), false); return void, nil }),
		"shutdownNow()Ljava/util/List;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.newArrayList(t.shutdown(pp(a), true))), nil
		}),
		"isShutdown()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := pp(a)
			p.mu.Lock()
			defer p.mu.Unlock()
			return Bool(p.state != poolRunning), nil
		}),
		"isTerminating()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := pp(a)
			p.mu.Lock()
			defer p.mu.Unlock()
			return Bool(p.state != poolRunning && !p.terminated), nil
		}),
		"isTerminated()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := pp(a)
			p.mu.Lock()
			defer p.mu.Unlock()
			return Bool(p.terminated), nil
		}),
		"awaitTermination(J"+unit+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			switch t.block(pp(a).term, max(timeoutNanos(a[1].J(), a[2].R), 0), true) {
			case signaled:
				return Bool(true), nil
			case interrupted:
				return void, t.interruptedExc()
			}
			return Bool(false), nil
		}),
		"finalize()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"setThreadFactory("+tf+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			pp(a).factory = a[1].R
			return void, nil
		}),
		"getThreadFactory()"+tf, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(pp(a).factory), nil }),
		"setCorePoolSize(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := pp(a)
			n := int(a[1].I())
			if n < 0 || n > p.max {
				return void, t.throwNew("java/lang/IllegalArgumentException", "")
			}
			p.mu.Lock()
			p.core = n
			p.avail.broadcast()
			p.mu.Unlock()
			return void, nil
		}),
		"getCorePoolSize()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(pp(a).core)), nil }),
		"prestartCoreThread()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := pp(a)
			p.mu.Lock()
			if p.nworkers >= p.core || p.state != poolRunning {
				p.mu.Unlock()
				return Bool(false), nil
			}
			p.nworkers++
			p.mu.Unlock()
			return Bool(true), t.startWorker(p, nil)
		}),
		"prestartAllCoreThreads()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := pp(a)
			n := 0
			for {
				p.mu.Lock()
				if p.nworkers >= p.core || p.state != poolRunning {
					p.mu.Unlock()
					return Int(int32(n)), nil
				}
				p.nworkers++
				p.mu.Unlock()
				if exc := t.startWorker(p, nil); exc != nil {
					return void, exc
				}
				n++
			}
		}),
		"allowsCoreThreadTimeOut()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(pp(a).coreTimeout), nil }),
		"allowCoreThreadTimeOut(Z)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := pp(a)
			if a[1].Z() && p.keepAlive <= 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "Core threads must have nonzero keep alive times")
			}
			p.mu.Lock()
			p.coreTimeout = a[1].Z()
			p.avail.broadcast()
			p.mu.Unlock()
			return void, nil
		}),
		"setMaximumPoolSize(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := pp(a)
			n := int(a[1].I())
			if n <= 0 || n < p.core {
				return void, t.throwNew("java/lang/IllegalArgumentException", "")
			}
			p.max = n
			return void, nil
		}),
		"getMaximumPoolSize()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(pp(a).max)), nil }),
		"setKeepAliveTime(J"+unit+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := pp(a)
			ns := timeoutNanos(a[1].J(), a[2].R)
			if ns < 0 || ns == 0 && p.coreTimeout {
				return void, t.throwNew("java/lang/IllegalArgumentException", "")
			}
			p.keepAlive = ns
			return void, nil
		}),
		"getKeepAliveTime("+unit+")J", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Long(convertTime(pp(a).keepAlive, 0, enumOf(a[1].R).ordinal)), nil
		}),
		"getQueue()"+bq, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(pp(a).queueObj), nil }),
		"remove("+run+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := pp(a)
			p.mu.Lock()
			i := slices.Index(p.queue, a[1].R)
			if i >= 0 {
				p.queue = slices.Delete(p.queue, i, i+1)
			}
			p.mu.Unlock()
			t.tryTerminate(p)
			return Bool(i >= 0), nil
		}),
		"purge()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := pp(a)
			p.mu.Lock()
			p.queue = slices.DeleteFunc(p.queue, func(r *Object) bool {
				f := futureOf(r)
				return f != nil && f.state >= ftCancelled
			})
			p.mu.Unlock()
			t.tryTerminate(p)
			return void, nil
		}),
		"getPoolSize()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := pp(a)
			p.mu.Lock()
			defer p.mu.Unlock()
			return Int(int32(p.nworkers)), nil
		}),
		"getActiveCount()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := pp(a)
			p.mu.Lock()
			defer p.mu.Unlock()
			return Int(int32(p.active)), nil
		}),
		"getLargestPoolSize()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := pp(a)
			p.mu.Lock()
			defer p.mu.Unlock()
			return Int(int32(p.largest)), nil
		}),
		"getTaskCount()J", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := pp(a)
			p.mu.Lock()
			defer p.mu.Unlock()
			return Long(p.completed + int64(p.active+len(p.queue)+len(p.pending))), nil
		}),
		"getCompletedTaskCount()J", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := pp(a)
			p.mu.Lock()
			defer p.mu.Unlock()
			return Long(p.completed), nil
		}),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.poolString(pp(a)), nil }),
		"beforeExecute(Ljava/lang/Thread;"+run+")V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"afterExecute("+run+"Ljava/lang/Throwable;)V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"terminated()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
	)
	defGoClass("java/util/concurrent/ThreadPoolExecutor$Worker", "", []string{"java/lang/Runnable"},
		"run()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, t.runWorker(a[0].R.native.(*worker)) }),
	)
	defGoClass("java/util/concurrent/Executors$DefaultThreadFactory", "", []string{"java/util/concurrent/ThreadFactory"},
		"newThread("+run+")Ljava/lang/Thread;", nat(func(t *Thread, a []Value) (Value, *Object) {
			f := a[0].R.native.(*threadFactory)
			name := f.prefix + strconv.FormatInt(f.n.Add(1), 10)
			return Ref(t.newJavaThread(name, a[1].R, f.daemon)), nil
		}),
	)

	// ScheduledThreadPoolExecutor.
	stpe := func(t *Thread, self *Object, core int, factory *Object) *Object {
		p, exc := t.newPool(core, maxInt, 10e6, factory, nil)
		if exc != nil {
			return exc
		}
		p.self = self
		self.native = p
		return nil
	}
	sched := func(t *Thread, a []Value, callable, runnable *Object, delay, period int64) (Value, *Object) {
		f, exc := scheduledTask(t, callable, runnable, period)
		if exc != nil {
			return void, exc
		}
		if exc := t.schedule(pp(a), f, delay); exc != nil {
			return void, exc
		}
		return Ref(f.self), nil
	}
	periodic := func(fixedRate bool) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			period := timeoutNanos(a[3].J(), a[4].R)
			if a[4].R == nil {
				return void, t.npe("")
			}
			if period <= 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "")
			}
			if !fixedRate {
				period = -period
			}
			return sched(t, a, nil, a[1].R, timeoutNanos(a[2].J(), a[4].R), period)
		})
	}
	reg("java/util/concurrent/ScheduledThreadPoolExecutor",
		"<init>(I)V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, stpe(t, a[0].R, int(a[1].I()), nil) }),
		"<init>(I"+tf+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[2].R == nil {
				return void, t.npe("")
			}
			return void, stpe(t, a[0].R, int(a[1].I()), a[2].R)
		}),
		"schedule("+run+"J"+unit+")"+sfut, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || a[3].R == nil {
				return void, t.npe("")
			}
			return sched(t, a, nil, a[1].R, timeoutNanos(a[2].J(), a[3].R), 0)
		}),
		"schedule("+call+"J"+unit+")"+sfut, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || a[3].R == nil {
				return void, t.npe("")
			}
			return sched(t, a, a[1].R, nil, timeoutNanos(a[2].J(), a[3].R), 0)
		}),
		"scheduleAtFixedRate("+run+"JJ"+unit+")"+sfut, periodic(true),
		"scheduleWithFixedDelay("+run+"JJ"+unit+")"+sfut, periodic(false),
		"execute("+run+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, exc := sched(t, a, nil, a[1].R, 0, 0)
			return void, exc
		}),
		"submit("+run+")"+fut, nat(func(t *Thread, a []Value) (Value, *Object) { return sched(t, a, nil, a[1].R, 0, 0) }),
		"submit("+run+obj+")"+fut, nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := sched(t, a, nil, a[1].R, 0, 0)
			if exc == nil {
				futureOf(v.R).result = a[2].R
			}
			return v, exc
		}),
		"submit("+call+")"+fut, nat(func(t *Thread, a []Value) (Value, *Object) { return sched(t, a, a[1].R, nil, 0, 0) }),
		"setContinueExistingPeriodicTasksAfterShutdownPolicy(Z)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			pp(a).contPeriodic = a[1].Z()
			return void, nil
		}),
		"getContinueExistingPeriodicTasksAfterShutdownPolicy()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Bool(pp(a).contPeriodic), nil
		}),
		"setExecuteExistingDelayedTasksAfterShutdownPolicy(Z)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			pp(a).execDelayed = a[1].Z()
			return void, nil
		}),
		"getExecuteExistingDelayedTasksAfterShutdownPolicy()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Bool(pp(a).execDelayed), nil
		}),
		"setRemoveOnCancelPolicy(Z)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			pp(a).removeOnCancel = a[1].Z()
			return void, nil
		}),
		"getRemoveOnCancelPolicy()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(pp(a).removeOnCancel), nil }),
		"shutdown()V", nat(func(t *Thread, a []Value) (Value, *Object) { t.shutdown(pp(a), false); return void, nil }),
		"shutdownNow()Ljava/util/List;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.newArrayList(t.shutdown(pp(a), true))), nil
		}),
		"getQueue()"+bq, nat(func(t *Thread, a []Value) (Value, *Object) {
			o, exc := t.allocInit("java/util/concurrent/LinkedBlockingQueue")
			if exc != nil {
				return void, exc
			}
			p := pp(a)
			p.mu.Lock()
			xs := slices.Clone(p.queue)
			for _, f := range p.pending {
				xs = append(xs, f.self)
			}
			p.mu.Unlock()
			o.native = &arrayList{a: xs}
			return Ref(o), nil
		}),
	)

	// Executors.
	newTPE := func(t *Thread, core, max int, keepAlive int64, factory *Object, cached bool) (Value, *Object) {
		if factory == nil {
			factory = t.vm.defaultFactory(false, "")
		}
		p, exc := t.newPool(core, max, keepAlive, factory, nil)
		if exc != nil {
			return void, exc
		}
		p.cached = cached
		q, exc := t.allocInit("java/util/concurrent/LinkedBlockingQueue")
		if exc != nil {
			return void, exc
		}
		q.native = &arrayList{}
		p.queueObj = q
		o, exc := t.poolObject("java/util/concurrent/ThreadPoolExecutor", p)
		return Ref(o), exc
	}
	fixed := func(t *Thread, n int32, factory *Object) (Value, *Object) {
		if n <= 0 {
			return void, t.throwNew("java/lang/IllegalArgumentException", "")
		}
		return newTPE(t, int(n), int(n), 0, factory, false)
	}
	scheduled := func(t *Thread, n int32, factory *Object) (Value, *Object) {
		o, exc := t.allocInit("java/util/concurrent/ScheduledThreadPoolExecutor")
		if exc != nil {
			return void, exc
		}
		return Ref(o), stpe(t, o, int(n), factory)
	}
	nonNull := func(f func(t *Thread, a []Value) (Value, *Object)) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[len(a)-1].R == nil {
				return void, t.npe("")
			}
			return f(t, a)
		})
	}
	workStealing := 0
	reg("java/util/concurrent/Executors",
		"newFixedThreadPool(I)Ljava/util/concurrent/ExecutorService;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return fixed(t, a[0].I(), nil)
		}),
		"newFixedThreadPool(I"+tf+")Ljava/util/concurrent/ExecutorService;", nonNull(func(t *Thread, a []Value) (Value, *Object) {
			return fixed(t, a[0].I(), a[1].R)
		}),
		"newWorkStealingPool(I)Ljava/util/concurrent/ExecutorService;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].I() <= 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "")
			}
			workStealing++
			return newTPE(t, 0, int(a[0].I()), 60e9, t.vm.defaultFactory(true, "ForkJoinPool-"+strconv.Itoa(workStealing)+"-worker-"), true)
		}),
		"newWorkStealingPool()Ljava/util/concurrent/ExecutorService;", nat(func(t *Thread, a []Value) (Value, *Object) {
			workStealing++
			return newTPE(t, 0, maxInt, 60e9, t.vm.defaultFactory(true, "ForkJoinPool-"+strconv.Itoa(workStealing)+"-worker-"), true)
		}),
		"newSingleThreadExecutor()Ljava/util/concurrent/ExecutorService;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return fixed(t, 1, nil)
		}),
		"newSingleThreadExecutor("+tf+")Ljava/util/concurrent/ExecutorService;", nonNull(func(t *Thread, a []Value) (Value, *Object) {
			return fixed(t, 1, a[0].R)
		}),
		"newCachedThreadPool()Ljava/util/concurrent/ExecutorService;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return newTPE(t, 0, maxInt, 60e9, nil, true)
		}),
		"newCachedThreadPool("+tf+")Ljava/util/concurrent/ExecutorService;", nonNull(func(t *Thread, a []Value) (Value, *Object) {
			return newTPE(t, 0, maxInt, 60e9, a[0].R, true)
		}),
		"newThreadPerTaskExecutor("+tf+")Ljava/util/concurrent/ExecutorService;", nonNull(func(t *Thread, a []Value) (Value, *Object) {
			return newTPE(t, 0, maxInt, 0, a[0].R, true)
		}),
		"newVirtualThreadPerTaskExecutor()Ljava/util/concurrent/ExecutorService;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return newTPE(t, 0, maxInt, 0, t.vm.defaultFactory(true, "virtual-"), true)
		}),
		"newSingleThreadScheduledExecutor()Ljava/util/concurrent/ScheduledExecutorService;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return scheduled(t, 1, nil)
		}),
		"newSingleThreadScheduledExecutor("+tf+")Ljava/util/concurrent/ScheduledExecutorService;", nonNull(func(t *Thread, a []Value) (Value, *Object) {
			return scheduled(t, 1, a[0].R)
		}),
		"newScheduledThreadPool(I)Ljava/util/concurrent/ScheduledExecutorService;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return scheduled(t, a[0].I(), nil)
		}),
		"newScheduledThreadPool(I"+tf+")Ljava/util/concurrent/ScheduledExecutorService;", nonNull(func(t *Thread, a []Value) (Value, *Object) {
			return scheduled(t, a[0].I(), a[1].R)
		}),
		"unconfigurableExecutorService(Ljava/util/concurrent/ExecutorService;)Ljava/util/concurrent/ExecutorService;", nonNull(func(t *Thread, a []Value) (Value, *Object) {
			return a[0], nil
		}),
		"unconfigurableScheduledExecutorService(Ljava/util/concurrent/ScheduledExecutorService;)Ljava/util/concurrent/ScheduledExecutorService;", nonNull(func(t *Thread, a []Value) (Value, *Object) {
			return a[0], nil
		}),
		"defaultThreadFactory()"+tf, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(t.vm.defaultFactory(false, "")), nil }),
		"privilegedThreadFactory()"+tf, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(t.vm.defaultFactory(false, "")), nil }),
		"callable("+run+obj+")"+call, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			return Ref(t.vm.newGo("java/util/concurrent/Executors$RunnableAdapter", [2]*Object{a[0].R, a[1].R})), nil
		}),
		"callable("+run+")"+call, nonNull(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.newGo("java/util/concurrent/Executors$RunnableAdapter", [2]*Object{a[0].R, nil})), nil
		}),
		"privilegedCallable("+call+")"+call, nonNull(func(t *Thread, a []Value) (Value, *Object) { return a[0], nil }),
		"privilegedCallableUsingCurrentClassLoader("+call+")"+call, nonNull(func(t *Thread, a []Value) (Value, *Object) {
			return a[0], nil
		}),
	)
	defGoClass("java/util/concurrent/Executors$RunnableAdapter", "", []string{"java/util/concurrent/Callable"},
		"call()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			ra := a[0].R.native.([2]*Object)
			if _, exc := t.vcall(ra[0], "run", "()V"); exc != nil {
				return void, exc
			}
			return Ref(ra[1]), nil
		}),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := t.toStringObj(a[0].R.native.([2]*Object)[0])
			if exc != nil {
				return void, exc
			}
			return t.str(identityString(a[0].R) + "[Wrapped task = " + GoString(s) + "]"), nil
		}),
	)

	// CompletableFuture.
	defGoClass("java/util/concurrent/CompletableFuture$AsyncPool", "", []string{"java/util/concurrent/Executor"},
		"execute("+run+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			p := a[0].R.native.(*asyncPool)
			name := "ForkJoinPool.commonPool-worker-" + strconv.FormatInt(p.n.Add(1), 10)
			task := a[1].R
			return void, t.spawn(name, true, func(t *Thread) *Object {
				_, exc := t.vcall(task, "run", "()V")
				return exc
			})
		}),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.str("java.util.concurrent.ForkJoinPool@" + strconv.FormatInt(int64(uint32(a[0].R.IdentityHash())), 16)), nil
		}),
	)
	defGoClass("java/util/concurrent/CompletableFuture$Delayed", "", []string{"java/util/concurrent/Executor"},
		"execute("+run+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			d := a[0].R.native.(*delayedExec)
			task := a[1].R
			return void, t.spawn("CompletableFutureDelayScheduler", true, func(t *Thread) *Object {
				if t.block(nil, d.ns, false) == stopped {
					return nil
				}
				_, exc := t.vcall(d.exec, "execute", "("+run+")V", Ref(task))
				return exc
			})
		}),
	)
	c := func(a []Value) *cfut { return cfOfObj(a[0].R) }
	execArg := func(t *Thread, e *Object) (*Object, *Object) {
		if e == nil {
			return nil, t.npe("")
		}
		return e, nil
	}
	call1 := func(t *Thread, f *Object, iface string, args ...Value) (Value, *Object) {
		switch iface {
		case "Function":
			return t.vcall(f, "apply", "("+obj+")"+obj, args...)
		case "BiFunction":
			return t.vcall(f, "apply", "("+obj+obj+")"+obj, args...)
		case "Consumer":
			_, exc := t.vcall(f, "accept", "("+obj+")V", args...)
			return void, exc
		case "BiConsumer":
			_, exc := t.vcall(f, "accept", "("+obj+obj+")V", args...)
			return void, exc
		case "Runnable":
			_, exc := t.vcall(f, "run", "()V")
			return void, exc
		}
		panic(iface)
	}
	// uni is thenApply, thenAccept and thenRun, in their three forms.
	uni := func(name, iface string) []any {
		desc := "(Ljava/util/function/" + iface + ";"
		if iface == "Runnable" {
			desc = "(" + run
		}
		body := func(f *Object) func(t *Thread, val, exc *Object, d *cfut) {
			return func(t *Thread, val, exc *Object, d *cfut) {
				if exc != nil {
					t.relay(d, nil, exc)
					return
				}
				v, e := call1(t, f, iface, Ref(val))
				t.settle(d, v, e)
			}
		}
		return []any{
			name + desc + ")" + cf, nat(func(t *Thread, a []Value) (Value, *Object) {
				if a[1].R == nil {
					return void, t.npe("")
				}
				return t.then(c(a), false, nil, body(a[1].R))
			}),
			name + "Async" + desc + ")" + cf, nat(func(t *Thread, a []Value) (Value, *Object) {
				if a[1].R == nil {
					return void, t.npe("")
				}
				return t.then(c(a), true, nil, body(a[1].R))
			}),
			name + "Async" + desc + exe + ")" + cf, nat(func(t *Thread, a []Value) (Value, *Object) {
				e, exc := execArg(t, a[2].R)
				if exc != nil || a[1].R == nil {
					return void, orNPE(t, exc)
				}
				return t.then(c(a), true, e, body(a[1].R))
			}),
		}
	}
	// variants registers a method's three forms: body gets the function
	// and the receiver's result.
	variants := func(name, desc string, body func(t *Thread, a []Value) (func(t *Thread, val, exc *Object, d *cfut), *Object)) []any {
		mk := func(async, withExec bool) Native {
			return nat(func(t *Thread, a []Value) (Value, *Object) {
				var e *Object
				if withExec {
					var exc *Object
					if e, exc = execArg(t, a[len(a)-1].R); exc != nil {
						return void, exc
					}
				}
				b, exc := body(t, a)
				if exc != nil {
					return void, exc
				}
				return t.then(c(a), async, e, b)
			})
		}
		return []any{
			name + "(" + desc + ")" + cf, mk(false, false),
			name + "Async(" + desc + ")" + cf, mk(true, false),
			name + "Async(" + desc + exe + ")" + cf, mk(true, true),
		}
	}
	// binary is the methods on two stages: when picks the stages' result.
	binary := func(name, iface string, either bool) []any {
		desc := cs + "Ljava/util/function/" + iface + ";"
		if iface == "Runnable" {
			desc = cs + run
		}
		return variants(name, desc, func(t *Thread, a []Value) (func(t *Thread, val, exc *Object, d *cfut), *Object) {
			other, exc := t.stageCF(a[1].R)
			if exc != nil {
				return nil, exc
			}
			f := a[2].R
			if f == nil {
				return nil, t.npe("")
			}
			self := c(a)
			return func(t *Thread, val, exc *Object, d *cfut) {
				fire := func(t *Thread, x, y *cfut) {
					xv, xe := x.result()
					var yv, ye *Object
					if y != nil {
						yv, ye = y.result()
					}
					if xe != nil || ye != nil {
						t.relay(d, nil, cmp.Or(xe, ye))
						return
					}
					var v Value
					var e *Object
					switch iface {
					case "BiFunction", "BiConsumer":
						v, e = call1(t, f, iface, Ref(xv), Ref(yv))
					default:
						v, e = call1(t, f, iface, Ref(xv))
					}
					t.settle(d, v, e)
				}
				if either {
					t.either(self, other, func(t *Thread, g *cfut) { fire(t, g, nil) })
				} else {
					t.both(self, other, func(t *Thread) { fire(t, self, other) })
				}
			}, nil
		})
	}
	cfNatives := []any{
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { t.cfOf(a[0].R); return void, nil }),
		"isDone()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			f := c(a)
			f.mu.Lock()
			defer f.mu.Unlock()
			return Bool(f.done), nil
		}),
		"get()" + obj, nat(func(t *Thread, a []Value) (Value, *Object) { return t.joinCF(c(a), true, -1) }),
		"get(J" + unit + ")" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.joinCF(c(a), true, max(timeoutNanos(a[1].J(), a[2].R), 1))
		}),
		"join()" + obj, nat(func(t *Thread, a []Value) (Value, *Object) { return t.joinCF(c(a), false, -1) }),
		"getNow(" + obj + ")" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			f := c(a)
			f.mu.Lock()
			done := f.done
			f.mu.Unlock()
			if !done {
				return a[1], nil
			}
			return t.joinCF(f, false, 0)
		}),
		"resultNow()" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			f := c(a)
			f.mu.Lock()
			defer f.mu.Unlock()
			switch {
			case !f.done:
				return void, t.throwNew("java/lang/IllegalStateException", "Task has not completed")
			case f.exc == nil:
				return Ref(f.val), nil
			case f.exc.class.isSubclassOfName("java/util/concurrent/CancellationException"):
				return void, t.throwNew("java/lang/IllegalStateException", "Task was cancelled")
			}
			return void, t.throwNew("java/lang/IllegalStateException", "Task completed with exception")
		}),
		"exceptionNow()Ljava/lang/Throwable;", nat(func(t *Thread, a []Value) (Value, *Object) {
			f := c(a)
			f.mu.Lock()
			x, done := f.exc, f.done
			f.mu.Unlock()
			switch {
			case !done:
				return void, t.throwNew("java/lang/IllegalStateException", "Task has not completed")
			case x == nil:
				return void, t.throwNew("java/lang/IllegalStateException", "Task completed with a result")
			case x.class.isSubclassOfName("java/util/concurrent/CancellationException"):
				return void, t.throwNew("java/lang/IllegalStateException", "Task was cancelled")
			}
			if x.class.isSubclassOfName("java/util/concurrent/CompletionException") {
				if cause := t.cause(x); cause != nil {
					x = cause
				}
			}
			return Ref(x), nil
		}),
		"complete(" + obj + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Bool(t.complete(c(a), a[1].R, nil, false)), nil
		}),
		"completeExceptionally(Ljava/lang/Throwable;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return Bool(t.complete(c(a), nil, a[1].R, false)), nil
		}),
		"toCompletableFuture()" + cf, nat(func(t *Thread, a []Value) (Value, *Object) { return a[0], nil }),
		"allOf([" + cf + ")" + cf, nat(func(t *Thread, a []Value) (Value, *Object) {
			fs, exc := cfArray(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			d := t.newCF()
			var left atomic.Int64
			left.Store(int64(len(fs)))
			fire := func(t *Thread) {
				if left.Add(-1) != 0 {
					return
				}
				for _, f := range fs {
					if _, x := f.result(); x != nil {
						t.relay(d, nil, x)
						return
					}
				}
				t.complete(d, nil, nil, false)
			}
			if len(fs) == 0 {
				left.Store(1)
				fire(t)
			}
			for _, f := range fs {
				t.whenDone(f, fire)
			}
			return Ref(d.self), nil
		}),
		"anyOf([" + cf + ")" + cf, nat(func(t *Thread, a []Value) (Value, *Object) {
			fs, exc := cfArray(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			d := t.newCF()
			for _, f := range fs {
				f := f
				t.whenDone(f, func(t *Thread) {
					v, x := f.result()
					t.relay(d, v, x)
				})
			}
			return Ref(d.self), nil
		}),
		"cancel(Z)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			f := c(a)
			done := t.complete(f, nil, t.throwNew("java/util/concurrent/CancellationException", ""), false)
			_, x := f.result()
			return Bool(done || x != nil && x.class.isSubclassOfName("java/util/concurrent/CancellationException")), nil
		}),
		"isCancelled()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, x := c(a).result()
			return Bool(x != nil && x.class.isSubclassOfName("java/util/concurrent/CancellationException")), nil
		}),
		"isCompletedExceptionally()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, x := c(a).result()
			return Bool(x != nil), nil
		}),
		"obtrudeValue(" + obj + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			t.complete(c(a), a[1].R, nil, true)
			return void, nil
		}),
		"obtrudeException(Ljava/lang/Throwable;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			t.complete(c(a), nil, a[1].R, true)
			return void, nil
		}),
		"getNumberOfDependents()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			f := c(a)
			f.mu.Lock()
			defer f.mu.Unlock()
			return Int(int32(len(f.deps))), nil
		}),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			f := c(a)
			f.mu.Lock()
			done, x, n := f.done, f.exc, len(f.deps)
			f.mu.Unlock()
			s := identityString(a[0].R)
			switch {
			case !done && n == 0:
				s += "[Not completed]"
			case !done:
				s += "[Not completed, " + strconv.Itoa(n) + " dependents]"
			case x != nil:
				xs, exc := t.toStringObj(x)
				if exc != nil {
					return void, exc
				}
				s += "[Completed exceptionally: " + GoString(xs) + "]"
			default:
				s += "[Completed normally]"
			}
			return t.str(s), nil
		}),
		"newIncompleteFuture()" + cf, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(t.newCF().self), nil }),
		"defaultExecutor()" + exe, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(t.vm.asyncExecutor()), nil }),
		"copy()" + cf, nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.then(c(a), false, nil, func(t *Thread, val, exc *Object, d *cfut) { t.relay(d, val, exc) })
		}),
		"minimalCompletionStage()" + cs, nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.then(c(a), false, nil, func(t *Thread, val, exc *Object, d *cfut) { t.relay(d, val, exc) })
		}),
		"completeAsync(Ljava/util/function/Supplier;" + exe + ")" + cf, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || a[2].R == nil {
				return void, t.npe("")
			}
			return a[0], t.supplyAsync(c(a), a[1].R, a[2].R, true)
		}),
		"completeAsync(Ljava/util/function/Supplier;)" + cf, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return a[0], t.supplyAsync(c(a), a[1].R, t.vm.asyncExecutor(), true)
		}),
		"orTimeout(J" + unit + ")" + cf, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[2].R == nil {
				return void, t.npe("")
			}
			t.timeout(c(a), timeoutNanos(a[1].J(), a[2].R), func(t *Thread) (*Object, *Object) {
				return nil, t.throwNew("java/util/concurrent/TimeoutException", "")
			})
			return a[0], nil
		}),
		"completeOnTimeout(" + obj + "J" + unit + ")" + cf, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[3].R == nil {
				return void, t.npe("")
			}
			v := a[1].R
			t.timeout(c(a), timeoutNanos(a[2].J(), a[3].R), func(t *Thread) (*Object, *Object) { return v, nil })
			return a[0], nil
		}),
		"delayedExecutor(J" + unit + exe + ")" + exe, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || a[2].R == nil {
				return void, t.npe("")
			}
			return Ref(t.vm.newGo("java/util/concurrent/CompletableFuture$Delayed", &delayedExec{timeoutNanos(a[0].J(), a[1].R), a[2].R})), nil
		}),
		"delayedExecutor(J" + unit + ")" + exe, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return Ref(t.vm.newGo("java/util/concurrent/CompletableFuture$Delayed", &delayedExec{timeoutNanos(a[0].J(), a[1].R), t.vm.asyncExecutor()})), nil
		}),
		"completedFuture(" + obj + ")" + cf, nat(func(t *Thread, a []Value) (Value, *Object) {
			d := t.newCF()
			t.complete(d, a[0].R, nil, false)
			return Ref(d.self), nil
		}),
		"completedStage(" + obj + ")" + cs, nat(func(t *Thread, a []Value) (Value, *Object) {
			d := t.newCF()
			t.complete(d, a[0].R, nil, false)
			return Ref(d.self), nil
		}),
		"failedFuture(Ljava/lang/Throwable;)" + cf, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			d := t.newCF()
			t.complete(d, nil, a[0].R, false)
			return Ref(d.self), nil
		}),
		"failedStage(Ljava/lang/Throwable;)" + cs, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			d := t.newCF()
			t.complete(d, nil, a[0].R, false)
			return Ref(d.self), nil
		}),
		"supplyAsync(Ljava/util/function/Supplier;)" + cf, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			d := t.newCF()
			return Ref(d.self), t.supplyAsync(d, a[0].R, t.vm.asyncExecutor(), true)
		}),
		"supplyAsync(Ljava/util/function/Supplier;" + exe + ")" + cf, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil || a[1].R == nil {
				return void, t.npe("")
			}
			d := t.newCF()
			return Ref(d.self), t.supplyAsync(d, a[0].R, a[1].R, true)
		}),
		"runAsync(" + run + ")" + cf, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			d := t.newCF()
			return Ref(d.self), t.supplyAsync(d, a[0].R, t.vm.asyncExecutor(), false)
		}),
		"runAsync(" + run + exe + ")" + cf, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil || a[1].R == nil {
				return void, t.npe("")
			}
			d := t.newCF()
			return Ref(d.self), t.supplyAsync(d, a[0].R, a[1].R, false)
		}),
	}
	all := cfNatives
	all = append(all, uni("thenApply", "Function")...)
	all = append(all, uni("thenAccept", "Consumer")...)
	all = append(all, uni("thenRun", "Runnable")...)
	all = append(all, binary("thenCombine", "BiFunction", false)...)
	all = append(all, binary("thenAcceptBoth", "BiConsumer", false)...)
	all = append(all, binary("runAfterBoth", "Runnable", false)...)
	all = append(all, binary("applyToEither", "Function", true)...)
	all = append(all, binary("acceptEither", "Consumer", true)...)
	all = append(all, binary("runAfterEither", "Runnable", true)...)
	fnArg := func(f func(t *Thread, f *Object) func(t *Thread, val, exc *Object, d *cfut)) func(t *Thread, a []Value) (func(t *Thread, val, exc *Object, d *cfut), *Object) {
		return func(t *Thread, a []Value) (func(t *Thread, val, exc *Object, d *cfut), *Object) {
			if a[1].R == nil {
				return nil, t.npe("")
			}
			return f(t, a[1].R), nil
		}
	}
	composeWith := func(t *Thread, g Value, exc *Object, d *cfut) {
		if exc == nil && g.R == nil {
			exc = t.npe("")
		}
		if exc != nil {
			t.relay(d, nil, exc)
			return
		}
		gf, exc := t.stageCF(g.R)
		if exc != nil {
			t.relay(d, nil, exc)
			return
		}
		t.whenDone(gf, func(t *Thread) {
			v, x := gf.result()
			t.relay(d, v, x)
		})
	}
	all = append(all, variants("thenCompose", "Ljava/util/function/Function;", fnArg(func(t *Thread, f *Object) func(t *Thread, val, exc *Object, d *cfut) {
		return func(t *Thread, val, exc *Object, d *cfut) {
			if exc != nil {
				t.relay(d, nil, exc)
				return
			}
			g, e := call1(t, f, "Function", Ref(val))
			composeWith(t, g, e, d)
		}
	}))...)
	all = append(all, variants("whenComplete", "Ljava/util/function/BiConsumer;", fnArg(func(t *Thread, f *Object) func(t *Thread, val, exc *Object, d *cfut) {
		return func(t *Thread, val, exc *Object, d *cfut) {
			_, e := call1(t, f, "BiConsumer", Ref(val), Ref(exc))
			if exc == nil && e != nil {
				t.relay(d, nil, e)
				return
			}
			t.relay(d, val, exc)
		}
	}))...)
	all = append(all, variants("handle", "Ljava/util/function/BiFunction;", fnArg(func(t *Thread, f *Object) func(t *Thread, val, exc *Object, d *cfut) {
		return func(t *Thread, val, exc *Object, d *cfut) {
			v, e := call1(t, f, "BiFunction", Ref(val), Ref(exc))
			t.settle(d, v, e)
		}
	}))...)
	all = append(all, variants("exceptionally", "Ljava/util/function/Function;", fnArg(func(t *Thread, f *Object) func(t *Thread, val, exc *Object, d *cfut) {
		return func(t *Thread, val, exc *Object, d *cfut) {
			if exc == nil {
				t.relay(d, val, nil)
				return
			}
			v, e := call1(t, f, "Function", Ref(exc))
			t.settle(d, v, e)
		}
	}))...)
	all = append(all, variants("exceptionallyCompose", "Ljava/util/function/Function;", fnArg(func(t *Thread, f *Object) func(t *Thread, val, exc *Object, d *cfut) {
		return func(t *Thread, val, exc *Object, d *cfut) {
			if exc == nil {
				t.relay(d, val, nil)
				return
			}
			g, e := call1(t, f, "Function", Ref(exc))
			composeWith(t, g, e, d)
		}
	}))...)
	reg("java/util/concurrent/CompletableFuture", all...)

	// Concurrent collections: the ArrayDeque, ArrayList and HashMap
	// algorithms, holding the collection's monitor.
	copyNatives("java/util/ArrayDeque", "java/util/concurrent/ConcurrentLinkedQueue", syncAll)
	copyNatives("java/util/ArrayDeque", "java/util/concurrent/LinkedBlockingQueue", syncAll)
	copyNatives("java/util/ArrayList", "java/util/concurrent/CopyOnWriteArrayList", syncAll)
	snapshotIter := func(t *Thread, a []Value) (Value, *Object) {
		m := a[0].R.monitor()
		m.enter(t)
		xs := slices.Clone(a[0].R.native.(*arrayList).a)
		m.exit(t)
		return t.vcall(t.newFixedList(xs, true), "iterator", "()Ljava/util/Iterator;")
	}
	for _, q := range []string{"java/util/concurrent/ConcurrentLinkedQueue", "java/util/concurrent/LinkedBlockingQueue"} {
		reg(q,
			"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { a[0].R.native = &arrayList{}; return void, nil }),
			"iterator()Ljava/util/Iterator;", nat(snapshotIter),
		)
	}
	capacity := func(o *Object) int {
		if n, ok := lbqCapacity.Load(o); ok {
			return n.(int)
		}
		return maxInt
	}
	offer := func(t *Thread, o, x *Object, ns int64) (bool, *Object) {
		if x == nil {
			return false, t.npe("")
		}
		m := o.monitor()
		m.enter(t)
		defer m.exit(t)
		var deadline time.Time
		if ns > 0 {
			deadline = time.Now().Add(time.Duration(ns))
		}
		for {
			l := o.native.(*arrayList)
			if len(l.a) < capacity(o) {
				l.a = append(l.a, x)
				t.notify(o, true)
				return true, nil
			}
			ms := int64(0)
			if ns >= 0 {
				left := time.Until(deadline)
				if ns == 0 || left <= 0 {
					return false, nil
				}
				ms = max(int64(left/time.Millisecond), 1)
			}
			if exc := t.wait(o, ms); exc != nil {
				return false, exc
			}
		}
	}
	reg("java/util/concurrent/LinkedBlockingQueue",
		"<init>(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].I() <= 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "")
			}
			a[0].R.native = &arrayList{}
			lbqCapacity.Store(a[0].R, int(a[1].I()))
			return void, nil
		}),
		"remainingCapacity()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			m := a[0].R.monitor()
			m.enter(t)
			defer m.exit(t)
			return Int(int32(capacity(a[0].R) - len(a[0].R.native.(*arrayList).a))), nil
		}),
		"put("+obj+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, exc := offer(t, a[0].R, a[1].R, -1)
			return void, exc
		}),
		"offer("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			ok, exc := offer(t, a[0].R, a[1].R, 0)
			return Bool(ok), exc
		}),
		"add("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			ok, exc := offer(t, a[0].R, a[1].R, 0)
			if exc == nil && !ok {
				exc = t.throwNew("java/lang/IllegalStateException", "Queue full")
			}
			return Bool(ok), exc
		}),
		"offer("+obj+"J"+unit+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			ok, exc := offer(t, a[0].R, a[1].R, max(timeoutNanos(a[2].J(), a[3].R), 0))
			return Bool(ok), exc
		}),
		"take()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) { return t.takeWait(a[0].R, -1) }),
		"poll(J"+unit+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.takeWait(a[0].R, max(timeoutNanos(a[1].J(), a[2].R), 0))
		}),
		"drainTo("+coll+")I", nat(func(t *Thread, a []Value) (Value, *Object) { return drainTo(t, a[0].R, a[1].R, maxInt) }),
		"drainTo("+coll+"I)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			return drainTo(t, a[0].R, a[1].R, int(a[2].I()))
		}),
	)
	for _, cl := range []string{"java/util/concurrent/ConcurrentLinkedQueue", "java/util/concurrent/LinkedBlockingQueue", "java/util/concurrent/CopyOnWriteArrayList"} {
		for _, k := range []string{"toString()Ljava/lang/String;", "containsAll(" + coll + ")Z"} {
			if n := natives["java/util/AbstractCollection."+k]; n != nil {
				natives[cl+"."+k] = syncWrap(n)
			}
		}
	}
	reg("java/util/concurrent/ExecutorService", "close()V", nat(func(t *Thread, a []Value) (Value, *Object) {
		v, exc := t.vcall(a[0].R, "isTerminated", "()Z")
		if exc != nil || v.Z() {
			return void, exc
		}
		if _, exc := t.vcall(a[0].R, "shutdown", "()V"); exc != nil {
			return void, exc
		}
		units, exc := t.enumConstants(t.vm.mustLoad("java/util/concurrent/TimeUnit"))
		if exc != nil {
			return void, exc
		}
		for {
			v, exc := t.vcall(a[0].R, "awaitTermination", "(J"+unit+")Z", Long(1<<62), Ref(units[0]))
			if exc != nil || v.Z() {
				return void, exc
			}
		}
	}))
	reg("java/util/concurrent/CopyOnWriteArrayList",
		"<init>("+"[Ljava/lang/Object;"+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			a[0].R.native = &arrayList{a: slices.Clone(a[1].R.native.([]*Object))}
			return void, nil
		}),
		"iterator()Ljava/util/Iterator;", nat(snapshotIter),
		"listIterator()Ljava/util/ListIterator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			m := a[0].R.monitor()
			m.enter(t)
			xs := slices.Clone(a[0].R.native.(*arrayList).a)
			m.exit(t)
			return t.vcall(t.newFixedList(xs, true), "listIterator", "()Ljava/util/ListIterator;")
		}),
		"addIfAbsent("+obj+")Z", syncWrap(nat(func(t *Thread, a []Value) (Value, *Object) {
			l := a[0].R.native.(*arrayList)
			for _, x := range l.a {
				if eq, exc := t.keyEq(a[1].R, x); exc != nil || eq {
					return Bool(false), exc
				}
			}
			l.a = append(l.a, a[1].R)
			return Bool(true), nil
		})),
		"addAllAbsent("+coll+")I", syncWrap(nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := t.elems(a[1].R)
			if exc != nil {
				return void, exc
			}
			l := a[0].R.native.(*arrayList)
			n := 0
		next:
			for _, x := range xs {
				for _, y := range l.a {
					if eq, exc := t.keyEq(x, y); exc != nil {
						return void, exc
					} else if eq {
						continue next
					}
				}
				l.a = append(l.a, x)
				n++
			}
			return Int(int32(n)), nil
		})),
	)
}

// lbqCapacity holds the capacities of bounded LinkedBlockingQueues.
var lbqCapacity sync.Map

func drainTo(t *Thread, q, c *Object, n int) (Value, *Object) {
	if c == nil {
		return void, t.npe("")
	}
	if c == q {
		return void, t.throwNew("java/lang/IllegalArgumentException", "")
	}
	m := q.monitor()
	m.enter(t)
	l := q.native.(*arrayList)
	n = min(n, len(l.a))
	xs := slices.Clone(l.a[:n])
	l.a = slices.Delete(l.a, 0, n)
	t.notify(q, true)
	m.exit(t)
	for _, x := range xs {
		if _, exc := t.vcall(c, "add", "(Ljava/lang/Object;)Z", Ref(x)); exc != nil {
			return void, exc
		}
	}
	return Int(int32(len(xs))), nil
}

// delayedExec is the payload of a CompletableFuture.delayedExecutor.
type delayedExec struct {
	ns   int64
	exec *Object
}

func cfOfObj(o *Object) *cfut {
	f, _ := o.native.(*cfut)
	if f == nil {
		f = (&Thread{}).cfOf(o)
	}
	return f
}

func orNPE(t *Thread, exc *Object) *Object {
	if exc != nil {
		return exc
	}
	return t.npe("")
}

func cfArray(t *Thread, arr *Object) ([]*cfut, *Object) {
	if arr == nil {
		return nil, t.npe("")
	}
	xs := arr.native.([]*Object)
	fs := make([]*cfut, len(xs))
	for i, x := range xs {
		if x == nil {
			return nil, t.npe("")
		}
		fs[i] = t.cfOf(x)
	}
	return fs, nil
}

// supplyAsync runs a Supplier, or a Runnable if !supplier, on exec and
// completes d with its result.
func (t *Thread) supplyAsync(d *cfut, f, exec *Object, supplier bool) *Object {
	task := t.vm.newRunnable(func(t *Thread) *Object {
		var v Value
		var exc *Object
		if supplier {
			v, exc = t.vcall(f, "get", "()Ljava/lang/Object;")
		} else {
			_, exc = t.vcall(f, "run", "()V")
		}
		t.settle(d, v, exc)
		return nil
	})
	_, exc := t.vcall(exec, "execute", "(Ljava/lang/Runnable;)V", Ref(task))
	return exc
}
