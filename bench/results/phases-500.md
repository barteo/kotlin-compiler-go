# Where kotlinc's time goes: 500 files

- openjdk version "21.0.13.1" 2026-11-17, info: kotlinc-jvm 2.5.0 (JRE 21.0.13.1+2-1-24.04.1-Ubuntu)
- kotlinc warm, profiled: 58762 ms; with `-Xbackend-threads=0`: 41475 ms (profiling slows kotlinc down;
  bench/run.sh measures it without, and the phase times below include it)
- kc -j 1: parse 346.6 ms | index 13.3 ms | check 2,966.8 ms | prefetch 23.9 ms | load 62.8 ms | kmeta 15.1 ms | inline 0.5 ms | codegen 1,375.3 ms | create 12.7 ms | write 2,575.9 ms | meta 231.6 ms
- kc -j 4: parse 222.1 ms | index 27.3 ms | check 2,183.2 ms | prefetch 35.9 ms | load 46.7 ms | kmeta 15.9 ms | inline 0.6 ms | codegen 1,238.5 ms | create 13.5 ms | write 4,108.6 ms | meta 538.9 ms

## kotlinc phases (`-Xdump-perf`)

Median of runs 6-10, 501 files, 202505 lines.

| kotlinc phase | Wall time | Share |
|:---|---:|---:|
| Init | 36 ms | 0% |
| Analyze (parse, resolve, check) | 32,291 ms | 57% |
| FIR to IR | 3,202 ms | 6% |
| IR lowering | 9,823 ms | 17% |
| Bytecode generation | 11,741 ms | 21% |
| **Total** | **57,092 ms** | |

- GC pauses: 2,492 ms per run
- Classpath lookups of Kotlin classes: 414, 37 ms per run

## kotlinc profile (JFR)

99,297 samples

| Phase | Share of samples |
|:---|---:|
| Frontend: body resolution (calls, types, inference) | 21.8% |
| IR lowering | 21.0% |
| Bytecode generation | 20.5% |
| Frontend: checkers (diagnostics) | 20.0% |
| FIR to IR | 7.9% |
| Frontend: lexing and parsing | 4.2% |
| Frontend: building raw FIR | 1.4% |
| Frontend: loading classpath symbols | 1.4% |
| Frontend: declaration resolution | 1.2% |
| Frontend: other | 0.3% |
| Other | 0.3% |

96 distinct lowering classes sampled; the largest:

- (pass infrastructure): 5.8%
- ConstEvaluationLowering: 1.1%
- JvmInlineClassLowering: 0.8%
- JvmArgumentNullabilityAssertionsLowering: 0.6%
- SyntheticAccessorLowering: 0.6%

321 distinct checker classes sampled; the largest:

- (tree traversal): 2.9%
- FirOptInUsageBaseChecker: 0.9%
- FirConflictsDeclarationChecker: 0.9%
- FirReifiedChecker: 0.7%
- FirMissingDependencyClassChecker: 0.6%
