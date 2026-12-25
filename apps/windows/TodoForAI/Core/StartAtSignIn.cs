namespace TodoForAI.Core;

/// <summary>The rules for opening the app when the user signs in
/// (StartupEntry). On by default, but only the user can turn it on again
/// after it was turned off, here or in Windows.</summary>
public static class StartAtSignIn
{
    /// <summary>At launch: whether to write the startup entry. The first
    /// time, yes. After that a missing entry was removed on purpose; one
    /// that starts something else (an older version wrote it, or the app
    /// moved) is corrected.</summary>
    public static bool ShouldWrite(bool writtenBefore, string? entry, string command) =>
        entry == null ? !writtenBefore : entry != command;

    /// <summary>What Task Manager and Windows Settings keep for a startup
    /// app: the first byte is odd when the user switched it off, and there
    /// is nothing until they touch the switch.</summary>
    public static bool IsBlocked(byte[]? approval) => approval is { Length: > 0 } && (approval[0] & 1) == 1;
}
