namespace TodoForAI.Core;

/// <summary>How the list window arranges itself, from its width alone
/// (device-independent pixels).</summary>
public readonly record struct Layout(bool Narrow, bool NavCompact, bool Labels, double NavWidth, double ListWidth)
{
    public const double NarrowBelow = 720, CompactBelow = 1040;

    public static Layout For(double width)
    {
        if (width < NarrowBelow) return new(Narrow: true, NavCompact: false, Labels: false, NavWidth: 0, ListWidth: 0);
        if (width < CompactBelow)
            // Half of a 1920-pixel screen: icons only, so the list and the
            // to-do keep most of their width.
            return new(false, NavCompact: true, Labels: width >= 900, NavWidth: 52, ListWidth: width < 860 ? 290 : 330);
        return new(false, false, true, 232, width < 1160 ? 340 : 380);
    }
}
