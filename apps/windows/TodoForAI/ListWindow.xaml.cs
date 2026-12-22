using System;
using System.Diagnostics;
using System.IO;
using System.Threading.Tasks;
using System.Windows;
using Microsoft.Web.WebView2.Core;

namespace TodoForAI;

/// <summary>
/// The list: the server's web viewer in WebView2, signed in with a one-time
/// link from `todo open --print` (Mac plan D5). Links to other sites open in
/// the default browser.
/// </summary>
public partial class ListWindow : Window
{
    Uri? origin;
    bool webReady;

    /// <summary>The web view's cookies and cache (the viewer's sign-in
    /// session). Kept apart from the todo data folder.</summary>
    public static string WebDataFolder =>
        Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), "TodoForAI", "WebView2");

    public ListWindow()
    {
        InitializeComponent();
        Loaded += async (_, _) => await Load();
    }

    async Task Load()
    {
        ErrorPanel.Visibility = Visibility.Collapsed;
        Starting.Visibility = Visibility.Visible;
        try
        {
            await EnsureWebView();
            var link = await TodoCli.SignInLink();
            origin = new Uri(link.GetLeftPart(UriPartial.Authority));
            Web.CoreWebView2.Navigate(link.ToString());
            Web.Visibility = Visibility.Visible;
            Starting.Visibility = Visibility.Collapsed;
        }
        catch (WebView2RuntimeNotFoundException)
        {
            ShowError("The Microsoft Edge WebView2 Runtime is missing. It comes with Windows 11 and current Windows 10; install it from Microsoft (search for \"WebView2 Runtime\") and try again.");
        }
        catch (Exception e)
        {
            ShowError(e.Message);
        }
    }

    async Task EnsureWebView()
    {
        if (webReady) return;
        var env = await CoreWebView2Environment.CreateAsync(userDataFolder: WebDataFolder);
        await Web.EnsureCoreWebView2Async(env);
        var core = Web.CoreWebView2;
        core.Settings.AreDevToolsEnabled = Debugger.IsAttached;
        core.Settings.IsStatusBarEnabled = false;
        core.NavigationStarting += (_, e) =>
        {
            if (IsOwnPage(e.Uri)) return;
            e.Cancel = true;
            OpenInBrowser(e.Uri);
        };
        // target="_blank" links: open in the browser, or here if they're ours.
        core.NewWindowRequested += (_, e) =>
        {
            e.Handled = true;
            if (IsOwnPage(e.Uri)) core.Navigate(e.Uri);
            else OpenInBrowser(e.Uri);
        };
        core.DocumentTitleChanged += (_, _) =>
            Title = string.IsNullOrWhiteSpace(core.DocumentTitle) ? "To-do for AI" : core.DocumentTitle;
        webReady = true;
    }

    bool IsOwnPage(string uri)
    {
        if (!Uri.TryCreate(uri, UriKind.Absolute, out var u)) return false;
        if (u.Scheme is "about" or "blob" or "data") return true;
        return origin != null && u.Scheme == origin.Scheme && u.Host == origin.Host && u.Port == origin.Port;
    }

    static void OpenInBrowser(string uri)
    {
        if (!Uri.TryCreate(uri, UriKind.Absolute, out var u) || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "mailto"))
            return;
        Process.Start(new ProcessStartInfo(u.ToString()) { UseShellExecute = true });
    }

    void ShowError(string message)
    {
        Starting.Visibility = Visibility.Collapsed;
        Web.Visibility = Visibility.Collapsed;
        ErrorText.Text = message;
        ErrorPanel.Visibility = Visibility.Visible;
    }

    async void TryAgain_Click(object sender, RoutedEventArgs e) => await Load();
}
