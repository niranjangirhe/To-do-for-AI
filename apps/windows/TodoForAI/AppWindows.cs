using System.Windows;

namespace TodoForAI;

/// <summary>Opens the app's windows, one of each. Closing a window frees it;
/// the app keeps running in the tray.</summary>
public static class AppWindows
{
    static ListWindow? list;

    public static void ShowList()
    {
        if (list == null)
        {
            list = new ListWindow();
            list.Closed += (_, _) => list = null;
            list.Show();
        }
        Bring(list);
    }

    static void Bring(Window w)
    {
        if (w.WindowState == WindowState.Minimized) w.WindowState = WindowState.Normal;
        w.Activate();
        // Windows won't let a background app steal focus; flashing Topmost
        // brings it forward after a tray click or a second launch.
        w.Topmost = true;
        w.Topmost = false;
        w.Focus();
    }
}
