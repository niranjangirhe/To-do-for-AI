using System;
using System.Diagnostics;
using System.IO;
using System.Windows;
using System.Windows.Input;

namespace TodoForAI;

public enum SettingsTab { General, Agents, YourList }

/// <summary>Settings: server and command-line tool, agents, and where
/// the list is (Mac SettingsView).</summary>
public partial class SettingsWindow : Window
{
    readonly AppState state = AppState.Shared;

    public SettingsWindow()
    {
        InitializeComponent();
        Theme.Dress(this);
        NotificationsBox.IsChecked = AppSettings.Notifications;
        QuickAddKeyBox.IsChecked = AppSettings.QuickAddKey;
        ShowQuickAddKey();
        // The build script adds these files; a build from the IDE has none.
        LicensesSection.Visibility = File.Exists(LicenseFile) && File.Exists(NoticesFile) ? Visibility.Visible : Visibility.Collapsed;
        Loaded += (_, _) =>
        {
            state.Changed += Update;
            Hub.Shared.YourList.Opened();
            Update();
        };
        // The server doesn't ask an online database by itself whether it is
        // still there (one that sleeps when unused stays asleep), so ask when
        // the user looks.
        Activated += (_, _) => { if (state.Status?.Place == Core.ListPlace.Online) Hub.Shared.WindowActivated(); };
        Closed += (_, _) =>
        {
            state.Changed -= Update;
            Hub.Shared.YourList.Closed();
            state.ClearMessage();
        };
    }

    public void Select(SettingsTab tab) => Tabs.SelectedIndex = (int)tab;

    void Update()
    {
        var s = state.Status;
        ServerStatus.Text = state.StatusLine;
        StartsAtLogOn.Text = state.StartsAtLogOn;
        ServerButtons.Visibility = s != null ? Visibility.Visible : Visibility.Collapsed;
        StartButton.Visibility = s?.Running == true ? Visibility.Collapsed : Visibility.Visible;
        StopButton.Visibility = RestartButton.Visibility = s?.Running == true ? Visibility.Visible : Visibility.Collapsed;
        ServerButtons.IsEnabled = !state.Busy;

        CliText.Text = s?.Cli is { } cli ? "Installed at " + cli : "Not installed. Install adds todo to your PATH (no admin needed).";
        InstallCliButton.Visibility = s?.Cli == null ? Visibility.Visible : Visibility.Collapsed;
        InstallCliButton.IsEnabled = !state.Busy && s != null;
        DataFolder.Text = s?.DataFolder ?? "";
        VersionText.Text = Updater.InstalledVersion is { } v
            ? $"Version {v}. Checks daily."
            : $"Version {s?.Version ?? "?"} (a build folder: no updates).";
        UpdateButton.IsEnabled = Updater.IsInstalled;
        UninstallButton.IsEnabled = !state.Busy && s != null;
    }

    void Notifications_Click(object sender, RoutedEventArgs e) => AppSettings.Notifications = NotificationsBox.IsChecked == true;

    void QuickAddKey_Click(object sender, RoutedEventArgs e)
    {
        Hub.Shared.SetQuickAddKey(QuickAddKeyBox.IsChecked == true);
        ShowQuickAddKey();
    }

    void ShowQuickAddKey() => QuickAddKeyText.Text = QuickAddKeyBox.IsChecked == true && !Hub.Shared.QuickAddKeyWorks
        ? "Another app already uses Win Alt N. Close that app, then turn this off and on again." : "";

    // Server

    async void Start_Click(object sender, RoutedEventArgs e) => await state.StartServer();
    async void Stop_Click(object sender, RoutedEventArgs e) => await state.StopServer();
    async void Restart_Click(object sender, RoutedEventArgs e) => await state.RestartServer();
    async void InstallCli_Click(object sender, RoutedEventArgs e) => await state.InstallCommandLineTool();

    void ShowData_Click(object sender, RoutedEventArgs e)
    {
        var folder = state.Status?.DataFolder;
        if (folder == null || !Directory.Exists(folder)) return;
        Process.Start(new ProcessStartInfo("explorer.exe") { ArgumentList = { folder }, UseShellExecute = false });
    }

    static readonly string LicenseFile = Path.Combine(AppContext.BaseDirectory, "LICENSE.txt");
    static readonly string NoticesFile = Path.Combine(AppContext.BaseDirectory, "THIRD-PARTY-NOTICES.txt");

    void License_Click(object sender, RoutedEventArgs e) => OpenText(LicenseFile);
    void Notices_Click(object sender, RoutedEventArgs e) => OpenText(NoticesFile);

    // Notepad, not the .txt default: it is always there.
    static void OpenText(string file) =>
        Process.Start(new ProcessStartInfo("notepad.exe") { ArgumentList = { file }, UseShellExecute = false });

    async void CheckUpdates_Click(object sender, RoutedEventArgs e) => await Updater.Check(userAsked: true);

    async void Uninstall_Click(object sender, RoutedEventArgs e)
    {
        var deleteData = DeleteDataBox.IsChecked == true;
        var text = deleteData
            ? "This removes To-do for AI and DELETES the list on this PC, settings and logs. It can't be undone."
              + (string.IsNullOrEmpty(state.Status?.OnlineAddress) ? "" : "\n\nYour online list is not deleted: it stays in your database.")
              + "\n\nUninstall and delete everything?"
            : "This removes To-do for AI from this PC and from your agents. Your list and settings stay in " + state.Status?.DataFolder
              + ". If you install the app again, it asks whether to use them.\n\nUninstall?";
        if (MessageBox.Show(this, text, "Uninstall To-do for AI", MessageBoxButton.YesNo,
                deleteData ? MessageBoxImage.Warning : MessageBoxImage.Question, MessageBoxResult.No) != MessageBoxResult.Yes)
            return;
        var problems = await state.Uninstall(deleteData);
        if (problems.Count > 0)
            MessageBox.Show(this, "Uninstall didn't finish:\n\n" + string.Join("\n", problems), "Uninstall To-do for AI",
                MessageBoxButton.OK, MessageBoxImage.Warning);
    }

    void Window_PreviewKeyDown(object sender, KeyEventArgs e) => e.Handled = Question.HandleKey(e);
}
