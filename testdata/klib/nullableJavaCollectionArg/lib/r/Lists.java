package r;

import java.util.ArrayList;
import java.util.List;

public class Lists {
    public static List<String> nonEmpty(Response<List<String>> response) {
        List<String> out = new ArrayList<>();
        for (String s : response.body()) {
            if (!s.isEmpty()) {
                out.add(s);
            }
        }
        return out;
    }
}
