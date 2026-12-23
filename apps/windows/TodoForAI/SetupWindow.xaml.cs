using System;
using System.ComponentModel;
using System.Linq;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Input;
using System.Windows.Threading;
using TodoForAI.Core;

namespace TodoForAI;

/// <summary>
/// First run (Mac plan §1), in two steps: a check per part of this computer
/// with its agents, then where the list is kept. The server starts by itself;
/// what changes other programs (agent configs, the user PATH) waits for
/// "Set up".
/// </summary>
public partial class SetupWindow : Window
{
    readonly AppState state = AppState.Shared;
    readonly YourListModel list = Hub.Shared.YourList;
    /// <summary>At the second step.</summary>
    bool atList;
    /// <summary>The list's page was shown, so it has to hear of the end.</summary>
    bool openedList;

    public SetupWindow()
    {
        InitializeComponent();
        Theme.Dress(this);
        Height = Math.Min(Height, SystemParameters.WorkArea.Height);
        Loaded += (_, _) => { state.Changed += Update; list.PropertyChanged += ListChanged; Update(); };
        Closed += (_, _) =>
        {
            state.Changed -= Update;
            list.PropertyChanged -= ListChanged;
            if (openedList) list.Closed();
            state.ClearMessage();
            AppSettings.SetupShown = true;
        };
    }

    bool AgentsToSetUp => (state.Status?.Agents ?? []).Any(a => a.Installed && !a.Configured);

    bool AllDone => state.Status is { } s && s.Running && s.Cli != null && !AgentsToSetUp;

    void ListChanged(object? sender, PropertyChangedEventArgs e)
    {
        if (e.PropertyName is nameof(YourListModel.Choice) or nameof(YourListModel.IsWorking) or nameof(YourListModel.HasQuestion)) Update();
    }

    void Update()
    {
        ComputerStep.Visibility = atList ? Visibility.Collapsed : Visibility.Visible;
        ListStep.Visibility = BackButton.Visibility = atList ? Visibility.Visible : Visibility.Collapsed;
        if (atList) UpdateList(); else UpdateComputer();
    }

    void UpdateList()
    {
        Heading.Text = "Where should your list be kept?";
        Intro.Text = "You can change this later in Settings › Your list.";
        // Another choice is first tested and switched to, on the page.
        var ready = list.Choice == list.Current && !list.IsWorking && !list.HasQuestion;
        NextButton.Content = "Open my list";
        NextButton.Visibility = list.Choice == list.Current ? Visibility.Visible : Visibility.Collapsed;
        NextButton.IsEnabled = NextButton.IsDefault = ready;
        BackButton.IsEnabled = !list.IsWorking;
        SkipButton.Visibility = Working.Visibility = Visibility.Collapsed;
    }

    void UpdateComputer()
    {
        var s = state.Status;
        Steps.Children.Clear();
        AddStep(s != null, "Data folder", s?.DataFolder ?? "Checking…");
        AddStep(s?.Running == true, "Server",
            s == null ? state.StatusLine : $"{state.StatusLine} · starts at log on: {state.StartsAtLogOn}",
            state.Problem);
        AddStep(s?.Cli != null, "todo command", s?.Cli ?? "Not installed yet (adds it to your PATH; no admin needed)");

        Heading.Text = AllDone ? "To-do for AI is set up" : "Set up To-do for AI";
        Intro.Text = "A to-do list you share with your AI agents. Each item keeps the context needed to pick the work up later, in any agent.";
        NextButton.Content = AllDone ? "Continue" : "Set up";
        NextButton.Visibility = Visibility.Visible;
        NextButton.IsEnabled = !state.Busy && s != null;
        NextButton.IsDefault = true;
        SkipButton.Visibility = AllDone ? Visibility.Collapsed : Visibility.Visible;
        Working.Visibility = state.Busy ? Visibility.Visible : Visibility.Collapsed;
    }

    void Go(bool toList)
    {
        atList = toList;
        if (toList && !openedList)
        {
            openedList = true;
            list.Opened();
        }
        Update();
        // The button that had the focus may be gone.
        Dispatcher.BeginInvoke(DispatcherPriority.Input, () => { if (NextButton.IsVisible) NextButton.Focus(); else BackButton.Focus(); });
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

    async void Next_Click(object sender, RoutedEventArgs e)
    {
        if (atList)
        {
            AppWindows.ShowList();
            Close();
        }
        else if (AllDone) Go(toList: true);
        else await SetUp();
    }

    void Skip_Click(object sender, RoutedEventArgs e) => Go(toList: true);

    void Back_Click(object sender, RoutedEventArgs e) => Go(toList: false);

    void Window_PreviewKeyDown(object sender, KeyEventArgs e) => e.Handled = Question.HandleKey(e);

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
}
