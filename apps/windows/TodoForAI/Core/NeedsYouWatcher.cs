using System.Collections.Generic;
using System.Linq;

namespace TodoForAI.Core;

/// <summary>What a notification says and which item it is about.</summary>
public sealed record Ask(string ItemId, string Heading, string Text);

/// <summary>
/// Finds items that started to need the user since the last look. The first
/// load of each server only teaches it what was there already.
/// </summary>
public sealed class NeedsYouWatcher
{
    HashSet<string>? known;
    int generation = -1;

    /// <summary>`Ended` lists items that no longer need the user, whose
    /// notifications can go.</summary>
    public (List<Ask> New, List<string> Ended) Look(TodoStore store)
    {
        if (generation != store.Generation)
        {
            generation = store.Generation;
            known = null;
        }
        if (store.State != StoreState.Ready) return ([], []);
        var now = store.OpenItems.Where(i => Wording.GroupOf(store.StatusOf(i)) == Group.NeedsYou).ToList();
        var ids = now.Select(i => i.Id).ToHashSet();
        var before = known;
        known = ids;
        if (before == null) return ([], []);
        return (now.Where(i => !before.Contains(i.Id)).Select(i => Describe(store, i)).ToList(),
            before.Where(id => !ids.Contains(id)).ToList());
    }

    /// <summary>"Claude Code is asking", then "Title: the question".</summary>
    public static Ask Describe(TodoStore store, ItemSummary i)
    {
        var item = store.ProgressOf(i.Id);
        var question = item == null ? null : Wording.Question(item.Progress);
        return new Ask(i.Id, item == null ? "This needs you" : Wording.AskingTitle(item),
            question == null ? i.Title : i.Title + ": " + Wording.OneLine(Wording.QuestionText(question)));
    }
}
