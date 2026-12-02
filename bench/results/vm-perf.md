# kc run against the JVM

`go run ./bench/vmperf` writes this report from the programs of `bench/vm`: the median of 9 runs of each. **Work** is the time the program measures around its own work with `System.nanoTime()`, so it leaves out compiling and starting the VM; **peak RSS** is the whole process's. `kc run` compiles in memory before it runs, so its peak RSS includes the compiler's.

- Date: 2026-12-02
- Machine: Intel(R) Xeon(R) Processor @ 2.30GHz, 4 CPUs, linux/amd64
- Go: go1.27.2
- Kotlin standard library: 2.4.21
- Java: openjdk version "21.0.13.1" 2026-11-17

| Program | kc run | java -Xint | java | kc / -Xint | kc / java | kc peak RSS | -Xint peak RSS |
|:---|---:|---:|---:|---:|---:|---:|---:|
| collections | 542 ms | 803 ms | 197 ms | 0.68× | 2.75× | 147 MB | 69 MB |
| coroutines | 2491 ms | 3161 ms | 211 ms | 0.79× | 11.78× | 68 MB | 46 MB |
| fib | 270 ms | 126 ms | 10 ms | 2.14× | 27.18× | 45 MB | 36 MB |
| jackson | 1604 ms | 2455 ms | 424 ms | 0.65× | 3.78× | 113 MB | 74 MB |
| nbody | 1080 ms | 859 ms | 36 ms | 1.26× | 29.88× | 59 MB | 38 MB |
| objects | 507 ms | 242 ms | 89 ms | 2.09× | 5.67× | 230 MB | 79 MB |
| sieve | 1783 ms | 733 ms | 65 ms | 2.43× | 27.50× | 66 MB | 50 MB |
| strings | 312 ms | 734 ms | 111 ms | 0.42× | 2.81× | 101 MB | 65 MB |
| **geometric mean** | | | | **1.09×** | **9.01×** | | |

## Startup: `testdata/run/hello.kt`, wall time

| Command | Wall | Peak RSS |
|:---|---:|---:|
| kc run -no-stdlib | 19 ms | 30 MB |
| kc run | 41 ms | 42 MB |
| java (kotlinc's jar) | 47 ms | 39 MB |
