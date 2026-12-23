using System;
using System.Windows;
using Microsoft.Win32;

namespace TodoForAI;

/// <summary>
/// The app's colours: light, dark or high contrast, following Windows while
/// the app runs. WPF's ThemeMode does the same for its own controls and
/// title bars, and keeps its resources first in the application's list; these
/// come after it, so they win.
///
/// The dictionaries are added from code, not App.xaml: setting
/// Application.Resources there would replace the one ThemeMode filled.
/// </summary>
public static class Theme
{
    const string Themes = "pack://application:,,,/TodoForAI;component/Themes/";
    static ResourceDictionary? colours;
    static string? shown;

    public static event Action? Changed;

    public static void Start(Application app)
    {
        Apply(app);
        app.Resources.MergedDictionaries.Add(new ResourceDictionary { Source = new Uri(Themes + "Controls.xaml") });
        SystemEvents.UserPreferenceChanged += (_, e) =>
        {
            if (e.Category is UserPreferenceCategory.General or UserPreferenceCategory.Color
                or UserPreferenceCategory.Accessibility or UserPreferenceCategory.VisualStyle)
                app.Dispatcher.BeginInvoke(() => Apply(app));
        };
    }

    public static void Apply(Application app)
    {
        var name = SystemParameters.HighContrast ? "HighContrast" : IsLight ? "Light" : "Dark";
        if (name == shown) return;
        shown = name;
        var next = new ResourceDictionary { Source = new Uri(Themes + name + ".xaml") };
        var all = app.Resources.MergedDictionaries;
        var at = colours == null ? -1 : all.IndexOf(colours);
        if (at >= 0) all[at] = next; else all.Add(next);
        colours = next;
        Native.FollowThemeInMenus();
        Changed?.Invoke();
    }

    /// <summary>For the windows with an ordinary title bar: the app's font and
    /// colours. On Windows 11 22H2 and later WPF gives them Mica; its style
    /// leaves the first Windows 11 with nothing behind the text.</summary>
    public static void Dress(Window window)
    {
        window.SetResourceReference(System.Windows.Controls.Control.FontFamilyProperty, "AppFont");
        window.SetResourceReference(System.Windows.Controls.Control.ForegroundProperty, "TextBrush");
        window.FontSize = 14;
        window.UseLayoutRounding = true;
        if (!OperatingSystem.IsWindowsVersionAtLeast(10, 0, 22621))
            window.SetResourceReference(System.Windows.Controls.Control.BackgroundProperty, "PaneBrush");
    }

    /// <summary>The same question, with the same answer when the value is
    /// missing, as WPF's ThemeManager; otherwise its controls and ours could
    /// disagree.</summary>
    static bool IsLight
    {
        get
        {
            const string key = @"HKEY_CURRENT_USER\Software\Microsoft\Windows\CurrentVersion\Themes\Personalize";
            try
            {
                return ((Registry.GetValue(key, "AppsUseLightTheme", null) ?? Registry.GetValue(key, "SystemUsesLightTheme", null)) as int? ?? 0) != 0;
            }
            catch (Exception)
            {
                return true;
            }
        }
    }
}
