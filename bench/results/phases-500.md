# Where kotlinc's time goes: 500 files

- openjdk version "21.0.13.1" 2026-11-17, info: kotlinc-jvm 2.5.0 (JRE 21.0.13.1+2-1-24.04.1-Ubuntu)
- kotlinc warm, profiled: 55540 ms; with `-Xbackend-threads=0`: 39765 ms (profiling slows kotlinc down;
  bench/run.sh measures it without, and the phase times below include it)
- kc -j 1: parse 366.7 ms | index 13.9 ms | check 3,178.1 ms | prefetch 21.9 ms | load 51.6 ms | kmeta 12.9 ms | inline 0.6 ms | codegen 1,411.3 ms | create 13.6 ms | write 1,802.5 ms | meta 218.0 ms
- kc -j 4: parse 277.5 ms | index 26.9 ms | check 2,075.8 ms | prefetch 31.2 ms | load 45.6 ms | kmeta 15.1 ms | inline 0.9 ms | codegen 1,011.5 ms | create 9.6 ms | write 2,616.3 ms | meta 471.7 ms

## kotlinc phases (`-Xdump-perf`)

Median of runs 6-10, 501 files, 202505 lines.

| kotlinc phase | Wall time | Share |
|:---|---:|---:|
| Init | 35 ms | 0% |
| Analyze (parse, resolve, check) | 30,712 ms | 56% |
| FIR to IR | 3,094 ms | 6% |
| IR lowering | 10,220 ms | 19% |
| Bytecode generation | 11,077 ms | 20% |
| **Total** | **55,139 ms** | |

- GC pauses: 2,617 ms per run
- Classpath lookups of Kotlin classes: 414, 30 ms per run

## kotlinc profile (JFR)

93,091 samples

| Phase | Share of samples |
|:---|---:|
| IR lowering | 23.8% |
| Frontend: checkers (diagnostics) | 21.2% |
| Frontend: body resolution (calls, types, inference) | 19.5% |
| Bytecode generation | 18.7% |
| FIR to IR | 7.1% |
| Frontend: lexing and parsing | 5.0% |
| Frontend: declaration resolution | 1.5% |
| Frontend: building raw FIR | 1.4% |
| Frontend: loading classpath symbols | 1.3% |
| Frontend: other | 0.3% |
| Other | 0.2% |

93 distinct lowering classes sampled; the largest:

- (pass infrastructure): 6.4%
- ConstEvaluationLowering: 1.3%
- JvmInlineClassLowering: 0.9%
- JvmStaticInObjectLowering: 0.7%
- JvmArgumentNullabilityAssertionsLowering: 0.7%

331 distinct checker classes sampled; the largest:

- (tree traversal): 3.1%
- FirOptInUsageBaseChecker: 1.0%
- FirConflictsDeclarationChecker: 0.9%
- FirReifiedChecker: 0.8%
- FirMissingDependencyClassChecker: 0.7%
