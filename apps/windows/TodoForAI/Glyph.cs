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

/// <summary>The app's own picture, drawn, so it is sharp at any size: the dog
/// peeking over a to-do, as in apps/mac/Icon/icon-small.svg.</summary>
public sealed class Logo : FrameworkElement
{
    static readonly Brush Fur = Frozen("#E3B178"), Ears = Frozen("#8A5A34"), Ink = Frozen("#26231F"), Green = Frozen("#3F9D6C");

    static readonly Pen Outline = Round(Ink, 4), Check = Round(Green, 6);

    static readonly Geometry
        Head = Shape("M32 4C45 4 52 11 52 22 52 35 44 42 32 42 20 42 12 35 12 22 12 11 19 4 32 4Z"),
        LeftEar = Shape("M20 6C9 3 3 12 3 23 3 31 6 36 10 36 16 36 16 27 17 20 18 15 22 12 20 6Z"),
        RightEar = Shape("M44 6C55 3 61 12 61 23 61 31 58 36 54 36 48 36 48 27 47 20 46 15 42 12 44 6Z"),
        Tick = Shape("M23.5 49.5L29.5 55.5 41 43.5");

    static Brush Frozen(string color)
    {
        var b = new SolidColorBrush((Color)ColorConverter.ConvertFromString(color));
        b.Freeze();
        return b;
    }

    static Pen Round(Brush brush, double width)
    {
        var p = new Pen(brush, width) { StartLineCap = PenLineCap.Round, EndLineCap = PenLineCap.Round, LineJoin = PenLineJoin.Round };
        p.Freeze();
        return p;
    }

    static Geometry Shape(string path)
    {
        var g = Geometry.Parse(path);
        g.Freeze();
        return g;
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
        dc.DrawGeometry(Fur, Outline, Head);
        dc.DrawGeometry(Ears, Outline, LeftEar);
        dc.DrawGeometry(Ears, Outline, RightEar);
        dc.DrawEllipse(Ink, null, new Point(25.5, 19), 3.2, 3.2);
        dc.DrawEllipse(Ink, null, new Point(38.5, 19), 3.2, 3.2);
        dc.DrawEllipse(Ink, null, new Point(32, 27.5), 5, 3.8);
        dc.DrawRoundedRectangle(Brushes.White, Outline, new Rect(6, 36, 52, 26), 5, 5);
        dc.DrawRoundedRectangle(Fur, Outline, new Rect(6, 31, 12, 14), 6, 6);
        dc.DrawRoundedRectangle(Fur, Outline, new Rect(46, 31, 12, 14), 6, 6);
        dc.DrawGeometry(null, Check, Tick);
        dc.Pop();
    }
}
