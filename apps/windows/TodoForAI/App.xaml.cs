using System;
using System.IO;
using System.IO.Pipes;
using System.Linq;
using System.Threading;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Shell;
using System.Windows.Threading;

namespace TodoForAI;

/// <summary>
/// To-do for AI for Windows: lives in the tray; the list opens in a window.
/// One copy per user: launching it again (Start menu, a second double
/// click) passes its arguments to the running copy, which shows the list
/// by default.
/// </summary>
public partial class App : Application
{
    /// <summary>A copy with its own data folder (testing) runs beside the
    /// normal one.</summary>
    static readonly string Instance = AppState.SideBySide
        ? "." + Convert.ToHexString(System.Security.Cryptography.SHA256.HashData(
            System.Text.Encoding.UTF8.GetBytes(Environment.GetEnvironmentVariable("TODO_FOR_AI_HOME")!.ToLowerInvariant())))[..12]
        : "";
    static readonly string MutexName = @"Local\TodoForAI.App" + Instance;
    /// <summary>Pipe names are machine-wide, so the user name keeps two
    /// accounts on one PC apart; CurrentUserOnly also refuses other users.</summary>
    static readonly string PipeName = "TodoForAI.App." + Environment.UserName + Instance;

    Mutex? single;
    CancellationTokenSource? stopListening;
    TrayIcon? tray;

    protected override void OnStartup(StartupEventArgs e)
    {
        base.OnStartup(e);

        // Windows started the app because a notification was used; it tells
        // which one through COM (Notifications.cs), so no window opens here.
        var forNotification = e.Args.Contains(Notifications.LaunchArgument, StringComparer.OrdinalIgnoreCase);

        single = new Mutex(initiallyOwned: true, MutexName, out var first);
        if (!first)
        {
            if (!forNotification) SendToRunningCopy(e.Args);
            Shutdown();
            return;
        }
        // Uninstalling forgets that setup was shown but keeps the list. Look
        // before `todo` runs: it makes the data folder.
        var reinstalled = !AppSettings.SetupShown && File.Exists(Path.Combine(Core.ServerConfig.DefaultHome, "config.toml"));
        stopListening = new CancellationTokenSource();
        _ = Listen(stopListening.Token);

        var appId = AppIdentity();
        Theme.Start(this);
        tray = new TrayIcon();
        Hub.Shared.Start(appId);
        AppState.Shared.Start();
        Updater.StartChecking();
        AddJumpList();
        _ = Task.Run(Hub.RemoveOldWebData);
        DispatcherUnhandledException += KeepRunning;
        if (forNotification) return;

        // Opening the app always shows a window: setup the first time, the
        // question about the old list after a reinstall, else the list. Only
        // a start at log on is quiet (StartupEntry). Launch arguments (same
        // as the Mac app's) open the others.
        var shown = false;
        if (e.Args.Contains("--show-setup", StringComparer.OrdinalIgnoreCase) || !AppSettings.SetupShown)
        {
            AppWindows.ShowSetup(welcomeBack: reinstalled);
            shown = true;
        }
        foreach (var arg in e.Args.Where(a => !a.Equals("--show-setup", StringComparison.OrdinalIgnoreCase)))
            shown |= AppWindows.Run(arg);
        if (!shown && !e.Args.Contains(StartupEntry.Background, StringComparer.OrdinalIgnoreCase)) AppWindows.ShowList();
    }

    int mistakes;

    /// <summary>A mistake in one window shouldn't take down the tray app,
    /// which keeps the server running. It is said once and logged; when
    /// they don't stop, the app does.</summary>
    void KeepRunning(object sender, DispatcherUnhandledExceptionEventArgs e)
    {
        Updater.Log("unexpected: " + e.Exception);
        if (++mistakes > 20) return;
        e.Handled = true;
        if (mistakes == 1)
            Dispatcher.BeginInvoke(() => MessageBox.Show(
                "Something went wrong in To-do for AI. Your to-dos are safe.\n\n" + e.Exception.Message + "\n\nThe details are in logs\\app.log in the data folder (Settings, General, Data).",
                "To-do for AI", MessageBoxButton.OK, MessageBoxImage.Warning));
    }

    /// <summary>A test copy beside the installed app must not share its
    /// taskbar button or notifications.</summary>
    static string AppIdentity()
    {
        var own = "TodoForAI" + (Instance.Length > 0 ? Instance : ".Development");
        return Native.AppId(own, always: AppState.SideBySide);
    }

    /// <summary>Right click on the taskbar button: New to-do. It starts the
    /// app again, which passes the argument to this copy.</summary>
    void AddJumpList()
    {
        if (AppState.SideBySide || Environment.ProcessPath is not { } program) return;
        try
        {
            var list = new JumpList { ShowFrequentCategory = false, ShowRecentCategory = false };
            list.JumpItems.Add(new JumpTask
            {
                Title = "New to-do", Description = "Opens Quick add",
                ApplicationPath = program, IconResourcePath = program, Arguments = "--quick-add",
            });
            JumpList.SetJumpList(this, list);
            list.Apply();
        }
        catch (Exception e) { Updater.Log("jump list: " + e.Message); }
    }

    /// <summary>A second launch: hand the arguments (or --show-list) to the
    /// running copy and quit.</summary>
    static void SendToRunningCopy(string[] args)
    {
        if (args.Contains(StartupEntry.Background, StringComparer.OrdinalIgnoreCase)) return;
        var commands = args.Where(a => a.StartsWith("--")).ToArray();
        if (commands.Length == 0) commands = ["--show-list"];
        try
        {
            using var pipe = new NamedPipeClientStream(".", PipeName, PipeDirection.Out, PipeOptions.CurrentUserOnly);
            pipe.Connect(3000);
            // This copy was just started by the user, so it may come to the
            // front; pass that on, or the window opens without the keyboard.
            Native.AllowSetForegroundWindow(-1);
            using var w = new StreamWriter(pipe);
            foreach (var c in commands) w.WriteLine(c);
        }
        catch
        {
            // The running copy is just starting or quitting; nothing to do.
        }
    }

    async Task Listen(CancellationToken stop)
    {
        while (!stop.IsCancellationRequested)
        {
            try
            {
                using var pipe = new NamedPipeServerStream(PipeName, PipeDirection.In, 1,
                    PipeTransmissionMode.Byte, PipeOptions.Asynchronous | PipeOptions.CurrentUserOnly);
                await pipe.WaitForConnectionAsync(stop);
                using var r = new StreamReader(pipe);
                while (await r.ReadLineAsync(stop) is { } line)
                {
                    var command = line.Trim();
                    Updater.Log("from a second launch: " + command);
                    await Dispatcher.InvokeAsync(() => AppWindows.Run(command));
                }
            }
            catch (OperationCanceledException)
            {
                return;
            }
            catch (IOException)
            {
                // A client that went away mid-message; wait for the next.
            }
        }
    }

    protected override void OnExit(ExitEventArgs e)
    {
        // Quit leaves the server running: agents keep using it (Mac Q4).
        AppState.Shared.Stop();
        if (tray != null) Hub.Shared.Stop();
        stopListening?.Cancel();
        tray?.Dispose();
        single?.Dispose();
        base.OnExit(e);
    }
}
