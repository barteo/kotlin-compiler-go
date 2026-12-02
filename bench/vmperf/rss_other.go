//go:build !unix

package main

import "os"

// peakRSS is 0 where the OS doesn't report a process's peak memory.
func peakRSS(ps *os.ProcessState) int64 { return 0 }
