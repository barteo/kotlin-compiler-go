# kc vs kotlinc on kotlinx-coroutines-core

Kotlin/kotlinx.coroutines 1.11.0's kotlinx-coroutines-core for the JVM: 169 files, 34248 lines (common, concurrent and jvm).

- Machine: Linux x86_64, 4 CPUs
- go version go1.27.2 linux/amd64
- Picked up _JAVA_OPTIONS: -XX:+UnlockDiagnosticVMOptions -XX:DisableIntrinsic=_base64_encodeBlock,_base64_decodeBlock
- info: kotlinc-jvm 2.4.21 (JRE 21.0.13.1+2-1-24.04.1-Ubuntu)
- kotlinc JVM options: -Xmx8g
- Cooldown before each run (outside timing): 0 s

| Command | Wall time | vs `kc -j 1` | CPU time (user+sys) | Peak memory |
|:---|---:|---:|---:|---:|
| `kc -j 1` | 576 ± 50 ms | — | 1,213 ms | 143 MB |
| `kc -j 4` | 418 ± 38 ms | 1.4x faster | 1,234 ms | 155 MB |
| `kotlinc (cold JVM)` | 19,926 ± 1,299 ms | 34.6x slower | 63,706 ms | 1,119 MB |

- kotlinc in a warm JVM (median of the last 5 of 10 runs in one JVM): 4472 ms
- Class files: kc 790, kotlinc 850
