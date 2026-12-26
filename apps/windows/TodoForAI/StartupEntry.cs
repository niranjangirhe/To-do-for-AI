using System;
using Microsoft.Win32;
using TodoForAI.Core;

namespace TodoForAI;

/// <summary>
/// Opens the app in the tray when the user signs in, through HKCU\...\Run,
/// so Task Manager and Windows Settings list it under Startup apps. The
/// server has its own scheduled task and starts without this; only when a
/// policy blocks that task does the server depend on the app being open (W2).
/// </summary>
public static class StartupEntry
{
    const string RunKey = @"Software\Microsoft\Windows\CurrentVersion\Run";
    const string ApprovedKey = @"Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run";
    // The app's old name; under a new one, the old entry would stay behind.
    const string ValueName = "To-do for AI";

    /// <summary>Started by Windows at sign-in, not by the user: no window.</summary>
    public const string Background = "--background";

    static string Command => $"\"{Environment.ProcessPath}\" {Background}";

    /// <summary>Only the installed app: a test copy or a build folder must
    /// not take the entry over.</summary>
    public static bool Available => !AppState.SideBySide && Updater.IsInstalled;

    /// <summary>The app opens at the next sign-in.</summary>
    public static bool IsOn => Available && Read(RunKey) is string && !Blocked;

    /// <summary>Switched off in Task Manager or Windows Settings.</summary>
    public static bool IsBlocked => Available && Read(RunKey) is string && Blocked;

    static bool Blocked => StartAtSignIn.IsBlocked(Read(ApprovedKey) as byte[]);

    /// <summary>At launch: adds the entry the first time, corrects an old
    /// one, and otherwise leaves the user's choice alone.</summary>
    public static void Match()
    {
        if (!Available) return;
        try
        {
            if (StartAtSignIn.ShouldWrite(AppSettings.StartupEntryWritten, Read(RunKey) as string, Command)) Write();
            AppSettings.StartupEntryWritten = true;
        }
        catch (Exception e) { Updater.Log("startup entry: " + e.Message); }
    }

    /// <summary>The user's choice in Settings. Turning it on also lifts
    /// Windows' own switch, or it would stay off.</summary>
    public static void Set(bool on)
    {
        if (!Available) return;
        Delete(ApprovedKey);
        if (on) Write(); else Delete(RunKey);
        AppSettings.StartupEntryWritten = true;
    }

    /// <summary>For uninstalling: nothing stays behind.</summary>
    public static void Remove()
    {
        if (AppState.SideBySide) return;
        Delete(RunKey);
        Delete(ApprovedKey);
    }

    static void Write()
    {
        using var key = Registry.CurrentUser.CreateSubKey(RunKey);
        key.SetValue(ValueName, Command);
    }

    static object? Read(string path)
    {
        try
        {
            using var key = Registry.CurrentUser.OpenSubKey(path);
            return key?.GetValue(ValueName);
        }
        catch (Exception) { return null; }
    }

    static void Delete(string path)
    {
        using var key = Registry.CurrentUser.OpenSubKey(path, writable: true);
        key?.DeleteValue(ValueName, throwOnMissingValue: false);
    }
}
