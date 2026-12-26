using System;
using System.Diagnostics;
using System.Globalization;
using System.Linq;
using System.Windows;
using System.Windows.Automation.Peers;
using System.Windows.Controls;
using System.Windows.Data;
using System.Windows.Documents;
using System.Windows.Media;
using System.Windows.Threading;
using TodoForAI.Core;

namespace TodoForAI;

/// <summary>Attached properties the styles in Themes\Controls.xaml use.</summary>
public static class Ui
{
    /// <summary>Grey text in an empty text box.</summary>
    public static readonly DependencyProperty PlaceholderProperty = DependencyProperty.RegisterAttached(
        "Placeholder", typeof(string), typeof(Ui), new PropertyMetadata(""));
    public static string GetPlaceholder(DependencyObject o) => (string)o.GetValue(PlaceholderProperty);
    public static void SetPlaceholder(DependencyObject o, string value) => o.SetValue(PlaceholderProperty, value);

    /// <summary>A PasswordBox's password, which WPF doesn't let a binding
    /// reach by itself. Null until it is bound.</summary>
    public static readonly DependencyProperty PasswordProperty = DependencyProperty.RegisterAttached(
        "Password", typeof(string), typeof(Ui),
        new FrameworkPropertyMetadata(null, FrameworkPropertyMetadataOptions.BindsTwoWayByDefault, PasswordChanged));
    public static string? GetPassword(DependencyObject o) => (string?)o.GetValue(PasswordProperty);
    public static void SetPassword(DependencyObject o, string? value) => o.SetValue(PasswordProperty, value);

    static void PasswordChanged(DependencyObject o, DependencyPropertyChangedEventArgs e)
    {
        if (o is not PasswordBox box) return;
        box.PasswordChanged -= PasswordTyped;
        var text = e.NewValue as string ?? "";
        if (box.Password != text) box.Password = text;
        box.PasswordChanged += PasswordTyped;
    }

    static void PasswordTyped(object sender, RoutedEventArgs e)
    {
        var box = (PasswordBox)sender;
        box.SetCurrentValue(PasswordProperty, box.Password);
    }

    /// <summary>Shows Markdown in a RichTextBox.</summary>
    public static readonly DependencyProperty MarkdownProperty = DependencyProperty.RegisterAttached(
        "Markdown", typeof(string), typeof(Ui), new PropertyMetadata(null, MarkdownChanged));
    public static string? GetMarkdown(DependencyObject o) => (string?)o.GetValue(MarkdownProperty);
    public static void SetMarkdown(DependencyObject o, string? value) => o.SetValue(MarkdownProperty, value);

    static void MarkdownChanged(DependencyObject o, DependencyPropertyChangedEventArgs e)
    {
        if (o is not RichTextBox box) return;
        var text = e.NewValue as string ?? "";
        try { box.Document = Document(text); }
        catch (Exception ex)
        {
            // Text from an agent must never take the window down.
            Updater.Log("notes: " + ex.Message);
            box.Document = new FlowDocument(new Paragraph(new Run(text)));
        }
        NoPadding(box, null);
        box.Loaded -= NoPadding;
        box.Loaded += NoPadding;
    }

    /// <summary>A RichTextBox gives its document 5 pixels left and right when
    /// it first shows it, whatever the document says.</summary>
    static void NoPadding(object sender, RoutedEventArgs? e) => ((RichTextBox)sender).Document.PagePadding = new Thickness(0);

    /// <summary>Bound to a TextBlock's own text: screen readers read the
    /// text when it comes. WPF doesn't tell them by itself.</summary>
    public static readonly DependencyProperty AnnounceProperty = DependencyProperty.RegisterAttached(
        "Announce", typeof(string), typeof(Ui), new PropertyMetadata("", (o, e) =>
        {
            if (o is not UIElement u || e.NewValue is not string { Length: > 0 }) return;
            u.Dispatcher.BeginInvoke(DispatcherPriority.Background, () =>
                UIElementAutomationPeer.CreatePeerForElement(u)?.RaiseAutomationEvent(AutomationEvents.LiveRegionChanged));
        }));
    public static string GetAnnounce(DependencyObject o) => (string)o.GetValue(AnnounceProperty);
    public static void SetAnnounce(DependencyObject o, string value) => o.SetValue(AnnounceProperty, value);

