using System;
using System.Diagnostics;
using System.IO;
using System.Linq;
using System.Runtime.InteropServices;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Threading;
using Microsoft.Win32;
using TodoForAI.Core;

namespace TodoForAI;

/// <summary>
/// The list for the whole app: one connection and one set of models, which
/// the window, the tray panel, Quick add and the notifications share. It
/// follows AppState (`todo status`) for which server to use.
/// </summary>
public sealed class Hub : IShell
{
    static Hub? shared;
    /// <summary>Made on first use, which has to be on the UI thread.</summary>
    public static Hub Shared => shared ??= new Hub();

    public TodoStore Store { get; } = new();
    public MainModel Main { get; }
    public TrayModel Tray { get; } = new();
    public YourListModel YourList { get; }

    readonly AppState state = AppState.Shared;
    readonly NeedsYouWatcher watcher = new();
    readonly DispatcherTimer askSoon = new() { Interval = TimeSpan.FromMilliseconds(500) };
    readonly DispatcherTimer minute = new() { Interval = TimeSpan.FromMinutes(1) };
    Notifications? notifications;
    Hotkey? hotkey;
    bool running;
    string? problem;
    StoreState listState;
    int cleanedFor = -1;

    Hub()
    {
        Main = new MainModel(Store, this);
        YourList = new YourListModel(state, () => Store.State == StoreState.Ready && Store.OpenItems.Count == 0 && Store.Projects.Count == 0, Main.Sync);
    }

    /// <summary>Shows a plain balloon from the tray icon, and runs the
    /// action when it is clicked.</summary>
    public Action<string, string, Action>? Balloon { get; set; }

    /// <summary>How many to-dos wait for the user.</summary>
    public int NeedsYou => Main.Screen == Screen.Stopped ? 0 : Store.OpenItems.Count(i => Store.GroupOf(i) == Group.NeedsYou);

    public void Start(string appId)
    {
        notifications = Notifications.Start(appId, (arguments, typed) =>
            Application.Current?.Dispatcher.BeginInvoke(() => NotificationUsed(arguments, typed)));
        hotkey = new Hotkey(AppWindows.ShowQuickAdd);
        hotkey.Set(AppSettings.QuickAddKey);
        state.Changed += Follow;
        state.ListCopied += Reload;
        Store.Changed += ListChanged;
        minute.Tick += (_, _) => { Main.Update(); UpdateTray(); };
        minute.Start();
        askSoon.Tick += (_, _) => Notify();
        SystemEvents.PowerModeChanged += Woke;
        Follow();
        UpdateTray();
    }

    public void Stop()
    {
        SystemEvents.PowerModeChanged -= Woke;
        state.Changed -= Follow;
        state.ListCopied -= Reload;
        minute.Stop();
        askSoon.Stop();
        hotkey?.Dispose();
        notifications?.Dispose();
        Store.Close();
    }

    void Woke(object sender, PowerModeChangedEventArgs e)
    {
        if (e.Mode == PowerModes.Resume) Application.Current?.Dispatcher.BeginInvoke(() => Store.RetryNow());
    }

    /// <summary>After every `todo status`: the same server again does
    /// nothing, another one (or its new token) starts over.</summary>
    void Follow()
    {
        var s = state.Status;
        if (state.Switching) Store.Pause();
        else if (s != null)
        {
            Store.Resume();
            // The server on this PC keeps its address with another database.
            var list = s.Place == ListPlace.Online ? $"{s.Database} {s.OnlineAddress}" : "";
            Store.ConnectTo(ServerConfig.Load(string.IsNullOrEmpty(s.DataFolder) ? ServerConfig.DefaultHome : s.DataFolder), list);
        }
        YourList.SetStatus(s?.List, state.Busy);
        Main.SetServer(new ServerInfo(s != null, s?.Running == true, state.Busy, state.StoppedByUser, state.Problem, s?.Place == ListPlace.Online)
        {
            Agents = s?.Agents is { } agents ? Wording.AnyOf(agents.Where(a => a.Configured).Select(a => a.Name).ToList()) : null,
        });
        // It just came up: don't wait for the next attempt.
        var now = s?.Running == true;
        if (now && !running && Store.State != StoreState.Ready) _ = Store.RetryNow();
        running = now;
        // The online database went away or came back; the server sends no
        // event for that.
        if (now && !state.Switching && s!.Problem != problem)
        {
            problem = s.Problem;
            if (problem != null || Store.State != StoreState.Ready) _ = Store.RetryNow();
        }
        UpdateTray();
    }

    void Reload() => _ = Store.RetryNow();

    void ListChanged()
    {
        // The list noticed first that its database is away, or back: Settings
        // shouldn't say otherwise until the next check.
        if (Store.State != listState)
        {
            listState = Store.State;
            if (listState == StoreState.Failed || (listState == StoreState.Ready && problem != null)) _ = state.Refresh();
        }
        UpdateTray();
        Notify();
    }

    void Notify()
    {
        var (asks, ended) = watcher.Look(Store, DateTimeOffset.Now);
        askSoon.IsEnabled = watcher.Waiting;
        foreach (var key in ended) notifications?.Remove(key);
        if (Store.State == StoreState.Ready && cleanedFor != Store.Generation)
        {
            cleanedFor = Store.Generation;
            notifications?.KeepOnly(NeedsYouWatcher.Keys(Store));
        }
        if (!AppSettings.Notifications || AppWindows.ListIsActive) return;
        foreach (var ask in asks)
            if (notifications?.Ask(ask) != true) Balloon?.Invoke(ask.Heading, ask.Text, () => OpenItem(ask.ItemId));
    }

