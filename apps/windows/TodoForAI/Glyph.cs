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
/// with a to-do, as in apps/mac/Icon/icon-small.svg.</summary>
public sealed class Logo : FrameworkElement
{
    static readonly Brush Fur = Frozen("#E3B178"), Ears = Frozen("#8A5A34"), Ink = Frozen("#26231F"), Green = Frozen("#3F9D6C");

    static readonly Pen Outline = Round(Ink, 4), Check = Round(Green, 6);

    static readonly Geometry
        Head = Shape("M32 5C45 5 52 12 52 23 52 36 44 43 32 43 20 43 12 36 12 23 12 12 19 5 32 5Z"),
        LeftEar = Shape("M20 7C9 4 3 13 3 24 3 32 6 37 10 37 16 37 16 28 17 21 18 16 22 13 20 7Z"),
        RightEar = Shape("M44 7C55 4 61 13 61 24 61 32 58 37 54 37 48 37 48 28 47 21 46 16 42 13 44 7Z"),
        Tick = Shape("M23 48.5L29.5 54.5 41 42");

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
        dc.DrawEllipse(Ink, null, new Point(25.5, 20), 3.2, 3.2);
        dc.DrawEllipse(Ink, null, new Point(38.5, 20), 3.2, 3.2);
        dc.DrawEllipse(Ink, null, new Point(32, 28.5), 5, 3.8);
        dc.DrawRoundedRectangle(Brushes.White, Outline, new Rect(13, 35, 38, 26), 5, 5);
        dc.DrawGeometry(null, Check, Tick);
        dc.Pop();
    }
}
