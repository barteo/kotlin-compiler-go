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
| `kc -j 1` | 492 ± 21 ms | — | 906 ms | 140 MB |
| `kc -j 4` | 419 ± 42 ms | 1.2x faster | 1,271 ms | 157 MB |
| `kotlinc (cold JVM)` | 22,591 ± 266 ms | 45.9x slower | 71,016 ms | 1,048 MB |

- kotlinc in a warm JVM (median of the last 5 of 10 runs in one JVM): 4795 ms
- Class files: kc 790, kotlinc 850
