using System;
using System.Collections.Generic;
using System.Linq;
using System.Text;
using System.Text.RegularExpressions;

namespace TodoForAI.Core;

public enum BlockKind { Paragraph, Heading, Item, Quote, Code, Rule, Table }

/// <summary>`Level`: a heading's (1-6), a list item's depth (0-…), or for
/// code that belongs to a list item, that item's depth + 1.
/// `Marker`: what stands before a list item ("•", "3.", "☑"); empty when it
/// goes on after a code block. `Children`: what a quote holds.</summary>
public sealed record MdBlock(BlockKind Kind, IReadOnlyList<MdSpan> Spans, int Level = 0, string Marker = "",
    IReadOnlyList<MdBlock>? Children = null, MdTable? Table = null);

public enum ColumnAlign { Left, Center, Right }

/// <summary>The first row is the header. Every row has a cell for each of
/// the columns in `Align`.</summary>
public sealed record MdTable(IReadOnlyList<ColumnAlign> Align, IReadOnlyList<IReadOnlyList<IReadOnlyList<MdSpan>>> Rows);

/// <summary>`Link` is set only for http and https addresses.</summary>
public sealed record MdSpan(string Text, bool Bold = false, bool Italic = false, bool Code = false, string? Link = null);

/// <summary>
/// The Markdown agents write in notes: headings, lists, quotes, tables, code,
/// bold, italic and links. It becomes plain records that the window draws as text.
/// HTML is never interpreted; it shows as the characters it is. Anything not
/// understood shows as written.
/// </summary>
public static partial class Markdown
{
    /// <summary>A longer text than this is only cut into lines, so a hostile
    /// one can't keep the window busy.</summary>
    const int MaxSpans = 4000;

    public static List<MdBlock> Parse(string text) => Parse(text, 0);

    static List<MdBlock> Parse(string text, int nesting)
    {
        var blocks = new List<MdBlock>();
        var lines = text.ReplaceLineEndings("\n").Split('\n');
        var paragraph = new StringBuilder();
        // How far the items above the current one are indented.
        var indents = new List<int>();
        void Flush()
        {
            if (paragraph.Length > 0) blocks.Add(new MdBlock(BlockKind.Paragraph, Spans(paragraph.ToString())));
            paragraph.Clear();
        }
        // The list item that the next line can still belong to.
        MdBlock? InList() => paragraph.Length == 0 && blocks.Count > 0
            && blocks[^1] is { Kind: BlockKind.Item } or { Kind: BlockKind.Code, Level: > 0 } ? blocks[^1] : null;
        for (var i = 0; i < lines.Length; i++)
        {
            var line = lines[i];
            var t = line.Trim();
            var indent = Indent(line);
            if (Fence(t) is { } fence)
            {
                var inList = indent >= 2 && InList() != null;
                Flush();
                var code = new List<string>();
                while (++i < lines.Length && !Closes(lines[i].Trim(), fence)) code.Add(Unindent(lines[i], indent));
                // It belongs to the item it is indented under.
                var level = inList ? Math.Clamp(indents.Count(n => n < indent), 1, 6) : 0;
                blocks.Add(new MdBlock(BlockKind.Code, [new MdSpan(string.Join("\n", code), Code: true)], level));
                continue;
            }
            if (t.Length == 0) { Flush(); continue; }
            var hashes = 0;
            while (hashes < t.Length && t[hashes] == '#') hashes++;
            if (hashes is >= 1 and <= 6 && t.Length > hashes && t[hashes] == ' ')
            {
                Flush();
                blocks.Add(new MdBlock(BlockKind.Heading, Spans(t[(hashes + 1)..].TrimEnd('#', ' ')), hashes));
                continue;
            }
            if (IsRule(t)) { Flush(); blocks.Add(new MdBlock(BlockKind.Rule, [])); continue; }
            if (t[0] == '>' && nesting < 4)
            {
                Flush();
                var inner = new List<string>();
                for (; i < lines.Length && lines[i].TrimStart() is ['>', ..] q; i++) inner.Add(q.StartsWith("> ", StringComparison.Ordinal) ? q[2..] : q[1..]);
                i--;
                blocks.Add(new MdBlock(BlockKind.Quote, [], Children: Parse(string.Join("\n", inner), nesting + 1)));
                continue;
            }
            if (ListItem(line) is { } item)
            {
                Flush();
                if (InList() == null) indents.Clear();
                while (indents.Count > 0 && indent < indents[^1]) indents.RemoveAt(indents.Count - 1);
                if (indents.Count == 0 || indent >= indents[^1] + 2) indents.Add(indent);
                blocks.Add(new MdBlock(BlockKind.Item, Spans(item.Text), Math.Min(indents.Count - 1, 5), item.Marker));
                continue;
            }
            if (t.Contains('|') && i + 1 < lines.Length && Divider(lines[i + 1]) is { } align)
            {
                Flush();
                var header = Cells(t);
                while (align.Count < header.Count) align.Add(ColumnAlign.Left);
                align.RemoveRange(header.Count, align.Count - header.Count);
                var rows = new List<IReadOnlyList<IReadOnlyList<MdSpan>>>();
                void Row(List<string> cells)
                {
                    var row = new List<IReadOnlyList<MdSpan>>();
                    for (var c = 0; c < header.Count; c++) row.Add(c < cells.Count ? Spans(cells[c]) : []);
                    rows.Add(row);
                }
                Row(header);
                for (i += 2; i < lines.Length && lines[i].Contains('|'); i++) Row(Cells(lines[i]));
                i--;
                blocks.Add(new MdBlock(BlockKind.Table, [], Table: new MdTable(align, rows)));
                continue;
            }
            // A line right after a list item, or an indented one later, goes
            // on with it. After a code block it must be indented.
            if (InList() is { } last && (indent >= 2 || last.Kind == BlockKind.Item && lines[i - 1].Trim().Length > 0))
            {
                if (last.Kind == BlockKind.Item) blocks[^1] = last with { Spans = [.. last.Spans, new MdSpan("\n"), .. Spans(t)] };
                else blocks.Add(new MdBlock(BlockKind.Item, Spans(t), last.Level - 1));
                continue;
            }
            // Line breaks stay, as on the Mac: people write their notes with them.
            if (paragraph.Length > 0) paragraph.Append('\n');
            paragraph.Append(t);
        }
        Flush();
        return blocks;
    }

