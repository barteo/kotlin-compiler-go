package kotlin.annotations.jvm;

import java.lang.annotation.Retention;
import java.lang.annotation.RetentionPolicy;

// A stub of kotlin-annotations-jvm's UnderMigration.
@Retention(RetentionPolicy.CLASS)
public @interface UnderMigration {
    MigrationStatus status();
}
