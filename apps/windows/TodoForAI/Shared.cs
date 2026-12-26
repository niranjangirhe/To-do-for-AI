using System;
using System.Windows;
using System.Windows.Controls;
using Microsoft.Win32;
using TodoForAI.Core;

namespace TodoForAI;

/// <summary>The app's own small settings, in HKCU\Software\Fetchup
/// (the items and the server config live in the todo data folder).</summary>
public static class AppSettings
{
    const string Key = @"Software\Fetchup";
    /// <summary>The key's name before 0.6; its settings are taken along.</summary>
    const string OldKey = @"Software\To-do for AI";

    static AppSettings()
    {
        try
        {
            using (var old = Registry.CurrentUser.OpenSubKey(OldKey))
            {
                if (old == null) return;
                using var now = Registry.CurrentUser.CreateSubKey(Key);
                foreach (var name in old.GetValueNames())
                    if (now.GetValue(name) == null) now.SetValue(name, old.GetValue(name)!, old.GetValueKind(name));
            }
            Registry.CurrentUser.DeleteSubKeyTree(OldKey, throwOnMissingSubKey: false);
        }
        catch (Exception e) { Updater.Log("settings: " + e.Message); }
    }

    /// <summary>The setup window was closed once; it doesn't open by itself
    /// again.</summary>
    public static bool SetupShown
    {
        get
        {
            using var k = Registry.CurrentUser.OpenSubKey(Key);
            return k?.GetValue("SetupShown") is int v && v != 0;
        }
        set
        {
            if (removed) return;
            using var k = Registry.CurrentUser.CreateSubKey(Key);
            k.SetValue("SetupShown", value ? 1 : 0, RegistryValueKind.DWord);
        }
    }

    /// <summary>A notification when an agent asks something.</summary>
    public static bool Notifications { get => Read("Notifications", 1) != 0; set => Write("Notifications", value ? 1 : 0); }

    /// <summary>Win+Alt+N opens Quick add from any app.</summary>
    public static bool QuickAddKey { get => Read("QuickAddKey", 1) != 0; set => Write("QuickAddKey", value ? 1 : 0); }

    /// <summary>The entry that opens the app at sign-in was written once,
    /// or the user chose; if it is missing now, it stays missing.</summary>
    public static bool StartupEntryWritten { get => Read("StartupEntryWritten", 0) != 0; set => Write("StartupEntryWritten", value ? 1 : 0); }

    /// <summary>The list window's last size; 0 before it was ever closed.</summary>
    public static (double Width, double Height, bool Maximised) ListSize
    {
        get => (Read("ListWidth", 0), Read("ListHeight", 0), Read("ListMaximised", 0) != 0);
        set
        {
            Write("ListWidth", (int)value.Width);
            Write("ListHeight", (int)value.Height);
            Write("ListMaximised", value.Maximised ? 1 : 0);
        }
    }

    /// <summary>A copy running beside the normal one for testing keeps its
    /// settings apart too.</summary>
    static string Name(string name) => AppState.SideBySide ? "Test " + name : name;

    static int Read(string name, int otherwise)
    {
        try
        {
            using var k = Registry.CurrentUser.OpenSubKey(Key);
            return k?.GetValue(Name(name)) as int? ?? otherwise;
        }
        catch (Exception) { return otherwise; }
    }

    static void Write(string name, int value)
    {
        if (removed) return; // a window closing after Uninstall
        try
        {
            using var k = Registry.CurrentUser.CreateSubKey(Key);
            k.SetValue(Name(name), value, RegistryValueKind.DWord);
        }
        catch (Exception e) { Updater.Log("settings: " + e.Message); }
    }

    static bool removed;

    public static void Remove()
    {
        removed = true;
        Registry.CurrentUser.DeleteSubKeyTree(Key, throwOnMissingSubKey: false);
    }
}

/// <summary>Text made in code, in one of the theme's colours; it follows
/// when the theme changes.</summary>
static class Colours
{
    public static TextBlock Text(string text, string brush, double size = 14)
    {
        var t = new TextBlock { Text = text, FontSize = size, TextWrapping = TextWrapping.Wrap };
        t.SetResourceReference(TextBlock.ForegroundProperty, brush);
        return t;
    }
}