    static int Indent(string line)
    {
        var n = 0;
        foreach (var c in line)
        {
            if (c == ' ') n++; else if (c == '\t') n += 4; else break;
        }
        return n;
    }

    static string Unindent(string line, int indent)
    {
        var at = 0;
        while (at < indent && at < line.Length && line[at] == ' ') at++;
        return line[at..];
    }

    /// <summary>The three or more ` or ~ that open a code block.</summary>
    static string? Fence(string t)
    {
        if (t.Length < 3 || t[0] is not ('`' or '~')) return null;
        var n = 0;
        while (n < t.Length && t[n] == t[0]) n++;
        return n >= 3 && !t.AsSpan(n).Contains('`') ? t[..n] : null;
    }

    /// <summary>At least as many as opened it, so a longer fence can hold a
    /// shorter one.</summary>
    static bool Closes(string t, string fence) =>
        t.StartsWith(fence, StringComparison.Ordinal) && t.Trim(fence[0]).Length == 0;

    static bool IsRule(string t)
    {
        if (t[0] is not ('-' or '*' or '_')) return false;
        var n = 0;
        foreach (var c in t)
        {
            if (c == t[0]) n++; else if (c != ' ') return false;
        }
        return n >= 3;
    }

    /// <summary>The alignments if this is the line under a table's header.</summary>
    static List<ColumnAlign>? Divider(string line)
    {
        if (!line.Contains('|') || !line.Contains('-')) return null;
        var align = new List<ColumnAlign>();
        foreach (var cell in Cells(line))
        {
            var dashes = cell.AsSpan();
            var (left, right) = (cell.StartsWith(':'), cell.EndsWith(':'));
            if (left) dashes = dashes[1..];
            if (right && dashes.Length > 0) dashes = dashes[..^1];
            if (dashes.Length == 0 || dashes.ContainsAnyExcept('-')) return null;
            align.Add(!right ? ColumnAlign.Left : left ? ColumnAlign.Center : ColumnAlign.Right);
        }
        return align;
    }

    static List<string> Cells(string line)
    {
        var t = line.Trim();
        if (t.StartsWith('|')) t = t[1..];
        if (t.EndsWith('|') && !t.EndsWith("\\|", StringComparison.Ordinal)) t = t[..^1];
        var cells = new List<string>();
        foreach (var cell in t.Replace("\\|", "\u0001").Split('|')) cells.Add(LineBreaks(cell.Replace('\u0001', '|').Trim()));
        return cells;
    }

    /// <summary>`&lt;br&gt;` is the only way to write a line break in a cell.
    /// It stays as written inside `code`.</summary>
    static string LineBreaks(string cell)
    {
        if (!cell.Contains('<')) return cell;
        var parts = cell.Split('`');
        for (var i = 0; i < parts.Length; i += 2) parts[i] = Br().Replace(parts[i], "\n");
        return string.Join('`', parts);
    }

    [GeneratedRegex(@"[ \t]*<br\s*/?>[ \t]*", RegexOptions.CultureInvariant | RegexOptions.IgnoreCase)]
    private static partial Regex Br();

