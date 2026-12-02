import org.chromium.build.annotations.*;

public class MarkedMembers {
    @NullMarked
    public String markedProduce() { return ""; }

    @NullMarked
    public void markedConsume(String arg) {}

    public String unannotatedProduce() { return ""; }

    public void unannotatedConsume(String arg) {}

    @NullMarked
    public MarkedMembers(String arg) {}

    public MarkedMembers() {}
}
