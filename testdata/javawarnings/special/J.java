public class J {
    @MaybeNull public String maybe() { return null; }
    @NeverNull public void take(@NeverNull J nn) {}
}
