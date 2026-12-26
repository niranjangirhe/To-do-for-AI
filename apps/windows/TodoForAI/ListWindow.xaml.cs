using System;
using System.ComponentModel;
using System.Globalization;
using System.Linq;
using System.Windows;
using System.Windows.Automation.Peers;
using System.Windows.Controls;
using System.Windows.Controls.Primitives;
using System.Windows.Input;
using System.Windows.Media;
using System.Windows.Threading;
using TodoForAI.Core;

namespace TodoForAI;

/// <summary>
/// The list, native: what it shows and does is in Core\MainModel.cs, which
/// outlives the window. Here are only the parts that need WPF: the title
/// bar, columns, keys, focus and the taskbar badge.
/// </summary>
public partial class ListWindow : Window
{
    readonly MainModel main = Hub.Shared.Main;
    readonly WindowFrame frame;
    IInputElement? beforeDialog;
    bool narrow;

    public ListWindow()
    {
        InitializeComponent();
        // Before the bindings run, so nothing flashes in the wrong place.
        LayOut(Width);
        DataContext = main;
        frame = new WindowFrame(this, Root, MaximizeButton, MaximizeIcon);
        PlaceOnScreen();
        SizeChanged += (_, e) => { if (e.WidthChanged) LayOut(Root.ActualWidth > 0 ? Root.ActualWidth : e.NewSize.Width); };
        // Agents may have changed a shared online list from another
        // computer, which sends no event here.
        Activated += (_, _) => { Hub.Shared.WindowActivated(); KeepRow(); };
        main.PropertyChanged += Main_PropertyChanged;
        main.RowsChanged += KeepRow;
        Theme.Changed += KeepRow;
        Hub.Shared.Store.Changed += Badge;
        Closed += (_, _) =>
        {
            main.PropertyChanged -= Main_PropertyChanged;
            main.RowsChanged -= KeepRow;
            Theme.Changed -= KeepRow;
            Hub.Shared.Store.Changed -= Badge;
        };
        Loaded += (_, _) =>
        {
            Badge();
            if (main.HasDialog) FocusDialog(); else FocusList();
        };
    }

    protected override void OnSourceInitialized(EventArgs e)
    {
        base.OnSourceInitialized(e);
        frame.Attach();
    }

    // Size

    /// <summary>The size it had last time, if it still fits a screen;
    /// otherwise the design's, or most of a smaller screen.</summary>
    void PlaceOnScreen()
    {
        var area = SystemParameters.WorkArea;
        WindowStartupLocation = WindowStartupLocation.CenterScreen;
        var (width, height, maximised) = AppSettings.ListSize;
        Width = Math.Clamp(width > 0 ? width : 1280, MinWidth, Math.Max(MinWidth, area.Width * 0.94));
        Height = Math.Clamp(height > 0 ? height : 800, MinHeight, Math.Max(MinHeight, area.Height * 0.94));
        if (maximised) WindowState = WindowState.Maximized;
        Closing += (_, _) =>
        {
            var b = RestoreBounds;
            if (!b.IsEmpty) AppSettings.ListSize = (b.Width, b.Height, WindowState == WindowState.Maximized);
        };
    }

    void LayOut(double width)
    {
        var l = Core.Layout.For(width);
        narrow = l.Narrow;
        main.ShowsLabels = l.Labels;
        main.NavCompact = l.NavCompact;
        if (!l.Narrow) main.NavOpen = false;
        main.IsNarrow = l.Narrow;
        NavColumn.Width = new GridLength(l.NavWidth);
        listWidth = l.ListWidth;
        ContentPanel.CornerRadius = new CornerRadius(l.Narrow ? 0 : 8, 0, 0, 0);
        ContentPanel.BorderThickness = new Thickness(l.Narrow ? 0 : 1, 1, 0, 0);
        // As drawn: a line under the commands only beside the to-do.
        CommandBar.BorderThickness = new Thickness(0, 0, 0, l.Narrow ? 0 : 1);
        ShowNav(l.NavWidth);
        ShowColumns();
    }

