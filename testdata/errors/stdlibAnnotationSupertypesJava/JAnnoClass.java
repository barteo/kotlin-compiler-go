import java.lang.annotation.Annotation;

public class JAnnoClass implements java.lang.annotation.Documented {
    @Override
    public Class<? extends Annotation> annotationType() { return getClass(); }
}
