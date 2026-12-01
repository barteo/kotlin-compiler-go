# Kotlin's box tests in kc's interpreter

The box tests of JetBrains/kotlin v2.4.21 (`compiler/testData/codegen/box`), each compiled by kc against its own runtime library (`kc -runtime`, no JDK) and run in kc's interpreter (`internal/vm`), as `kc run` runs a program: its `box()` must return `"OK"`. `bench/conformance -vm` writes this file.

Of 7480 test files, 905 are skipped and 6575 run. 6575 compile against the runtime library (100.0%), and of those 6575 pass (100.0%).

Against the JVM run (kc's output, compiled against the JDK, run by BoxRunner): of the 6575 tests that pass there, 6575 pass here (100.0%) and 0 don't; 0 pass only here.

| Result | Tests | Share |
|:---|---:|---:|
| pass | 6575 | 100.0% |
| parse/unsupported | 0 | 0.0% |
| check error | 0 | 0.0% |
| crash | 0 | 0.0% |
| codegen error | 0 | 0.0% |
| missing krt API | 0 | 0.0% |
| linkage error | 0 | 0.0% |
| exception | 0 | 0.0% |
| wrong result | 0 | 0.0% |
| timeout | 0 | 0.0% |

