using System;
using System.Windows;
using System.Windows.Automation;
using System.Windows.Controls;
using System.Windows.Controls.Primitives;
using System.Windows.Input;
using System.Windows.Interop;
using System.Windows.Media;
using TodoForAI.Core;

namespace TodoForAI;

/// <summary>
/// The list window's own title bar. WindowChrome (in the XAML) does moving,
/// resizing, double click and the right-click menu; this adds the Mica
/// background, the margin a maximised window needs, and the Snap layouts
/// menu over the maximise button, which Windows shows only when the window
/// answers that the pointer is on a real maximise button.
/// </summary>
sealed class WindowFrame
{
    readonly Window window;
    readonly FrameworkElement root;
    readonly Button maximize;
    readonly Glyph maximizeIcon;
    IntPtr handle;

    /// <summary>Call after InitializeComponent.</summary>
    public WindowFrame(Window window, FrameworkElement root, Button maximize, Glyph maximizeIcon)
    {
        (this.window, this.root, this.maximize, this.maximizeIcon) = (window, root, maximize, maximizeIcon);
        window.StateChanged += (_, _) => Fit();
        window.SizeChanged += (_, _) => Fit();
        window.Loaded += (_, _) => Fit();
        window.PreviewKeyDown += (_, e) =>
        {
            // Alt+Space: the window menu.
            if (e.Key != Key.System || e.SystemKey != Key.Space) return;
            SystemCommands.ShowSystemMenu(window, window.PointToScreen(new Point(0, 48)) is var p && PresentationSource.FromVisual(window)?.CompositionTarget is { } t
                ? t.TransformFromDevice.Transform(p) : new Point());
            e.Handled = true;
        };
        Theme.Changed += Background;
        window.Closed += (_, _) => Theme.Changed -= Background;
    }

    /// <summary>Call at the end of OnSourceInitialized: hooks run last added
    /// first, and this one has to come before WindowChrome's.</summary>
    public void Attach()
    {
        handle = new WindowInteropHelper(window).Handle;
        HwndSource.FromHwnd(handle)?.AddHook(Messages);
        Background();
        Fit();
    }

    void Background()
    {
        if (handle == IntPtr.Zero) return;
        // Mica in high contrast would show the wallpaper's colours.
        if (!SystemParameters.HighContrast && Native.TryMica(handle))
        {
            Native.HideSystemButtons(handle);
            window.SetResourceReference(Control.BackgroundProperty, "WindowTintBrush");
        }
        else
        {
            window.SetResourceReference(Control.BackgroundProperty, "PaneBrush");
        }
    }

    /// <summary>A maximised window is larger than the screen by the width of
    /// its invisible frame. Measured rather than calculated, so it is right
    /// for every scale and taskbar.</summary>
    void Fit()
    {
        var maximised = window.WindowState == WindowState.Maximized;
        maximizeIcon.Kind = maximised ? Icon.Restore : Icon.Maximize;
        var name = maximised ? "Restore" : "Maximize";
        if (AutomationProperties.GetName(maximize) != name) AutomationProperties.SetName(maximize, name);
        var margin = new Thickness();
        if (maximised && handle != IntPtr.Zero && Native.GetWindowRect(handle, out var r)
            && Native.Monitor(Native.MonitorFromWindow(handle, 2)) is { } m)
        {
            var dpi = VisualTreeHelper.GetDpi(window);
            double Over(int pixels, double scale) => Math.Clamp(pixels / scale, 0, 24);
            margin = new Thickness(Over(m.Work.Left - r.Left, dpi.DpiScaleX), Over(m.Work.Top - r.Top, dpi.DpiScaleY),
                Over(r.Right - m.Work.Right, dpi.DpiScaleX), Over(r.Bottom - m.Work.Bottom, dpi.DpiScaleY));
        }
        if (root.Margin != margin) root.Margin = margin;
    }

    public void ToggleMaximize()
    {
        if (window.WindowState == WindowState.Maximized) SystemCommands.RestoreWindow(window);
        else SystemCommands.MaximizeWindow(window);
    }

    IntPtr Messages(IntPtr hwnd, int message, IntPtr wParam, IntPtr lParam, ref bool handled)
    {
        switch (message)
        {
            case Native.WM_NCHITTEST:
                if (!OverMaximize(lParam)) { Look(null); break; }
                handled = true;
                return Native.HTMAXBUTTON;
            case Native.WM_NCMOUSEMOVE when wParam == Native.HTMAXBUTTON:
                Native.TrackNonClientLeave(hwnd);
                if (maximize.Tag as string != "Down") Look("Over");
                break;
            case Native.WM_NCMOUSELEAVE:
                Look(null);
                break;
            // Windows would draw and run an old-style button for these.
            case Native.WM_NCLBUTTONDOWN or Native.WM_NCLBUTTONDBLCLK when wParam == Native.HTMAXBUTTON:
                Look("Down");
                handled = true;
                break;
            case Native.WM_NCLBUTTONUP when wParam == Native.HTMAXBUTTON:
                var pressed = maximize.Tag as string == "Down";
                Look(null);
                handled = true;
                if (pressed) window.Dispatcher.BeginInvoke(ToggleMaximize);
                break;
        }
        return IntPtr.Zero;
    }

    void Look(string? state)
    {
        if (maximize.Tag as string != state) maximize.Tag = state;
    }

    bool OverMaximize(IntPtr lParam)
    {
        if (!maximize.IsVisible || PresentationSource.FromVisual(maximize) == null) return false;
        // Signed: screens left of or above the main one have negative places.
        var at = maximize.PointFromScreen(new Point((short)(lParam.ToInt64() & 0xFFFF), (short)((lParam.ToInt64() >> 16) & 0xFFFF)));
        // The top edge still resizes.
        var edge = window.WindowState == WindowState.Maximized ? 0 : 6;
        return at.X >= 0 && at.X < maximize.ActualWidth && at.Y >= edge && at.Y < maximize.ActualHeight;
    }
}
