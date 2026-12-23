using System;
using System.Runtime.InteropServices;

namespace TodoForAI;

/// <summary>The Windows calls WPF has no wrapper for.</summary>
static class Native
{
    [StructLayout(LayoutKind.Sequential)]
    public struct Rect { public int Left, Top, Right, Bottom; }

    [StructLayout(LayoutKind.Sequential)]
    public struct Point { public int X, Y; }

    [StructLayout(LayoutKind.Sequential)]
    public struct MonitorInfo { public int Size; public Rect Monitor, Work; public uint Flags; }

    [StructLayout(LayoutKind.Sequential)]
    struct Margins { public int Left, Right, Top, Bottom; }

    [StructLayout(LayoutKind.Sequential)]
    struct TrackMouse { public int Size; public uint Flags; public IntPtr Window; public uint HoverTime; }

    public const int WM_NCHITTEST = 0x0084, WM_NCMOUSEMOVE = 0x00A0, WM_NCLBUTTONDOWN = 0x00A1, WM_NCLBUTTONUP = 0x00A2,
        WM_NCLBUTTONDBLCLK = 0x00A3, WM_NCMOUSELEAVE = 0x02A2, WM_HOTKEY = 0x0312;
    public const int HTMAXBUTTON = 9;

    [DllImport("dwmapi.dll")] static extern int DwmSetWindowAttribute(IntPtr window, int attribute, ref int value, int size);
    [DllImport("dwmapi.dll")] static extern int DwmExtendFrameIntoClientArea(IntPtr window, ref Margins margins);
    [DllImport("user32.dll", EntryPoint = "GetWindowLongPtrW", SetLastError = true)] static extern IntPtr GetWindowLongPtr(IntPtr window, int index);
    [DllImport("user32.dll", EntryPoint = "SetWindowLongPtrW", SetLastError = true)] static extern IntPtr SetWindowLongPtr(IntPtr window, int index, IntPtr value);
    [DllImport("user32.dll")] [return: MarshalAs(UnmanagedType.Bool)] public static extern bool AllowSetForegroundWindow(int process);
    [DllImport("user32.dll")] [return: MarshalAs(UnmanagedType.Bool)] public static extern bool SetForegroundWindow(IntPtr window);
    [DllImport("uxtheme.dll", EntryPoint = "#135")] static extern int SetPreferredAppMode(int mode);
    [DllImport("uxtheme.dll", EntryPoint = "#136")] static extern void FlushMenuThemes();
    [DllImport("user32.dll")] static extern IntPtr GetSystemMenu(IntPtr window, [MarshalAs(UnmanagedType.Bool)] bool revert);
    [DllImport("user32.dll")] [return: MarshalAs(UnmanagedType.Bool)] public static extern bool GetWindowRect(IntPtr window, out Rect rect);
    [DllImport("user32.dll")] public static extern IntPtr MonitorFromWindow(IntPtr window, uint flags);
    [DllImport("user32.dll")] public static extern IntPtr MonitorFromPoint(Point point, uint flags);
    [DllImport("user32.dll", EntryPoint = "GetMonitorInfoW")] [return: MarshalAs(UnmanagedType.Bool)] static extern bool GetMonitorInfo(IntPtr monitor, ref MonitorInfo info);
    [DllImport("user32.dll")] [return: MarshalAs(UnmanagedType.Bool)] public static extern bool GetCursorPos(out Point point);
    [DllImport("user32.dll", SetLastError = true)] [return: MarshalAs(UnmanagedType.Bool)]
    public static extern bool SetWindowPos(IntPtr window, IntPtr after, int x, int y, int width, int height, uint flags);
    [DllImport("user32.dll", EntryPoint = "TrackMouseEvent")] [return: MarshalAs(UnmanagedType.Bool)] static extern bool TrackMouseEvent(ref TrackMouse track);
    [DllImport("user32.dll", SetLastError = true)] [return: MarshalAs(UnmanagedType.Bool)] public static extern bool RegisterHotKey(IntPtr window, int id, uint modifiers, uint key);
    [DllImport("user32.dll", SetLastError = true)] [return: MarshalAs(UnmanagedType.Bool)] public static extern bool UnregisterHotKey(IntPtr window, int id);
    [DllImport("shell32.dll", PreserveSig = true)] static extern int GetCurrentProcessExplicitAppUserModelID([MarshalAs(UnmanagedType.LPWStr)] out string id);
    [DllImport("shell32.dll", PreserveSig = true)] static extern int SetCurrentProcessExplicitAppUserModelID([MarshalAs(UnmanagedType.LPWStr)] string id);

