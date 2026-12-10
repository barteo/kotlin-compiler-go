# Where kotlinc's time goes: 500 files

- openjdk version "21.0.13.1" 2026-11-17, info: kotlinc-jvm 2.5.0 (JRE 21.0.13.1+2-1-24.04.1-Ubuntu)
- kotlinc warm, profiled: 76121 ms; with `-Xbackend-threads=0`: 49128 ms (profiling slows kotlinc down;
  bench/run.sh measures it without, and the phase times below include it)
- kc -j 1: parse 429.2 ms | index 21.0 ms | check 3,907.9 ms | prefetch 30.0 ms | load 62.3 ms | kmeta 18.5 ms | inline 0.7 ms | codegen 2,068.5 ms | write 3,191.4 ms | meta 359.9 ms
- kc -j 4: parse 254.4 ms | index 30.7 ms | check 2,602.7 ms | prefetch 39.9 ms | load 60.2 ms | kmeta 15.1 ms | inline 0.6 ms | codegen 1,509.5 ms | write 5,558.9 ms | meta 712.3 ms

## kotlinc phases (`-Xdump-perf`)

Median of runs 6-10, 501 files, 202505 lines.

| kotlinc phase | Wall time | Share |
|:---|---:|---:|
| Init | 42 ms | 0% |
| Analyze (parse, resolve, check) | 44,418 ms | 59% |
| FIR to IR | 4,519 ms | 6% |
| IR lowering | 12,330 ms | 16% |
| Bytecode generation | 13,985 ms | 19% |
| **Total** | **75,293 ms** | |

- GC pauses: 3,045 ms per run
- Classpath lookups of Kotlin classes: 414, 50 ms per run

## kotlinc profile (JFR)

126,530 samples

| Phase | Share of samples |
|:---|---:|
| Frontend: body resolution (calls, types, inference) | 22.3% |
| IR lowering | 21.7% |
| Frontend: checkers (diagnostics) | 20.5% |
| Bytecode generation | 19.1% |
| FIR to IR | 7.6% |
| Frontend: lexing and parsing | 3.9% |
| Frontend: loading classpath symbols | 1.5% |
| Frontend: declaration resolution | 1.5% |
| Frontend: building raw FIR | 1.4% |
| Frontend: other | 0.2% |
| Other | 0.2% |

100 distinct lowering classes sampled; the largest:

- (pass infrastructure): 6.0%
- ConstEvaluationLowering: 1.1%
- JvmInlineClassLowering: 0.8%
- JvmStaticInObjectLowering: 0.6%
- JvmArgumentNullabilityAssertionsLowering: 0.6%

353 distinct checker classes sampled; the largest:

- (tree traversal): 2.8%
- FirOptInUsageBaseChecker: 1.1%
- FirConflictsDeclarationChecker: 0.8%
- FirReifiedChecker: 0.7%
- FirMissingDependencyClassChecker: 0.7%
