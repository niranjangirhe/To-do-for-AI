using System;
using System.Collections.Generic;
using System.Windows;
using System.Windows.Documents;
using System.Windows.Media;
using TodoForAI.Core;

namespace TodoForAI;

/// <summary>One of the design's icons, in the colour of the text around it.
/// Screen readers skip it: the text or button beside it has the words.</summary>
public sealed class Glyph : FrameworkElement
{
    static readonly Dictionary<Icon, Geometry> geometries = [];

    public static readonly DependencyProperty KindProperty = DependencyProperty.Register(
        nameof(Kind), typeof(Icon), typeof(Glyph), new FrameworkPropertyMetadata(Icon.None, FrameworkPropertyMetadataOptions.AffectsRender));

    public static readonly DependencyProperty IconSizeProperty = DependencyProperty.Register(
        nameof(IconSize), typeof(double), typeof(Glyph), new FrameworkPropertyMetadata(16.0, FrameworkPropertyMetadataOptions.AffectsMeasure | FrameworkPropertyMetadataOptions.AffectsRender));

    /// <summary>Line width on the 24-unit grid, as in the design.</summary>
    public static readonly DependencyProperty LineProperty = DependencyProperty.Register(
        nameof(Line), typeof(double), typeof(Glyph), new FrameworkPropertyMetadata(1.8, FrameworkPropertyMetadataOptions.AffectsRender));

    public static readonly DependencyProperty ForegroundProperty = TextElement.ForegroundProperty.AddOwner(
        typeof(Glyph), new FrameworkPropertyMetadata(Brushes.Black, FrameworkPropertyMetadataOptions.Inherits | FrameworkPropertyMetadataOptions.AffectsRender));

    static Glyph()
    {
        IsHitTestVisibleProperty.OverrideMetadata(typeof(Glyph), new UIPropertyMetadata(false));
        HorizontalAlignmentProperty.OverrideMetadata(typeof(Glyph), new FrameworkPropertyMetadata(HorizontalAlignment.Center));
        VerticalAlignmentProperty.OverrideMetadata(typeof(Glyph), new FrameworkPropertyMetadata(VerticalAlignment.Center));
    }

    public Icon Kind { get => (Icon)GetValue(KindProperty); set => SetValue(KindProperty, value); }
    public double IconSize { get => (double)GetValue(IconSizeProperty); set => SetValue(IconSizeProperty, value); }
    public double Line { get => (double)GetValue(LineProperty); set => SetValue(LineProperty, value); }
    public Brush Foreground { get => (Brush)GetValue(ForegroundProperty); set => SetValue(ForegroundProperty, value); }

    protected override Size MeasureOverride(Size availableSize) => new(IconSize, IconSize);

    protected override void OnRender(DrawingContext dc)
    {
        if (Kind == Icon.None || IconSize <= 0) return;
        if (!geometries.TryGetValue(Kind, out var g))
        {
            g = Geometry.Parse(IconPaths.Of(Kind));
            g.Freeze();
            geometries[Kind] = g;
        }
        var pen = new Pen(Foreground, Line)
        {
            StartLineCap = PenLineCap.Round, EndLineCap = PenLineCap.Round, LineJoin = PenLineJoin.Round,
        };
        dc.PushTransform(new ScaleTransform(IconSize / 24, IconSize / 24));
        dc.DrawGeometry(null, pen, g);
        dc.Pop();
    }
}

/// <summary>The app's own picture, drawn, so it is sharp at any size.</summary>
public sealed class Logo : FrameworkElement
{
    static readonly Brush Paper = Frozen("#FFFDF8"), Ink = Frozen("#26231F"), Green = Frozen("#3F9D6C");

    static Brush Frozen(string color)
    {
        var b = new SolidColorBrush((Color)ColorConverter.ConvertFromString(color));
        b.Freeze();
        return b;
    }

    static Logo()
    {
        HorizontalAlignmentProperty.OverrideMetadata(typeof(Logo), new FrameworkPropertyMetadata(HorizontalAlignment.Center));
        VerticalAlignmentProperty.OverrideMetadata(typeof(Logo), new FrameworkPropertyMetadata(VerticalAlignment.Center));
    }

    public double IconSize { get; set; } = 18;

    protected override Size MeasureOverride(Size availableSize) => new(IconSize, IconSize);

    protected override void OnRender(DrawingContext dc)
    {
        dc.PushTransform(new ScaleTransform(IconSize / 64, IconSize / 64));
        dc.DrawRoundedRectangle(Paper, new Pen(Ink, 4), new Rect(6, 6, 52, 52), 12, 12);
        dc.DrawGeometry(null, new Pen(Green, 7) { StartLineCap = PenLineCap.Round, EndLineCap = PenLineCap.Round, LineJoin = PenLineJoin.Round },
            Geometry.Parse("M18 33 L27 42 L46 21"));
        dc.Pop();
    }
}
