using System;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Controls.Primitives;
using System.Windows.Interop;
using Forms = System.Windows.Forms;
using Icon = System.Drawing.Icon;

namespace TodoForAI;

/// <summary>
/// The tray icon (WINDOWS-APP-PLAN §1). Left click opens the panel with what
/// needs the user, double click the list; right click shows the menu with
/// every command, rebuilt from AppState each time it opens. The menu is WPF's
/// (the icon itself has to be WinForms'), so it looks like the app's others
/// and is dark when Windows is.
/// </summary>
public sealed class TrayIcon : IDisposable
{
    readonly Forms.NotifyIcon icon;
    ContextMenu menu = new();
    /// <summary>Never on screen: it brings the app to the front for the menu.</summary>
    readonly HwndSource front = new(new HwndSourceParameters("To-do for AI menu") { WindowStyle = unchecked((int)0x80000000) /* WS_POPUP */, ExtendedWindowStyle = 0x80 /* WS_EX_TOOLWINDOW */ });
    readonly Icon appIcon;
    readonly AppState state = AppState.Shared;

    public TrayIcon()
    {
        using (var s = Application.GetResourceStream(new Uri("pack://application:,,,/AppIcon.ico")).Stream)
            appIcon = new Icon(s, Forms.SystemInformation.SmallIconSize);

        icon = new Forms.NotifyIcon
        {
            Icon = appIcon,
            Text = "To-do for AI",
            Visible = true,
        };
        icon.MouseClick += (_, e) =>
        {
            if (e.Button == Forms.MouseButtons.Left) AppWindows.ToggleTrayPanel();
            else if (e.Button == Forms.MouseButtons.Right) OpenMenu();
        };
        icon.MouseDoubleClick += (_, e) =>
        {
            if (e.Button == Forms.MouseButtons.Left) AppWindows.ShowList();
        };
        icon.BalloonTipClicked += (_, _) => { balloon?.Invoke(); balloon = null; };
        Hub.Shared.Balloon = ShowBalloon;
        state.Changed += Update;
        Update();
    }

    void OpenMenu()
    {
        menu.IsOpen = false;
        // A new one each time: one that is in no window keeps the colours of
        // the theme it was first shown in.
        menu = new ContextMenu { Placement = PlacementMode.MousePoint };
        Build();
        // Windows closes a menu whose program isn't the one in front, and
        // would give it no keys.
        Native.SetForegroundWindow(front.Handle);
        menu.IsOpen = true;
    }

    Action? balloon;

    /// <summary>For a Windows where the app's own notifications don't
    /// work (Notifications.cs).</summary>
    void ShowBalloon(string title, string text, Action clicked)
    {
        balloon = clicked;
        icon.ShowBalloonTip(10_000, Shorten(title, 60), Shorten(text, 250), Forms.ToolTipIcon.None);
    }

    void Update()
    {
        var problem = state.Problem;
        icon.Icon = problem == null ? appIcon : System.Drawing.SystemIcons.Warning;
        // NotifyIcon.Text is limited to 127 characters.
        var text = "To-do for AI · " + state.StatusLine + (problem != null ? "\n⚠ " + problem : "");
        icon.Text = text.Length > 127 ? text[..126] + "…" : text;
        if (menu.IsOpen) Build();
    }

