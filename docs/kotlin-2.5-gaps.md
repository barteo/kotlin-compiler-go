# Kotlin 2.5 gaps

kc follows kotlinc 2.5.0, checked against 2.5.0-RC2 until 2.5.0 is
published. This file lists the 2.5 features kc doesn't implement yet and
the steps that need a release.

## Not implemented yet

2.5.0-RC2's conformance tests (`docs/conformance.md`, "Results") show
these. The baselines record their tests as failures:

- Collection literals and context-sensitive resolution by the expected
  type: 42 diagnostics tests rejected, and most of the errors on lines
  that expect none.
- Unnamed local variables (UnnamedLocalVariables): kc reports repeated
  `val _ = e` as REDECLARATION, so 1 diagnostics test is rejected.
- Callable references adapted to a generic vararg parameter: 4 box tests
  with wrong results.
- A `when` without a matching branch throws a `NullPointerException`
  instead of `NoWhenBranchMatchedException` (3 box tests), and a throwing
  companion object initializer fails to verify (1).
- Version overloads (`@IntroducedAt`).
- The renaming short form of name-based destructuring,
  `val (a = p) = e`, which is still experimental in 2.5.

Other new 2.5 language features may change behaviour that no test covers
yet. `kotlin25Features` in `bench/conformance/testfile.go` lists them
all.

## Needs a release

- **detekt fork's Gradle build** depends on kc's Maven artifacts
  2.4.21-2. Only its `kc/build.sh`, which kc's CI runs, uses 2.5.0-RC2.
  Moving it needs kc artifacts built for 2.5, then a change in the fork.
- **Release tags**: `release.yml`'s tag pattern accepts no release built
  against an RC.
- **2.5.0 final**: when it is published, change `2.5.0-RC2` and its
  SHA-256s to `2.5.0` (`git grep 2.5.0-RC2` finds every place), and
  re-check the goldens.
