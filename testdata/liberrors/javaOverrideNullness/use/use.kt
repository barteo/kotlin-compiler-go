// A Java method overrides another by its JVM signature, whatever the
// nullability annotations of each make their types.

import p.DeclProvider
import p.FileProvider
import p.KotlinFileProvider

class AppFileProvider : FileProvider()

class AppKotlinFileProvider : KotlinFileProvider()

class AppDeclProvider : DeclProvider()

fun use(p: FileProvider) {
    p.insert("u", "v")
    p.insert(null, "v") // ERROR inferred type is Nothing? but
}
