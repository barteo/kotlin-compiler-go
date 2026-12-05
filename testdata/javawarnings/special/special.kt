// kotlinc: -Xjsr305=ignore -Xjsr305=@NeverNull:warn
// -Xjsr305=@fq.Name:level sets one annotation's level, whatever the
// global one is.

fun use(j: J) {
    j.maybe().length
    j.take(null) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
}
