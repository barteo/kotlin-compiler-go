package util;

// A Java annotation whose default values hold annotations of the
// program's Kotlin code, which the Kotlin code instantiates.
public @interface Marked {
    Mark mark() default @Mark(id = 1, level = Level.HIGH);
    Mark[] marks() default {@Mark(id = 2), @Mark(id = 3, name = "z", tags = {"a"})};
    int count() default 3;
}
