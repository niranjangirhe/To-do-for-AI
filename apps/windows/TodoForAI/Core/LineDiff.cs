using System;
using System.Collections.Generic;
using System.Linq;

namespace TodoForAI.Core;

public enum LineChange { Same, Added, Removed }

/// <summary>One line of a version of the notes for the agent. ReadAs is for
/// a screen reader, which doesn't see the colour.</summary>
public sealed record DiffLine(LineChange Change, string Text)
{
    public string Mark => Change switch { LineChange.Added => "+", LineChange.Removed => "−", _ => "" };
    public bool IsAdded => Change == LineChange.Added;
    public bool IsRemoved => Change == LineChange.Removed;
    public string ReadAs => Change == LineChange.Same ? Text : $"{Change}: {Text}";
    public override string ToString() => ReadAs;

    /// <summary>More changes than this are shown as one block out, one in:
    /// finding the shortest way between two unlike texts takes too much
    /// memory.</summary>
    const int MaxChanges = 2000;

    static string[] Lines(string s) => s.Length == 0 ? [] : s.ReplaceLineEndings("\n").Split('\n');

    /// <summary>What changed between two versions, line by line, with the
    /// fewest changes (Myers).</summary>
    public static List<DiffLine> Between(string old, string @new)
    {
        string[] a = Lines(old), b = Lines(@new);
        int start = 0, endA = a.Length, endB = b.Length;
        while (start < endA && start < endB && a[start] == b[start]) start++;
        while (endA > start && endB > start && a[endA - 1] == b[endB - 1]) { endA--; endB--; }

        var all = b.Take(start).Select(t => new DiffLine(LineChange.Same, t)).ToList();
        all.AddRange(Middle(a[start..endA], b[start..endB]));
        all.AddRange(b.Skip(endB).Select(t => new DiffLine(LineChange.Same, t)));
        return all;
    }

    static List<DiffLine> Middle(string[] a, string[] b)
    {
        int n = a.Length, m = b.Length, max = Math.Min(n + m, MaxChanges);
        // far[k]: how far into `a` the best way with d changes gets on
        // diagonal k = x - y. One copy for each d, to walk back.
        var steps = new List<int[]>();
        var far = new int[2 * max + 3];
        var mid = max + 1;
        for (var d = 0; d <= max; d++)
        {
            steps.Add(far[(mid - d - 1)..(mid + d + 2)]);
            for (var k = -d; k <= d; k += 2)
            {
                var x = k == -d || (k != d && far[mid + k - 1] < far[mid + k + 1]) ? far[mid + k + 1] : far[mid + k - 1] + 1;
                while (x < n && x - k < m && a[x] == b[x - k]) x++;
                far[mid + k] = x;
                if (x >= n && x - k >= m) return Walk(a, b, steps);
            }
        }
        return [.. a.Select(t => new DiffLine(LineChange.Removed, t)), .. b.Select(t => new DiffLine(LineChange.Added, t))];
    }

    static List<DiffLine> Walk(string[] a, string[] b, List<int[]> steps)
    {
        var back = new List<DiffLine>();
        int x = a.Length, y = b.Length;
        for (var d = steps.Count - 1; d >= 0; d--)
        {
            var far = steps[d];
            int mid = d + 1, k = x - y;
            var added = k == -d || (k != d && far[mid + k - 1] < far[mid + k + 1]);
            var from = added ? k + 1 : k - 1;
            var fromX = d == 0 ? 0 : far[mid + from];
            var fromY = d == 0 ? 0 : fromX - from;
            while (x > fromX && y > fromY) { back.Add(new(LineChange.Same, a[--x])); y--; }
            if (d == 0) break;
            back.Add(added ? new(LineChange.Added, b[--y]) : new(LineChange.Removed, a[--x]));
        }
        back.Reverse();
        // Between two unchanged lines: first what went, then what came.
        var sorted = new List<DiffLine>();
        for (var i = 0; i < back.Count;)
        {
            if (back[i].Change == LineChange.Same) { sorted.Add(back[i++]); continue; }
            var end = back.FindIndex(i, l => l.Change == LineChange.Same);
            if (end < 0) end = back.Count;
            sorted.AddRange(back.Skip(i).Take(end - i).OrderBy(l => l.IsAdded));
            i = end;
        }
        return sorted;
    }
}
