using System;
using System.Windows;
using System.Windows.Controls;

namespace TodoForAI;

/// <summary>Quick add: title, optional summary, priority (`todo add`).</summary>
public partial class QuickAddWindow : Window
{
    public QuickAddWindow()
    {
        InitializeComponent();
        Loaded += (_, _) => TitleBox.Focus();
    }

    void Title_Changed(object sender, TextChangedEventArgs e) =>
        AddButton.IsEnabled = TitleBox.Text.Trim().Length > 0;

    string Priority => Low.IsChecked == true ? "low" : High.IsChecked == true ? "high" : "normal";

    async void Add_Click(object sender, RoutedEventArgs e)
    {
        var title = TitleBox.Text.Trim();
        if (title.Length == 0) return;
        AddButton.IsEnabled = false;
        Saving.Visibility = Visibility.Visible;
        ErrorText.Visibility = Visibility.Collapsed;
        try
        {
            await TodoCli.Add(title, SummaryBox.Text.Trim(), Priority);
            Close();
        }
        catch (Exception ex)
        {
            ErrorText.Text = "⚠ " + ex.Message;
            ErrorText.Visibility = Visibility.Visible;
            AddButton.IsEnabled = true;
        }
        finally
        {
            Saving.Visibility = Visibility.Collapsed;
        }
    }
}
