using System;
using System.Diagnostics;
using System.IO;
using Velopack;

namespace TodoForAI;

/// <summary>
/// Entry point. Velopack runs first: the installer and updater start the
/// app with hook arguments (--veloapp-…), which it handles and then exits
/// without showing anything.
/// </summary>
public static class Program
{
    [STAThread]
    public static void Main(string[] args)
    {
        VelopackApp.Build()
            // An update answered with "Later" is on disk already. By default
            // Velopack would install it at the next launch without asking,
            // and end a copy that is running. The app asks again instead.
            .SetAutoApplyOnStartup(false)
            // Apps & features → Uninstall. Run what Settings → Uninstall runs,
            // keeping the items (the uninstaller asks nothing). Velopack
            // allows 30 seconds and shows no window.
            .OnBeforeUninstallFastCallback(_ => RunTodoUninstall())
            .Run();

        var app = new App();
        app.InitializeComponent();
        app.Run();
    }

    /// <summary>`todo uninstall`: stops the server and its database, removes
    /// the scheduled task, agent entries and the todo command. Blocking, for
    /// the uninstall hook, which has no UI thread to await on.</summary>
    static void RunTodoUninstall()
    {
        var todo = Path.Combine(AppContext.BaseDirectory, "todo.exe");
        if (!File.Exists(todo)) return;
        try
        {
            using var p = Process.Start(new ProcessStartInfo(todo, "uninstall")
            {
                CreateNoWindow = true,
                UseShellExecute = false,
                RedirectStandardOutput = true,
                RedirectStandardError = true,
            });
            if (p == null) return;
            p.StandardOutput.ReadToEndAsync();
            p.StandardError.ReadToEndAsync();
            if (!p.WaitForExit(TimeSpan.FromSeconds(25))) p.Kill(entireProcessTree: true);
        }
        catch
        {
            // Nothing to show it to; Velopack removes the app either way.
        }
        Updater.EndProcessesInAppFolder();
        try { StartupEntry.Remove(); AppSettings.Remove(); } catch { }
        try { Notifications.Unregister(); } catch { }
        Hub.RemoveOldWebData();
    }
}
