import java.util.ListIterator;
import kotlin.jvm.PurelyImplements;

@PurelyImplements("kotlin.collections.MutableListIterator")
public abstract class Iter<T> implements ListIterator<T> {}
