package d;

public interface JavaDefaults {
    int required(String s);

    default int optional(String s) {
        return required(s) + 1;
    }
}