    double listWidth = 380;

    /// <summary>In a narrow window the navigation pane opens over the list.</summary>
    void ShowNav(double width)
    {
        NavPane.Width = narrow ? 280 : width;
        NavPane.Visibility = !narrow || main.NavOpen ? Visibility.Visible : Visibility.Collapsed;
        NavScrim.Visibility = narrow && main.NavOpen ? Visibility.Visible : Visibility.Collapsed;
        NavPane.BorderThickness = new Thickness(0, 0, narrow ? 1 : 0, 0);
        if (narrow) NavPane.SetResourceReference(Border.BackgroundProperty, "PaneBrush");
        else NavPane.Background = Brushes.Transparent;
    }

    void ShowColumns()
    {
        var everything = new GridLength(1, GridUnitType.Star);
        var nothing = new GridLength(0);
        ListColumn.Width = !narrow ? new GridLength(listWidth) : main.ShowsDetail ? nothing : everything;
        DetailColumn.Width = !narrow || main.ShowsDetail ? everything : nothing;
        ListPane.BorderThickness = new Thickness(0, 0, narrow ? 0 : 1, 0);
    }

    void Main_PropertyChanged(object? sender, PropertyChangedEventArgs e)
    {
        switch (e.PropertyName)
        {
            case nameof(MainModel.ShowsDetail):
                ShowColumns();
                if (!narrow || !IsActive) break;
                // The part that had the focus is gone.
                if (main.ShowsDetail) Later(() => BackButton.Focus());
                else Later(FocusList);
                break;
            case nameof(MainModel.NavOpen):
                ShowNav(NavColumn.Width.Value);
                if (main.NavOpen) Later(() => FocusSelected(NavList));
                else if (NavPane.IsKeyboardFocusWithin || !IsKeyboardFocusWithin) Later(FocusList);
                break;
            case nameof(MainModel.Detail):
                DetailScroll.ScrollToTop();
                break;
            case nameof(MainModel.Dialog):
                if (main.HasDialog)
                {
                    if (IsKeyboardFocusWithin && !DialogHost.IsKeyboardFocusWithin) beforeDialog ??= Keyboard.FocusedElement;
                    FocusDialog();
                }
                else
                {
                    var back = beforeDialog;
                    beforeDialog = null;
                    // Not to a row: the focus would choose it, and what was just
                    // added is open now. The list goes to the chosen row.
                    if (back is ListBoxItem { DataContext: ListEntry }) back = null;
                    Later(() => { if (back is not UIElement { IsVisible: true, IsEnabled: true } u || !u.Focus()) FocusList(); });
                }
                break;
        }
    }

    // Focus

    /// <summary>After layout, when what just appeared can take it.</summary>
    void Later(Action action) => Dispatcher.BeginInvoke(DispatcherPriority.Loaded, () => { if (IsLoaded) action(); });

    void FocusDialog() => Later(() =>
    {
        // A question starts on Cancel, a form on its first field. That is
        // looked up: "First" can mean the form's buttons, which come before
        // its fields in the layout, and what was typed next would be lost.
        DialogHost.UpdateLayout();
        if (main.Dialog is FormModel && Ui.Below<TextBox>(DialogHost) is { } field) field.Focus();
        else DialogHost.MoveFocus(new TraversalRequest(main.Dialog is ConfirmDialog ? FocusNavigationDirection.Last : FocusNavigationDirection.First));
    });

    bool telling;

    /// <summary>Another theme makes the search badges anew, sometimes more
    /// than once. For screen readers the list of badges and each entry in it
    /// remember what they held, and would have no badges.</summary>
    void Badge_Loaded(object sender, RoutedEventArgs e)
    {
        if (telling) return;
        telling = true;
        Later(() =>
        {
            telling = false;
            // Null when nothing has asked for it.
            if (UIElementAutomationPeer.FromElement(BadgeList) is { } list) Refresh(list);
        });

        static void Refresh(AutomationPeer peer)
        {
            peer.ResetChildrenCache();
            foreach (var child in peer.GetChildren() ?? []) Refresh(child);
        }
    }

