using System;
using System.Drawing;
using System.Windows.Forms;
using Application = System.Windows.Application;

namespace TodoForAI;

/// <summary>
/// The tray icon (WINDOWS-APP-PLAN §1). Left click opens the panel with what
/// needs the user, double click the list; right click shows the menu with
/// every command, rebuilt from AppState each time it opens.
/// </summary>
public sealed class TrayIcon : IDisposable
{
    readonly NotifyIcon icon;
    readonly ContextMenuStrip menu = new();
    readonly Icon appIcon;
    readonly AppState state = AppState.Shared;

    public TrayIcon()
    {
        using (var s = Application.GetResourceStream(new Uri("pack://application:,,,/AppIcon.ico")).Stream)
            appIcon = new Icon(s, SystemInformation.SmallIconSize);

        menu.Opening += (_, e) =>
        {
            Build();
            e.Cancel = false;
        };
        icon = new NotifyIcon
        {
            Icon = appIcon,
            Text = "To-do for AI",
            ContextMenuStrip = menu,
            Visible = true,
        };
        icon.MouseClick += (_, e) =>
        {
            if (e.Button == MouseButtons.Left) AppWindows.ToggleTrayPanel();
        };
        icon.MouseDoubleClick += (_, e) =>
        {
            if (e.Button == MouseButtons.Left) AppWindows.ShowList();
        };
        icon.BalloonTipClicked += (_, _) => { balloon?.Invoke(); balloon = null; };
        Hub.Shared.Balloon = ShowBalloon;
        state.Changed += Update;
        Update();
        Build();
    }

    Action? balloon;

    /// <summary>For a Windows where the app's own notifications don't
    /// work (Notifications.cs).</summary>
    void ShowBalloon(string title, string text, Action clicked)
    {
        balloon = clicked;
        icon.ShowBalloonTip(10_000, Shorten(title, 60), Shorten(text, 250), ToolTipIcon.None);
    }

    void Update()
    {
        var problem = state.Problem;
        icon.Icon = problem == null ? appIcon : SystemIcons.Warning;
        // NotifyIcon.Text is limited to 127 characters.
        var text = "To-do for AI · " + state.StatusLine + (problem != null ? "\n⚠ " + problem : "");
        icon.Text = text.Length > 127 ? text[..126] + "…" : text;
        if (menu.Visible) Build();
    }

    void Build()
    {
        menu.Items.Clear();
        var s = state.Status;

        menu.Items.Add(new ToolStripMenuItem(state.StatusLine) { Enabled = false });
        if (state.Problem is { } p)
            menu.Items.Add(new ToolStripMenuItem("⚠ " + Shorten(p, 80)) { Enabled = false, ToolTipText = p });
        if (state.Fallback && state.IsLocal)
            menu.Items.Add(new ToolStripMenuItem("Server runs while this app is open") { Enabled = false,
                ToolTipText = "Windows didn't allow a scheduled task, so the app starts at log on and keeps the server running." });

        menu.Items.Add(new ToolStripSeparator());
        var open = new ToolStripMenuItem("Open list", null, (_, _) => AppWindows.ShowList())
        {
            Font = new Font(menu.Font, FontStyle.Bold), // the double-click action
        };
        menu.Items.Add(open);
        menu.Items.Add(new ToolStripMenuItem("Quick add…", null, (_, _) => AppWindows.ShowQuickAdd())
        {
            ShortcutKeyDisplayString = Hub.Shared.QuickAddKeyWorks ? "Win+Alt+N" : null,
        });
        menu.Items.Add(new ToolStripMenuItem("Open in browser", null, (_, _) => Hub.Shared.OpenInBrowser()));

        menu.Items.Add(new ToolStripSeparator());
        var agents = new ToolStripMenuItem("Agents");
        foreach (var a in s?.Agents ?? [])
        {
            var agent = a;
            var item = new ToolStripMenuItem(AgentLabel(agent))
            {
                Checked = agent.Configured,
                Enabled = !state.Busy && (agent.Installed || agent.Configured),
                ToolTipText = agent.Problem ?? agent.ConfigPath,
            };
            item.Click += async (_, _) => await state.SetAgent(agent, !agent.Configured);
            agents.DropDownItems.Add(item);
        }
        if (agents.DropDownItems.Count == 0)
            agents.DropDownItems.Add(new ToolStripMenuItem("Checking…") { Enabled = false });
        menu.Items.Add(agents);

        var connection = new ToolStripMenuItem("Connection");
        var local = new ToolStripMenuItem("Local") { Checked = state.IsLocal, Enabled = !state.Busy && !state.IsLocal };
        local.Click += async (_, _) => await state.UseLocal();
        connection.DropDownItems.Add(local);
        // Switching to remote needs a URL and token: Settings.
        connection.DropDownItems.Add(new ToolStripMenuItem(state.IsLocal ? "Remote…" : "Remote · " + s?.ServerUrl, null,
            (_, _) => AppWindows.ShowSettings(SettingsTab.Connection))
        {
            Checked = !state.IsLocal,
        });
        menu.Items.Add(connection);

        if (state.IsLocal && s != null)
        {
            // Quit leaves the server running for agents; this stops it.
            var server = s.Running
                ? new ToolStripMenuItem("Stop server", null, async (_, _) => await state.StopServer())
                : new ToolStripMenuItem("Start server", null, async (_, _) => await state.StartServer());
            server.Enabled = !state.Busy;
            menu.Items.Add(server);
        }

        menu.Items.Add(new ToolStripSeparator());
        menu.Items.Add(new ToolStripMenuItem("Settings…", null, (_, _) => AppWindows.ShowSettings()));
        menu.Items.Add(new ToolStripMenuItem("Check for updates…", null, async (_, _) => await Updater.Check(userAsked: true)));
        menu.Items.Add(new ToolStripMenuItem("Quit To-do for AI", null, (_, _) => Application.Current.Shutdown()));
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
        menu.Dispose();
        appIcon.Dispose();
    }
}
