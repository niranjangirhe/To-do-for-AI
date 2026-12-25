using System;
using System.ComponentModel;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Controls.Primitives;
using System.Windows.Input;
using System.Windows.Media;
using System.Windows.Navigation;
using System.Windows.Threading;
using TodoForAI.Core;

namespace TodoForAI;

/// <summary>Settings › Your list. What it says and does is in
/// Core\YourListModel.cs; this passes the clicks on.</summary>
public partial class YourListPage : UserControl
{
    readonly YourListModel model = Hub.Shared.YourList;
    /// <summary>The button that began what is going on.</summary>
    UIElement? pressed;

    public YourListPage()
    {
        InitializeComponent();
        DataContext = model;
        Loaded += (_, _) => { model.PropertyChanged -= Changed; model.PropertyChanged += Changed; };
        Unloaded += (_, _) => model.PropertyChanged -= Changed;
    }

    /// <summary>As the last step of setup: without copying from other lists,
    /// and a switch only asks when there is something to ask.</summary>
    public bool IsSetup
    {
        get => isSetup;
        set
        {
            isSetup = value;
            PlacesTitle.Visibility = OfferArea.Visibility = CopyArea.Visibility = value ? Visibility.Collapsed : Visibility.Visible;
        }
    }
    bool isSetup;

    /// <summary>A result can come below the edge of a small window.</summary>
    void Changed(object? sender, PropertyChangedEventArgs e)
    {
        if (e.PropertyName == nameof(YourListModel.HasResult) && model.HasResult)
            Dispatcher.BeginInvoke(DispatcherPriority.Loaded, () => ResultCard.BringIntoView());
        // Where the list is now, is said at the top.
        if (e.PropertyName == nameof(YourListModel.HasMoved) && model.HasMoved) Scroller.ScrollToTop();
        // The button was off while it worked, or its question is answered.
        if ((e.PropertyName == nameof(YourListModel.IsWorking) && !model.IsWorking) || (e.PropertyName == nameof(YourListModel.HasQuestion) && !model.HasQuestion))
            Dispatcher.BeginInvoke(DispatcherPriority.Input, Refocus);
    }

    void Refocus()
    {
        if (!IsVisible || model.IsWorking || model.HasQuestion || Window.GetWindow(this) is not { IsActive: true }) return;
        if (Keyboard.FocusedElement is ButtonBase { IsVisible: true } or TextBoxBase or PasswordBox) return; // the user went on
        if (pressed is { IsVisible: true, IsEnabled: true } && pressed.Focus()) return;
        if (PlaceList.ItemContainerGenerator.ContainerFromIndex(Array.IndexOf(ListPlaces.All, model.Choice)) is { } row) Ui.Below<RadioButton>(row)?.Focus();
    }

    static async void Do(Func<Task> work)
    {
        try { await work(); }
        catch (Exception e) { Updater.Log("your list: " + e); }
    }

    void Details_Click(object sender, RoutedEventArgs e)
    {
        if (((FrameworkElement)sender).DataContext is not Notice n) return;
        n.ShowsDetail = !n.ShowsDetail;
        if (n.ShowsDetail && Ui.Above<ContentPresenter>(VisualTreeHelper.GetParent((DependencyObject)sender)) is { } all)
            Dispatcher.BeginInvoke(DispatcherPriority.Loaded, () => all.BringIntoView());
    }

    void Notice_Click(object sender, RoutedEventArgs e)
    {
        if (((FrameworkElement)sender).DataContext is Notice n) Begin(sender, n.Press);
    }

    void Change_Click(object sender, RoutedEventArgs e) => model.ChangeSaved();

    void CancelChange_Click(object sender, RoutedEventArgs e)
    {
        model.CancelChange();
        pressed = ChangeButton;
        Dispatcher.BeginInvoke(DispatcherPriority.Input, Refocus);
    }

    void Test_Click(object sender, RoutedEventArgs e) => Begin(sender, model.Test);
    void Use_Click(object sender, RoutedEventArgs e) => Begin(sender, isSetup ? model.AskIfNeeded : model.Ask);
    void Copy_Click(object sender, RoutedEventArgs e) => Begin(sender, model.Copy.Press);

    void SyncNow_Click(object sender, RoutedEventArgs e) => Begin(sender, model.Sync.SyncNow);
    void Download_Click(object sender, RoutedEventArgs e) => Begin(sender, model.Sync.DownloadAgain);
    static SyncChangeModel? ChangeOf(object sender) => ((FrameworkElement)sender).DataContext as SyncChangeModel;
    void AskDiscard_Click(object sender, RoutedEventArgs e) => ChangeOf(sender)?.AskDiscard();
    void KeepChange_Click(object sender, RoutedEventArgs e) => ChangeOf(sender)?.Keep();
    void Discard_Click(object sender, RoutedEventArgs e) { if (ChangeOf(sender) is { } c) Begin(sender, c.Discard); }
    void TryChange_Click(object sender, RoutedEventArgs e) { if (ChangeOf(sender) is { } c) Begin(sender, c.TryAgain); }
    void Restore_Click(object sender, RoutedEventArgs e) { if (ChangeOf(sender) is { } c) Begin(sender, c.Restore); }

    void Begin(object button, Func<Task> work)
    {
        pressed = (UIElement)button;
        Do(async () =>
        {
            await work();
            // The button may be gone with what it was about.
            await Dispatcher.BeginInvoke(DispatcherPriority.Input, Refocus);
        });
    }

    void Copy_Expanded(object sender, RoutedEventArgs e) =>
        Dispatcher.BeginInvoke(DispatcherPriority.Background, () => ((FrameworkElement)sender).BringIntoView());

    void Link_RequestNavigate(object sender, RequestNavigateEventArgs e)
    {
        Ui.OpenInBrowser(e.Uri.ToString());
        e.Handled = true;
    }
}
