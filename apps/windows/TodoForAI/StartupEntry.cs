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
    const string ValueName = "Fetchup";
    /// <summary>The entry's name before 0.6; Match renames it.</summary>
    const string OldName = "To-do for AI";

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
            RenameOld();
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

    /// <summary>Also takes along whether the user switched it off.</summary>
    static void RenameOld()
    {
        foreach (var path in new[] { ApprovedKey, RunKey })
        {
            using var key = Registry.CurrentUser.OpenSubKey(path, writable: true);
            if (key?.GetValue(OldName) is not { } value) continue;
            if (key.GetValue(ValueName) == null) key.SetValue(ValueName, value, key.GetValueKind(OldName));
            key.DeleteValue(OldName, throwOnMissingValue: false);
        }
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
        key?.DeleteValue(OldName, throwOnMissingValue: false);
    }
}
