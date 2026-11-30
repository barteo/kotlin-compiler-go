# kc vs kotlinc

- Machine: Linux x86_64, 4 CPUs
- go version go1.27.2 linux/amd64
- Picked up _JAVA_OPTIONS: -XX:+UnlockDiagnosticVMOptions -XX:DisableIntrinsic=_base64_encodeBlock,_base64_decodeBlock
- info: kotlinc-jvm 2.4.21 (JRE 21.0.13.1+2-1-24.04.1-Ubuntu)
- kotlinc JVM options: -Xmx8g
- Cooldown before each run (outside timing): 0 s

## 500 files (202004 lines)

| Command | Wall time | vs `kc -j 1` | CPU time (user+sys) | Peak memory |
|:---|---:|---:|---:|---:|
| `kc -j 1` | 6,185 ± 212 ms | — | 12,911 ms | 889 MB |
| `kc -j 4` | 4,022 ± 238 ms | 1.5x faster | 12,826 ms | 977 MB |
| `kotlinc (cold JVM)` | 95,729 ms | 15.5x slower | 235,593 ms | 4,136 MB |

- kotlinc in a warm JVM (median of the last 2 of 4 runs in one JVM): 71847 ms
- Same program output: yes (checksum: 2194537)

