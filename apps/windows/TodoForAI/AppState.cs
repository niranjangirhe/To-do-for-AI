using System;
using System.Collections.Generic;
using System.Threading.Tasks;
using System.Windows.Threading;

namespace TodoForAI;

/// <summary>
/// What the tray shows: the result of `todo status --json`, refreshed every
/// 15 seconds and after every action. Same behaviour as the Mac app's
/// AppState; server upkeep (the scheduled task) comes in build step 5.
/// </summary>
public sealed class AppState
{
    public static AppState Shared { get; } = new();

    public InstallStatus? Status { get; private set; }
    public string? LastError { get; private set; }
    public bool Busy { get; private set; }

    /// <summary>Raised on the UI thread after Status, LastError or Busy change.</summary>
    public event Action? Changed;

    readonly DispatcherTimer timer;

    AppState()
    {
        // Cheap (one short process), and keeps the tray icon honest if the
        // server stops while the menu is closed.
        timer = new DispatcherTimer { Interval = TimeSpan.FromSeconds(15) };
        timer.Tick += async (_, _) => await Refresh();
    }

    public void Start()
    {
        timer.Start();
        _ = Refresh();
    }

    public void Stop() => timer.Stop();

    public string? Problem => LastError ?? Status?.Problem;

    public bool IsLocal => Status?.Mode != "remote";

    public string StatusLine
    {
        get
        {
            var s = Status;
            if (s == null) return LastError == null ? "Checking…" : "Not available";
            var state = s.Running ? "Running" : (s.Mode == "remote" ? "Not reachable" : "Stopped");
            var version = s.ServerVersion != null ? $" · v{s.ServerVersion}" : "";
            return $"{state} · {s.Mode}{version}";
        }
    }

    public async Task Refresh()
    {
        try
        {
            Status = await TodoCli.Status();
            LastError = null;
        }
        catch (Exception e)
        {
            LastError = e.Message;
        }
        Changed?.Invoke();
    }

    /// <summary>Adds or removes the To-do for AI bridge in an agent's config.</summary>
    public Task SetAgent(AgentStatus agent, bool enabled) =>
        Perform(enabled ? ["setup", agent.Agent] : ["setup", "--remove", agent.Agent]);

    // Quit leaves the server running for agents; stopping is separate (Mac Q4).
    public Task StopServer() => Perform(["server", "stop"]);
    public Task StartServer() => Perform(["server", "start"]);

    public Task UseLocal() => Perform(["config", "set", "mode", "local"]);

    async Task Perform(IEnumerable<string> args, string? input = null)
    {
        Busy = true;
        Changed?.Invoke();
        string? failure = null;
        try
        {
            await TodoCli.Run(args, input);
        }
        catch (Exception e)
        {
            failure = e.Message;
            System.Media.SystemSounds.Beep.Play();
        }
        Busy = false;
        await Refresh();
        // After Refresh(), which clears errors when status works.
        if (failure != null)
        {
            LastError = failure;
            Changed?.Invoke();
        }
    }
}