    bool keeping;

    /// <summary>The rows may have been made anew, by an agent's change or
    /// another theme. The chosen one keeps its highlight, and the keyboard
    /// goes back to it if its row took the focus along.</summary>
    void KeepRow()
    {
        if (keeping) return;
        keeping = true;
        Later(() =>
        {
            keeping = false;
            if (main.Selected is { } row && Rows.SelectedItem != row) Rows.SelectedItem = row;
            // Not from another window of the app.
            if (!IsActive || main.HasDialog) return;
            if (Keyboard.FocusedElement is Visual at && at != this && at.IsDescendantOf(this)) return;
            if (Keyboard.FocusedElement is FrameworkContentElement) return; // a link in the notes
            if (Keyboard.FocusedElement is DependencyObject other && Ui.Above<ContextMenu>(other) != null) return;
            FocusList();
        });
    }

    /// <summary>Older activity is loaded shortly before its end is
    /// reached.</summary>
    void Rows_ScrollChanged(object sender, ScrollChangedEventArgs e)
    {
        if (e.ExtentHeight > e.ViewportHeight && e.VerticalOffset + e.ViewportHeight > e.ExtentHeight - 400) Run(main.MoreActivity);
    }

    void Rows_SelectionChanged(object sender, SelectionChangedEventArgs e)
    {
        if (Rows.SelectedItem == null) KeepRow();
    }

    void FocusList()
    {
        if (main.HasDialog) return;
        if (main.ShowsList && FocusSelected(Rows)) return;
        // An empty view or no list: its name in the navigation pane, not
        // whatever comes first in the window.
        if (NavPane.IsVisible && FocusSelected(NavList)) return;
        Body.MoveFocus(new TraversalRequest(FocusNavigationDirection.First));
    }

    /// <summary>WPF gives the focus to the window itself when the row or box
    /// that had it goes away (ticked off, moved, sent); then no key would
    /// work in the list.</summary>
    protected override void OnGotKeyboardFocus(KeyboardFocusChangedEventArgs e)
    {
        base.OnGotKeyboardFocus(e);
        if (e.NewFocus == this) Later(() => { if (IsKeyboardFocused) FocusList(); });
    }

    static bool FocusSelected(ListBox list)
    {
        if (list.SelectedItem == null) return list.Items.Count > 0 && list.Focus();
        // A row that was just added has nothing on screen before a layout.
        list.UpdateLayout();
        list.ScrollIntoView(list.SelectedItem);
        list.UpdateLayout();
        return list.ItemContainerGenerator.ContainerFromItem(list.SelectedItem) is ListBoxItem i ? i.Focus() : list.Focus();
    }

    void FocusSearch()
    {
        if (main.HasDialog || main.ShowsState) return;
        if (main.IsNarrow)
        {
            main.DetailOpen = false;
            main.SearchOpen = true;
            Later(() => { BarSearchBox.Focus(); BarSearchBox.SelectAll(); });
        }
        else
        {
            SearchBox.Focus();
            SearchBox.SelectAll();
        }
    }

    // Keys

    void Window_PreviewKeyDown(object sender, KeyEventArgs e)
    {
        var key = e.Key == Key.System ? e.SystemKey : e.Key;
        // An open drop-down or menu uses its keys itself.
        if (Keyboard.FocusedElement is DependencyObject focus && (Ui.Above<ContextMenu>(focus) != null || Ui.Above<ComboBox>(focus) is { IsDropDownOpen: true })) return;
        e.Handled = Shortcut(key, Keyboard.Modifiers);
    }

