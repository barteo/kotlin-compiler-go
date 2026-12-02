//go:build kc_opstats

package vm

import (
	"fmt"
	"os"
	"sort"
	"sync"
)

// With the kc_opstats build tag, the interpreter counts each executed
// instruction together with the one or two that follow it in the code,
// and prints the most common sequences to stderr at exit: what to fuse
// into superinstructions.
const opStats = true

var opCounts = struct {
	sync.Mutex
	pairs, triples map[[3]byte]int
}{pairs: map[[3]byte]int{}, triples: map[[3]byte]int{}}

func countOp(code []instr, pc int) {
	opCounts.Lock()
	if pc+1 < len(code) {
		opCounts.pairs[[3]byte{code[pc].op, code[pc+1].op}]++
	}
	if pc+2 < len(code) {
		opCounts.triples[[3]byte{code[pc].op, code[pc+1].op, code[pc+2].op}]++
	}
	opCounts.Unlock()
}

func printOpStats() {
	opCounts.Lock()
	defer opCounts.Unlock()
	for _, m := range []map[[3]byte]int{opCounts.pairs, opCounts.triples} {
		keys := make([][3]byte, 0, len(m))
		total := 0
		for k, n := range m {
			keys = append(keys, k)
			total += n
		}
		sort.Slice(keys, func(i, j int) bool { return m[keys[i]] > m[keys[j]] })
		for i, k := range keys {
			if i == 25 {
				break
			}
			fmt.Fprintf(os.Stderr, "%6.2f%% %s %s %s\n", 100*float64(m[k])/float64(total), opName(k[0]), opName(k[1]), opName(k[2]))
		}
		fmt.Fprintln(os.Stderr)
	}
}

var opNames = map[byte]string{
	0x02: "iconst", 0x03: "iconst", 0x04: "iconst", 0x05: "iconst", 0x06: "iconst", 0x07: "iconst", 0x08: "iconst",
	0x10: "bipush", 0x11: "sipush", 0x12: "ldc", 0x15: "iload", 0x16: "lload", 0x17: "fload", 0x18: "dload", 0x19: "aload",
	0x2e: "iaload", 0x33: "baload", 0x36: "istore", 0x37: "lstore", 0x39: "dstore", 0x3a: "astore", 0x4f: "iastore", 0x54: "bastore",
	0x59: "dup", 0x60: "iadd", 0x61: "ladd", 0x63: "dadd", 0x64: "isub", 0x67: "dsub", 0x68: "imul", 0x69: "lmul", 0x6b: "dmul",
	0x6f: "ddiv", 0x70: "irem", 0x84: "iinc", 0x85: "i2l", 0x88: "l2i", 0x94: "lcmp", 0x97: "dcmpl", 0x98: "dcmpg",
	0x99: "ifeq", 0x9a: "ifne", 0x9b: "iflt", 0x9c: "ifge", 0x9d: "ifgt", 0x9e: "ifle",
	0x9f: "if_icmpeq", 0xa0: "if_icmpne", 0xa1: "if_icmplt", 0xa2: "if_icmpge", 0xa3: "if_icmpgt", 0xa4: "if_icmple",
	0xa7: "goto", 0xac: "ireturn", 0xad: "lreturn", 0xaf: "dreturn", 0xb0: "areturn", 0xb1: "return",
	0xb2: "getstatic", 0xb3: "putstatic", 0xb4: "getfield", 0xb5: "putfield", 0xb6: "invokevirtual", 0xb7: "invokespecial",
	0xb8: "invokestatic", 0xb9: "invokeinterface", 0xbb: "new", 0xc0: "checkcast", 0xc6: "ifnull", 0xc7: "ifnonnull",
}

func opName(op byte) string {
	if s, ok := opNames[op]; ok {
		return s
	}
	return fmt.Sprintf("%#x", op)
}
