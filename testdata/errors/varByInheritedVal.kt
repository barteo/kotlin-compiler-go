interface IVar {
    var a: String
}
open class CVal {
    val a: String = ""
}
open class CVar {
    var a: String = ""
}

class ByVal : CVal(), IVar // ERROR class 'ByVal' overrides 'var' property 'a' of IVar with inherited 'val' property 'a' of CVal
class ByVar : CVar(), IVar
