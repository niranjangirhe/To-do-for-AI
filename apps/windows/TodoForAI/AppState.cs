using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using System.Threading;
using System.Threading.Tasks;
using System.Windows.Threading;
using TodoForAI.Core;

namespace TodoForAI;

/// <summary>
/// What the tray shows: the result of `todo status --json`, refreshed every
/// 15 seconds and after every action. It also keeps the server running
/// (WINDOWS-APP-PLAN W2), the way the Mac app's AppState does with launchd:
/// a scheduled task runs the app's own todow.exe.
/// </summary>
public sealed class AppState : IListWork
{
    public static AppState Shared { get; } = new();

    public InstallStatus? Status { get; private set; }
    public string? LastError { get; private set; }
    /// <summary>The last action's result, shown in the window that started it.</summary>
    public string? Message { get; private set; }
    public bool Busy { get; private set; }

    /// <summary>The scheduled task couldn't be registered, so the server
    /// runs while the app is open, which it is from sign-in on unless the
    /// user turned that off (StartupEntry).</summary>
    public bool Fallback { get; private set; }

    /// <summary>Run with its own data folder (TODO_FOR_AI_HOME), as in
    /// testing: `todo` then leaves the per-user task, the todo command and
    /// agents alone, and the app leaves its startup entry alone.</summary>
    public static bool SideBySide => !string.IsNullOrEmpty(Environment.GetEnvironmentVariable("TODO_FOR_AI_HOME"));

    /// <summary>Raised on the UI thread after any property changes.</summary>
    public event Action? Changed;

    readonly DispatcherTimer timer;
    bool refreshing, refreshAgain;

    /// <summary>The connection mode the task was last matched to.</summary>
    bool serviceMatched;
    /// <summary>Server versions this launch already tried to replace, so a
    /// server that keeps coming back as another version isn't restarted in
    /// a loop.</summary>
    readonly HashSet<string> replacedVersions = [];
    DateTime? lastStartAttempt;
    bool reregistered;
    /// <summary>When the user stopped the server, so KeepServerCurrent
    /// leaves it stopped (an agent that needs it still starts it). Cleared
    /// by Start server, or when a status check begun after the stop sees it
    /// running. A check begun before could still see the old server and
    /// clear it, and the app would start the server again (the Mac app's
    /// 0.2 fix).</summary>
    DateTime? userStoppedAt;
    /// <summary>The server is off because the user stopped it here.</summary>
    public bool StoppedByUser => userStoppedAt != null;
    /// <summary>The todo command's copy was refreshed this launch.</summary>
    bool cliRefreshed;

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

    public string StatusLine
    {
        get
        {
            var s = Status;
            if (s == null) return LastError == null ? "Checking…" : "Not available";
            var state = s.Running ? "Running" : "Stopped";
            var version = s.ServerVersion != null ? $" · v{s.ServerVersion}" : "";
            var place = s.Place == ListPlace.ThisPc ? "on this PC" : "online list";
            return $"{state} · {place}{version}";
        }
    }

    public async Task Refresh()
    {
        if (Switching) return; // checks again when it is done
        // One at a time: the timer can fire while an action's refresh runs.
        // A refresh asked for meanwhile runs once more afterwards, so an
        // action always shows its result.
        if (refreshing)
        {
            refreshAgain = true;
            return;
        }
        refreshing = true;
        try
        {
            do
            {
                refreshAgain = false;
                await RefreshOnce();
            } while (refreshAgain);
        }
        finally
        {
            refreshing = false;
            Changed?.Invoke();
        }
    }

    async Task RefreshOnce()
    {
        var began = DateTime.Now;
        try
        {
            Status = await TodoCli.Status();
            LastError = null;
        }
        catch (Exception e)
        {
            LastError = e.Message;
            return;
        }
        if (Switching) return; // it began meanwhile, and waits for this
        if (Status.Running && userStoppedAt is { } stopped && began > stopped)
            userStoppedAt = null;
        if (!serviceMatched) await MatchService();
        else await KeepServerCurrent(Status);
        await RefreshCommandLineTool();
    }

