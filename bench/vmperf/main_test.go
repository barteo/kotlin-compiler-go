package main

import (
	"math"
	"testing"
	"time"
)

func TestParseWork(t *testing.T) {
	if got := parseWork([]byte("warning\nbench-ns 1234\n")); got != 1234 {
		t.Errorf("got %v", got)
	}
	if got := parseWork([]byte("bench-ns x\n")); got != 0 {
		t.Errorf("got %v", got)
	}
}

func TestMedian(t *testing.T) {
	if got := median([]time.Duration{5, 1, 3}); got != 3 {
		t.Errorf("odd: got %v", got)
	}
	if got := median([]int64{4, 1, 3, 2}); got != 2 {
		t.Errorf("even: got %v", got)
	}
	if got := median[int64](nil); got != 0 {
		t.Errorf("empty: got %v", got)
	}
}

func TestGeomean(t *testing.T) {
	if got := geomean([]float64{1, 4}); math.Abs(got-2) > 1e-9 {
		t.Errorf("got %v", got)
	}
	if got := geomean(nil); got != 0 {
		t.Errorf("empty: got %v", got)
	}
}

func TestFacade(t *testing.T) {
	if got := facade("nbody"); got != "NbodyKt" {
		t.Errorf("got %s", got)
	}
}
