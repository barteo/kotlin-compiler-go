# Where kotlinc's time goes: 500 files

- openjdk version "21.0.13.1" 2026-11-17, info: kotlinc-jvm 2.5.0 (JRE 21.0.13.1+2-1-24.04.1-Ubuntu)
- kotlinc warm, profiled: 80727 ms; with `-Xbackend-threads=0`: 41242 ms (profiling slows kotlinc down;
  bench/run.sh measures it without, and the phase times below include it)
- kc -j 1: parse 368.7 ms | index 13.3 ms | check 3,298.3 ms | prefetch 23.2 ms | load 63.0 ms | kmeta 30.4 ms | inline 0.5 ms | codegen 1,733.0 ms | write 2,302.5 ms | meta 271.6 ms
- kc -j 4: parse 171.9 ms | index 21.8 ms | check 2,037.5 ms | prefetch 31.4 ms | load 58.1 ms | kmeta 29.8 ms | inline 0.9 ms | codegen 1,087.7 ms | write 3,149.8 ms | meta 428.8 ms

## kotlinc phases (`-Xdump-perf`)

Median of runs 6-10, 501 files, 202505 lines.

| kotlinc phase | Wall time | Share |
|:---|---:|---:|
| Init | 45 ms | 0% |
| Analyze (parse, resolve, check) | 42,331 ms | 54% |
| FIR to IR | 5,646 ms | 7% |
| IR lowering | 12,860 ms | 16% |
| Bytecode generation | 17,974 ms | 23% |
| **Total** | **78,856 ms** | |

- GC pauses: 2,783 ms per run
- Classpath lookups of Kotlin classes: 414, 43 ms per run

## kotlinc profile (JFR)

127,189 samples

| Phase | Share of samples |
|:---|---:|
| Bytecode generation | 22.5% |
| Frontend: body resolution (calls, types, inference) | 21.9% |
| IR lowering | 20.3% |
| Frontend: checkers (diagnostics) | 19.0% |
| FIR to IR | 7.7% |
| Frontend: lexing and parsing | 3.9% |
| Frontend: building raw FIR | 1.5% |
| Frontend: loading classpath symbols | 1.4% |
| Frontend: declaration resolution | 1.2% |
| Frontend: other | 0.3% |
| Other | 0.2% |

94 distinct lowering classes sampled; the largest:

- (pass infrastructure): 5.5%
- ConstEvaluationLowering: 1.0%
- JvmInlineClassLowering: 0.7%
- JvmArgumentNullabilityAssertionsLowering: 0.6%
- SyntheticAccessorLowering: 0.6%

355 distinct checker classes sampled; the largest:

- (tree traversal): 2.6%
- FirOptInUsageBaseChecker: 1.0%
- FirConflictsDeclarationChecker: 0.7%
- FirReifiedChecker: 0.7%
- FirMissingDependencyClassChecker: 0.7%
