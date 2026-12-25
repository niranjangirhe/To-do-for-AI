using System;
using System.Diagnostics;
using System.IO;
using System.Linq;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Threading;
using Velopack;
using Velopack.Sources;

namespace TodoForAI;

/// <summary>
/// Updates from the GitHub releases, through Velopack (WINDOWS-APP-PLAN W3).
/// Checks a minute after launch and then daily, and on "Check for updates".
///
/// Windows won't replace a running program, and the app folder has three
/// that keep running after the app quits: todow.exe (the server, run by the
/// scheduled task), postgres.exe and its DLLs. Before Velopack swaps the
/// folder, the server is stopped cleanly and the task removed, so an agent
/// can't start it again from this folder; then anything still running from
/// the folder is ended. The new version registers the task again when it
/// starts. Agents keep working throughout: they run the copy of todo.exe in
/// %LOCALAPPDATA%\Programs\todo-for-ai\bin, which is outside this folder.
/// </summary>
public static class Updater
{
    public const string Repository = "https://github.com/niranjangirhe/To-do-for-AI";

    static UpdateManager? manager;
    static UpdateInfo? ready;
    static DispatcherTimer? timer;

    /// <summary>Testing only: a folder or web address with Velopack
    /// packages (vpk pack's output) to update from instead of GitHub.</summary>
    public const string SourceEnv = "TODO_FOR_AI_UPDATES";

    static UpdateManager Manager => manager ??= Environment.GetEnvironmentVariable(SourceEnv) is { Length: > 0 } source
        ? new UpdateManager(source)
        : new UpdateManager(new GithubSource(Repository, null, false));

    /// <summary>False when running from a build folder rather than the
    /// installed app; there is nothing to update then.</summary>
    public static bool IsInstalled
    {
        get
        {
            try { return Manager.IsInstalled; } catch { return false; }
        }
    }

    public static string? InstalledVersion
    {
        get
        {
            try { return IsInstalled ? Manager.CurrentVersion?.ToString() : null; } catch { return null; }
        }
    }

    /// <summary>Appends a line to logs\app.log in the data folder, so update
    /// problems that show no window (the daily check) can be found.</summary>
    public static void Log(string line)
    {
        try
        {
            var home = Environment.GetEnvironmentVariable("TODO_FOR_AI_HOME") is { Length: > 0 } h
                ? h : Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), "todo-for-ai");
            var dir = Path.Combine(home, "logs");
            Directory.CreateDirectory(dir);
            File.AppendAllText(Path.Combine(dir, "app.log"), $"{DateTime.Now:yyyy-MM-dd HH:mm:ss} {line}{Environment.NewLine}");
        }
        catch
        {
            // Logging must never break the app.
        }
    }

    public static void StartChecking()
    {
        Log($"app started, installed={IsInstalled}, version={InstalledVersion}, source={Environment.GetEnvironmentVariable(SourceEnv) ?? "GitHub"}");
        if (!IsInstalled) return;
        timer = new DispatcherTimer { Interval = TimeSpan.FromMinutes(1) };
        timer.Tick += async (_, _) =>
        {
            timer.Interval = TimeSpan.FromDays(1);
            await Check(userAsked: false);
        };
        timer.Start();
    }

    /// <summary>Looks for a newer release and downloads it. Asks before
    /// installing, since installing restarts the app and the server.</summary>
    static bool asking;

    public static async Task Check(bool userAsked)
    {
        Log($"update check (asked: {userAsked})");
        if (!IsInstalled)
        {
            if (userAsked) Tell("Updates work in the installed app, not in a build folder.");
            return;
        }
        try
        {
            if (ready == null)
            {
                var info = await Manager.CheckForUpdatesAsync();
                Log("found: " + (info?.TargetFullRelease.Version.ToString() ?? "nothing newer"));
                if (info == null)
                {
                    if (userAsked) Tell($"To-do for AI {InstalledVersion} is the latest version.");
                    return;
                }
                await Manager.DownloadUpdatesAsync(info);
                ready = info;
                Log("downloaded");
            }
            // One question at a time: the daily check can come round while
            // the user is still looking at the window from "Check now".
            if (asking) return;
            asking = true;
            var version = ready.TargetFullRelease.Version;
            bool answer;
            try
            {
                answer = AppDialog.Ask(null, $"Install To-do for AI {version}?",
                    "It is downloaded and ready. The app and its server restart, which takes a few seconds; agents reconnect by themselves.",
                    "Install now", "Later");
            }
            finally
            {
                asking = false;
            }
            Log("install now: " + answer);
            if (answer) await Install(ready);
        }
        catch (Exception e)
        {
            Log("update failed: " + e);
            // Offline, Windows' own words say nothing to a user.
            if (userAsked) Tell(e is System.Net.Http.HttpRequestException { StatusCode: null }
                ? "GitHub, where updates come from, can’t be reached. Check the internet connection and try again."
                : Core.FormModel.Sentence(e.Message), error: true);
        }
    }

    static async Task Install(UpdateInfo info)
    {
        // Cleanly first: the database shuts down properly and the task is
        // gone, so nothing starts the server again from this folder.
        try { await TodoCli.Run("server", "disable"); } catch (Exception e) { Log("server disable: " + e.Message); }
        EndProcessesInAppFolder();
        Log("applying " + info.TargetFullRelease.Version);
        Manager.ApplyUpdatesAndRestart(info);
    }

    /// <summary>Ends every program running from the app folder except this
    /// one (a server or database left running), and waits for them to exit,
    /// so their files can be replaced or deleted. Ending Postgres this way is
    /// safe: it replays its write-ahead log at the next start.</summary>
    public static void EndProcessesInAppFolder()
    {
        var folder = Path.TrimEndingDirectorySeparator(AppContext.BaseDirectory) + Path.DirectorySeparatorChar;
        var self = Environment.ProcessId;
        foreach (var p in Process.GetProcesses())
        {
            using (p)
            {
                if (p.Id == self) continue;
                string? path;
                try { path = p.MainModule?.FileName; } catch { continue; } // other users' or protected processes
                if (path == null || !path.StartsWith(folder, StringComparison.OrdinalIgnoreCase)) continue;
                try
                {
                    p.Kill(entireProcessTree: true);
                    p.WaitForExit(10_000);
                }
                catch
                {
                    // Already gone.
                }
            }
        }
    }

    /// <summary>
    /// Removes the app itself (shortcuts, the app folder, its Apps &amp;
    /// features entry) with Velopack's Update.exe, after this app quits:
    /// Update.exe can't delete a running TodoForAI.exe. Returns false in a
    /// build folder, which has no Update.exe.
    /// </summary>
    public static bool RemoveAppAfterQuit()
    {
        if (!IsInstalled) return false;
        var update = Path.GetFullPath(Path.Combine(AppContext.BaseDirectory, "..", "Update.exe"));
        if (!File.Exists(update)) return false;
        // ping waits about 3 seconds without needing a console (timeout does).
        Process.Start(new ProcessStartInfo("cmd.exe")
        {
            // Not ArgumentList: it writes inner quotes as \", which cmd doesn't
            // understand. With /s, cmd removes only the outermost quotes.
            Arguments = $"/d /s /c \"ping -n 4 127.0.0.1 >nul & \"{update}\" uninstall --silent\"",
            CreateNoWindow = true,
            UseShellExecute = false,
            WorkingDirectory = Path.GetTempPath(),
        });
        return true;
    }

    static void Tell(string text, bool error = false) => AppDialog.Tell(null, error ? "Couldn’t check for updates" : "Updates", text);
}