    /// <summary>
    /// The scheduled task runs the server, from this app's own
    /// todow.exe (a task left by another copy, say an older install, is
    /// replaced). Runs at launch.
    /// </summary>
    async Task MatchService()
    {
        serviceMatched = true;
        var s = Status!;
        try
        {
            var program = TodoCli.ServiceProgram;
            if (program == null)
            {
                // A development build without todow.exe next to todo.exe.
                Fallback = true;
            }
            else if (!s.Managed || !SamePath(s.ServiceExe, program))
            {
                try
                {
                    await TodoCli.Run("server", "enable", "--exe", program);
                    Fallback = false;
                }
                catch (Exception e)
                {
                    Fallback = true;
                    LastError = "Couldn't set up the server to start at log on, so it runs while this app is open: " + e.Message;
                }
            }
            else
            {
                Fallback = false;
            }
        }
        catch (Exception e)
        {
            LastError = "Couldn't start the server task: " + e.Message;
        }
        var error = LastError;
        try { Status = await TodoCli.Status(); } catch { }
        LastError = error;
        if (Status != null) await KeepServerCurrent(Status);
    }

    /// <summary>
    /// Once per launch, if the todo command is installed: copy this
    /// version's todo.exe over it. After an app update the copy agents run
    /// is otherwise the old version, and it also learns where this app's
    /// Postgres is. Unchanged files aren't copied.
    /// </summary>
    async Task RefreshCommandLineTool()
    {
        if (cliRefreshed || Status?.Cli == null || !Updater.IsInstalled || SideBySide) return;
        cliRefreshed = true;
        try { await TodoCli.Run("cli", "install"); }
        catch (Exception e) { LastError = "Couldn't update the todo command: " + e.Message; }
    }

    /// <summary>
    /// After an app update the old server keeps running until replaced; a
    /// server started outside the task (an older `todo` on the PATH) can
    /// also hold the port. `todo server restart` stops whichever it is and
    /// starts this version through the task. A server that stopped (its
    /// supervisor was ended, or the task was) is started again.
    /// </summary>
    async Task KeepServerCurrent(InstallStatus s)
    {
        if (!s.Managed && !Fallback) return;
        string[] args;
        if (s.Running && s.ServerVersion is { } running && running != s.Version && replacedVersions.Add(running))
        {
            args = ["server", "restart"];
        }
        else if (!s.Running && userStoppedAt == null && (lastStartAttempt == null || DateTime.Now - lastStartAttempt > TimeSpan.FromMinutes(1)))
        {
            lastStartAttempt = DateTime.Now;
            args = ["server", "start"];
        }
        else
        {
            return;
        }
        // Not Perform(): it calls Refresh(), which would come back here.
        SetBusy(true);
        try
        {
            await TodoCli.Run(args);
            Status = await TodoCli.Status();
        }
        catch (Exception e)
        {
            LastError = e.Message;
            if (s.Managed) await ReregisterOnce();
        }
        finally
        {
            SetBusy(false);
        }
    }

    /// <summary>The task looks registered but can't start the server (say,
    /// its program was moved or deleted): register it again, once per
    /// launch.</summary>
    async Task ReregisterOnce()
    {
        var program = TodoCli.ServiceProgram;
        if (reregistered || program == null) return;
        reregistered = true;
        try
        {
            await TodoCli.Run("server", "disable");
            await TodoCli.Run("server", "enable", "--exe", program);
            Status = await TodoCli.Status();
            LastError = null;
        }
        catch (Exception e)
        {
            LastError = "Couldn't restart the server task: " + e.Message;
        }
    }

    static bool SamePath(string? a, string b) =>
        a != null && string.Equals(Path.GetFullPath(a), Path.GetFullPath(b), StringComparison.OrdinalIgnoreCase);