    public void UpdateTray() => Tray.Update(Store, Main, state.Problem, DateTimeOffset.Now);

    /// <summary>Another computer's changes to a shared online list send no
    /// event here while its database sleeps, so look again when the user does.</summary>
    public void WindowActivated()
    {
        if (Store.State == StoreState.Ready && Store.LoadedAt is { } at && DateTimeOffset.Now - at < TimeSpan.FromSeconds(3)) return;
        _ = Store.RetryNow();
    }

    // Notifications

    async void NotificationUsed(string arguments, string typed)
    {
        if (ToastText.Parse(arguments) is not { } c) return;
        try
        {
            switch (c.Action)
            {
                case "copy":
                    // Windows takes the notification away; the prompt is copied.
                    if (!Copy(Wording.Prompt(c.ItemId))) { AppWindows.ShowList(); Main.CopyPrompt(c.ItemId); }
                    break;
                case "reply" when typed.Trim().Length > 0:
                    await Reply(c.ItemId, c.QuestionId, typed.Trim());
                    break;
                default:
                    // The app may have been started for this click.
                    await Ready();
                    OpenItem(c.ItemId);
                    break;
            }
        }
        catch (Exception e) { Updater.Log("notification used: " + e); }
    }

    async Task Reply(string id, string? questionId, string text)
    {
        var failure = "The list isn’t connected.";
        if (await Ready())
        {
            try
            {
                if (text.Length > Limits.Answer) throw new ApiException(ApiFailure.Invalid, $"This is {text.Length} characters; the limit is {Limits.Answer}.");
                var title = Store.Find(id)?.Title ?? "";
                if (questionId != null) await Store.AnswerQuestion(id, questionId, text.ReplaceLineEndings("\n"));
                else await Store.Answer(id, text.ReplaceLineEndings("\n"));
                notifications?.Answered(id, title);
                return;
            }
            catch (ApiException e) { failure = FormModel.Sentence(e.Message); }
        }
        // Never lose what was typed: it goes into the to-do's reply box.
        AppWindows.ShowList();
        Main.KeepReply(id, questionId, text, failure + " Your answer is still here; send it again.");
    }

    /// <summary>Waits for the list, which takes a moment after the app was
    /// started by a notification.</summary>
    async Task<bool> Ready()
    {
        for (var i = 0; i < 100 && Store.State != StoreState.Ready; i++) await Task.Delay(200);
        return Store.State == StoreState.Ready;
    }

    public void OpenItem(string id)
    {
        AppWindows.ShowList();
        Main.OpenItem(id);
    }

    // The shortcut

    public bool QuickAddKeyWorks => hotkey?.Works == true;

    public void SetQuickAddKey(bool on)
    {
        AppSettings.QuickAddKey = on;
        hotkey?.Set(on);
    }

    // Quick add

    FormModel? quick;
    /// <summary>What was typed in Quick add stays until it is added.</summary>
    public FormModel Quick
    {
        get
        {
            quick ??= new FormModel(Store);
            quick.RefreshProjects();
            return quick;
        }
    }

    /// <summary>Null, with the error in the form, when it wasn't saved. A
    /// stopped server is started for it.</summary>
    public async Task<Item?> SaveQuick()
    {
        var form = Quick;
        var item = await form.Save();
        if (item == null && form.Unreachable)
        {
            await state.StartServer();
            _ = Store.RetryNow();
            if (await Ready()) item = await form.Save();
        }
        if (item != null && quick == form) quick = null;
        return item;
    }

    // IShell

    public bool Copy(string text)
    {
        for (var i = 0; i < 4; i++)
        {
            try
            {
                Clipboard.SetDataObject(text, copy: true);
                return true;
            }
            catch (ExternalException) { System.Threading.Thread.Sleep(30); }
        }
        return false;
    }

    public async void StartServer()
    {
        await state.StartServer();
        _ = Store.RetryNow();
    }

    public void ShowListSettings() => AppWindows.ShowSettings(SettingsTab.YourList);

    public void ShowAgentSettings() => AppWindows.ShowSettings(SettingsTab.Agents);

    public void UseOnlineList()
    {
        ShowListSettings();
        YourList.Choose(ListPlace.Online);
    }

    /// <summary>The web viewer, signed in with a one-time link.</summary>
    public async void OpenInBrowser(string? item = null)
    {
        try { Ui.OpenInBrowser((await TodoCli.SignInLink(item)).ToString()); }
        catch (Exception e)
        {
            Updater.Log("open in browser: " + e.Message);
            Main.Say(FormModel.Sentence(e.Message));
            if (!AppWindows.ListIsOpen) AppDialog.Tell(null, "Couldn’t open the browser", FormModel.Sentence(e.Message));
        }
    }

    // Leftovers

    /// <summary>
    /// Earlier versions showed the web viewer in a WebView2 control, which
    /// kept its own cookies and cache. Nothing uses the folder now.
    /// </summary>
    public static void RemoveOldWebData()
    {
        // The folder belongs to the installed app, not to a test copy.
        if (AppState.SideBySide) return;
        var folder = Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), "TodoForAI", "WebView2");
        try { if (Directory.Exists(folder)) Directory.Delete(folder, recursive: true); }
        catch (Exception e) { Updater.Log("old web data: " + e.Message); }
    }
}
