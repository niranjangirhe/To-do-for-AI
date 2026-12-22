using System;
using System.Windows;
using System.Windows.Input;
using System.Windows.Interop;
using System.Windows.Media;
using System.Windows.Threading;
using TodoForAI.Core;

namespace TodoForAI;

/// <summary>
/// What needs the user and what is running, over the tray icon. Left click
/// on the icon opens it; it closes when the user clicks elsewhere. The menu
/// with every command stays on the right click (TrayIcon.cs).
/// </summary>
public partial class TrayPanel : Window
{
    const double Gap = 12;
    long closedAt = long.MinValue / 2;
    Native.Point clicked;

    public TrayPanel()
    {
        InitializeComponent();
        DataContext = Hub.Shared.Tray;
        Deactivated += (_, _) => Close_();
        // Later: the window itself gets its new size only after this event.
        SizeChanged += (_, _) => Dispatcher.BeginInvoke(DispatcherPriority.Loaded, Place);
        DpiChanged += (_, _) => Place();
    }

    protected override void OnSourceInitialized(EventArgs e)
    {
        base.OnSourceInitialized(e);
        var handle = new WindowInteropHelper(this).Handle;
        Native.MakeToolWindow(handle);
        if (Native.TryRoundCorners(handle)) Edge.BorderThickness = new Thickness(0);
    }

    /// <summary>The click that should close the panel first takes the focus
    /// away from it, which closes it; it must not open it again.</summary>
    public void Toggle()
    {
        if (IsVisible) { Close_(); return; }
        if (Environment.TickCount64 - closedAt < 300) return;
        Hub.Shared.UpdateTray();
        Hub.Shared.WindowActivated();
        Native.GetCursorPos(out clicked);
        Show();
        UpdateLayout();
        Place();
        Activate();
        OpenButton.Focus();
    }

    void Close_()
    {
        if (!IsVisible) return;
        closedAt = Environment.TickCount64;
        Hide();
    }

    /// <summary>In the corner of the screen beside the icon that was
    /// clicked, whichever side the taskbar is on. In pixels, since each
    /// screen can have its own scale.</summary>
    void Place()
    {
        var handle = new WindowInteropHelper(this).Handle;
        if (handle == IntPtr.Zero || Native.Monitor(Native.MonitorFromPoint(clicked, 2)) is not { } m) return;
        // First onto that screen, which can change this window's scale.
        var dpi = VisualTreeHelper.GetDpi(this);
        MaxHeight = Math.Max(200, (m.Work.Bottom - m.Work.Top) / dpi.DpiScaleY - 2 * Gap);
        if (!Native.GetWindowRect(handle, out var r)) return;
        int width = r.Right - r.Left, height = r.Bottom - r.Top, gap = (int)(Gap * dpi.DpiScaleX);
        var x = Math.Max(m.Work.Left + gap, Math.Min(clicked.X - width / 2, m.Work.Right - gap - width));
        var y = clicked.Y > (m.Work.Top + m.Work.Bottom) / 2 ? m.Work.Bottom - gap - height : m.Work.Top + gap;
        if (x != r.Left || y != r.Top)
            Native.SetWindowPos(handle, IntPtr.Zero, x, y, 0, 0, Native.SWP_NOSIZE | Native.SWP_NOZORDER | Native.SWP_NOACTIVATE);
    }

    void Window_PreviewKeyDown(object sender, KeyEventArgs e)
    {
        if (e.Key != Key.Escape) return;
        e.Handled = true;
        Close_();
    }

    /// <summary>Closes first: the window that opens takes the focus.</summary>
    void Then(Action action) { Close_(); action(); }

    void Card_Click(object sender, RoutedEventArgs e) { if ((sender as FrameworkElement)?.DataContext is TrayCard c) Then(() => Hub.Shared.OpenItem(c.Id)); }
    void Open_Click(object sender, RoutedEventArgs e) => Then(AppWindows.ShowList);
    void New_Click(object sender, RoutedEventArgs e) => Then(AppWindows.ShowQuickAdd);
    void Settings_Click(object sender, RoutedEventArgs e) => Then(() => AppWindows.ShowSettings());
    void MoreNeeds_Click(object sender, RoutedEventArgs e) => Then(() => { AppWindows.ShowList(); Hub.Shared.Main.GoTo(Group.NeedsYou); });
    void MoreRunning_Click(object sender, RoutedEventArgs e) => Then(() => { AppWindows.ShowList(); Hub.Shared.Main.GoTo(Group.Running); });

    void Message_Click(object sender, RoutedEventArgs e)
    {
        if (Hub.Shared.Tray.IsStopped) Hub.Shared.StartServer();
        else Hub.Shared.Main.TryAgain();
    }
}