/// <summary>One check box per agent; shared by Settings and the setup
/// window. Rebuilt whenever AppState changes.</summary>
public sealed class AgentList : StackPanel
{
    readonly AppState state = AppState.Shared;

    /// <summary>Set during first run: a box of an agent that isn't connected
    /// yet then only chooses, and "Set up" connects. Without it, and for an
    /// agent that is connected, a click acts at once.</summary>
    public AgentChoice? Choice { get; set; }

    public AgentList()
    {
        Loaded += (_, _) => { state.Changed += Build; Build(); };
        Unloaded += (_, _) => state.Changed -= Build;
    }

    void Build()
    {
        Children.Clear();
        var agents = state.Status?.Agents;
        if (agents == null)
        {
            Children.Add(Colours.Text("Checking…", "SecondaryTextBrush"));
            return;
        }
        foreach (var a in agents)
        {
            var agent = a;
            var detail = agent.Problem
                ?? (!agent.Installed && !agent.Configured ? "Not installed"
                    : agent.NeedsGuide ? "Works, but doesn’t have the guide for agents yet"
                    : Choice != null && !agent.Configured ? Choice.Says(agent) : agent.ConfigPath);
            var more = Colours.Text(detail, agent.Problem != null ? "NeedsBrush" : "SecondaryTextBrush", 12);
            var box = new CheckBox
            {
                IsChecked = Choice?.IsTicked(agent) ?? agent.Configured,
                IsEnabled = !state.Busy && (agent.Installed || agent.Configured),
                Margin = new Thickness(0, 0, 0, 10),
                VerticalContentAlignment = VerticalAlignment.Top,
                Content = new StackPanel
                {
                    Children =
                    {
                        new TextBlock { Text = agent.Name },
                        more,
                    },
                },
            };
            // Its text is made of two parts, which Narrator doesn't put together.
            System.Windows.Automation.AutomationProperties.SetName(box, agent.Name);
            System.Windows.Automation.AutomationProperties.SetHelpText(box, detail);
            box.Click += async (_, _) =>
            {
                Choice?.Tick(agent, box.IsChecked == true);
                if (Choice == null || agent.Configured)
                {
                    await state.SetAgent(agent, box.IsChecked == true);
                    return;
                }
                if (agent.Problem != null) return;
                // In place: a new box would lose the keyboard focus.
                more.Text = Choice.Says(agent);
                System.Windows.Automation.AutomationProperties.SetHelpText(box, more.Text);
            };
            if (!agent.NeedsGuide) { Children.Add(box); continue; }
            var add = new Button
            {
                Content = "Add guide", Padding = new Thickness(14, 5, 14, 5), VerticalAlignment = VerticalAlignment.Top,
                IsEnabled = !state.Busy, ToolTip = $"Installs a short guide that teaches {agent.Name} to use the list well",
            };
            add.Click += async (_, _) => await state.SetAgent(agent, true);
            DockPanel.SetDock(add, Dock.Right);
            Children.Add(new DockPanel { Children = { add, box } });
        }
    }
}

/// <summary>The last action's error or message, under a window's content.</summary>
public sealed class ResultLine : TextBlock
{
    readonly AppState state = AppState.Shared;

    public ResultLine()
    {
        TextWrapping = TextWrapping.Wrap;
        Margin = new Thickness(0, 8, 0, 0);
        Loaded += (_, _) => { state.Changed += Update; Update(); };
        Unloaded += (_, _) => state.Changed -= Update;
    }

    void Update()
    {
        if (state.LastError is { } e)
        {
            Text = "⚠ " + e;
            SetResourceReference(ForegroundProperty, "ErrorBrush");
            Visibility = Visibility.Visible;
        }
        else if (state.Message is { } m)
        {
            Text = "✓ " + m;
            SetResourceReference(ForegroundProperty, "DoneBrush");
            Visibility = Visibility.Visible;
        }
        else
        {
            Visibility = Visibility.Collapsed;
        }
    }
}
