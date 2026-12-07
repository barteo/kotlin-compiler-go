// A stub of Vert.x's io.vertx.codegen.annotations.Nullable, with the
// target and retention of vertx-codegen 4.5's, which kotlinc's test
// infrastructure takes from Maven (see foreignStubs in bench/conformance/foreign.go).
package io.vertx.codegen.annotations;

import java.lang.annotation.ElementType;
import java.lang.annotation.Retention;
import java.lang.annotation.RetentionPolicy;
import java.lang.annotation.Target;

@Target(ElementType.TYPE_USE)
@Retention(RetentionPolicy.RUNTIME)
public @interface Nullable {
}
