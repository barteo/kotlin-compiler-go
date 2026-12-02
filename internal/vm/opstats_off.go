//go:build !kc_opstats

package vm

const opStats = false

func countOp([]instr, int) {}

func printOpStats() {}