    bool Shortcut(Key key, ModifierKeys modifiers)
    {
        var inText = Keyboard.FocusedElement as TextBoxBase;
        if (main.HasDialog)
        {
            if ((key, modifiers) == (Key.Enter, ModifierKeys.Control) && main.Dialog is FormModel) { _ = main.SaveDialog(); return true; }
            return (key, modifiers) == (Key.Escape, ModifierKeys.None) && main.Escape();
        }
        switch (key, modifiers)
        {
            case (Key.N, ModifierKeys.Control): if (main.CanChange) main.NewItem(); return true;
            case (Key.C, ModifierKeys.Control | ModifierKeys.Shift): if (main.ShowsDetail || main.ShowsList) main.CopyPrompt(); return true;
            case (Key.Enter, ModifierKeys.Control):
                if (inText?.DataContext is QuestionCard card) _ = main.SendReply(card);
                else if (main.ShowsDetail || Rows.IsKeyboardFocusWithin) _ = main.ToggleDone();
                return true;
            case (Key.F, ModifierKeys.Control): FocusSearch(); return true;
            case (Key.Z, ModifierKeys.Control):
                // Typing comes first; an untouched box has nothing to undo.
                if (inText is { CanUndo: true, IsReadOnly: false } || !main.CanUndo) return false;
                _ = main.Undo();
                return true;
            case (Key.F2, ModifierKeys.None): if (main.ShowsDetail || Rows.IsKeyboardFocusWithin) main.EditItem(); return true;
            case (Key.F5, ModifierKeys.None): main.TryAgain(); return true;
            case (Key.Left, ModifierKeys.Alt) or (Key.BrowserBack, ModifierKeys.None):
                if (!main.ShowsBack) return false;
                main.DetailOpen = false;
                return true;
            case (Key.Escape, ModifierKeys.None): return main.Escape();
            default: return false;
        }
    }

    /// <summary>Down goes from the search box to what it found.</summary>
    void Search_PreviewKeyDown(object sender, KeyEventArgs e)
    {
        if (e.Key is not (Key.Down or Key.Enter) || Keyboard.Modifiers != ModifierKeys.None) return;
        e.Handled = true;
        FocusList();
    }

    /// <summary>Tab goes from the search in the title bar to its badges, not
    /// through the commands between them, and Shift+Tab back.</summary>
    void ClearSearch_PreviewKeyDown(object sender, KeyEventArgs e)
    {
        if (e.Key == Key.Tab && Keyboard.Modifiers == ModifierKeys.None) e.Handled = Ui.Below<ToggleButton>(BadgeList)?.Focus() == true;
    }

    void Badges_PreviewKeyDown(object sender, KeyEventArgs e)
    {
        if (e.Key != Key.Tab || Keyboard.Modifiers != ModifierKeys.Shift || Keyboard.FocusedElement != Ui.Below<ToggleButton>(BadgeList)) return;
        // Hidden in a narrow window, where the search box is just above.
        e.Handled = ClearSearchButton.IsVisible && ClearSearchButton.Focus();
    }

    void Rows_KeyDown(object sender, KeyEventArgs e)
    {
        if (Keyboard.Modifiers != ModifierKeys.None || Rows.SelectedItem is not ListEntry { IsHeader: false }) return;
        if (e.Key == Key.Enter)
        {
            e.Handled = true;
            if (narrow) main.DetailOpen = true;
            else if (main.Detail is { IsAsking: true }) Ui.Below<TextBox>(AskingList)?.Focus();
            else DetailBody.MoveFocus(new TraversalRequest(FocusNavigationDirection.First));
        }
        else if (e.Key == Key.Delete)
        {
            e.Handled = true;
            main.DeleteItem();
        }
    }

