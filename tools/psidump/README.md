# psidump

`PsiDump.java` writes the PSI tree that stock Kotlin 2.5.0 builds for a
source file. The psi package's tree-shape goldens in `psi/testdata/trees`
come from it. CI never runs it, so the Go tests need no JVM.

## Jars

Fetch these from Maven Central (`repo.maven.apache.org/maven2` or
`maven-central.storage-download.googleapis.com/maven2`) into one directory:

| Artifact | SHA-256 |
|---|---|
| `annotations-13.0.jar` | `ace2a10dc8e2d5fd34925ecac03e4988b2c0f851650c94b8cef49ba1bd111478` |
| `kotlin-compiler-embeddable-2.5.0.jar` | `16f389272d6bfd2a02dde9b2f5b99048de8a55ffa03877accb45ec46fba15b81` |
| `kotlin-reflect-1.6.10.jar` | `3277ac102ae17aad10a55abec75ff5696c8d109790396434b496e75087854203` |
| `kotlin-script-runtime-2.5.0.jar` | `a990932c6a7e24c06da8138f1641366f3ccf6b767c79a703c893e4d198789e21` |
| `kotlin-stdlib-2.5.0.jar` | `6163cdd7e635d01bf9f0329f9b4e7f67bb46454497c235e82d129fee470183a7` |
| `kotlinx-coroutines-core-jvm-1.8.0.jar` | `9860906a1937490bf5f3b06d2f0e10ef451e65b95b269f22daf68a3d1f5065c5` |
| `trove4j-1.0.20200330.jar` | `c5fd725bffab51846bf3c77db1383c60aaaebfe1b7fe2f00d23fe1b7df0a439d` |

## Run

JDK 17 or newer runs the single-file program directly:

```bash
CP=$(ls /path/to/jars/*.jar | tr '\n' ':')
java -cp "$CP" tools/psidump/PsiDump.java psi/kinds.txt OUT_DIR [--text] [--rel ROOT] FILE...
```

It writes `OUT_DIR/<name>.tree`, where `<name>` is the file name, or the
path relative to `ROOT` when `--rel ROOT` is given, one line per node in preorder:
`<depth> <KIND> <start> <end> ["leaf text"]`. Offsets are UTF-16, as in the
IntelliJ API. An element type with no name in `psi/kinds.txt` prints as
`?debugName`.

With `--text`, nodes without children also print their text and error
elements their message (`!"message"`). The tests use `--text` dumps and
collapse KDoc's inner nodes into the single `KDOC` leaf that psi builds.

## Regenerating the goldens

From the repository root, with `CP` set as above:

```bash
(cd psi/testdata/src && java -cp "$CP" ../../../tools/psidump/PsiDump.java ../../kinds.txt ../trees --text --rel . *)
```

```bash
java -cp "$CP" tools/psidump/PsiDump.java psi/kinds.txt /tmp/corpus --text --rel . $(find testdata -name '*.kt' | sort)
```

```bash
go test ./psi -run TestCorpusTrees -update -oracle /tmp/corpus
```

Run `go test ./psi -oracle /tmp/corpus` to see the first differing line of
each corpus file that no longer matches.
