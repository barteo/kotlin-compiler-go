# Where kotlinc's time goes: 500 files

- openjdk version "21.0.13.1" 2026-11-17, info: kotlinc-jvm 2.5.0 (JRE 21.0.13.1+2-1-24.04.1-Ubuntu)
- kotlinc warm, profiled: 95566 ms; with `-Xbackend-threads=0`: 52274 ms (profiling slows kotlinc down;
  bench/run.sh measures it without, and the phase times below include it)
- kc -j 1: parse 435.0 ms | index 18.8 ms | check 4,379.1 ms | prefetch 28.2 ms | load 49.8 ms | kmeta 17.7 ms | inline 0.7 ms | codegen 1,922.1 ms | create 17.5 ms | write 3,233.3 ms | meta 252.6 ms
- kc -j 4: parse 225.1 ms | index 33.5 ms | check 2,479.3 ms | prefetch 40.7 ms | load 72.5 ms | kmeta 14.1 ms | inline 0.9 ms | codegen 1,348.0 ms | create 13.0 ms | write 4,826.6 ms | meta 556.5 ms

## kotlinc phases (`-Xdump-perf`)

Median of runs 6-10, 501 files, 202505 lines.

| kotlinc phase | Wall time | Share |
|:---|---:|---:|
| Init | 48 ms | 0% |
| Analyze (parse, resolve, check) | 51,800 ms | 57% |
| FIR to IR | 5,844 ms | 6% |
| IR lowering | 13,940 ms | 15% |
| Bytecode generation | 19,917 ms | 22% |
| **Total** | **91,550 ms** | |

- GC pauses: 3,328 ms per run
- Classpath lookups of Kotlin classes: 414, 47 ms per run

## kotlinc profile (JFR)

131,262 samples

| Phase | Share of samples |
|:---|---:|
| IR lowering | 21.9% |
| Frontend: checkers (diagnostics) | 21.0% |
| Frontend: body resolution (calls, types, inference) | 20.2% |
| Bytecode generation | 19.9% |
| FIR to IR | 7.6% |
| Frontend: lexing and parsing | 4.8% |
| Frontend: building raw FIR | 1.6% |
| Frontend: loading classpath symbols | 1.4% |
| Frontend: declaration resolution | 1.0% |
| Frontend: other | 0.3% |
| Other | 0.2% |

95 distinct lowering classes sampled; the largest:

- (pass infrastructure): 6.1%
- ConstEvaluationLowering: 1.1%
- JvmInlineClassLowering: 0.7%
- JvmArgumentNullabilityAssertionsLowering: 0.7%
- SyntheticAccessorLowering: 0.6%

362 distinct checker classes sampled; the largest:

- (tree traversal): 2.8%
- FirOptInUsageBaseChecker: 1.0%
- FirReifiedChecker: 0.8%
- FirConflictsDeclarationChecker: 0.7%
- FirMissingDependencyClassChecker: 0.7%