    /// <summary>Enter sends, Shift+Enter starts a new line. Input methods
    /// report their own Enter as another key, so it isn't caught here.</summary>
    void Reply_PreviewKeyDown(object sender, KeyEventArgs e)
    {
        if (e.Key != Key.Enter || Keyboard.Modifiers != ModifierKeys.None) return;
        e.Handled = true;
        if ((sender as FrameworkElement)?.DataContext is QuestionCard card) _ = main.SendReply(card);
    }

    // Mouse

    /// <summary>In one column, a click opens the to-do; the arrow keys only
    /// choose. The check box handles its own clicks.</summary>
    void Rows_MouseLeftButtonUp(object sender, MouseButtonEventArgs e)
    {
        if (narrow && Ui.Above<ListBoxItem>(e.OriginalSource)?.DataContext is ListEntry { IsHeader: false } row && main.Selected == row) main.DetailOpen = true;
    }

    /// <summary>In a narrow window the pane closes once a view is picked;
    /// the arrow keys only look through them.</summary>
    void Nav_MouseLeftButtonUp(object sender, MouseButtonEventArgs e)
    {
        if (Ui.Above<ListBoxItem>(e.OriginalSource) != null) PickNav();
    }

    /// <summary>The list box says nothing when its chosen view is picked
    /// again, which ends a search.</summary>
    void PickNav()
    {
        if (main.IsSearching && NavList.SelectedItem is NavEntry view) main.CurrentNav = view;
        main.NavOpen = false;
    }

    void Nav_KeyDown(object sender, KeyEventArgs e)
    {
        if (e.Key != Key.Enter || Keyboard.Modifiers != ModifierKeys.None) return;
        e.Handled = true;
        PickNav();
        Later(FocusList);
    }

    /// <summary>Windows has chosen the row under the pointer by now; beside
    /// the rows there is nothing to act on.</summary>
    void Rows_ContextMenuOpening(object sender, ContextMenuEventArgs e)
    {
        var byKeyboard = e.CursorLeft < 0 && e.CursorTop < 0;
        if (main.Detail == null || (!byKeyboard && Ui.Above<ListBoxItem>(e.OriginalSource)?.DataContext is not ListEntry { IsHeader: false }))
        {
            e.Handled = true;
            return;
        }
        RowDone.Header = main.Detail.DoneLabel;
        RowDone.IsEnabled = RowEdit.IsEnabled = RowDelete.IsEnabled = main.CanChange;
    }

    /// <summary>The wheel moves the page also over the text boxes in it,
    /// unless that box has more text than it shows.</summary>
    void Detail_PreviewMouseWheel(object sender, MouseWheelEventArgs e)
    {
        if (Ui.Above<TextBoxBase>(e.OriginalSource) is not { } box) return;
        if (box is TextBox && box.ExtentHeight > box.ViewportHeight + 1) return;
        DetailScroll.ScrollToVerticalOffset(DetailScroll.VerticalOffset - e.Delta * 0.4);
        e.Handled = true;
    }

    // Commands

    void Check_Click(object sender, RoutedEventArgs e)
    {
        if (sender is not CheckBox { DataContext: ItemRow row } box) return;
        Run(async () =>
        {
            await main.ToggleDone(row.Id);
            // Back to what the to-do says, if it couldn't be changed.
            box.GetBindingExpression(ToggleButton.IsCheckedProperty)?.UpdateTarget();
        });
    }

    static async void Run(Func<System.Threading.Tasks.Task> work)
    {
        try { await work(); }
        catch (Exception e) { Updater.Log("list window: " + e); }
    }

