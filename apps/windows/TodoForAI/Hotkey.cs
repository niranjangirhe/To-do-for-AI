using System;
using System.Windows.Interop;

namespace TodoForAI;

/// <summary>Win+Alt+N from any app. Windows gives a combination to one
/// program only, so another may already have it.</summary>
sealed class Hotkey : IDisposable
{
    const int Id = 1;
    const uint Alt = 1, Win = 8, NoRepeat = 0x4000, N = 0x4E;
    readonly HwndSource window;
    readonly Action pressed;

    /// <summary>Windows gave it to this app.</summary>
    public bool Works { get; private set; }

    public Hotkey(Action pressed)
    {
        this.pressed = pressed;
        // A window that only gets messages (HWND_MESSAGE) and never shows.
        window = new HwndSource(new HwndSourceParameters("To-do for AI keys") { ParentWindow = new IntPtr(-3), WindowStyle = 0, Width = 0, Height = 0 });
        window.AddHook(Messages);
    }

    public void Set(bool on)
    {
        if (on == Works) return;
        if (!on)
        {
            Native.UnregisterHotKey(window.Handle, Id);
            Works = false;
            return;
        }
        Works = Native.RegisterHotKey(window.Handle, Id, Win | Alt | NoRepeat, N);
        if (!Works) Updater.Log("Win+Alt+N is taken by another app");
    }

    IntPtr Messages(IntPtr hwnd, int message, IntPtr wParam, IntPtr lParam, ref bool handled)
    {
        if (message == Native.WM_HOTKEY && wParam == Id)
        {
            handled = true;
            window.Dispatcher.BeginInvoke(pressed);
        }
        return IntPtr.Zero;
    }

    public void Dispose()
    {
        Set(false);
        window.Dispose();
    }
}
