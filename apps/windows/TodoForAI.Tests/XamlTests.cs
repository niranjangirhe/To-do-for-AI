using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using System.Reflection;
using System.Runtime.CompilerServices;
using System.Text.RegularExpressions;
using System.Xml;
using System.Xml.Linq;
using TodoForAI.Core;
using static TodoForAI.Tests.Program;

namespace TodoForAI.Tests;

/// <summary>
/// Finds what the XAML compiler lets through and WPF only throws or stays
/// silent about while running: resource keys that don't exist (or, for
/// StaticResource, not yet), binding paths that don't exist, two-way
/// bindings to properties without a public setter, setters for names that
/// aren't in their template, and text with too little contrast.
/// </summary>
static partial class XamlTests
{
    static readonly XNamespace X = "http://schemas.microsoft.com/winfx/2006/xaml";
    static readonly XNamespace D = "http://schemas.microsoft.com/expression/blend/2008";
    static readonly XNamespace Ui = "clr-namespace:TodoForAI";

    /// <summary>Properties WPF binds in both directions unless told otherwise.</summary>
    static readonly HashSet<string> twoWay = ["TextBox.Text", "RadioButton.IsChecked", "CheckBox.IsChecked", "ComboBox.SelectedItem", "ListBox.SelectedItem"];

    public static void All()
    {
        var root = Path.GetFullPath(Path.Combine(Here(), "..", "TodoForAI"));
        var files = Directory.GetFiles(root, "*.xaml", SearchOption.AllDirectories)
            .Where(f => !Path.GetRelativePath(root, f).Split(Path.DirectorySeparatorChar)[0].Equals("obj", StringComparison.Ordinal)
                && !Path.GetRelativePath(root, f).StartsWith("bin"))
            .ToDictionary(f => Path.GetRelativePath(root, f).Replace('\\', '/'), f => XDocument.Load(f, LoadOptions.SetLineInfo));

        var themes = new[] { "Light", "Dark", "HighContrast" }.Select(n => Keys(files[$"Themes/{n}.xaml"].Root!)).ToList();
        Check(themes[0].SetEquals(themes[1]), string.Join(" ", themes[0].Except(themes[1]).Concat(themes[1].Except(themes[0]))), "the light and dark themes have the same colours");
        // High contrast has no copies of the Windows theme's own brushes.
        var own = themes[0].Intersect(themes[2]).ToHashSet();
        var all = own.Concat(Keys(files["Themes/Controls.xaml"].Root!)).ToHashSet();

        foreach (var (name, doc) in files)
        {
            var local = doc.Descendants().Attributes(X + "Key").Select(a => a.Value).ToHashSet();
            foreach (var e in doc.Descendants())
                foreach (var a in e.Attributes())
                    CheckAttribute(name, doc, e, a, all, local);
            foreach (var setter in doc.Descendants().Where(e => e.Attribute("TargetName") != null))
            {
                var template = setter.Ancestors().First(p => p.Name.LocalName is "ControlTemplate" or "DataTemplate");
                Check(template.Descendants().Any(n => (string?)n.Attribute(X + "Name") == (string?)setter.Attribute("TargetName")),
                    At(name, setter) + (string?)setter.Attribute("TargetName"), "TargetName is in its template");
            }
            // Without it a chosen row gets the Windows accent colour, not ours.
            foreach (var list in doc.Descendants().Where(e => e.Name.LocalName == "ListBox"))
                Check(list.Attribute("ItemContainerStyle") != null, At(name, list), "a list has the app's row style");
        }

        // At 200% a 1080p screen is only 540 units high; a taller window would
        // open with its title bar above the edge.
        foreach (var (name, doc) in files.Where(f => f.Value.Root!.Name.LocalName == "Window" && f.Value.Root.Attribute("Height") != null))
            Check(File.ReadAllText(Path.Combine(root, name + ".cs")).Contains("SystemParameters.WorkArea"), name, "a window with a fixed height fits a small screen");

        // Keys named in code, and the names of controls and styles.
        foreach (var f in Directory.GetFiles(root, "*.cs"))
            foreach (Match m in CodeKeys().Matches(File.ReadAllText(f)))
                Check(all.Contains(m.Value.Trim('"')), $"{Path.GetFileName(f)}: {m.Value}", "a colour named in code exists");

        Contrast(files["Themes/Light.xaml"], "light");
        Contrast(files["Themes/Dark.xaml"], "dark");
    }

