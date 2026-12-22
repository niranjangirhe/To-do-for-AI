using System.Diagnostics;
using System.IO;
using System.Windows;
using System.Windows.Media;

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

        UpdateConnection();
    }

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
        TestResult.Foreground = ok ? Brushes.SeaGreen : Brushes.Firebrick;
    }

    async void UseRemote_Click(object sender, RoutedEventArgs e)
    {
        if (await state.UseRemote(UrlBox.Text.Trim(), TokenBox.Password)) TokenBox.Clear();
    }

    async void UseLocal_Click(object sender, RoutedEventArgs e) => await state.UseLocal();
}
