using System.Linq;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Controls;

namespace TodoForAI;

/// <summary>
/// First run (Mac plan §1): one window with a check per step. The server
/// starts by itself; steps that change other programs (agent configs, the
/// user PATH) wait for "Set up".
/// </summary>
public partial class SetupWindow : Window
{
    readonly AppState state = AppState.Shared;

    public SetupWindow()
    {
        InitializeComponent();
        Theme.Dress(this);
        Loaded += (_, _) => { state.Changed += Update; Update(); };
        Closed += (_, _) =>
        {
            state.Changed -= Update;
            AppSettings.SetupShown = true;
        };
    }

    bool AgentsToSetUp => (state.Status?.Agents ?? []).Any(a => a.Installed && !a.Configured);

    bool AllDone => state.Status is { } s && s.Running && s.Cli != null && !AgentsToSetUp;

    void Update()
    {
        var s = state.Status;
        Steps.Children.Clear();
        AddStep(s != null, "Data folder", s?.DataFolder ?? "Checking…");
        AddStep(s?.Running == true, "Server",
            s == null ? state.StatusLine : $"{state.StatusLine} · starts at log on: {state.StartsAtLogOn}",
            state.Problem);
        AddStep(s?.Cli != null, "todo command", s?.Cli ?? "Not installed yet (adds it to your PATH; no admin needed)");

        Heading.Text = AllDone ? "To-do for AI is set up" : "Set up To-do for AI";
        SetUpButton.Content = AllDone ? "Done" : "Set up";
        LaterButton.Visibility = AllDone ? Visibility.Collapsed : Visibility.Visible;
        SetUpButton.IsEnabled = !state.Busy && s != null;
        Working.Visibility = state.Busy ? Visibility.Visible : Visibility.Collapsed;
    }

    void AddStep(bool done, string title, string detail, string? warning = null)
    {
        var mark = Colours.Text(warning != null ? "⚠" : done ? "✓" : "○",
            warning != null ? "NeedsBrush" : done ? "DoneBrush" : "SecondaryTextBrush", 16);
        mark.Width = 26;
        var more = Colours.Text(warning ?? detail, "SecondaryTextBrush", 12);
        more.MaxWidth = 490;
        var text = new StackPanel { Children = { new TextBlock { Text = title }, more } };
        Steps.Children.Add(new StackPanel
        {
            Orientation = Orientation.Horizontal,
            Margin = new Thickness(0, 0, 0, 10),
            Children = { mark, text },
        });
    }

    async void SetUp_Click(object sender, RoutedEventArgs e)
    {
        if (AllDone)
        {
            Close();
            return;
        }
        await SetUp();
    }

    /// <summary>Agents first, so the CLI step points them at the copy it makes.</summary>
    async Task SetUp()
    {
        var settingUpAgents = AgentsToSetUp;
        if (settingUpAgents) await state.SetUpNewAgents();
        if (state.LastError != null) return;
        if (state.Status?.Cli == null) await state.InstallCommandLineTool();
        if (settingUpAgents && state.LastError == null)
            state.Note("Restart your agents (Claude Code, Codex, Antigravity) to load To-do for AI.", appending: true);
    }

    void OpenList_Click(object sender, RoutedEventArgs e) => AppWindows.ShowList();

    void Close_Click(object sender, RoutedEventArgs e) => Close();
}
