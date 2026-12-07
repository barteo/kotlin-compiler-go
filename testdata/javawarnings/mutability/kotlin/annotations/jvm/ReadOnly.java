package kotlin.annotations.jvm;

import java.lang.annotation.*;

@Target({ElementType.METHOD, ElementType.FIELD, ElementType.PARAMETER})
public @interface ReadOnly {
}