    void New_Click(object sender, RoutedEventArgs e) => main.NewItem();
    void CopyPrompt_Click(object sender, RoutedEventArgs e) => main.CopyPrompt();
    void CopyId_Click(object sender, RoutedEventArgs e) => main.CopyId();
    void CopyContext_Click(object sender, RoutedEventArgs e) => main.CopyContext();
    void Done_Click(object sender, RoutedEventArgs e) => Run(main.ToggleDone);
    void Edit_Click(object sender, RoutedEventArgs e) => main.EditItem();
    void Delete_Click(object sender, RoutedEventArgs e) => main.DeleteItem();
    void Refresh_Click(object sender, RoutedEventArgs e) => main.TryAgain();
    void OpenInBrowser_Click(object sender, RoutedEventArgs e) => Hub.Shared.OpenInBrowser(main.Detail?.Id);
    void Send_Click(object sender, RoutedEventArgs e)
    {
        if ((sender as FrameworkElement)?.DataContext is QuestionCard card) Run(() => main.SendReply(card));
    }
    void ChangeAnswer_Click(object sender, RoutedEventArgs e)
    {
        if ((sender as FrameworkElement)?.DataContext is not AskedRow row) return;
        main.ChangeAnswer(row.QuestionId);
        // Once its box is drawn. It comes after the open questions.
        Dispatcher.BeginInvoke(() =>
        {
            if (main.Detail?.Asking.FirstOrDefault(c => c.IsChange) is not { } card) return;
            if (AskingList.ItemContainerGenerator.ContainerFromItem(card) is not { } at || Ui.Below<TextBox>(at) is not { } box) return;
            box.Focus();
            box.SelectAll();
        }, System.Windows.Threading.DispatcherPriority.Loaded);
    }
    void CancelChange_Click(object sender, RoutedEventArgs e) => main.CancelChange();
    void Linked_Click(object sender, RoutedEventArgs e)
    {
        if ((sender as FrameworkElement)?.DataContext is LinkRow row) main.OpenItem(row.Id);
    }
    void ReloadDetail_Click(object sender, RoutedEventArgs e) => Run(main.ReloadDetail);
    void ContextToggle_Click(object sender, RoutedEventArgs e) { if (main.Detail is { } d) d.ContextOpen = !d.ContextOpen; }
    void ShowMoreText_Click(object sender, RoutedEventArgs e) { if ((sender as FrameworkElement)?.DataContext is LongRow row) row.Expanded = !row.Expanded; }
    void ShowMoreNotes_Click(object sender, RoutedEventArgs e) { if (main.Detail is { } d) d.NotesExpanded = !d.NotesExpanded; }
    void ShowMoreSteps_Click(object sender, RoutedEventArgs e) { if (main.Detail is { } d) d.StepsExpanded = !d.StepsExpanded; }
    void History_Click(object sender, RoutedEventArgs e) => main.ShowHistory();
    void TryAgain_Click(object sender, RoutedEventArgs e) => main.TryAgain();
    void State_Click(object sender, RoutedEventArgs e) => main.StateAction();
    void StateLink_Click(object sender, RoutedEventArgs e) => main.StateLinkAction();
    void Settings_Click(object sender, RoutedEventArgs e) { main.NavOpen = false; AppWindows.ShowSettings(); }
    void Sync_Click(object sender, RoutedEventArgs e) { main.NavOpen = false; AppWindows.ShowSettings(SettingsTab.YourList); }
    void Toast_Click(object sender, RoutedEventArgs e) => main.ToastAction();

    void More_Click(object sender, RoutedEventArgs e)
    {
        var menu = MoreButton.ContextMenu!;
        MoreDelete.IsEnabled = main.CanChange;
        menu.PlacementTarget = MoreButton;
        menu.Placement = PlacementMode.Bottom;
        menu.IsOpen = true;
    }

    void Filter_Click(object sender, RoutedEventArgs e)
    {
        var menu = new ContextMenu { PlacementTarget = FilterButton, Placement = PlacementMode.Bottom, MaxHeight = 480 };
        foreach (var choice in main.FilterChoices())
        {
            // A TextBlock: in a plain header "_" would mark an access key.
            var item = new MenuItem { Header = new TextBlock { Text = choice.Label }, IsCheckable = true, IsChecked = choice.Chosen };
            item.Click += (_, _) => { choice.Choose(); Later(FocusList); };
            menu.Items.Add(item);
        }
        menu.IsOpen = true;
    }

