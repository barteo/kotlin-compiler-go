import org.jspecify.annotations.NullMarked;
import org.jspecify.annotations.Nullable;

// A supertype's type argument annotated: E is SelfN?, outside Self's bound.
@NullMarked
public class SelfN extends Self<@Nullable SelfN> {}