    [GeneratedRegex("\"[A-Z][A-Za-z]+Brush\"|\"AppFont\"")]
    private static partial Regex CodeKeys();

    static string Here([CallerFilePath] string file = "") => Path.GetDirectoryName(file)!;
    static HashSet<string> Keys(XElement dictionary) => dictionary.Elements().Attributes(X + "Key").Select(a => a.Value).ToHashSet();
    static string At(string file, XObject o) => $"{file}:{((IXmlLineInfo)o).LineNumber} ";

    static void CheckAttribute(string file, XDocument doc, XElement e, XAttribute a, HashSet<string> all, HashSet<string> local)
    {
        foreach (Match m in Regex.Matches(a.Value, @"\{(Static|Dynamic)Resource ([A-Za-z]+)\}"))
        {
            var key = m.Groups[2].Value;
            var isLocal = local.Contains(key);
            Check(all.Contains(key) || isLocal, At(file, a) + key, "the resource exists");
            if (m.Groups[1].Value == "Dynamic") continue;
            // A colour looked up once wouldn't follow the theme.
            Check(!key.EndsWith("Brush"), At(file, a) + key, "brushes are DynamicResource");
            if (isLocal)
                Check(doc.Descendants().Where(x => (string?)x.Attribute(X + "Key") == key).Any(d => d.IsBefore(e) && !d.Descendants().Contains(e)),
                    At(file, a) + key, "a StaticResource comes after what it refers to");
        }
        if (Regex.Match(a.Value, @"^\{Binding(.*)\}$", RegexOptions.Singleline) is { Success: true } b) CheckBinding(file, e, a, b.Groups[1].Value);
    }

    static void CheckBinding(string file, XElement e, XAttribute a, string text)
    {
        var parts = Regex.Split(text.Trim(), @",\s*(?![^{]*\})").Select(p => p.Trim()).ToList();
        var path = parts.FirstOrDefault(p => p.Length > 0 && !p.Contains('=')) ?? parts.FirstOrDefault(p => p.StartsWith("Path="))?[5..] ?? "";
        if (text.Contains("RelativeSource Self")) return;
        Type? type;
        if (text.Contains("AncestorType=ListBox"))
        {
            Check(path.StartsWith("DataContext."), At(file, a), "the path starts at the list's DataContext");
            path = path["DataContext.".Length..];
            type = typeof(MainModel);
        }
        else type = Context(e, a);
        // Styles for rows: any type the list shows.
        var types = type != null ? [type] : StyleTypes(e);
        Check(types.Length > 0, At(file, a) + a.Value, "the binding's source type is known");
        foreach (var t in types)
        {
            var at = t;
            PropertyInfo? p = null;
            foreach (var name in path.Split('.', StringSplitOptions.RemoveEmptyEntries))
            {
                p = at.GetProperty(name);
                if (p == null) break;
                at = p.PropertyType;
            }
            Check(p != null, At(file, a) + $"{t.Name} has no {path}", "the binding path exists");
            if (p == null) continue;
            if (text.Contains("StaticResource Show}") || text.Contains("StaticResource Hide}") || text.Contains("StaticResource Not}"))
                Check(p.PropertyType == typeof(bool), At(file, a) + path, "the converter gets a bool");
            var isTwoWay = text.Contains("Mode=TwoWay") || (!text.Contains("Mode=") && twoWay.Contains(e.Name.LocalName + "." + a.Name.LocalName));
            // Run.Text also binds both ways.
            if (e.Name.LocalName == "Run") Check(text.Contains("Mode=OneWay"), At(file, a), "a Run binds one way");
            if (isTwoWay) Check(p.GetSetMethod() != null, At(file, a) + path, "a two-way binding has a public setter");
        }
    }

    /// <summary>The nearest DataContext, as WPF would find it: an element's
    /// own Binding for DataContext itself starts at its parent's.</summary>
    static Type? Context(XElement e, XAttribute a)
    {
        var from = a.Name.LocalName == "DataContext" ? e.Parent! : e;
        foreach (var x in from.AncestorsAndSelf())
        {
            var declared = (string?)x.Attribute(D + "DataContext") ?? (x.Name.LocalName == "DataTemplate" ? (string?)x.Attribute("DataType") : null);
            if (declared == null)
            {
                if (x.Name.LocalName == "Style" && x.Parent?.Name.LocalName == "ResourceDictionary") return null;
                continue;
            }
            var name = Regex.Match(declared, @"core:(\w+)").Groups[1].Value;
            return typeof(MainModel).Assembly.GetType("TodoForAI.Core." + name);
        }
        return null;
    }

