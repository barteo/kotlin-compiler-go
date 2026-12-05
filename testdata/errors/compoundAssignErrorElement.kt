// a[i] += v on an array whose element type is an error type: K2 finds
// neither a[i].plusAssign(v) nor a[i] = a[i].plus(v) (KT-84061).

fun f() {
    val arr = Array(1) { unresolvedCall() } // ERROR unresolved reference: unresolvedCall
    arr[0] += 0 // ERROR unresolved reference: plusAssign
    var x = unresolvedCall() // ERROR unresolved reference: unresolvedCall
    x += 0
}
