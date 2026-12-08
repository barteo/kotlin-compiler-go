import java.lang.invoke.MethodHandle
import java.lang.invoke.VarHandle

fun test(mh: MethodHandle, vh: VarHandle, args: Array<Any?>) {
    mh.invokeExact("1", "2")
    mh.invokeExact(*args, "X") // ERROR spread operator is prohibited for arguments to signature-polymorphic calls
    mh.invoke(*arrayOf<Any?>("A")) // ERROR spread operator is prohibited
    mh.invokeWithArguments(*args)
    vh.get()
    vh.set(*args) // ERROR spread operator is prohibited
}