    static (string Text, string Marker)? ListItem(string line)
    {
        var t = line.Trim();
        if (t.Length > 1 && t[0] is '-' or '*' or '+' && t[1] == ' ')
        {
            t = t[2..].TrimStart();
            if (t.StartsWith("[ ] ", StringComparison.Ordinal)) return (t[4..], "☐");
            if (t.StartsWith("[x] ", StringComparison.OrdinalIgnoreCase)) return (t[4..], "☑");
            return (t, "•");
        }
        var digits = 0;
        while (digits < t.Length && digits < 9 && char.IsAsciiDigit(t[digits])) digits++;
        if (digits > 0 && t.Length > digits + 1 && t[digits] is '.' or ')' && t[digits + 1] == ' ')
            return (t[(digits + 2)..].TrimStart(), t[..digits] + ".");
        return null;
    }

    [GeneratedRegex(@"`([^`]+)`|\*\*(?=\S)(.+?)(?<=\S)\*\*|__(?=\S)(.+?)(?<=\S)__|(?<![\w*])\*(?=[^\s*])([^*]+?)(?<=\S)\*(?!\w)|(?<!\w)_(?=[^\s_])([^_]+?)(?<=\S)_(?!\w)|!?\[([^\]]*)\]\(([^\s()]+)(?:\s+""[^""]*"")?\)|(https?://[^\s<>()\[\]""'`]+)",
        RegexOptions.CultureInvariant | RegexOptions.Singleline, matchTimeoutMilliseconds: 300)]
    private static partial Regex Inline();

    public static List<MdSpan> Spans(string text)
    {
        var spans = new List<MdSpan>();
        try { Add(spans, text, bold: false, italic: false, depth: 0); }
        catch (RegexMatchTimeoutException) { return [new MdSpan(text)]; }
        return spans;
    }

    static void Add(List<MdSpan> spans, string text, bool bold, bool italic, int depth)
    {
        var at = 0;
        void Plain(int end) { if (end > at) spans.Add(new MdSpan(text[at..end], bold, italic)); }
        foreach (Match m in Inline().Matches(text))
        {
            if (spans.Count > MaxSpans) break;
            Plain(m.Index);
            at = m.Index + m.Length;
            if (m.Groups[1].Success) spans.Add(new MdSpan(m.Groups[1].Value, bold, italic, Code: true));
            else if (m.Groups[2].Success || m.Groups[3].Success) Inner(m.Groups[2].Success ? 2 : 3, true, italic);
            else if (m.Groups[4].Success || m.Groups[5].Success) Inner(m.Groups[4].Success ? 4 : 5, bold, true);
            else if (m.Groups[8].Success)
            {
                var url = m.Groups[8].Value.TrimEnd('.', ',', ';', ':', '!', '?');
                spans.Add(new MdSpan(url, bold, italic, Link: SafeLink(url)));
                at = m.Index + url.Length;
            }
            else
            {
                // The address is shown when it isn't one we open, so the
                // text can't promise something else.
                var (label, url) = (m.Groups[6].Value, m.Groups[7].Value);
                var link = SafeLink(url);
                spans.Add(link != null
                    ? new MdSpan(label.Length > 0 ? label : url, bold, italic, Link: link)
                    : new MdSpan(label.Length > 0 ? $"{label} ({url})" : url, bold, italic));
            }
            void Inner(int group, bool b, bool it)
            {
                if (depth < 4) Add(spans, m.Groups[group].Value, b, it, depth + 1);
                else spans.Add(new MdSpan(m.Groups[group].Value, b, it));
            }
        }
        Plain(text.Length);
    }

    /// <summary>Only web addresses open; anything else (file:, a program's
    /// own scheme) is an agent asking Windows to run something.</summary>
    public static string? SafeLink(string url) =>
        Uri.TryCreate(url, UriKind.Absolute, out var u) && (u.Scheme == Uri.UriSchemeHttp || u.Scheme == Uri.UriSchemeHttps)
            ? u.AbsoluteUri : null;
}

/// <summary>How wide the columns of a table are. The same as `TableWidths`
/// in the Mac app.</summary>
public static class TableWidths
{
    /// <summary>`ideal` is a column's width with every cell on one line,
    /// `least` the narrowest it is still easy to read at. With too little
    /// room for that, the result is wider than `available` and the table
    /// scrolls sideways.</summary>
    public static double[] Fit(IReadOnlyList<double> least, IReadOnlyList<double> ideal, double available)
    {
        if (ideal.Sum() <= available) return [.. ideal];
        var spare = available - least.Sum();
        if (spare <= 0) return [.. least];
        // Every column gets its least; the rest goes where text would wrap.
        var wants = least.Zip(ideal, (l, i) => Math.Min(i, available) - l).ToArray();
        var total = wants.Sum();
        return [.. least.Zip(wants, (l, w) => l + spare * w / total)];
    }

    /// <summary>Long words, such as addresses, may break; short text isn't
    /// squeezed.</summary>
    public static double Least(double ideal, double longestWord) =>
        Math.Min(ideal, Math.Max(90, Math.Min(longestWord, 160)));
}