    void Badge_Click(object sender, RoutedEventArgs e)
    {
        if (sender is not ToggleButton { DataContext: SearchBadge badge } button) return;
        if (badge.IsMenu)
        {
            var menu = new ContextMenu { PlacementTarget = button, Placement = PlacementMode.Bottom, MaxHeight = 480 };
            foreach (var choice in main.ProjectChoices())
            {
                var item = new MenuItem { Header = new TextBlock { Text = choice.Label }, IsCheckable = true, IsChecked = choice.Chosen };
                item.Click += (_, _) => choice.Choose();
                menu.Items.Add(item);
            }
            menu.IsOpen = true;
        }
        else Run(() => main.Choose(badge));
        // It switched itself; back to what the model says.
        button.GetBindingExpression(ToggleButton.IsCheckedProperty)?.UpdateTarget();
    }

    void ShowMoreFound_Click(object sender, RoutedEventArgs e) => Run(main.ShowMore);
    void ClearBadges_Click(object sender, RoutedEventArgs e) => Run(main.ClearSearchFilters);
    void ClearFilter_Click(object sender, RoutedEventArgs e) { main.ClearFilter(); Later(FocusList); }

    void Menu_Click(object sender, RoutedEventArgs e) => main.NavOpen = !main.NavOpen;
    void NavScrim_Click(object sender, MouseButtonEventArgs e) => main.NavOpen = false;
    void Back_Click(object sender, RoutedEventArgs e) => main.DetailOpen = false;
    void SearchButton_Click(object sender, RoutedEventArgs e) => FocusSearch();
    void ClearSearch_Click(object sender, RoutedEventArgs e) { main.SearchText = ""; SearchBox.Focus(); }

    void AddDetails_Click(object sender, RoutedEventArgs e) { if (main.Dialog is FormModel f) f.ShowDetails = true; }
    void SaveDialog_Click(object sender, RoutedEventArgs e) => Run(main.SaveDialog);
    void CancelDialog_Click(object sender, RoutedEventArgs e) => main.CancelDialog();
    void AcceptDialog_Click(object sender, RoutedEventArgs e) => main.AcceptDialog();
    void CopyText_Loaded(object sender, RoutedEventArgs e) { if (sender is TextBox t) { t.Focus(); t.SelectAll(); } }

    void Minimize_Click(object sender, RoutedEventArgs e) => SystemCommands.MinimizeWindow(this);
    void Maximize_Click(object sender, RoutedEventArgs e) => frame.ToggleMaximize();
    void Close_Click(object sender, RoutedEventArgs e) => Close();

    // The number on the taskbar button

    int badge = -1;

    void Badge()
    {
        var n = Hub.Shared.NeedsYou;
        if (n == badge || TaskbarItemInfo == null) return;
        badge = n;
        TaskbarItemInfo.Overlay = n == 0 ? null : BadgeImage(n);
        TaskbarItemInfo.Description = n == 0 ? "" : n == 1 ? "1 to-do needs you" : $"{n} to-dos need you";
    }

    static DrawingImage BadgeImage(int n)
    {
        var circle = new SolidColorBrush(Color.FromRgb(0xA3, 0x3A, 0x16));
        var drawing = new DrawingGroup();
        using (var dc = drawing.Open())
        {
            dc.DrawEllipse(circle, null, new Point(16, 16), 16, 16);
            var text = new FormattedText(n > 9 ? "9+" : n.ToString(), CultureInfo.InvariantCulture, FlowDirection.LeftToRight,
                new Typeface(new FontFamily("Segoe UI"), FontStyles.Normal, FontWeights.Bold, FontStretches.Normal), n > 9 ? 17 : 22, Brushes.White, 1);
            dc.DrawText(text, new Point(16 - text.Width / 2, 16 - text.Height / 2));
        }
        var image = new DrawingImage(drawing);
        image.Freeze();
        return image;
    }
}