    void Build()
    {
        menu.Items.Clear();
        var s = state.Status;

        menu.Items.Add(Entry(state.StatusLine));
        if (state.Problem is { } p)
            menu.Items.Add(Entry("⚠ " + Shorten(p, 80), tip: p));
        if (state.Fallback && state.IsLocal)
            menu.Items.Add(Entry("Server runs while this app is open",
                tip: "Windows didn't allow a scheduled task, so the app starts at log on and keeps the server running."));

        menu.Items.Add(new Separator());
        var open = Entry("Open list", AppWindows.ShowList);
        open.FontWeight = FontWeights.SemiBold; // the double-click action
        menu.Items.Add(open);
        var add = Entry("Quick add…", AppWindows.ShowQuickAdd);
        if (Hub.Shared.QuickAddKeyWorks) add.InputGestureText = "Win+Alt+N";
        menu.Items.Add(add);
        menu.Items.Add(Entry("Open in browser", () => Hub.Shared.OpenInBrowser()));

        menu.Items.Add(new Separator());
        var agents = new MenuItem { Header = "Agents" };
        foreach (var agent in s?.Agents ?? [])
        {
            var item = Entry(AgentLabel(agent), () => state.SetAgent(agent, !agent.Configured), agent.Problem ?? agent.ConfigPath);
            item.IsChecked = agent.Configured;
            item.IsEnabled = !state.Busy && (agent.Installed || agent.Configured);
            agents.Items.Add(item);
        }
        if (agents.Items.Count == 0) agents.Items.Add(Entry("Checking…"));
        menu.Items.Add(agents);

        var connection = new MenuItem { Header = "Connection" };
        var local = Entry("Local", state.UseLocal);
        local.IsChecked = state.IsLocal;
        local.IsEnabled = !state.Busy && !state.IsLocal;
        connection.Items.Add(local);
        // Switching to remote needs a URL and token: Settings.
        var remote = Entry(state.IsLocal ? "Remote…" : "Remote · " + s?.ServerUrl, () => AppWindows.ShowSettings(SettingsTab.Connection));
        remote.IsChecked = !state.IsLocal;
        connection.Items.Add(remote);
        menu.Items.Add(connection);

        if (state.IsLocal && s != null)
        {
            // Quit leaves the server running for agents; this stops it.
            var server = s.Running ? Entry("Stop server", state.StopServer) : Entry("Start server", state.StartServer);
            server.IsEnabled = !state.Busy;
            menu.Items.Add(server);
        }

        menu.Items.Add(new Separator());
        menu.Items.Add(Entry("Settings…", () => AppWindows.ShowSettings()));
        menu.Items.Add(Entry("Check for updates…", () => Updater.Check(userAsked: true)));
        menu.Items.Add(Entry("Quit To-do for AI", () => Application.Current.Shutdown()));
    }

    /// <summary>A line that only says something.</summary>
    static MenuItem Entry(string text, string? tip = null)
    {
        // As a TextBlock: a plain string would lose its first underscore.
        var item = new MenuItem { Header = new TextBlock { Text = text }, IsEnabled = false, ToolTip = tip };
        System.Windows.Automation.AutomationProperties.SetName(item, text);
        ToolTipService.SetShowOnDisabled(item, true);
        return item;
    }

    static MenuItem Entry(string text, Action action, string? tip = null)
    {
        var item = Entry(text, tip);
        item.IsEnabled = true;
        // After the menu has closed: what opens takes the focus.
        item.Click += (_, _) => item.Dispatcher.BeginInvoke(action);
        return item;
    }

    static MenuItem Entry(string text, Func<Task> work, string? tip = null)
    {
        // Typed: a bare async lambda would choose this same method again.
        Action action = async () =>
        {
            try { await work(); }
            catch (Exception e) { Updater.Log("tray menu: " + e); }
        };
        return Entry(text, action, tip);
    }

    static string AgentLabel(AgentStatus a)
    {
        if (a.Problem != null) return a.Name + " (needs fixing)";
        if (!a.Installed && !a.Configured) return a.Name + " (not installed)";
        return a.Name;
    }

    static string Shorten(string s, int max)
    {
        s = s.ReplaceLineEndings(" ");
        return s.Length > max ? s[..(max - 1)] + "…" : s;
    }

    public void Dispose()
    {
        state.Changed -= Update;
        icon.Visible = false;
        icon.Dispose();
        front.Dispose();
        menu.IsOpen = false;
        appIcon.Dispose();
    }
}
