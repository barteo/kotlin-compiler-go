# kc run against the JVM

`go run ./bench/vmperf` writes this report from the programs of `bench/vm`: the median of 5 runs of each. **Work** is the time the program measures around its own work with `System.nanoTime()`, so it leaves out compiling and starting the VM; **peak RSS** is the whole process's. `kc run` compiles in memory before it runs, so its peak RSS includes the compiler's.

- Date: 2026-12-02
- Machine: Intel(R) Xeon(R) Processor @ 2.30GHz, 4 CPUs, linux/amd64
- Go: go1.27.2
- Kotlin standard library: 2.4.21
- Java: openjdk version "21.0.13.1" 2026-11-17

| Program | kc run | java -Xint | java | kc / -Xint | kc / java | kc peak RSS | -Xint peak RSS |
|:---|---:|---:|---:|---:|---:|---:|---:|
| collections | 614 ms | 805 ms | 182 ms | 0.76× | 3.36× | 145 MB | 69 MB |
| coroutines | 2451 ms | 2990 ms | 214 ms | 0.82× | 11.45× | 70 MB | 46 MB |
| fib | 313 ms | 120 ms | 11 ms | 2.61× | 27.72× | 45 MB | 36 MB |
| jackson | 1778 ms | 2407 ms | 417 ms | 0.74× | 4.26× | 111 MB | 72 MB |
| nbody | 2654 ms | 816 ms | 32 ms | 3.25× | 83.20× | 60 MB | 38 MB |
| objects | 632 ms | 232 ms | 93 ms | 2.73× | 6.83× | 230 MB | 78 MB |
| sieve | 2348 ms | 760 ms | 68 ms | 3.09× | 34.36× | 67 MB | 50 MB |
| strings | 340 ms | 789 ms | 103 ms | 0.43× | 3.30× | 100 MB | 65 MB |
| **geometric mean** | | | | **1.39×** | **11.44×** | | |

## Startup: `testdata/run/hello.kt`, wall time

| Command | Wall | Peak RSS |
|:---|---:|---:|
| kc run -no-stdlib | 21 ms | 30 MB |
| kc run | 37 ms | 42 MB |
| java (kotlinc's jar) | 40 ms | 39 MB |
