using System.Linq;
using System.Windows;
using System.Windows.Automation;
using System.Windows.Input;

namespace TodoForAI;

/// <summary>
/// A question or a message in the app's own design, for the places outside
/// the list window, which draws its dialogs itself. Windows' own message
/// boxes are not used.
/// </summary>
public partial class AppDialog : Window
{
    AppDialog(string heading, string text, string? go, string cancel, bool enterConfirms)
    {
        InitializeComponent();
        Heading.Text = heading;
        Body.Text = text;
        Body.Visibility = text.Length > 0 ? Visibility.Visible : Visibility.Collapsed;
        AutomationProperties.SetName(this, heading);
        // A message has one button, which takes the accent.
        GoButton.Content = go ?? cancel;
        CancelButton.Content = cancel;
        CancelButton.Visibility = go == null ? Visibility.Collapsed : Visibility.Visible;
        // What deletes a list isn't one Enter away.
        Loaded += (_, _) => { Activate(); (enterConfirms ? GoButton : CancelButton).Focus(); };
    }

    /// <summary>True when the user goes ahead; Esc and Cancel don't.</summary>
    public static bool Ask(Window? owner, string heading, string text, string go, string cancel = "Cancel", bool enterConfirms = true) =>
        Show(owner, new AppDialog(heading, text, go, cancel, enterConfirms));

    public static void Tell(Window? owner, string heading, string text) => Show(owner, new AppDialog(heading, text, null, "OK", true));

    static bool Show(Window? owner, AppDialog d)
    {
        // Over the window the user is in; without one, in the middle of the
        // screen and above other apps, or nobody would see it.
        owner ??= Application.Current?.Windows.OfType<Window>().FirstOrDefault(w => w != d && w is { IsActive: true, IsVisible: true });
        if (owner is { IsVisible: true })
        {
            d.Owner = owner;
        }
        else
        {
            d.WindowStartupLocation = WindowStartupLocation.CenterScreen;
            d.ShowInTaskbar = d.Topmost = true;
        }
        return d.ShowDialog() == true;
    }

    void Go_Click(object sender, RoutedEventArgs e) => DialogResult = true;
    void Cancel_Click(object sender, RoutedEventArgs e) => DialogResult = false;

    void Window_PreviewKeyDown(object sender, KeyEventArgs e)
    {
        if (e.Key != Key.Escape) return;
        e.Handled = true;
        DialogResult = false;
    }

    void Drag(object sender, MouseButtonEventArgs e)
    {
        if (e.ButtonState == MouseButtonState.Pressed) DragMove();
    }
}