    static Type[] StyleTypes(XElement e)
    {
        var style = (string?)e.AncestorsAndSelf().FirstOrDefault(x => x.Name.LocalName == "Style")?.Attribute(X + "Key");
        return style switch
        {
            "ListRow" => [typeof(NavEntry), typeof(HeaderRow), typeof(ItemRow), typeof(MoreRow), typeof(ActivityRow)],
            "NavRow" => [typeof(NavEntry)],
            "EntryRow" => [typeof(HeaderRow), typeof(ItemRow), typeof(MoreRow), typeof(ActivityRow)],
            "ToneText" => [typeof(ItemRow), typeof(Notice)],
            "ToneGlyph" => [typeof(NavEntry), typeof(ItemRow), typeof(TrayCard), typeof(Notice)],
            _ => [],
        };
    }

    // Contrast (WCAG): 4.5 for text, 3 for controls and icons

    static void Contrast(XDocument theme, string name)
    {
        var colours = theme.Root!.Elements().Where(e => e.Attribute("Color") != null)
            .ToDictionary(e => (string)e.Attribute(X + "Key")!, e => (string)e.Attribute("Color")!);
        foreach (var back in new[] { "PaneBrush", "SurfaceBrush", "CardBrush", "PopupBrush" })
        {
            foreach (var text in new[] { "TextBrush", "SecondaryTextBrush", "AccentTextBrush", "NeedsBrush", "RunningBrush", "ReadyBrush", "DoneBrush", "ErrorBrush" })
                AtLeast(4.5, text, back);
            foreach (var line in new[] { "AccentBrush", "StrongLineBrush", "CheckLineBrush", "FocusBrush" }) AtLeast(3, line, back);
        }
        foreach (var text in new[] { "TextBrush", "NeedsBrush", "ErrorBrush" }) AtLeast(4.5, text, "AskBackBrush");
        foreach (var back in new[] { "AccentBrush", "AccentHoverBrush", "AccentPressedBrush" }) AtLeast(4.5, "OnAccentBrush", back);
        AtLeast(4.5, "SecondaryTextBrush", "FieldBrush");
        AtLeast(4.5, "ToastTextBrush", "ToastBackBrush");
        AtLeast(4.5, "ToastActionBrush", "ToastBackBrush");
        // The chosen row's tint lies over the page.
        AtLeast(4.5, "SecondaryTextBrush", "SurfaceBrush", "SelectedBrush");
        AtLeast(4.5, "NeedsBrush", "SurfaceBrush", "SelectedBrush");

        void AtLeast(double want, string front, string back, string? over = null)
        {
            var b = Parse(colours[back]);
            if (over != null) b = Over(Parse(colours[over]), b);
            double f = Luminance(Over(Parse(colours[front]), b)), g = Luminance(b);
            var ratio = (Math.Max(f, g) + 0.05) / (Math.Min(f, g) + 0.05);
            Check(ratio >= want, $"{name}: {front} on {back} {ratio:0.00}, want {want}", "contrast");
        }
    }

    static (double A, double R, double G, double B) Parse(string s)
    {
        var v = Convert.ToUInt32(s.TrimStart('#'), 16);
        var a = s.Length == 9 ? v >> 24 : 255;
        return (a / 255.0, ((v >> 16) & 255) / 255.0, ((v >> 8) & 255) / 255.0, (v & 255) / 255.0);
    }

    static (double A, double R, double G, double B) Over((double A, double R, double G, double B) f, (double A, double R, double G, double B) b) =>
        (1, f.R * f.A + b.R * (1 - f.A), f.G * f.A + b.G * (1 - f.A), f.B * f.A + b.B * (1 - f.A));

    static double Luminance((double A, double R, double G, double B) c)
    {
        static double L(double v) => v <= 0.03928 ? v / 12.92 : Math.Pow((v + 0.055) / 1.055, 2.4);
        return 0.2126 * L(c.R) + 0.7152 * L(c.G) + 0.0722 * L(c.B);
    }
}
