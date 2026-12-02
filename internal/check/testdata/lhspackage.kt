// The errors kotlinc 2.5.0 reports of the type arguments of package
// qualifiers below, as TestWarningsLHSPackage reads them: each line ends
// with a comment naming the diagnostics it reports, if any. kotlinc 2.4
// warned of those on a package that another package follows.
package org.example.foo

class PackageTest<T> {
    inner class A<K>
}

val k1 = org.example<Int, String>.foo.PackageTest.A::class // error
val k2 = org.example.foo<Int>.PackageTest::class // error
val k3 = org<Int>.example.foo.PackageTest::class // error
