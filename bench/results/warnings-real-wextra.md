# Warnings on real code

kc's warnings against kotlinc's on the survey's libraries, each module compiled by both with its build's options, by `bench/warnings.sh`, which [docs/conformance.md](../../docs/conformance.md#warnings-on-real-code) explains. A warning matches if the other compiler reports one of its name on its line. [warnings-real-wextra.tsv](warnings-real-wextra.tsv) lists those only one of them reports.

- kotlinc-jvm 2.5.0 (JRE 21.0.13.1+2-1-24.04.1-Ubuntu)
- warnings: default and -Wextra

| Module | Files | kotlinc | kc | Both | Only kotlinc | Only kc | Errors (kotlinc, kc) |
|:---|---:|---:|---:|---:|---:|---:|---:|
| kotlinpoet | 39 | 612 | 612 | 612 | 0 | 0 | 0, 0 |
| kotlinx-coroutines-core | 169 | 74 | 74 | 74 | 0 | 0 | 0, 0 |
| ktor-io | 72 | 34 | 34 | 34 | 0 | 0 | 0, 0 |
| ktor-utils | 90 | 8 | 8 | 8 | 0 | 0 | 0, 0 |
| ktor-http | 74 | 2 | 2 | 2 | 0 | 0 | 0, 0 |
| **all** | 444 | 730 | 730 | 730 | 0 | 0 | 0, 0 |

By warning, sorted by those only one compiler reports:

| Warning | kotlinc | kc | Both | Only kotlinc | Only kc |
|:---|---:|---:|---:|---:|---:|
| `REDUNDANT_VISIBILITY_MODIFIER` | 661 | 661 | 661 | 0 | 0 |
| `RETURN_VALUE_NOT_USED` | 25 | 25 | 25 | 0 | 0 |
| `ERROR_SUPPRESSION` | 17 | 17 | 17 | 0 | 0 |
| `RETURN_VALUE_NOT_USED_COERCION` | 6 | 6 | 6 | 0 | 0 |
| `CAN_BE_VAL` | 4 | 4 | 4 | 0 | 0 |
| `REDUNDANT_MODALITY_MODIFIER` | 3 | 3 | 3 | 0 | 0 |
| `REDUNDANT_RETURN_UNIT_TYPE` | 3 | 3 | 3 | 0 | 0 |
| `USELESS_CAST` | 3 | 3 | 3 | 0 | 0 |
| `ASSIGNED_VALUE_IS_NEVER_READ` | 2 | 2 | 2 | 0 | 0 |
| `CAN_BE_VAL_DELAYED_INITIALIZATION` | 2 | 2 | 2 | 0 | 0 |
| `DEPRECATION` | 2 | 2 | 2 | 0 | 0 |
| `REDUNDANT_CALL_OF_CONVERSION_METHOD` | 1 | 1 | 1 | 0 | 0 |
| `UNUSED_VARIABLE` | 1 | 1 | 1 | 0 | 0 |
