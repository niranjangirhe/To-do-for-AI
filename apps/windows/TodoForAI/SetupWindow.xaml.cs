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
    /// <summary>The agents that "Set up" connects.</summary>
    readonly AgentChoice agents = new();

    public SetupWindow()
    {
        InitializeComponent();
        AgentBoxes.Choice = agents;
        agents.Changed += Update;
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

    bool AgentsToSetUp => agents.ToSetUp(state.Status?.Agents).Count > 0;

    bool AllDone => state.Status is { } s && s.Running && s.Cli != null && !AgentsToSetUp;

    /// <summary>The first question after a reinstall: use the list that is
    /// still here, or start over. Nothing is deleted unless the user says so.</summary>
    bool atWelcome;

    public void WelcomeBack()
    {
        atWelcome = true;
        Hub.Shared.Store.Changed += Update;
        Closed += (_, _) => Hub.Shared.Store.Changed -= Update;
        Update();
    }

    void UpdateWelcome()
    {
        var s = state.Status;
        var store = Hub.Shared.Store;
        var loaded = store.State == Core.StoreState.Ready;
        // An empty list on this PC and no other: there is nothing to ask.
        if (s is { Place: Core.ListPlace.ThisPc } && string.IsNullOrEmpty(s.OnlineAddress) && !state.Busy && loaded
            && store.OpenItems.Count == 0 && store.Projects.Count == 0)
        {
            LeaveWelcome();
            return;
        }
        Heading.Text = "Welcome back";
        Intro.Text = "To-do for AI was on this PC before, and your list is still here.";
        var n = store.OpenItems.Count;
        OldList.Text = s == null ? "Looking for your list…"
            : (s.Place == Core.ListPlace.Online ? "Online at " + (s.Provider ?? s.Database) : "On this PC")
              + (loaded ? n == 1 ? ", 1 to-do open" : $", {n} to-dos open" : "");
        FreshButton.Visibility = NextButton.Visibility = Visibility.Visible;
        FreshButton.IsEnabled = NextButton.IsEnabled = !state.Busy && s != null;
        NextButton.Content = "Use my existing list";
        NextButton.IsDefault = true;
        BackButton.Visibility = SkipButton.Visibility = Visibility.Collapsed;
        Working.Visibility = state.Busy ? Visibility.Visible : Visibility.Collapsed;
    }

    void LeaveWelcome()
    {
        atWelcome = false;
        FreshButton.Visibility = Visibility.Collapsed;
        Update();
    }

    async void Fresh_Click(object sender, RoutedEventArgs e)
    {
        const string local = "The list on this PC is deleted, with all backups. This can't be undone.";
        const string online = "This PC forgets the address of your online list. That list is not deleted: it stays in your database.";
        var s = state.Status;
        var text = string.IsNullOrEmpty(s?.OnlineAddress) ? local
            : s.Place == Core.ListPlace.Online ? online + " A list on this PC from before is deleted, with all backups, which can't be undone."
            : local + " " + online;
        if (!AppDialog.Ask(this, "Start with an empty list?", text, "Start fresh", enterConfirms: false)) return;
        var a = await state.StartFresh();
        if (a.IsUnsent)
        {
            if (!AppDialog.Ask(this, "Delete changes that aren’t online?", a.Message + " This can’t be undone.", "Delete them and start fresh", enterConfirms: false)) return;
            a = await state.StartFresh(discardUnsent: true);
        }
        FreshProblem.Text = a.Ok ? "" : a.Message ?? "Something went wrong.";
        if (FreshProblem.Text.Length == 0) LeaveWelcome();
    }

    void ListChanged(object? sender, PropertyChangedEventArgs e)
    {
        if (e.PropertyName is nameof(YourListModel.Choice) or nameof(YourListModel.IsWorking) or nameof(YourListModel.HasQuestion)) Update();
    }

    void Update()
    {
        WelcomeStep.Visibility = atWelcome ? Visibility.Visible : Visibility.Collapsed;
        if (atWelcome)
        {
            ComputerStep.Visibility = ListStep.Visibility = Visibility.Collapsed;
            UpdateWelcome();
            return;
        }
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
        if (atWelcome) LeaveWelcome();
        else if (atList)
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
        if (settingUpAgents) await state.SetUpAgents(agents.ToSetUp(state.Status?.Agents));
        if (state.LastError != null) return;
        if (state.Status?.Cli == null) await state.InstallCommandLineTool();
        if (settingUpAgents && state.LastError == null)
            state.Note("Restart your agents (Claude Code, Codex, Antigravity) to load To-do for AI.", appending: true);
    }
}
