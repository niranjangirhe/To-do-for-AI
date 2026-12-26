using System;
using System.Collections.Generic;
using System.Text;
using System.Text.RegularExpressions;

namespace TodoForAI.Core;

public enum BlockKind { Paragraph, Heading, Item, Quote, Code, Rule }

/// <summary>`Level`: a heading's (1-6) or a list item's depth (0-…).
/// `Marker`: what stands before a list item ("•", "3.", "☑").</summary>
public sealed record MdBlock(BlockKind Kind, IReadOnlyList<MdSpan> Spans, int Level = 0, string Marker = "");

/// <summary>`Link` is set only for http and https addresses.</summary>
public sealed record MdSpan(string Text, bool Bold = false, bool Italic = false, bool Code = false, string? Link = null);

/// <summary>
/// The Markdown agents write in notes: headings, lists, quotes, code, bold,
/// italic and links. It becomes plain records that the window draws as text.
/// HTML is never interpreted; it shows as the characters it is. Anything not
/// understood shows as written.
/// </summary>
public static partial class Markdown
{
    /// <summary>A longer text than this is only cut into lines, so a hostile
    /// one can't keep the window busy.</summary>
    const int MaxSpans = 4000;

    public static List<MdBlock> Parse(string text)
    {
        var blocks = new List<MdBlock>();
        var lines = text.ReplaceLineEndings("\n").Split('\n');
        var paragraph = new StringBuilder();
        void Flush()
        {
            if (paragraph.Length > 0) blocks.Add(new MdBlock(BlockKind.Paragraph, Spans(paragraph.ToString())));
            paragraph.Clear();
        }
        for (var i = 0; i < lines.Length; i++)
        {
            var line = lines[i];
            var t = line.Trim();
            if (t.StartsWith("```", StringComparison.Ordinal) || t.StartsWith("~~~", StringComparison.Ordinal))
            {
                Flush();
                var fence = t[..3];
                var code = new List<string>();
                while (++i < lines.Length && !lines[i].TrimStart().StartsWith(fence, StringComparison.Ordinal)) code.Add(lines[i]);
                blocks.Add(new MdBlock(BlockKind.Code, [new MdSpan(string.Join("\n", code), Code: true)]));
                continue;
            }
            if (t.Length == 0) { Flush(); continue; }
            if (t[0] == '|')
            {
                // Tables keep their columns in a fixed-width font.
                Flush();
                var rows = new List<string> { t };
                while (i + 1 < lines.Length && lines[i + 1].TrimStart().StartsWith('|')) rows.Add(lines[++i].Trim());
                blocks.Add(new MdBlock(BlockKind.Code, [new MdSpan(string.Join("\n", rows), Code: true)]));
                continue;
            }
            var hashes = 0;
            while (hashes < t.Length && t[hashes] == '#') hashes++;
            if (hashes is >= 1 and <= 6 && t.Length > hashes && t[hashes] == ' ')
            {
                Flush();
                blocks.Add(new MdBlock(BlockKind.Heading, Spans(t[(hashes + 1)..].TrimEnd('#', ' ')), hashes));
                continue;
            }
            if (IsRule(t)) { Flush(); blocks.Add(new MdBlock(BlockKind.Rule, [])); continue; }
            if (t[0] == '>')
            {
                Flush();
                blocks.Add(new MdBlock(BlockKind.Quote, Spans(t.TrimStart('>', ' '))));
                continue;
            }
            if (ListItem(line) is { } item)
            {
                Flush();
                blocks.Add(new MdBlock(BlockKind.Item, Spans(item.Text), item.Depth, item.Marker));
                continue;
            }
            // An indented line right after a list item continues it.
            if (paragraph.Length == 0 && blocks.Count > 0 && blocks[^1].Kind == BlockKind.Item && line[0] is ' ' or '\t'
                && i > 0 && lines[i - 1].Trim().Length > 0)
            {
                blocks[^1] = blocks[^1] with { Spans = [.. blocks[^1].Spans, new MdSpan("\n"), .. Spans(t)] };
                continue;
            }
            // Line breaks stay, as on the Mac: people write their notes with them.
            if (paragraph.Length > 0) paragraph.Append('\n');
            paragraph.Append(t);
        }
        Flush();
        return blocks;
    }

    static bool IsRule(string t)
    {
        if (t.Length < 3 || t[0] is not ('-' or '*' or '_')) return false;
        foreach (var c in t) if (c != t[0]) return false;
        return true;
    }

    static (string Text, int Depth, string Marker)? ListItem(string line)
    {
        var indent = 0;
        var at = 0;
        for (; at < line.Length && line[at] is ' ' or '\t'; at++) indent += line[at] == '\t' ? 4 : 1;
        var t = line[at..];
        var depth = Math.Min(indent / 2, 5);
        if (t.Length > 1 && t[0] is '-' or '*' or '+' && t[1] == ' ')
        {
            t = t[2..].TrimStart();
            if (t.StartsWith("[ ] ", StringComparison.Ordinal)) return (t[4..], depth, "☐");
            if (t.StartsWith("[x] ", StringComparison.OrdinalIgnoreCase)) return (t[4..], depth, "☑");
            return (t, depth, "•");
        }
        var digits = 0;
        while (digits < t.Length && digits < 9 && char.IsAsciiDigit(t[digits])) digits++;
        if (digits > 0 && t.Length > digits + 1 && t[digits] is '.' or ')' && t[digits + 1] == ' ')
            return (t[(digits + 2)..].TrimStart(), depth, t[..digits] + ".");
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
