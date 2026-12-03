// inline has no effect on a primary constructor's property, whose
// accessors read its field: Kotlin 2.5 reports both the property
// (INLINE_PROPERTY_WITH_BACKING_FIELD_DEPRECATION_ERROR, where it begins)
// and the modifier (WRONG_MODIFIER_TARGET).
class G(
    inline val a: String, // ERROR inline property cannot have a backing field
    private inline var b: Int, // ERROR modifier 'inline' is not applicable to 'value parameter'
)
