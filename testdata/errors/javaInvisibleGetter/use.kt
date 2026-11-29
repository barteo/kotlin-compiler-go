// A Java property whose getter the code can't see, and a Java field it
// can't see, are invisible, not unresolved, as in K2.
import j.Super

fun test(s: Super) {
    s.name // ERROR cannot access 'getName': it is protected
    s.count // ERROR cannot access 'count'
}
