@Target(AnnotationTarget.TYPE)
annotation class Ann

interface I

class Plain : @Ann I
class Targeted : @field:Ann I // ERROR annotations on superclasses are meaningless
