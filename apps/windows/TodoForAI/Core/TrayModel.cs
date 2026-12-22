using System;
using System.Collections.ObjectModel;
using System.Collections.Generic;
using System.Linq;

namespace TodoForAI.Core;

public sealed record TrayCard(string Id, string Title, string Text, Icon Icon, string Tone)
{
    public bool HasText => Text.Length > 0;
    public string ReadAs => HasText ? $"{Title}. {Text}" : Title;
}

/// <summary>The panel over the tray icon: what needs the user, and what is
/// running.</summary>
public sealed class TrayModel : Observable
{
    const int MaxNeeds = 4, MaxRunning = 3;

    public ObservableCollection<TrayCard> Needs { get; } = [];
    public ObservableCollection<TrayCard> Running { get; } = [];
    public string MoreNeeds { get; private set; } = "";
    public string MoreRunning { get; private set; } = "";
    public bool HasNeeds => Needs.Count > 0;
    public bool HasRunning => Running.Count > 0;
    public bool HasMoreNeeds => MoreNeeds.Length > 0;
    public bool HasMoreRunning => MoreRunning.Length > 0;
    /// <summary>In place of the cards: nothing to do, or no list.</summary>
    public string Message { get; private set; } = "";
    public string MessageDetail { get; private set; } = "";
    public bool HasMessage => Message.Length > 0;
    public bool HasMessageDetail => MessageDetail.Length > 0;
    public string Button { get; private set; } = "";
    public bool HasButton => Button.Length > 0;
    public bool IsStopped { get; private set; }
    public string Problem { get; private set; } = "";
    public bool HasProblem => Problem.Length > 0;

    public void Update(TodoStore store, MainModel main, string? problem, DateTimeOffset now)
    {
        var open = store.LoadedAt == null || main.Screen == Screen.Stopped ? [] : store.OpenItems;
        var needs = open.Where(i => Wording.GroupOf(store.StatusOf(i)) == Group.NeedsYou).ToList();
        var running = open.Where(i => Wording.GroupOf(store.StatusOf(i)) == Group.Running).ToList();
        Fill(Needs, needs.Take(MaxNeeds).Select(i => NeedsCard(store, i)).ToList());
        Fill(Running, running.Take(MaxRunning).Select(i => RunningCard(store, i, now)).ToList());
        MoreNeeds = More(needs.Count - MaxNeeds);
        MoreRunning = More(running.Count - MaxRunning);
        IsStopped = main.Screen == Screen.Stopped;
        (Message, MessageDetail, Button) = main.Screen switch
        {
            Screen.Stopped => ("The list is stopped", "Agents can’t save or read to-dos until you start it again.", "Start"),
            Screen.Loading => ("Loading…", "", ""),
            Screen.Disconnected or Screen.SignIn or Screen.Failed => (main.StateTitle, main.StateText, "Try again"),
            _ when main.HasBanner => ("", main.Banner, "Try again"),
            _ when needs.Count + running.Count == 0 => ("Nothing needs you right now.", "", ""),
            _ => ("", "", ""),
        };
        Problem = problem != null && main.Screen is Screen.List or Screen.Empty ? problem ?? "" : "";
        RaiseAll();
    }

    static string More(int n) => n > 0 ? $"and {n} more" : "";

    /// <summary>Unchanged cards stay, so keyboard focus does too.</summary>
    static void Fill(ObservableCollection<TrayCard> have, List<TrayCard> want)
    {
        for (var i = 0; i < want.Count; i++)
            if (i >= have.Count) have.Add(want[i]);
            else if (have[i] != want[i]) have[i] = want[i];
        while (have.Count > want.Count) have.RemoveAt(have.Count - 1);
    }

    static TrayCard NeedsCard(TodoStore store, ItemSummary i)
    {
        var q = Wording.Question(store.ProgressOf(i.Id)?.Progress);
        var text = q == null ? i.Summary ?? "" : Wording.QuestionText(q);
        return new TrayCard(i.Id, i.Title, Wording.OneLine(text), Icon.Ask, nameof(Group.NeedsYou));
    }

    static TrayCard RunningCard(TodoStore store, ItemSummary i, DateTimeOffset now) =>
        new(i.Id, i.Title, $"{Wording.RowStatus(i, store.StatusOf(i), store.ProgressOf(i.Id)?.Progress, false)}, {LowerFirst(Wording.When(i.UpdatedAt, now))}",
            Icon.Running, nameof(Group.Running));

    static string LowerFirst(string s) => char.ToLowerInvariant(s[0]) + s[1..];
}
