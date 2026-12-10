// kotlinc reports a cycle in the hierarchy only on the classes of the
// last of their files, in the order of the files' paths.
open class A : B()
open class I : K()
interface ExceptionTracker : Storage.Strategy
