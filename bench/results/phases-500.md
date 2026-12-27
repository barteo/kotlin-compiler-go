# Where kotlinc's time goes: 500 files

- openjdk version "21.0.13.1" 2026-11-17, info: kotlinc-jvm 2.5.0 (JRE 21.0.13.1+2-1-24.04.1-Ubuntu)
- kotlinc warm, profiled: 60486 ms; with `-Xbackend-threads=0`: run 5: 52747 ms (profiling slows kotlinc down;
  bench/run.sh measures it without, and the phase times below include it)
- kc -j 1: parse 399.5 ms | index 14.8 ms | check 3,396.4 ms | prefetch 24.9 ms | load 59.2 ms | kmeta 17.3 ms | inline 0.6 ms | codegen 1,729.1 ms | create 11.8 ms | write 3,232.7 ms | meta 262.7 ms
- kc -j 4: parse 241.7 ms | index 26.2 ms | check 2,150.4 ms | prefetch 39.9 ms | load 57.1 ms | kmeta 16.6 ms | inline 0.7 ms | codegen 1,315.5 ms | create 11.2 ms | write 4,251.8 ms | meta 519.8 ms

## kotlinc phases (`-Xdump-perf`)

Median of runs 6-10, 501 files, 202505 lines.

| kotlinc phase | Wall time | Share |
|:---|---:|---:|
| Init | 33 ms | 0% |
| Analyze (parse, resolve, check) | 36,436 ms | 61% |
| FIR to IR | 3,178 ms | 5% |
| IR lowering | 9,352 ms | 16% |
| Bytecode generation | 11,209 ms | 19% |
| **Total** | **60,208 ms** | |

- GC pauses: 2,616 ms per run
- Classpath lookups of Kotlin classes: 414, 33 ms per run

## kotlinc profile (JFR)

96,620 samples

| Phase | Share of samples |
|:---|---:|
| IR lowering | 22.1% |
| Frontend: checkers (diagnostics) | 21.1% |
| Bytecode generation | 20.1% |
| Frontend: body resolution (calls, types, inference) | 19.7% |
| FIR to IR | 7.8% |
| Frontend: lexing and parsing | 5.0% |
| Frontend: building raw FIR | 1.3% |
| Frontend: declaration resolution | 1.2% |
| Frontend: loading classpath symbols | 1.2% |
| Frontend: other | 0.3% |
| Other | 0.2% |

95 distinct lowering classes sampled; the largest:

- (pass infrastructure): 5.7%
- ConstEvaluationLowering: 1.2%
- JvmInlineClassLowering: 0.9%
- JvmArgumentNullabilityAssertionsLowering: 0.7%
- JvmStaticInObjectLowering: 0.6%

349 distinct checker classes sampled; the largest:

- (tree traversal): 3.1%
- FirOptInUsageBaseChecker: 1.0%
- FirConflictsDeclarationChecker: 0.9%
- FirMissingDependencyClassChecker: 0.7%
- FirReifiedChecker: 0.7%
