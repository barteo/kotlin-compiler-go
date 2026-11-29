# detekt on kc

[detekt's fork](https://github.com/barteo/detekt/tree/kc-analysis-api/kc)
(branch `kc-analysis-api` of `barteo/detekt`) runs detekt-cli on
[kc's Analysis API](analysis-api.md) instead of FIR. kc answers detekt's
questions from its [analysis facts](psi.md). The fork's
[`kc/detekt.md`](https://github.com/barteo/detekt/blob/kc-analysis-api/kc/detekt.md)
describes how, and the timings and findings compared with stock detekt.

kc's side:
- `jvm/kc-aa`: `KcStandalone`, a linter's session over one module, and
  `KcLint*`, which answer from the facts.
- `analysis/ka` and `internal/kaops`: the check that builds the facts
  (`OpenFacts`) and their encoding for kc-aa (`OpKaFacts`).

## Checking kc against detekt

```bash
jvm/detekt/build.sh test
```

- It checks out the fork at the commit it pins (`DETEKT_COMMIT`), builds it
  against this checkout of kc and compares its findings on the fork's
  fixture with stock detekt's. CI runs it on every pull request.
- `DETEKT_SRC=<a clone of the fork>` builds the clone as it is instead.
- A change to detekt goes in the fork, and then `DETEKT_COMMIT` is set to
  it. The fork's
  [`kc/README.md`](https://github.com/barteo/detekt/blob/kc-analysis-api/kc/README.md)
  describes the build and how to run it.