    public const uint SWP_NOSIZE = 1, SWP_NOMOVE = 2, SWP_NOZORDER = 4, SWP_NOACTIVATE = 0x10;

    /// <summary>
    /// The Mica material behind the window's transparent parts (Windows 11
    /// 22H2 and later). False, with nothing changed that shows, anywhere
    /// else: the caller then paints an ordinary background.
    /// </summary>
    public static bool TryMica(IntPtr window)
    {
        if (!OperatingSystem.IsWindowsVersionAtLeast(10, 0, 22621)) return false;
        try
        {
            var margins = new Margins { Left = -1, Right = -1, Top = -1, Bottom = -1 };
            if (DwmExtendFrameIntoClientArea(window, ref margins) != 0) return false;
            var mica = 2; // DWMSBT_MAINWINDOW for DWMWA_SYSTEMBACKDROP_TYPE
            return DwmSetWindowAttribute(window, 38, ref mica, sizeof(int)) == 0;
        }
        catch (Exception e) when (e is DllNotFoundException or EntryPointNotFoundException)
        {
            return false;
        }
    }

    /// <summary>The window menu (right click on a title bar) dark when
    /// Windows is. Windows has no documented call for it; these two are what
    /// its own programs use since version 1903. Without them it is light.</summary>
    public static void FollowThemeInMenus()
    {
        if (!OperatingSystem.IsWindowsVersionAtLeast(10, 0, 18362)) return;
        try
        {
            SetPreferredAppMode(1); // AllowDark
            FlushMenuThemes();
        }
        catch (Exception e) when (e is DllNotFoundException or EntryPointNotFoundException) { }
    }

    /// <summary>Rounded corners for a window without a frame (Windows 11);
    /// Windows then draws its shadow too.</summary>
    public static bool TryRoundCorners(IntPtr window)
    {
        if (!OperatingSystem.IsWindowsVersionAtLeast(10, 0, 22000)) return false;
        try
        {
            var round = 2; // DWMWCP_ROUND for DWMWA_WINDOW_CORNER_PREFERENCE
            return DwmSetWindowAttribute(window, 33, ref round, sizeof(int)) == 0;
        }
        catch (Exception e) when (e is DllNotFoundException or EntryPointNotFoundException)
        {
            return false;
        }
    }

    const int GWL_STYLE = -16, GWL_EXSTYLE = -20;

    /// <summary>Without WS_SYSMENU, Windows doesn't draw its own caption
    /// buttons behind ours, where Mica would let them show through. The
    /// window menu still works: WindowFrame opens it.</summary>
    public static void HideSystemButtons(IntPtr window)
    {
        // Windows makes the menu when first asked, and only while the style
        // is there.
        GetSystemMenu(window, false);
        SetWindowLongPtr(window, GWL_STYLE, new IntPtr(GetWindowLongPtr(window, GWL_STYLE).ToInt64() & ~0x00080000L));
    }

    /// <summary>Keeps a panel out of Alt+Tab.</summary>
    public static void MakeToolWindow(IntPtr window) =>
        SetWindowLongPtr(window, GWL_EXSTYLE, new IntPtr(GetWindowLongPtr(window, GWL_EXSTYLE).ToInt64() | 0x00000080L));

    public static MonitorInfo? Monitor(IntPtr monitor)
    {
        var info = new MonitorInfo { Size = Marshal.SizeOf<MonitorInfo>() };
        return GetMonitorInfo(monitor, ref info) ? info : null;
    }

    /// <summary>Asks for WM_NCMOUSELEAVE once the pointer leaves the title
    /// bar's buttons.</summary>
    public static void TrackNonClientLeave(IntPtr window)
    {
        var t = new TrackMouse { Size = Marshal.SizeOf<TrackMouse>(), Flags = 0x00000002 | 0x00000010, Window = window };
        TrackMouseEvent(ref t);
    }

    /// <summary>
    /// The app's identity for the taskbar, jump list and notifications.
    /// Velopack sets the installed app's, the same as its Start menu
    /// shortcut has; a build folder gets one of its own.
    /// </summary>
    public static string AppId(string fallback, bool always = false)
    {
        try
        {
            if (!always && GetCurrentProcessExplicitAppUserModelID(out var id) == 0 && !string.IsNullOrEmpty(id)) return id;
        }
        catch (COMException) { }
        SetCurrentProcessExplicitAppUserModelID(fallback);
        return fallback;
    }
}