    void SetBusy(bool busy)
    {
        Busy = busy;
        Changed?.Invoke();
    }

    /// <summary>Adds or removes the To-do for AI bridge in an agent's config.</summary>
    public Task SetAgent(AgentStatus agent, bool enabled) =>
        Perform(enabled ? ["setup", agent.Agent] : ["setup", "--remove", agent.Agent]);

    // Quit leaves the server running for agents; stopping is separate (Mac Q4).
    public async Task StopServer()
    {
        // Until the stop is done, no refresh may clear it.
        userStoppedAt = DateTime.MaxValue;
        await Perform(["server", "stop"]);
        // If the stop failed, the next refresh sees it running and clears it.
        userStoppedAt = DateTime.Now;
    }

    public Task StartServer()
    {
        if (Switching) return Task.CompletedTask; // it starts by itself
        userStoppedAt = null;
        lastStartAttempt = DateTime.Now;
        return Perform(["server", "start"]);
    }

    public Task RestartServer() => Perform(["server", "restart"]);

    /// <summary>How the server starts at log on, for Settings.</summary>
    public string StartsAtLogOn =>
        Status?.Managed == true ? "Yes (scheduled task)"
        : SideBySide ? "No (this is a test copy)"
        : Fallback && StartupEntry.IsOn ? "Yes, through this app (Windows didn't allow a scheduled task)"
        : Fallback ? "No, only when you open this app (Windows didn't allow a scheduled task)"
        : "No";

    /// <summary>Sets up these agents. Named one by one, not `todo setup
    /// all`, which would also rewrite agents already set up, including one
    /// the user pointed at a server URL on purpose.</summary>
    public async Task SetUpAgents(IReadOnlyList<AgentStatus> agents)
    {
        if (agents.Count == 0) return;
        await Perform(["setup", .. agents.Select(a => a.Agent)]);
        if (LastError == null) Note("Agents set up.");
    }

    // Where the list is (IListWork, behind Settings › Your list)

    /// <summary>The server is moving to another list: it is away for a
    /// moment, and nothing may start it or load from it.</summary>
    public bool Switching { get; private set; }

    /// <summary>To-dos were copied into the list in use.</summary>
    public event Action? ListCopied;

    /// <summary>One at a time: several may start and stop the database on
    /// this PC.</summary>
    readonly SemaphoreSlim databaseTurn = new(1, 1);

    async Task<DatabaseAnswer> Database(string[] args, DatabaseTarget? target)
    {
        await databaseTurn.WaitAsync();
        try { return await TodoCli.Database(args, target); }
        finally { databaseTurn.Release(); }
    }

    static string Name(ListPlace place) => place == ListPlace.Online ? "online" : "local";

    public Task<DatabaseAnswer> TestDatabase(ListPlace place, DatabaseTarget? target) =>
        Database(["config", "test", "database", Name(place)], target);

    public Task<DatabaseAnswer> CountNew(ListPlace place, DatabaseTarget? target) =>
        Database(["copy", "--to", Name(place), "--dry-run"], target);

    /// <summary>`todo` tests the list first, restarts the server, and goes
    /// back if the list doesn't open.</summary>
    public Task<DatabaseAnswer> UseDatabase(ListPlace place, DatabaseTarget? target, bool leaveUnsent, bool upgrade) =>
        Switch(() => Database(["config", "set", "database", Name(place), .. leaveUnsent ? ["--leave-unsent"] : Array.Empty<string>(),
            .. upgrade ? ["--upgrade"] : Array.Empty<string>()], target));

