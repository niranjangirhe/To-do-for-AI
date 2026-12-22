using System;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Controls.Primitives;
using System.Windows.Input;
using System.Windows.Interop;
using System.Windows.Threading;
using TodoForAI.Core;

namespace TodoForAI;

/// <summary>
/// Quick add, over whatever the user is doing (Win+Alt+N). Enter adds,
/// Ctrl+Enter also copies the start prompt. It closes when the user goes
/// elsewhere; what was typed is still there next time (Hub.Quick).
/// </summary>
public partial class QuickAddWindow : Window
{
    readonly FormModel form = Hub.Shared.Quick;
    bool closing;

    public QuickAddWindow()
    {
        InitializeComponent();
        DataContext = form;
        HintText.Text = (Hub.Shared.QuickAddKeyWorks ? "Win Alt N opens this from anywhere. " : "") + "Ctrl Enter adds it and copies the prompt.";
        Hub.Shared.Store.Changed += form.RefreshProjects;
        Closing += (_, _) => closing = true;
        Closed += (_, _) => Hub.Shared.Store.Changed -= form.RefreshProjects;
        Deactivated += (_, _) =>
        {
            // Not while it saves: an error needs a place to show.
            if (!closing && !form.Busy && !saving) Dispatcher.BeginInvoke(DispatcherPriority.Background, () => { if (!closing && !IsActive) Close(); });
        };
        Loaded += (_, _) => { TitleBox.Focus(); TitleBox.SelectAll(); };
    }

    protected override void OnSourceInitialized(EventArgs e)
    {
        base.OnSourceInitialized(e);
        // Windows 11 rounds the corners and draws the edge and shadow.
        if (Native.TryRoundCorners(new WindowInteropHelper(this).Handle)) Edge.BorderThickness = new Thickness(0);
    }

    void Window_MouseLeftButtonDown(object sender, MouseButtonEventArgs e)
    {
        if (e.ButtonState == MouseButtonState.Pressed) DragMove();
    }

    void Window_PreviewKeyDown(object sender, KeyEventArgs e)
    {
        if (e.Key == Key.Escape && Keyboard.Modifiers == ModifierKeys.None) { e.Handled = true; if (!saving) Close(); }
        else if (e.Key == Key.Enter && Keyboard.Modifiers == ModifierKeys.Control) { e.Handled = true; Add(copy: true); }
    }

    void Add_Click(object sender, RoutedEventArgs e) => Add(copy: false);

    bool saving;

    async void Add(bool copy)
    {
        if (saving || !form.CanSave) return;
        saving = true;
        try
        {
            var item = await Hub.Shared.SaveQuick();
            if (item == null) return; // the form says why
            var main = Hub.Shared.Main;
            if (copy)
            {
                if (Hub.Shared.Copy(Wording.Prompt(item.Id))) main.Say("Added, and the prompt is copied");
                else { AppWindows.ShowList(); main.CopyPrompt(item.Id); } // shows the text to copy by hand
            }
            else main.SayAdded(item, form);
            if (!closing) Close();
        }
        catch (Exception ex)
        {
            Updater.Log("quick add: " + ex);
            MessageBox.Show(this, ex.Message, "Quick add", MessageBoxButton.OK, MessageBoxImage.Warning);
        }
        finally { saving = false; }
    }

    void For_Click(object sender, RoutedEventArgs e)
    {
        Menu(ForButton,
            ("Me", form.IsMe, () => form.IsMe = true),
            ("An agent", form.IsAgent, () => form.IsAgent = true),
            ("Someone else", form.IsOther, () =>
            {
                form.IsOther = true;
                Dispatcher.BeginInvoke(DispatcherPriority.Loaded, () => NameBox.Focus());
            }));
    }

    void Project_Click(object sender, RoutedEventArgs e)
    {
        var choices = new (string, bool, Action)[form.Projects.Count];
        for (var i = 0; i < choices.Length; i++)
        {
            var p = form.Projects[i];
            choices[i] = (p.Name, p == form.Project, () => form.Project = p);
        }
        Menu(ProjectButton, choices);
    }

    static void Menu(Button under, params (string Label, bool Chosen, Action Choose)[] choices)
    {
        var menu = new ContextMenu { PlacementTarget = under, Placement = PlacementMode.Bottom, MaxHeight = 400 };
        foreach (var (label, chosen, choose) in choices)
        {
            // A TextBlock: in a plain header "_" would mark an access key.
            var item = new MenuItem { Header = new TextBlock { Text = label }, IsCheckable = true, IsChecked = chosen };
            item.Click += (_, _) => choose();
            menu.Items.Add(item);
        }
        menu.IsOpen = true;
    }

    void Details_Click(object sender, RoutedEventArgs e)
    {
        form.ShowDetails = true;
        Dispatcher.BeginInvoke(DispatcherPriority.Loaded, () => SummaryBox.Focus());
    }
}
