# Metro factories in kc: a design

`kc -metro` writes each graph's code into its `Impl` class. There it calls
injected constructors, `@Provides` functions and member injections
directly, including those of the class path. The class path's could have
been compiled by either compiler. Metro 1.6.0 instead writes a factory
class for each binding, and graphs in other modules call those factories.
So a graph that `kotlinc` compiles can't use a module that `kc` compiled:
it finds no factory classes there. This document describes what `kc`
would have to write so that it can. It isn't implemented yet.

## What Metro writes

For a module compiled with Metro 1.6.0, where `lib` is the package:

| Declaration | Class Metro writes | Shape |
|---|---|---|
| `@Inject class Dep(s: String)` | `lib/Dep$MetroFactory` | `final class : dev.zacsweers.metro.internal.Factory<Dep>`, with a private constructor that takes a `Provider` for each parameter, `invoke(): Dep`, a `Companion` with `create(Provider<String>...)` and `newInstance(String...)` (also as statics), and `declarationMirror(String): Dep`, which throws `IllegalStateException("Never called")` |
| a class with `@Inject` members | `lib/Svc$MetroMembersInjector` | `: MembersInjector<Svc>`, with a `Provider` for each member, `injectMembers(Svc)`, a `Companion` with `create(...)`, and static `injectX(Svc, T)` for each member, named after the property or function (`injectSetY` for `setY`) |
| `@Provides fun s(): String` in object `Mod` | `lib/Mod$SMetroFactory` | an `object` (`INSTANCE`) `: Factory<String>`, with static `create()` and static `s()`, which calls the function |
| `@Provides fun l(): Long` in graph `G` | `lib/G$LMetroFactory` | a class with the receiver as `instance`, and static `create(G)` and `l(G)` |

A `@Provides` factory is named with the function's name, capitalized,
followed by `MetroFactory`: `s` gives `SMetroFactory`. Parameters become
`Provider` fields and `create` parameters, in declaration order. Each of
these classes is nested in its declaration's class, as an `InnerClasses`
entry, and the outer class's Kotlin metadata lists it as nested.

Metro also keeps a protobuf message in the Kotlin metadata of each class
it reads from other modules: `DependencyGraphProto` for graphs,
`InjectedClassProto` for injected classes, and binding containers'
too. The message sits in the class's compiler-plugin data, under the
plugin id `dev.zacsweers.metro.compiler`. It names the factories, for
example `lib/G.LMetroFactory` with its function `l`, and that is how
Metro, compiling a graph in another module, finds the `@Provides` of a
graph or container it doesn't compile. The `.proto` schemas are in
Metro's compiler jar, under `dev/zacsweers/metro/compiler/proto`.

## What kc would write

1. **Factory classes as Kotlin source.** `PlanMetro` already adds Kotlin
   members to classes (`MetroPlan.members`). For each injected class,
   class with injected members, and `@Provides` member of a graph or
   binding container in the module, it would add the nested class above:
   a `class MetroFactory private constructor(...)`, with a `companion
   object` whose `create` and `newInstance` are `@JvmStatic`. A `$`
   can't be written in a Kotlin name, so the plan would mark these
   classes, and codegen would name each one `Outer$MetroFactory`, not
   `Outer$Companion`-style. The simplest mark is a reserved name that
   codegen maps.
2. **Metadata.** `internal/kmeta` writes plugin data only for functions
   (`Function.PluginData`, used for Compose). It would need the same on
   classes (the `compilerPluginData` field of `Class`), and codegen
   would need to write it from a plan entry. The messages would be
   encoded with `kmeta`'s wire writer, using fields taken from Metro's
   schemas. Only the fields Metro reads would be written: provider
   factory class ids, with each function's name, and for graphs the
   accessors' and injectors' keys.
3. **The graph's own code stays as it is.** `Impl` would keep calling
   declarations directly. Factories are only for Metro's graphs in other
   modules, so `kc`'s output is unchanged apart from the extra classes.
4. **Tests.** A `TestMetroClassPath` case would compile the library with
   `kc` and the program with `kotlinc` plus Metro, run it, and compare the
   output with the reverse case. The class shapes would be compared with
   `javap -p` against Metro's, as the table above was taken.

## Risks

- The metadata protobufs are Metro's internal format, and nothing in the
  runtime pins them. They can change in any Metro release, so `kc` would
  have to follow each one. The factories' shapes are internal too
  (`dev.zacsweers.metro.internal.Factory`).
- Metro checks that a class-path declaration's factory exists and has
  the expected `create` signature. A mismatch fails at compile time in
  the consuming module rather than at run time, which keeps errors
  visible.
- The extra classes and statics add binary size to every Metro module
  that `kc` compiles. They could be written only under an option, for
  example `-P plugin:dev.zacsweers.metro.compiler:generate-factories=true`
  (a `kc` option, not Metro's).
