package exposed;

import java.util.List;

// Calls the boxed forms that @JvmExposeBoxed adds (see values.kt).
public class Callers {
    public static String run() {
        StringBuilder sb = new StringBuilder();
        sb.append(ValuesKt.makeCode().getCode()).append(' ');
        sb.append(ValuesKt.length(new Code("four"))).append(' ');
        sb.append(ValuesKt.wrapped().getCode()).append(ValuesKt.wrapped("x").getCode())
                .append(ValuesKt.wrapped("x", "y").getCode()).append(' ');
        sb.append(ValuesKt.repeat(new Code("ab"), 2).getCode()).append(' ');
        sb.append(ValuesKt.topCode().getCode()).append(' ');

        Count c = new Count(2);
        Count d = new Count();
        sb.append(c.getN()).append(d.getN()).append(new Count("hello").getN()).append(' ');
        sb.append(c.getTwice()).append(' ').append(c.plus(d).getN()).append(' ').append(c.compareTo(d)).append(' ');
        try {
            new Count(-1);
        } catch (IllegalArgumentException e) {
            sb.append(e.getMessage()).append(' ');
        }

        Holder h = new Holder(new Code("h"), new Count(5));
        h.setCount(new Count(6));
        sb.append(h.getCode().getCode()).append(h.getCount().getN()).append(' ');
        sb.append(h.rename(new Code("r"))).append(' ').append(new Holder("s")).append(' ');
        sb.append(new Defaults(new Code("e"))).append(' ').append(new Defaults(new Code("f"), 2)).append(' ');

        Pair2 p = new Pair2(new Code("p"), 1);
        sb.append(p.component1().getCode()).append(p.copy(new Code("q"), 2).getC().getCode()).append(' ');

        sb.append(Statics.make().getCode()).append(' ');
        Statics.setCurrent(new Code("set"));
        sb.append(Statics.getCurrent().getCode()).append(' ');
        sb.append(Single.make().getCode());
        return sb.toString();
    }

    public static Code code(String s) {
        return new Code(s);
    }

    public static Code identity(Code c) {
        return c;
    }

    public static Count count(Count c) {
        return c.plus(c);
    }

    public static List<Code> codes() {
        return List.of(new Code("x"), new Code("y"));
    }
}
