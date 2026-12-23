using System;
using System.ComponentModel;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Input;
using System.Windows.Threading;
using TodoForAI.Core;

namespace TodoForAI;

/// <summary>The question before a switch, drawn over the settings window as
/// the list window draws its dialogs.</summary>
public partial class MoveDialog : UserControl
{
    readonly YourListModel model = Hub.Shared.YourList;

    public MoveDialog()
    {
        InitializeComponent();
        DataContext = model;
        Loaded += (_, _) => { model.PropertyChanged -= Changed; model.PropertyChanged += Changed; };
        Unloaded += (_, _) => model.PropertyChanged -= Changed;
    }

    void Changed(object? sender, PropertyChangedEventArgs e)
    {
        // The page takes the focus back.
        if (e.PropertyName == nameof(YourListModel.HasQuestion) && model.HasQuestion)
            Dispatcher.BeginInvoke(DispatcherPriority.Input, FocusChoice);
    }

    /// <summary>The chosen answer; the button when there is no choice.</summary>
    void FocusChoice()
    {
        if (model.Question is not { } q) return;
        Host.UpdateLayout();
        var first = q.CanBring ? Ui.Below<RadioButton>(Host) : null;
        if (first == null) { Ui.Below<Button>(Host)?.Focus(); return; }
        first.Focus();
        if (!q.Bring) first.MoveFocus(new TraversalRequest(FocusNavigationDirection.Next));
    }

    /// <summary>Esc cancels and Enter goes ahead, wherever the focus is.</summary>
    public bool HandleKey(KeyEventArgs e)
    {
        if (!model.HasQuestion) return false;
        if (e.Key == Key.Escape) { model.Cancel(); return true; }
        if (e.Key == Key.Enter && Keyboard.FocusedElement is not Button) { Go(); return true; }
        // The tabs behind don't change.
        return Keyboard.Modifiers.HasFlag(ModifierKeys.Control) && e.Key is (Key.Tab or Key.PageUp or Key.PageDown);
    }

    async void Go()
    {
        try { await model.Go(); }
        catch (Exception e) { Updater.Log("your list: " + e); }
    }

    void Go_Click(object sender, RoutedEventArgs e) => Go();
    void Cancel_Click(object sender, RoutedEventArgs e) => model.Cancel();
}
