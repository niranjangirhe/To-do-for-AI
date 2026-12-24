using System;
using System.Collections.Generic;
using System.Windows;
using System.Windows.Input;

namespace TodoForAI;

/// <summary>Opens the app's windows, one of each. Closing a window frees it;
/// the app keeps running in the tray.</summary>
public static class AppWindows
{
    static readonly Dictionary<Type, Window> open = [];
    static TrayPanel? panel;

    public static void ShowList() => Show<ListWindow>();

    public static bool ListIsOpen => open.ContainsKey(typeof(ListWindow));

    /// <summary>The user is looking at the list, so a notification would
    /// only repeat what is on the screen.</summary>
    public static bool ListIsActive => open.TryGetValue(typeof(ListWindow), out var w) && w is { IsActive: true, WindowState: not WindowState.Minimized };

    public static void ShowQuickAdd() => Show<QuickAddWindow>();

    public static void ShowSetup(bool welcomeBack = false)
    {
        var w = Show<SetupWindow>();
        if (welcomeBack) w.WelcomeBack();
    }

    public static void ShowSettings(SettingsTab? tab = null)
    {
        var w = Show<SettingsWindow>();
        if (tab is { } t) w.Select(t);
    }

    /// <summary>The panel over the tray icon; a second click closes it.</summary>
    public static void ToggleTrayPanel()
    {
        panel ??= new TrayPanel();
        panel.Toggle();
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
            try { w.Show(); }
            catch
            {
                // Otherwise a window that failed once could never open again.
                open.Remove(typeof(T));
                throw;
            }
        }
        Bring(w);
        return (T)w;
    }

    static void Bring(Window w)
    {
        if (w.WindowState == WindowState.Minimized) SystemCommands.RestoreWindow(w);
        w.Activate();
        // Windows won't let a background app steal focus; flashing Topmost
        // brings it forward after a tray click or a second launch.
        w.Topmost = true;
        w.Topmost = false;
        if (!w.IsKeyboardFocusWithin) w.Focus();
    }
}