    /// <summary>An empty list on this PC in place of the one before (`todo
    /// reset`). An online list isn't deleted, only its address. It refuses
    /// while changes made here aren't online (IsUnsent), unless told to
    /// discard them.</summary>
    public async Task<DatabaseAnswer> StartFresh(bool discardUnsent = false)
    {
        var a = await Switch(() => Database(["reset", "--yes", .. discardUnsent ? ["--discard-unsent"] : Array.Empty<string>()], null));
        // The same address, but another list.
        if (a.Ok) ListCopied?.Invoke();
        return a;
    }

    public async Task<DatabaseAnswer> CopyFrom(ListPlace place, DatabaseTarget? target, bool dryRun)
    {
        if (dryRun) return await Database(["copy", "--from", Name(place), "--dry-run"], target);
        SetBusy(true);
        try
        {
            var a = await Database(["copy", "--from", Name(place)], target);
            if (a.Ok) ListCopied?.Invoke();
            return a;
        }
        finally { SetBusy(false); }
    }

    async Task<DatabaseAnswer> Switch(Func<Task<DatabaseAnswer>> work)
    {
        Message = null;
        Switching = true;
        SetBusy(true);
        try
        {
            // A check that is under way may be starting the server.
            while (refreshing) await Task.Delay(50);
            userStoppedAt = null;
            return await work();
        }
        finally
        {
            Switching = false;
            Busy = false;
            await Refresh();
        }
    }

    // Command-line tool (Windows: a copy in %LOCALAPPDATA%\Programs\todo-for-ai\bin
    // on the user PATH; no admin needed).

    public async Task InstallCommandLineTool()
    {
        await Perform(["cli", "install"]);
        if (LastError == null) Note("Installed: run todo in any new terminal.");
    }

    /// <summary>Sends what isn't online yet. Says what is left and would be
    /// lost with the data on this PC, or null.</summary>
    public async Task<string?> UnsentWarning()
    {
        SetBusy(true);
        // `todo uninstall` checks again, and says so if this didn't work.
        try { return (await Database(["sync"], null)) is { Ok: true, Message.Length: > 0 } a ? a.Message : null; }
        finally { SetBusy(false); }
    }

    /// <summary>
    /// Settings → Uninstall. `todo uninstall` stops the server and its
    /// database, removes the scheduled task, agent entries and the todo
    /// command, and with deleteData the items, settings and logs. Then the
    /// app removes itself (Velopack) and quits. Returns the problems that
    /// kept it from finishing; the app stays when there are any.
    /// </summary>
    public async Task<List<string>> Uninstall(bool deleteData, bool discardUnsent = false)
    {
        timer.Stop();
        SetBusy(true);
        var problems = new List<string>();
        var args = new List<string> { "uninstall" };
        if (deleteData) args.AddRange(["--delete-data", "--yes"]);
        if (discardUnsent) args.Add("--discard-unsent");
        try
        {
            await TodoCli.Run(args);
        }
        catch (Exception e)
        {
            // `todo uninstall` reports each problem on its own line.
            problems.AddRange(e.Message.Split('\n').Select(l => l.Trim())
                .Where(l => l.Length > 0 && !l.StartsWith("finished with problems")));
        }
        try { StartupEntry.Remove(); } catch (Exception e) { problems.Add("Startup entry: " + e.Message); }
        SetBusy(false);
        if (problems.Count > 0)
        {
            timer.Start();
            await Refresh();
            return problems;
        }
        AppSettings.Remove();
        Notifications.Unregister();
        Hub.RemoveOldWebData();
        if (!Updater.RemoveAppAfterQuit())
            Note("Removed. This is a build folder, not the installed app: delete it yourself.");
        System.Windows.Application.Current.Shutdown();
        return problems;
    }

    public void ClearMessage()
    {
        Message = null;
        Changed?.Invoke();
    }

    public void Note(string text, bool appending = false)
    {
        Message = appending && Message != null && !Message.Contains(text) ? Message + " " + text : text;
        Changed?.Invoke();
    }

    async Task Perform(IEnumerable<string> args, string? input = null)
    {
        Message = null;
        SetBusy(true);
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
