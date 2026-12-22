using System;
using System.Collections.Generic;
using System.Windows;

namespace TodoForAI;

/// <summary>Opens the app's windows, one of each. Closing a window frees it;
/// the app keeps running in the tray.</summary>
public static class AppWindows
{
    static readonly Dictionary<Type, Window> open = [];

    public static void ShowList() => Show<ListWindow>();

    public static void ShowQuickAdd() => Show<QuickAddWindow>();

    public static void ShowSetup() => Show<SetupWindow>();

    public static void ShowSettings(SettingsTab? tab = null)
    {
        var w = Show<SettingsWindow>();
        if (tab is { } t) w.Select(t);
    }

    /// <summary>Runs a launch argument: --show-list, --show-settings,
    /// --show-setup, --quick-add or --check-for-updates. Returns false for
    /// anything else.</summary>
    public static bool Run(string command)
    {
        switch (command.ToLowerInvariant())
        {
            case "--show-list": ShowList(); return true;
            case "--show-settings": ShowSettings(); return true;
            case "--show-setup": ShowSetup(); return true;
            case "--quick-add": ShowQuickAdd(); return true;
            case "--check-for-updates": _ = Updater.Check(userAsked: true); return true;
            default: return false;
        }
    }

    static T Show<T>() where T : Window, new()
    {
        if (!open.TryGetValue(typeof(T), out var w))
        {
            w = new T();
            w.Closed += (_, _) => open.Remove(typeof(T));
            open[typeof(T)] = w;
            w.Show();
        }
        Bring(w);
        return (T)w;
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