    static FlowDocument Document(string text)
    {
        // Said here, not left to inherit: a document has a font of its own.
        var doc = new FlowDocument { TextAlignment = TextAlignment.Left, FontSize = 14 };
        doc.SetResourceReference(FlowDocument.FontFamilyProperty, "AppFont");
        doc.SetResourceReference(FlowDocument.ForegroundProperty, "TextBrush");
        foreach (var b in Markdown.Parse(text))
        {
            var p = new Paragraph { Margin = new Thickness(0, 0, 0, 10), LineHeight = 21 };
            switch (b.Kind)
            {
                case BlockKind.Heading:
                    p.FontSize = b.Level <= 1 ? 18 : b.Level == 2 ? 16 : 14;
                    p.LineHeight = p.FontSize * 1.4;
                    p.FontWeight = FontWeights.SemiBold;
                    p.Margin = new Thickness(0, doc.Blocks.Count == 0 ? 0 : 6, 0, 6);
                    break;
                case BlockKind.Item:
                    // A hanging indent: the marker, a tab's width, the text.
                    p.Margin = new Thickness(22 + 20 * b.Level, 0, 0, 4);
                    p.TextIndent = -20;
                    p.Inlines.Add(new InlineUIContainer(new TextBlock { Text = b.Marker, Width = 20 }) { BaselineAlignment = BaselineAlignment.TextBottom });
                    break;
                case BlockKind.Quote:
                    p.Padding = new Thickness(12, 0, 0, 0);
                    p.BorderThickness = new Thickness(3, 0, 0, 0);
                    p.SetResourceReference(Block.BorderBrushProperty, "ControlLineBrush");
                    p.SetResourceReference(TextElement.ForegroundProperty, "SecondaryTextBrush");
                    break;
                case BlockKind.Code:
                    p.Padding = new Thickness(12, 9, 12, 9);
                    p.LineHeight = 18;
                    p.SetResourceReference(TextElement.BackgroundProperty, "HoverBrush");
                    break;
                case BlockKind.Rule:
                    p.BorderThickness = new Thickness(0, 1, 0, 0);
                    p.FontSize = 1;
                    p.LineHeight = 1;
                    p.Margin = new Thickness(0, 6, 0, 12);
                    p.SetResourceReference(Block.BorderBrushProperty, "ControlLineBrush");
                    break;
            }
            foreach (var s in b.Spans) p.Inlines.Add(Span(s));
            doc.Blocks.Add(p);
        }
        if (doc.Blocks.LastBlock is { } last)
            last.Margin = new Thickness(last.Margin.Left, last.Margin.Top, last.Margin.Right, 0);
        return doc;
    }

    static Inline Span(MdSpan s)
    {
        var run = new Run(s.Text);
        if (s.Bold) run.FontWeight = FontWeights.SemiBold;
        if (s.Italic) run.FontStyle = FontStyles.Italic;
        if (s.Code)
        {
            run.FontFamily = new FontFamily("Consolas, Courier New");
            run.FontSize = 13;
        }
        if (s.Link is not { } address) return run;
        // The tooltip shows where it goes: the text is the agent's choice.
        var link = new Hyperlink(run) { ToolTip = address };
        link.SetResourceReference(TextElement.ForegroundProperty, "AccentTextBrush");
        link.Click += (_, _) => OpenInBrowser(address);
        return link;
    }

    /// <summary>Web addresses only: anything else would let text from an
    /// agent start a program.</summary>
    public static void OpenInBrowser(string address)
    {
        if (Markdown.SafeLink(address) is not { } safe) return;
        try { Process.Start(new ProcessStartInfo(safe) { UseShellExecute = true })?.Dispose(); }
        catch (Exception e) { Updater.Log("open in browser: " + e.Message); }
    }

    /// <summary>The first T inside a visual that can take the focus.</summary>
    public static T? Below<T>(DependencyObject from) where T : UIElement
    {
        for (var i = 0; i < VisualTreeHelper.GetChildrenCount(from); i++)
        {
            var child = VisualTreeHelper.GetChild(from, i);
            if (child is T { IsVisible: true, IsEnabled: true, Focusable: true } found) return found;
            if (Below<T>(child) is { } inside) return inside;
        }
        return null;
    }

    /// <summary>The nearest T above a visual or text element.</summary>
    public static T? Above<T>(object? from) where T : DependencyObject
    {
        for (var o = from as DependencyObject; o != null;)
        {
            if (o is T found) return found;
            // A drop-down's own root has only a logical parent: its owner.
            o = (o is Visual or System.Windows.Media.Media3D.Visual3D ? VisualTreeHelper.GetParent(o) : null) ?? LogicalTreeHelper.GetParent(o);
        }
        return null;
    }
}

/// <summary>True hides, false shows.</summary>
public sealed class HideConverter : IValueConverter
{
    public object Convert(object? value, Type targetType, object? parameter, CultureInfo culture) =>
        value is true ? Visibility.Collapsed : Visibility.Visible;
    public object ConvertBack(object value, Type targetType, object parameter, CultureInfo culture) => Binding.DoNothing;
}

public sealed class NotConverter : IValueConverter
{
    public object Convert(object? value, Type targetType, object? parameter, CultureInfo culture) => value is not true;
    public object ConvertBack(object value, Type targetType, object parameter, CultureInfo culture) => Binding.DoNothing;
}
