# kc run and kc's interpreter

`kc run file.kt [-- args]` compiles a program in memory and runs it in kc's own JVM bytecode interpreter, inside the kc process, with no JVM and no JDK. Jars on `-cp` are interpreted too.

## Pieces

- `internal/vm`: the interpreter. Natives, the Go implementations of the runtime library's methods, live in `natives_*.go` and are registered with `reg(class, "name+desc", ...)`.
- `internal/krt`: kc's runtime library, which stands in for the JDK both to compile against (`kc -runtime`, `kc run`) and to run.
  - `classes.txt` lists its classes.
  - `go run ./tools/krtgen` writes their API, without bodies, as Java declarations under `java/` and `javax/`. It needs a local JDK 21.
  - `go run ./tools/krtarchive` builds class files of those declarations into `classes.bin`, which kc embeds. It needs no JDK, and `TestArchive` fails if `classes.bin` is out of date.
  - `go generate ./internal/krt` runs both.
- `cmd/kc/run.go`: the `kc run` command.
  - `-time` prints each phase's time: the compile's phases, then `vm` (starting the VM) and `run` (the program).
  - `-cpuprofile file` writes a CPU profile of the compile and the run.
  - `-vm-trace-missing` lists the classes and natives the program used that the runtime library lacks.

## Finding what's missing

- `go run ./tools/krtscan jars...` reads every class in the jars and lists the JDK classes, members and natives they refer to that the runtime library lacks, ranked by how many classes refer to each. `kc run -vm-trace-missing` finds only what one run reached before its first failure.
- `bench/interp-jars.sh` fetches the jars `TestInterpJars` uses from Maven Central, pinned and checked, and prints the directory to set `KC_TEST_JARS` to. `bench/interp-jars.sh scan` writes `bench/results/krt-gaps.md` from them.
- `KC_NATIVES=1 go test -run TestNativeCoverage ./internal/vm` lists the declared natives the VM doesn't implement.

## Adding an API

1. Add the class to `internal/krt/classes.txt` and run `go generate ./internal/krt`.
2. Implement its methods in a `internal/vm/natives_<area>.go` file with `reg`.
3. Cover it with a `testdata/run` program (with its `.out` from the JVM and its `psi/testdata/corpus.sum` line) or a `testdata/interp_jars` program.

## Tests

- `TestInterp` (`internal/driver`) runs the `testdata/run` programs in the VM. `testdata/interp_skip.txt` lists the programs it can't run yet, each with the missing API.
- `TestInterpJars` runs `testdata/interp_jars` programs against the jars their `// JARS:` line names, found in `KC_TEST_JARS` or beside the standard library.
- `bench/conformance -vm` runs Kotlin's box tests in the VM (`bench/results/box-vm.md`).

## Performance

Measured on 4 CPUs, as the median of 10 runs, with the standard library of Kotlin 2.4.21.

| | Wall time |
|---|---:|
| `kc run hello.kt`, without the standard library | 24 ms |
| `kc run hello.kt`, with the standard library | 46 ms |

kc used to build the runtime library's class files from its Java declarations each time it started, which took about 160 ms. It now reads them prebuilt from `classes.bin`. With the standard library, most of what remains is loading its classes for the compile, about 35 ms. Starting the VM and running hello take under 1 ms.

Throughput, against HotSpot 21 interpreting (`-Xint`):

| Benchmark | kc run | `java -Xint` |
|---|---:|---:|
| fib(30) | 237 ms | 81 ms |
| 1M-element IntArray loop ×20 | 1422 ms | 578 ms |
| 200k HashMap put and get | 440 ms | 452 ms |
