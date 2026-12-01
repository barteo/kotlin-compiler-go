package vm

import (
	"sync"
	"sync/atomic"
	"time"
)

// Stats are the counters a VM built with the vmstats build tag keeps,
// for benchmarks: without the tag statsOn is false, the counting code
// compiles away and Stats returns zeros.
type Stats struct {
	Ops           uint64        // bytecode instructions executed, on all threads
	Calls         uint64        // methods invoked: interpreted and native
	NativeCalls   uint64        // natives invoked
	Classes       int64         // classes defined
	ClassTime     time.Duration // time defining classes, outermost loads only
	Decoded       int64         // methods whose code was decoded
	DecodeTime    time.Duration // time decoding code and finding natives
	StatsCompiled bool          // whether kc was built with -tags vmstats
}

// vmStats is the VM's share of Stats; threads keep their own counts.
type vmStats struct {
	mu        sync.Mutex
	threads   []*Thread
	classes   atomic.Int64
	classNS   atomic.Int64
	loadDepth atomic.Int32
	decoded   atomic.Int64
	decodeNS  atomic.Int64
}

// Stats returns the VM's counters. Call it once the run has ended.
func (vm *VM) Stats() Stats {
	s := Stats{StatsCompiled: statsOn}
	if !statsOn {
		return s
	}
	vm.stats.mu.Lock()
	for _, t := range vm.stats.threads {
		s.Ops += t.ops
		s.Calls += t.calls
		s.NativeCalls += t.ncalls
	}
	vm.stats.mu.Unlock()
	s.Classes = vm.stats.classes.Load()
	s.ClassTime = time.Duration(vm.stats.classNS.Load())
	s.Decoded = vm.stats.decoded.Load()
	s.DecodeTime = time.Duration(vm.stats.decodeNS.Load())
	return s
}

func (vm *VM) statsThread(t *Thread) {
	vm.stats.mu.Lock()
	vm.stats.threads = append(vm.stats.threads, t)
	vm.stats.mu.Unlock()
}
