using System;
using System.Collections.Generic;
using System.Linq;

namespace TodoForAI.Core;

/// <summary>What a notification says and which item it is about. `Question`
/// is empty when the agent wrote none.</summary>
public sealed record Ask(string ItemId, string Heading, string Title, string Question)
{
    /// <summary>In one line, for a balloon.</summary>
    public string Text => Question.Length == 0 ? Title : ShortTitle + ": " + Question;

    /// <summary>A long title would push the question out of sight.</summary>
    public string ShortTitle => Title.Length > 60 ? Title[..59].TrimEnd() + "…" : Title;
}

/// <summary>
/// Finds items that started to need the user since the last look, and new
/// questions on items that already did. The first load of each server only
/// teaches it what was there already.
///
/// A find is reported after a short wait: some agents set the status first
/// and write the question after it, and until then the newest step is an
/// earlier note.
/// </summary>
public sealed class NeedsYouWatcher
{
    /// <summary>What each item asked at the last look.</summary>
    Dictionary<string, ProgressEntry?>? known;
    readonly Dictionary<string, DateTimeOffset> due = [];
    int generation = -1;

    public TimeSpan Wait { get; init; } = TimeSpan.FromSeconds(3);

    /// <summary>Something was found but not reported yet: look again soon.</summary>
    public bool Waiting => due.Count > 0;

    /// <summary>`Ended` lists items that no longer need the user, whose
    /// notifications can go.</summary>
    public (List<Ask> New, List<string> Ended) Look(TodoStore store, DateTimeOffset at)
    {
        if (generation != store.Generation)
        {
            generation = store.Generation;
            known = null;
            due.Clear();
        }
        if (store.State != StoreState.Ready) return ([], []);
        var now = store.OpenItems.Where(i => Wording.GroupOf(store.StatusOf(i)) == Group.NeedsYou).ToList();
        var asked = now.ToDictionary(i => i.Id, i => Wording.Question(store.ProgressOf(i.Id)?.Progress));
        var before = known;
        known = asked;
        if (before == null) return ([], []);
        foreach (var (id, question) in asked)
            if (!before.TryGetValue(id, out var last) || (question != last && question is { Author.IsAgent: true }))
                due.TryAdd(id, at + Wait);
        var ended = before.Keys.Where(id => !asked.ContainsKey(id)).ToList();
        foreach (var id in ended) due.Remove(id);
        var ready = now.Where(i => due.TryGetValue(i.Id, out var when) && when <= at).ToList();
        foreach (var i in ready) due.Remove(i.Id);
        return (ready.Select(i => Describe(store, i)).ToList(), ended);
    }

    /// <summary>"Claude Code is asking", the title and the question.</summary>
    public static Ask Describe(TodoStore store, ItemSummary i)
    {
        var item = store.ProgressOf(i.Id);
        var question = item == null ? null : Wording.Question(item.Progress);
        return new Ask(i.Id, item == null ? "This needs you" : Wording.AskingTitle(item), i.Title,
            question == null ? "" : Wording.OneLine(Wording.QuestionText(question)));
    }
}
