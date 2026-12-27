# Where kotlinc's time goes: 500 files

- openjdk version "21.0.13.1" 2026-11-17, info: kotlinc-jvm 2.5.0 (JRE 21.0.13.1+2-1-24.04.1-Ubuntu)
- kotlinc warm, profiled: 63867 ms; with `-Xbackend-threads=0`: 39903 ms (profiling slows kotlinc down;
  bench/run.sh measures it without, and the phase times below include it)
- kc -j 1: parse 391.3 ms | index 14.5 ms | check 3,145.1 ms | prefetch 25.1 ms | load 49.7 ms | kmeta 19.0 ms | inline 0.5 ms | codegen 1,462.0 ms | create 10.9 ms | write 1,848.0 ms | meta 209.9 ms
- kc -j 4: parse 247.7 ms | index 24.4 ms | check 2,064.0 ms | prefetch 32.8 ms | load 50.8 ms | kmeta 17.1 ms | inline 0.7 ms | codegen 1,104.8 ms | create 15.6 ms | write 3,068.9 ms | meta 458.6 ms

## kotlinc phases (`-Xdump-perf`)

Median of runs 6-10, 501 files, 202505 lines.

| kotlinc phase | Wall time | Share |
|:---|---:|---:|
| Init | 31 ms | 0% |
| Analyze (parse, resolve, check) | 33,570 ms | 54% |
| FIR to IR | 4,495 ms | 7% |
| IR lowering | 9,998 ms | 16% |
| Bytecode generation | 13,682 ms | 22% |
| **Total** | **61,776 ms** | |

- GC pauses: 2,386 ms per run
- Classpath lookups of Kotlin classes: 414, 31 ms per run

## kotlinc profile (JFR)

103,150 samples

| Phase | Share of samples |
|:---|---:|
| IR lowering | 21.6% |
| Bytecode generation | 20.3% |
| Frontend: body resolution (calls, types, inference) | 20.2% |
| Frontend: checkers (diagnostics) | 19.3% |
| FIR to IR | 8.6% |
| Frontend: lexing and parsing | 5.3% |
| Frontend: building raw FIR | 1.5% |
| Frontend: loading classpath symbols | 1.4% |
| Frontend: declaration resolution | 1.3% |
| Frontend: other | 0.3% |
| Other | 0.2% |

95 distinct lowering classes sampled; the largest:

- (pass infrastructure): 5.6%
- ConstEvaluationLowering: 1.1%
- JvmStaticInObjectLowering: 0.8%
- JvmInlineClassLowering: 0.8%
- FragmentSharedVariablesLowering: 0.6%

337 distinct checker classes sampled; the largest:

- (tree traversal): 2.7%
- FirOptInUsageBaseChecker: 1.0%
- FirConflictsDeclarationChecker: 0.8%
- FirMissingDependencyClassChecker: 0.7%
- FirReifiedChecker: 0.7%
