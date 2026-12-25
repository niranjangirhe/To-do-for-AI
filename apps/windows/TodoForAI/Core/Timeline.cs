using System;
using System.Collections.Generic;
using System.Linq;

namespace TodoForAI.Core;

/// <summary>One line of a to-do's Progress section: a step, or with
/// IsContext a change to the notes for the agent. Key stays the same when
/// newer entries come, so that an entry that was opened stays open.</summary>
public sealed record TimelineEntry(ProgressEntry Entry, bool IsContext, string Key)
{
    /// <summary>
    /// Everything recorded about an item, newest first: its steps, and the
    /// changes to the notes for the agent. Notes that came with the item are
    /// part of creating it. As in the server's activity feed, a step comes
    /// before a change of the same moment.
    /// </summary>
    public static List<TimelineEntry> Of(Item item)
    {
        var changes = (item.ContextVersions ?? []).Where(v => v.Version > 1 || v.CreatedAt != item.CreatedAt).OrderBy(v => v.Version)
            .Select(v => (Entry: new ProgressEntry(v.CreatedAt, v.Author, ""), IsContext: true));
        var seen = new Dictionary<string, int>();
        // Oldest first; OrderBy keeps the order of equal ones.
        var all = changes.Concat((item.Progress ?? []).Select(e => (Entry: e, IsContext: false))).OrderBy(e => e.Entry.At)
            .Select(e =>
            {
                var key = $"{e.Entry.At.UtcTicks}|{e.IsContext}|{e.Entry.Step}";
                seen[key] = seen.GetValueOrDefault(key) + 1;
                return new TimelineEntry(e.Entry, e.IsContext, $"{key}|{seen[key]}");
            }).ToList();
        all.Reverse();
        return all;
    }
}
