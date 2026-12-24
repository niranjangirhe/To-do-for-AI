using System;
using System.Collections.Generic;
using System.Linq;

namespace TodoForAI.Core;

/// <summary>What a notification says and what it is about: one question of
/// an item, or (without a QuestionId) a blocked item that has no question of
/// its own. `Question` is empty when the agent wrote none.</summary>
public sealed record Ask(string ItemId, string Heading, string Title, string Question, string? QuestionId = null)
{
    /// <summary>What tells it apart from other notifications: the answer to
    /// one question must not go to another.</summary>
    public string Key => QuestionId ?? ItemId;

    /// <summary>In one line, for a balloon.</summary>
    public string Text => Question.Length == 0 ? Title : ShortTitle + ": " + Question;

    /// <summary>A long title would push the question out of sight.</summary>
    public string ShortTitle => Title.Length > 60 ? Title[..59].TrimEnd() + "…" : Title;
}

/// <summary>
/// Finds questions asked since the last look, and blocked items that started
/// to need the user without one. The first load of each server only teaches
/// it what was there already.
///
/// A find is reported after a short wait: some agents set the status first
/// and write the question after it, and until then the newest step is an
/// earlier note.
/// </summary>
public sealed class NeedsYouWatcher
{
    /// <summary>One thing that waits for the user. `Entry` is what a blocked
    /// item without a question of its own asks through its progress.</summary>
    sealed record Asked(ItemSummary Item, ItemQuestion? Question, ProgressEntry? Entry);

    /// <summary>What waited at the last look, by Ask.Key.</summary>
    Dictionary<string, Asked>? known;
    readonly Dictionary<string, DateTimeOffset> due = [];
    int generation = -1;

    public TimeSpan Wait { get; init; } = TimeSpan.FromSeconds(3);

    /// <summary>Something was found but not reported yet: look again soon.</summary>
    public bool Waiting => due.Count > 0;

    /// <summary>Everything that waits for the user now, by Ask.Key.</summary>
    static Dictionary<string, Asked> Waits(TodoStore store)
    {
        var all = new Dictionary<string, Asked>();
        foreach (var i in store.OpenItems.Where(i => store.GroupOf(i) == Group.NeedsYou))
        {
            var item = store.ProgressOf(i.Id);
            var open = item?.OpenQuestions ?? [];
            foreach (var q in open) all[q.Id] = new Asked(i, q, null);
            if (open.Count == 0) all[i.Id] = new Asked(i, null, Wording.Question(item?.Progress));
        }
        return all;
    }

    /// <summary>The keys of the notifications that may stay.</summary>
    public static IEnumerable<string> Keys(TodoStore store) => Waits(store).Keys;

    /// <summary>`Ended` lists the keys of what no longer needs the user,
    /// whose notifications can go.</summary>
    public (List<Ask> New, List<string> Ended) Look(TodoStore store, DateTimeOffset at)
    {
        if (generation != store.Generation)
        {
            generation = store.Generation;
            known = null;
            due.Clear();
        }
        if (store.State != StoreState.Ready) return ([], []);
        var asked = Waits(store);
        var before = known;
        known = asked;
        if (before == null) return ([], []);
        foreach (var (key, now) in asked)
            if (!before.TryGetValue(key, out var last) || (now.Entry != last.Entry && now.Entry is { Author.IsAgent: true }))
                due.TryAdd(key, at + Wait);
        var ended = before.Keys.Where(key => !asked.ContainsKey(key)).ToList();
        foreach (var key in ended) due.Remove(key);
        var ready = asked.Where(a => due.TryGetValue(a.Key, out var when) && when <= at).ToList();
        foreach (var a in ready) due.Remove(a.Key);
        return (ready.Select(a => Describe(store, a.Value)).ToList(), ended);
    }

    /// <summary>"Claude Code is asking", the title and the question: the
    /// item's first open one, or what its progress asks.</summary>
    public static Ask Describe(TodoStore store, ItemSummary i)
    {
        var item = store.ProgressOf(i.Id);
        return Describe(store, new Asked(i, item?.OpenQuestions.FirstOrDefault(), Wording.Question(item?.Progress)));
    }

    static Ask Describe(TodoStore store, Asked a)
    {
        if (a.Question is { } q)
            return new Ask(a.Item.Id, Wording.AskingTitle(q), a.Item.Title, Wording.OneLine(q.Question), q.Id);
        var item = store.ProgressOf(a.Item.Id);
        return new Ask(a.Item.Id, item == null ? "This needs you" : Wording.AskingTitle(item), a.Item.Title,
            a.Entry == null ? "" : Wording.OneLine(Wording.QuestionText(a.Entry)));
    }
}
