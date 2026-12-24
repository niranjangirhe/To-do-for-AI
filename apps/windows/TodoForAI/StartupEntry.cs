using System;
using Microsoft.Win32;

namespace TodoForAI;

/// <summary>
/// The fallback for W2: when Windows won't let the app register the
/// scheduled task (a policy can block it), the app starts at log on from
/// HKCU\...\Run and keeps the server running itself while it is open.
/// </summary>
public static class StartupEntry
{
    const string RunKey = @"Software\Microsoft\Windows\CurrentVersion\Run";
    const string ValueName = "To-do for AI";

    /// <summary>Started by Windows at log on, not by the user: no window.</summary>
    public const string Background = "--background";

    static string Command => $"\"{Environment.ProcessPath}\" {Background}";

    public static bool IsSet
    {
        get
        {
            using var key = Registry.CurrentUser.OpenSubKey(RunKey);
            return key?.GetValue(ValueName) is string s && s == Command;
        }
    }

    public static void Set()
    {
        using var key = Registry.CurrentUser.CreateSubKey(RunKey);
        key.SetValue(ValueName, Command);
    }

    public static void Remove()
    {
        using var key = Registry.CurrentUser.OpenSubKey(RunKey, writable: true);
        if (key?.GetValue(ValueName) != null) key.DeleteValue(ValueName);
    }
}
