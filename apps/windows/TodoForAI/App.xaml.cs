using System;
using System.IO;
using System.IO.Pipes;
using System.Linq;
using System.Threading;
using System.Threading.Tasks;
using System.Windows;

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

        single = new Mutex(initiallyOwned: true, MutexName, out var first);
        if (!first)
        {
            SendToRunningCopy(e.Args);
            Shutdown();
            return;
        }
        stopListening = new CancellationTokenSource();
        _ = Listen(stopListening.Token);

        tray = new TrayIcon();
        AppState.Shared.Start();
        Updater.StartChecking();

        // The first launch shows the setup window. Launch arguments (same as
        // the Mac app's) open the others.
        if (e.Args.Contains("--show-setup", StringComparer.OrdinalIgnoreCase) || !AppSettings.SetupShown)
            AppWindows.ShowSetup();
        foreach (var arg in e.Args.Where(a => !a.Equals("--show-setup", StringComparison.OrdinalIgnoreCase)))
            AppWindows.Run(arg);
    }

    /// <summary>A second launch: hand the arguments (or --show-list) to the
    /// running copy and quit.</summary>
    static void SendToRunningCopy(string[] args)
    {
        var commands = args.Where(a => a.StartsWith("--")).ToArray();
        if (commands.Length == 0) commands = ["--show-list"];
        try
        {
            using var pipe = new NamedPipeClientStream(".", PipeName, PipeDirection.Out, PipeOptions.CurrentUserOnly);
            pipe.Connect(3000);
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
        stopListening?.Cancel();
        tray?.Dispose();
        single?.Dispose();
        base.OnExit(e);
    }
}
