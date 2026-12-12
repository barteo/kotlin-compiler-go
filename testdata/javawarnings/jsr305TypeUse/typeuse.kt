// kotlinc: -Xjsr305=strict
// Under -Xjsr305=strict, JSR-305's defaults for TYPE_USE reach the type
// arguments and array elements of the types they cover, and its
// nicknames and defaults that are type annotations make the types they
// are on.

fun results(a: A) {
    a.foo("").length
    a.bar().length // ERROR only safe (?.) or non-null asserted (!!.) calls are allowed
    a.nullableList()!!.get(0).length // ERROR only safe (?.) or non-null asserted (!!.) calls are allowed
    a.nullableElems().get(0).length // ERROR only safe (?.) or non-null asserted (!!.) calls are allowed
    a.nullableListOfNonNull()!!.get(0).length
    a.nullableListOfNonNull()!!.get(0)?.length // WARNING UNNECESSARY_SAFE_CALL
    a.nullableElems()!! // WARNING UNNECESSARY_NOT_NULL_ASSERTION
    a.map().getValue("").inc() // ERROR only safe (?.) or non-null asserted (!!.) calls are allowed
    a.array()[0].length
    a.array()[0]?.length // WARNING UNNECESSARY_SAFE_CALL
}

fun arguments(a: A, m: Map<String, Int?>, ok: Map<String, Int>) {
    a.takeMap(ok)
    a.takeMap(m) // ERROR type mismatch
}
