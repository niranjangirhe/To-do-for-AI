using System.Diagnostics;
using System.IO;
using System.Windows;

namespace TodoForAI;

public enum SettingsTab { General, Agents, Connection }

/// <summary>Settings: server and command-line tool, agents, connection mode
/// (Mac SettingsView).</summary>
public partial class SettingsWindow : Window
{
    readonly AppState state = AppState.Shared;
    bool loading;

    public SettingsWindow()
    {
        InitializeComponent();
        Theme.Dress(this);
        NotificationsBox.IsChecked = AppSettings.Notifications;
        QuickAddKeyBox.IsChecked = AppSettings.QuickAddKey;
        ShowQuickAddKey();
        Loaded += (_, _) =>
        {
            state.Changed += Update;
            LoadConnection();
            Update();
        };
        Closed += (_, _) =>
        {
            state.Changed -= Update;
            state.ClearMessage();
        };
    }

    public void Select(SettingsTab tab) => Tabs.SelectedIndex = (int)tab;

    void Update()
    {
        var s = state.Status;
        ServerStatus.Text = state.StatusLine;
        StartsAtLogOn.Text = state.IsLocal ? state.StartsAtLogOn : "No (remote mode: this PC runs no server)";
        ServerButtons.Visibility = state.IsLocal && s != null ? Visibility.Visible : Visibility.Collapsed;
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
        DatabaseText.Text = !state.IsLocal ? "Kept by the remote server."
            : s?.Database is null or "local" ? "This computer (a private database the server runs; no setup needed)."
            : "Online database at " + s.Database + " (set in config.toml).";

        UpdateConnection();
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

    async void CheckUpdates_Click(object sender, RoutedEventArgs e) => await Updater.Check(userAsked: true);

    async void Uninstall_Click(object sender, RoutedEventArgs e)
    {
        var deleteData = DeleteDataBox.IsChecked == true;
        var text = deleteData
            ? "This removes To-do for AI and DELETES every item, setting and log. It can't be undone.\n\nUninstall and delete everything?"
            : "This removes To-do for AI from this PC and from your agents. Your items are kept in " + state.Status?.DataFolder + ".\n\nUninstall?";
        if (MessageBox.Show(this, text, "Uninstall To-do for AI", MessageBoxButton.YesNo,
                deleteData ? MessageBoxImage.Warning : MessageBoxImage.Question, MessageBoxResult.No) != MessageBoxResult.Yes)
            return;
        var problems = await state.Uninstall(deleteData);
        if (problems.Count > 0)
            MessageBox.Show(this, "Uninstall didn't finish:\n\n" + string.Join("\n", problems), "Uninstall To-do for AI",
                MessageBoxButton.OK, MessageBoxImage.Warning);
    }

    // Connection

    /// <summary>A token saved from an earlier remote setup can be kept.</summary>
    bool HasSavedToken => !state.IsLocal;

    bool HasToken => TokenBox.Password.Length > 0 || HasSavedToken;

    void LoadConnection()
    {
        loading = true;
        var remote = !state.IsLocal;
        LocalRadio.IsChecked = !remote;
        RemoteRadio.IsChecked = remote;
        if (remote && state.Status?.ServerUrl is { } u) UrlBox.Text = u;
        loading = false;
    }

    void UpdateConnection()
    {
        var remote = RemoteRadio.IsChecked == true;
        RemotePanel.Visibility = remote ? Visibility.Visible : Visibility.Collapsed;
        UseLocalButton.Visibility = !remote && !state.IsLocal ? Visibility.Visible : Visibility.Collapsed;
        UseLocalButton.IsEnabled = !state.Busy;
        TokenLabel.Text = HasSavedToken ? "Token (saved; leave empty to keep it)" : "Token";
        var url = UrlBox.Text.Trim();
        TestButton.IsEnabled = url.Length > 0 && Testing.Visibility != Visibility.Visible;
        UseRemoteButton.IsEnabled = url.Length > 0 && HasToken && !state.Busy;
    }

    void Mode_Changed(object sender, RoutedEventArgs e)
    {
        if (!IsLoaded || loading) return;
        UpdateConnection();
    }

    void Input_Changed(object sender, RoutedEventArgs e)
    {
        if (!IsLoaded) return;
        TestResult.Text = "";
        UpdateConnection();
    }

    async void Test_Click(object sender, RoutedEventArgs e)
    {
        if (!HasToken)
        {
            ShowTest(false, "Enter the server's access token.");
            return;
        }
        Testing.Visibility = Visibility.Visible;
        UpdateConnection();
        var (ok, text) = await state.TestRemote(UrlBox.Text.Trim(), TokenBox.Password);
        Testing.Visibility = Visibility.Collapsed;
        ShowTest(ok, text);
        UpdateConnection();
    }

    void ShowTest(bool ok, string text)
    {
        TestResult.Text = (ok ? "✓ " : "✗ ") + text;
        TestResult.SetResourceReference(ForegroundProperty, ok ? "DoneBrush" : "ErrorBrush");
    }

    async void UseRemote_Click(object sender, RoutedEventArgs e)
    {
        if (await state.UseRemote(UrlBox.Text.Trim(), TokenBox.Password)) TokenBox.Clear();
    }

    async void UseLocal_Click(object sender, RoutedEventArgs e) => await state.UseLocal();
}
