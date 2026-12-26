using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.Globalization;
using System.Linq;
using System.Windows;
using System.Windows.Automation;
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
        var tables = new List<TableFit>();
        try { box.Document = Document(text, tables); }
        catch (Exception ex)
        {
            // Text from an agent must never take the window down.
            Updater.Log("notes: " + ex.Message);
            tables.Clear();
            box.Document = new FlowDocument(new Paragraph(new Run(text)));
        }
        box.SetValue(TablesProperty, tables);
        FitTables(box);
        box.SizeChanged -= BoxSized;
        box.SizeChanged += BoxSized;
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

    /// <summary>The tables of a RichTextBox: their columns are measured again
    /// when it gets another width.</summary>
    static readonly DependencyProperty TablesProperty = DependencyProperty.RegisterAttached(
        "Tables", typeof(List<TableFit>), typeof(Ui), new PropertyMetadata(null));

    static void BoxSized(object sender, SizeChangedEventArgs e)
    {
        if (e.WidthChanged) FitTables((RichTextBox)sender);
    }

    static void FitTables(RichTextBox box)
    {
        // Not laid out yet: it comes back here when it is.
        if (box.ActualWidth <= 0 || box.GetValue(TablesProperty) is not List<TableFit> tables) return;
        try { foreach (var t in tables) t.Fit(box); }
        catch (Exception ex) { Updater.Log("notes, table: " + ex.Message); }
    }

    static FlowDocument Document(string text, List<TableFit> tables)
    {
        // Said here, not left to inherit: a document has a font of its own.
        var doc = new FlowDocument { TextAlignment = TextAlignment.Left, FontSize = 14 };
        doc.SetResourceReference(FlowDocument.FontFamilyProperty, "AppFont");
        doc.SetResourceReference(FlowDocument.ForegroundProperty, "TextBrush");
        Fill(doc.Blocks, Markdown.Parse(text), tables, 0);
        return doc;
    }

    /// <summary>`inset`: what the quotes around it take from the width.</summary>
    static void Fill(BlockCollection into, IReadOnlyList<MdBlock> blocks, List<TableFit> tables, double inset)
    {
        foreach (var b in blocks)
        {
            if (b.Kind == BlockKind.Quote)
            {
                var quote = new Section { Padding = new Thickness(12, 0, 0, 0), BorderThickness = new Thickness(3, 0, 0, 0), Margin = new Thickness(0, 0, 0, 10) };
                quote.SetResourceReference(Block.BorderBrushProperty, "ControlLineBrush");
                quote.SetResourceReference(TextElement.ForegroundProperty, "SecondaryTextBrush");
                Fill(quote.Blocks, b.Children ?? [], tables, inset + 15);
                into.Add(quote);
                continue;
            }
            if (b.Table is { } rows)
            {
                var table = new TableFit(rows, inset);
                tables.Add(table);
                into.Add(table.Block);
                continue;
            }
            var p = new Paragraph { Margin = new Thickness(0, 0, 0, 10), LineHeight = 21 };
            switch (b.Kind)
            {
                case BlockKind.Heading:
                    p.FontSize = b.Level <= 1 ? 18 : b.Level == 2 ? 16 : 14;
                    p.LineHeight = p.FontSize * 1.4;
                    p.FontWeight = FontWeights.SemiBold;
                    p.Margin = new Thickness(0, into.Count == 0 ? 0 : 6, 0, 6);
                    break;
                case BlockKind.Item:
                    // A hanging indent: the marker, a tab's width, the text.
                    p.Margin = new Thickness(22 + 20 * b.Level, 0, 0, 4);
                    p.TextIndent = -20;
                    var marker = new TextBlock { Text = b.Marker, Width = 20 };
                    // Windows would take the ticked box from the emoji font,
                    // larger than the empty one and filled.
                    if (b.Marker is "☐" or "☑") marker.FontFamily = new FontFamily("Segoe UI Symbol");
                    p.Inlines.Add(new InlineUIContainer(marker) { BaselineAlignment = BaselineAlignment.TextBottom });
                    break;
                case BlockKind.Code:
                    // Under a list item it starts where the item's text does.
                    if (b.Level > 0) p.Margin = new Thickness(2 + 20 * b.Level, 0, 0, 8);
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
            into.Add(p);
        }
        if (into.LastBlock is { } last)
            last.Margin = new Thickness(last.Margin.Left, last.Margin.Top, last.Margin.Right, 0);
    }

    /// <summary>
    /// A table and its column widths. WPF gives every column of a table the
    /// same width unless told otherwise, so they are worked out from the text
    /// (TableWidths). Too wide even with narrow columns, the table moves into
    /// a box of its own that scrolls sideways.
    /// </summary>
    sealed class TableFit
    {
        const double Gap = 18;
        const double FontSize = 14;
        static readonly FontFamily CodeFont = new("Consolas, Courier New");

        readonly MdTable source;
        readonly double inset;
        readonly Table table = new() { CellSpacing = 0, Margin = new Thickness(0) };
        double[]? least, ideal;
        ScrollViewer? scroller;

        /// <summary>What stands in the document: the table, or its scroller.</summary>
        public Section Block { get; } = new() { Margin = new Thickness(0, 0, 0, 10) };

        public TableFit(MdTable source, double inset)
        {
            this.source = source;
            this.inset = inset;
            foreach (var _ in source.Align) table.Columns.Add(new TableColumn());
            var group = new TableRowGroup();
            for (var r = 0; r < source.Rows.Count; r++)
            {
                var row = new TableRow();
                if (r == 0) row.FontWeight = FontWeights.SemiBold;
                for (var c = 0; c < source.Align.Count; c++)
                {
                    var text = new Paragraph { Margin = new Thickness(0), LineHeight = 20 };
                    foreach (var s in source.Rows[r][c]) text.Inlines.Add(Span(s));
                    var cell = new TableCell(text)
                    {
                        Padding = new Thickness(0, 6, c < source.Align.Count - 1 ? Gap : 0, 6),
                        BorderThickness = new Thickness(0, r == 0 ? 0 : 1, 0, 0),
                        TextAlignment = source.Align[c] switch
                        {
                            ColumnAlign.Center => TextAlignment.Center,
                            ColumnAlign.Right => TextAlignment.Right,
                            _ => TextAlignment.Left,
                        },
                    };
                    // The line under the header is the stronger one.
                    cell.SetResourceReference(TableCell.BorderBrushProperty, r == 1 ? "ControlLineBrush" : "LineBrush");
                    row.Cells.Add(cell);
                }
                group.Rows.Add(row);
            }
            table.RowGroups.Add(group);
            Block.Blocks.Add(table);
        }

        public void Fit(RichTextBox box)
        {
            if (least == null || ideal == null) Measure(box);
            var gaps = Gap * (source.Align.Count - 1);
            var available = Math.Max(0, box.ActualWidth - inset - gaps - 1);
            var widths = TableWidths.Fit(least!, ideal!, available);
            for (var c = 0; c < widths.Length; c++)
                table.Columns[c].Width = new GridLength(widths[c] + (c < widths.Length - 1 ? Gap : 0));
            var width = widths.Sum() + gaps;
            var scrolls = width > available + gaps + 0.5;
            if (scrolls && scroller == null)
            {
                Block.Blocks.Clear();
                var doc = new FlowDocument(table) { TextAlignment = TextAlignment.Left, FontSize = FontSize, PagePadding = new Thickness(0) };
                doc.SetResourceReference(FlowDocument.FontFamilyProperty, "AppFont");
                doc.SetResourceReference(FlowDocument.ForegroundProperty, inset > 0 ? "SecondaryTextBrush" : "TextBrush");
                var inner = new RichTextBox { Document = doc, HorizontalAlignment = HorizontalAlignment.Left };
                inner.SetResourceReference(FrameworkElement.StyleProperty, "ReadOnlyText");
                AutomationProperties.SetName(inner, "Table");
                inner.Loaded += NoPadding;
                scroller = new ScrollViewer
                {
                    Content = inner,
                    Focusable = false,
                    // The scroll bar lies over the content: room for it
                    // below the last row.
                    Padding = new Thickness(0, 0, 0, 12),
                    HorizontalScrollBarVisibility = ScrollBarVisibility.Auto,
                    VerticalScrollBarVisibility = ScrollBarVisibility.Disabled,
                    PanningMode = PanningMode.Both,
                };
                Block.Blocks.Add(new BlockUIContainer(scroller));
            }
            else if (!scrolls && scroller != null)
            {
                ((RichTextBox)scroller.Content).Document.Blocks.Clear();
                scroller = null;
                Block.Blocks.Clear();
                Block.Blocks.Add(table);
            }
            if (scroller?.Content is RichTextBox own) own.Width = width + 1;
        }

        /// <summary>Each column's width with every cell on one line, and with
        /// its longest word on one.</summary>
        void Measure(RichTextBox box)
        {
            var font = box.TryFindResource("AppFont") as FontFamily ?? box.FontFamily;
            var dpi = VisualTreeHelper.GetDpi(box).PixelsPerDip;
            double Width(string text, MdSpan s, bool header) => new FormattedText(text, CultureInfo.CurrentUICulture, FlowDirection.LeftToRight,
                new Typeface(s.Code ? CodeFont : font, s.Italic ? FontStyles.Italic : FontStyles.Normal,
                    header || s.Bold ? FontWeights.SemiBold : FontWeights.Normal, FontStretches.Normal),
                s.Code ? 13 : FontSize, Brushes.Black, dpi).WidthIncludingTrailingWhitespace;
            // Alone in a cell, code would stand higher than the words beside
            // it: its font puts less above the line.
            double Baseline(FontFamily f, double size) => new FormattedText("x", CultureInfo.CurrentUICulture, FlowDirection.LeftToRight,
                new Typeface(f, FontStyles.Normal, FontWeights.Normal, FontStretches.Normal), size, Brushes.Black, dpi).Baseline;
            var lower = Math.Clamp(Baseline(font, FontSize) - Baseline(CodeFont, 13), 0, 6);
            ideal = new double[source.Align.Count];
            least = new double[source.Align.Count];
            for (var r = 0; r < source.Rows.Count; r++)
            {
                for (var c = 0; c < ideal.Length; c++)
                {
                    if (source.Rows[r][c].Count > 0 && source.Rows[r][c].All(s => s.Code))
                    {
                        var cell = table.RowGroups[0].Rows[r].Cells[c];
                        cell.Padding = new Thickness(0, 6 + lower, cell.Padding.Right, 6 - lower);
                    }
                    double line = 0, word = 0;
                    foreach (var s in source.Rows[r][c])
                    {
                        var lines = s.Text.Split('\n');
                        for (var i = 0; i < lines.Length; i++)
                        {
                            if (i > 0) line = 0;
                            line += Width(lines[i], s, r == 0);
                            // Two more, so that rounding never wraps a line that fits.
                            ideal[c] = Math.Max(ideal[c], Math.Ceiling(line) + 2);
                        }
                        var longest = s.Text.Split((char[]?)null, StringSplitOptions.RemoveEmptyEntries).MaxBy(x => x.Length);
                        if (longest != null) word = Math.Max(word, Width(longest[..Math.Min(longest.Length, 60)], s, r == 0));
                    }
                    least[c] = Math.Max(least[c], Math.Ceiling(word) + 2);
                }
            }
            for (var c = 0; c < ideal.Length; c++) least[c] = TableWidths.Least(ideal[c], least[c]);
        }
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
