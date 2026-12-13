# Warnings on real code

kc's warnings against kotlinc's on the survey's libraries, each module compiled by both with its build's options, by `bench/warnings.sh`, which [docs/conformance.md](../../docs/conformance.md#warnings-on-real-code) explains. A warning matches if the other compiler reports one of its name on its line. [warnings-real.tsv](warnings-real.tsv) lists those only one of them reports.

- kotlinc-jvm 2.5.0 (JRE 21.0.13.1+2-1-24.04.1-Ubuntu)
- warnings: default

| Module | Files | kotlinc | kc | Both | Only kotlinc | Only kc | Errors (kotlinc, kc) |
|:---|---:|---:|---:|---:|---:|---:|---:|
| kotlinpoet | 39 | 2 | 2 | 2 | 0 | 0 | 0, 0 |
| kotlinx-coroutines-core | 169 | 17 | 17 | 17 | 0 | 0 | 0, 0 |
| ktor-io | 72 | 29 | 29 | 29 | 0 | 0 | 0, 0 |
| ktor-utils | 90 | 4 | 4 | 4 | 0 | 0 | 0, 0 |
| ktor-http | 74 | 2 | 2 | 2 | 0 | 0 | 0, 0 |
| **all** | 444 | 54 | 54 | 54 | 0 | 0 | 0, 0 |

By warning, sorted by those only one compiler reports:

| Warning | kotlinc | kc | Both | Only kotlinc | Only kc |
|:---|---:|---:|---:|---:|---:|
| `RETURN_VALUE_NOT_USED` | 25 | 25 | 25 | 0 | 0 |
| `ERROR_SUPPRESSION` | 17 | 17 | 17 | 0 | 0 |
| `RETURN_VALUE_NOT_USED_COERCION` | 6 | 6 | 6 | 0 | 0 |
| `USELESS_CAST` | 3 | 3 | 3 | 0 | 0 |
| `DEPRECATION` | 2 | 2 | 2 | 0 | 0 |
| `REDUNDANT_CALL_OF_CONVERSION_METHOD` | 1 | 1 | 1 | 0 | 0 |
