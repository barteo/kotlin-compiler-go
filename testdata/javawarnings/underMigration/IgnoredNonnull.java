import java.lang.annotation.Retention;
import java.lang.annotation.RetentionPolicy;
import javax.annotation.Nonnull;
import javax.annotation.meta.TypeQualifierNickname;
import kotlin.annotations.jvm.MigrationStatus;
import kotlin.annotations.jvm.UnderMigration;

@Retention(RetentionPolicy.RUNTIME)
@Nonnull
@TypeQualifierNickname
@UnderMigration(status = MigrationStatus.IGNORE)
public @interface IgnoredNonnull {}
