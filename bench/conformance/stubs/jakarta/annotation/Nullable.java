// A stub of jakarta.annotation.Nullable, with the retention of
// jakarta.annotation-api 2.1's, which kotlinc's test infrastructure takes
// from Maven (see foreignStubs in bench/conformance/foreign.go).
package jakarta.annotation;

import java.lang.annotation.Documented;
import java.lang.annotation.Retention;
import java.lang.annotation.RetentionPolicy;

@Documented
@Retention(RetentionPolicy.RUNTIME)
public @interface Nullable {
}
