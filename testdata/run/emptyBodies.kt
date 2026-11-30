// Empty control structure bodies: a semicolon before else, which kotlinc's
// psi keeps in the then branch, and after while and for.

fun f(i: Int): Int {
    var r = 0
    if (i == 0) ;
    else r++
    if (i == 1) ;
    else if (i == 2) ;
    else r += 10
    if (i == 3) ; else { r += 100 }
    while (r > 1000) ;
    for (x in 0 until i) ;
    if (i == 4) r = 7;
    return r
}

fun main() {
    for (i in 0..5) println(f(i))
}
