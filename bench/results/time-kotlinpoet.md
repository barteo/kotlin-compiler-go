# kc vs kotlinc on kotlinpoet

square/kotlinpoet 2.4.0's JVM library: 39 files, 8696 lines (commonMain and jvmMain).

- Machine: Linux x86_64, 4 CPUs
- go version go1.27.2 linux/amd64
- Picked up _JAVA_OPTIONS: -XX:+UnlockDiagnosticVMOptions -XX:DisableIntrinsic=_base64_encodeBlock,_base64_decodeBlock
- info: kotlinc-jvm 2.4.21 (JRE 21.0.13.1+2-1-24.04.1-Ubuntu)
- kotlinc JVM options: -Xmx8g
- Cooldown before each run (outside timing): 0 s

| Command | Wall time | vs `kc -j 1` | CPU time (user+sys) | Peak memory |
|:---|---:|---:|---:|---:|
| `kc -j 1` | 279 ± 21 ms | — | 489 ms | 101 MB |
| `kc -j 4` | 207 ± 11 ms | 1.3x faster | 560 ms | 108 MB |
| `kotlinc (cold JVM)` | 14,104 ± 268 ms | 50.6x slower | 42,411 ms | 947 MB |

- kotlinc in a warm JVM (median of the last 5 of 10 runs in one JVM): 2794 ms
- Class files: kc 108, kotlinc 120
