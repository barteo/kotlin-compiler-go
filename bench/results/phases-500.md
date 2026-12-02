# Where kotlinc's time goes: 500 files

- openjdk version "21.0.13.1" 2026-11-17, info: kotlinc-jvm 2.5.0-RC2 (JRE 21.0.13.1+2-1-24.04.1-Ubuntu)
- kotlinc warm, profiled: 90617 ms; with `-Xbackend-threads=0`: 64167 ms in run 6, the last before kotlinc 2.5.0-RC2 crashed in its parallel backend
  (`ArrayIndexOutOfBoundsException` in `JvmIrCodegenFactory.invokeCodegen`; noted by hand, not a median) (profiling slows kotlinc down;
  bench/run.sh measures it without, and the phase times below include it)
- kc -j 1: parse 472.6 ms | index 16.5 ms | check 4,057.4 ms | prefetch 27.1 ms | load 57.6 ms | kmeta 19.5 ms | inline 0.6 ms | codegen 2,119.3 ms | write 2,665.9 ms | meta 344.8 ms
- kc -j 4: parse 237.0 ms | index 23.9 ms | check 2,279.5 ms | prefetch 40.9 ms | load 60.2 ms | kmeta 22.9 ms | inline 0.8 ms | codegen 1,269.0 ms | write 4,377.0 ms | meta 641.5 ms

## kotlinc phases (`-Xdump-perf`)

Median of runs 6-10, 501 files, 202505 lines.

| kotlinc phase | Wall time | Share |
|:---|---:|---:|
| Init | 63 ms | 0% |
| Analyze (parse, resolve, check) | 49,471 ms | 54% |
| FIR to IR | 5,980 ms | 6% |
| IR lowering | 16,074 ms | 17% |
| Bytecode generation | 20,628 ms | 22% |
| **Total** | **92,215 ms** | |

- GC pauses: 3,017 ms per run
- Classpath lookups of Kotlin classes: 414, 50 ms per run

## kotlinc profile (JFR)

156,401 samples

| Phase | Share of samples |
|:---|---:|
| IR lowering | 23.1% |
| Bytecode generation | 21.1% |
| Frontend: body resolution (calls, types, inference) | 19.7% |
| Frontend: checkers (diagnostics) | 18.8% |
| FIR to IR | 7.5% |
| Frontend: lexing and parsing | 5.2% |
| Frontend: building raw FIR | 1.6% |
| Frontend: loading classpath symbols | 1.2% |
| Frontend: declaration resolution | 1.0% |
| Other | 0.5% |
| Frontend: other | 0.3% |

96 distinct lowering classes sampled; the largest:

- (pass infrastructure): 6.3%
- ConstEvaluationLowering: 1.0%
- JvmArgumentNullabilityAssertionsLowering: 0.6%
- JvmInlineClassLowering: 0.6%
- ForLoopsLowering: 0.6%

356 distinct checker classes sampled; the largest:

- (tree traversal): 2.7%
- FirOptInUsageBaseChecker: 1.0%
- FirMissingDependencyClassChecker: 0.7%
- FirConflictsDeclarationChecker: 0.6%
- FirReifiedChecker: 0.6%
