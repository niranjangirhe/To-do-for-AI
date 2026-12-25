using System;
using System.Collections.Generic;
using System.Collections.ObjectModel;
using System.Linq;

namespace TodoForAI.Core;

/// <summary>Something with text that may be long: then five lines of it are
/// shown until the user asks for the rest.</summary>
public abstract class LongRow : Observable
{
    protected abstract bool IsAnyLong { get; }
    public bool IsLong => IsAnyLong;
    bool expanded;
    /// <summary>Stays when the row's words change.</summary>
    public bool Expanded { get => expanded; set { if (Set(ref expanded, value)) RaiseAll(); } }
    public string MoreLabel => Wording.More(expanded);
    protected bool Cut(string text) => !expanded && Wording.IsLong(text);
}

/// <summary>One line of the Progress section.</summary>
public sealed class StepRow : LongRow
{
    public string What { get; private set; } = "";
    public string Note { get; private set; } = "";
    /// <summary>"by Claude Code"</summary>
    public string By { get; private set; } = "";
    public string When { get; private set; } = "";
    public string Chat { get; private set; } = "";
    public bool IsNewest { get; private set; }
    public bool HasNote => Note.Length > 0;
    public bool HasChat => Chat.Length > 0;
    protected override bool IsAnyLong => Wording.IsLong(Note);
    public bool NoteCut => Cut(Note);
    public string ReadAs => string.Join(". ", new[] { $"{What} {By}, {When}", Chat, Note }.Where(s => s.Length > 0));

    public void Show(string what, string note, string by, string when, string chat, bool newest)
    {
        if ((what, note, by, when, chat, newest) == (What, Note, By, When, Chat, IsNewest)) return;
        (What, Note, By, When, Chat, IsNewest) = (what, note, by, when, chat, newest);
        RaiseAll();
    }

    public override string ToString() => ReadAs;
}

/// <summary>One question with its reply box. Without a QuestionId the to-do
/// is blocked and has no question of its own: the answer then goes into its
/// progress. With IsChange the question is answered already and gets a new
/// answer.</summary>
public sealed class QuestionCard(string itemId, string? questionId, bool isChange) : Observable
{
    public string ItemId { get; } = itemId;
    public string? QuestionId { get; } = questionId;
    public bool IsChange { get; } = isChange;
    /// <summary>What the typed answer is kept under.</summary>
    public string Key => QuestionId ?? ItemId;

    public string Heading { get; private set; } = "";
    public string Text { get; private set; } = "";
    public bool HasText => Text.Length > 0;
    /// <summary>For a screen reader: which question the box answers.</summary>
    public string BoxName => HasText ? "Your answer to: " + Wording.OneLine(Text) : "Write an answer";

    string reply = "", replyError = "";
    bool sending;
    public string Reply { get => reply; set { if (Set(ref reply, value)) { ReplyError = ""; Raise(nameof(CanSend)); } } }
    public string ReplyError { get => replyError; set { if (Set(ref replyError, value)) Raise(nameof(HasReplyError)); } }
    public bool HasReplyError => replyError.Length > 0;
    public bool Sending { get => sending; set { if (Set(ref sending, value)) Raise(nameof(CanSend)); } }
    public bool CanSend => !sending && reply.Trim().Length > 0;

    public void Show(string heading, string text)
    {
        if ((heading, text) == (Heading, Text)) return;
        (Heading, Text) = (heading, text);
        RaiseAll();
    }

    public override string ToString() => HasText ? $"{Heading}. {Text}" : Heading;
}

/// <summary>A question that was answered, or closed without an answer.</summary>
public sealed class AskedRow(string questionId) : LongRow
{
    public string QuestionId { get; } = questionId;
    public string Question { get; private set; } = "";
    public string Answer { get; private set; } = "";
    public string By { get; private set; } = "";
    public bool IsAnswered { get; private set; }
    public bool CanChange { get; private set; }
    public bool HasAnswer => Answer.Length > 0;
    protected override bool IsAnyLong => Wording.IsLong(Question) || Wording.IsLong(Answer);
    public bool QuestionCut => Cut(Question);
    public bool AnswerCut => Cut(Answer);

    public void Show(string question, string answer, string by, bool isAnswered, bool canChange)
    {
        if ((question, answer, by, isAnswered, canChange) == (Question, Answer, By, IsAnswered, CanChange)) return;
        (Question, Answer, By, IsAnswered, CanChange) = (question, answer, by, isAnswered, canChange);
        RaiseAll();
    }

    public string ReadAs => IsAnswered ? $"{Question} {Answer}. {By}" : $"{Question} {By}";
    public override string ToString() => ReadAs;
}

/// <summary>A linked to-do: how it belongs to this one, its title and
/// status, and "Added by Claude Code, Yesterday" ("" for a sibling).</summary>
public sealed record LinkRow(string Id, string How, string Title, string Status, string Added = "")
{
    public bool HasAdded => Added.Length > 0;
    public string ReadAs => $"{How}: {Title}, {Status}";
    public override string ToString() => ReadAs;
}

/// <summary>The open to-do. Shows the row's words at once and the rest when
/// it has loaded.</summary>
public sealed class DetailModel(string id) : Observable
{
    public string Id { get; } = id;
    public Item? Item { get; private set; }
    public bool Loaded => Item != null;

    public string Title { get; private set; } = "";
    public string Meta { get; private set; } = "";
    public string Summary { get; private set; } = "";
    public string Notes { get; private set; } = "";
    /// <summary>What waits for an answer: one card for each open question,
    /// or one for a blocked to-do without a question of its own. A question
    /// whose answer is being changed is here too.</summary>
    public ObservableCollection<QuestionCard> Asking { get; } = [];
    /// <summary>Questions that were answered or closed.</summary>
    public ObservableCollection<AskedRow> Asked { get; } = [];
    public ObservableCollection<LinkRow> Links { get; } = [];
    public bool HasAsked => Asked.Count > 0;
    public bool HasLinks => Links.Count > 0;
    public string AskedTitle { get; private set; } = "";
    /// <summary>The first card's words: the one the keyboard goes to.</summary>
    public string AskingTitle => Asking.FirstOrDefault()?.Heading ?? "";
    public string Question => Asking.FirstOrDefault()?.Text ?? "";
    public bool IsAsking => Asking.Count > 0;
    public bool IsAnswered { get; private set; }
    public bool IsDone { get; private set; }
    public string Context { get; private set; } = "";
    /// <summary>"High priority · Tags: a, b"</summary>
    public string Facts { get; private set; } = "";
    /// <summary>"Last changed by Claude Code, 5 min ago"</summary>
    public string Changed { get; private set; } = "";
    /// <summary>How many versions of the notes for the agent came before
    /// this one.</summary>
    public int EarlierVersions => Item is { ContextVersion: > 1 } i ? i.ContextVersion - 1 : 0;
    public bool HasEarlierVersions => EarlierVersions > 0;
    public string EarlierLabel => $"Earlier versions ({EarlierVersions})";
    /// <summary>Why it couldn't be loaded.</summary>
    public string Problem { get; private set; } = "";

    public bool HasSummary => Summary.Length > 0;
    public bool HasNotes => Notes.Length > 0;
    public bool HasQuestion => Question.Length > 0;
    public bool HasContext => Context.Trim().Length > 0;
    public bool HasChanged => Changed.Length > 0;
    public bool HasProblem => Problem.Length > 0;
    public bool IsLoading => !Loaded && !HasProblem;
    public string DoneLabel => IsDone ? "Mark as not done" : "Mark as done";

    bool notesExpanded;
    public bool NotesExpanded { get => notesExpanded; set { if (Set(ref notesExpanded, value)) { Raise(nameof(NotesCut)); Raise(nameof(NotesLabel)); } } }
    public bool NotesLong => Wording.IsLong(Notes);
    public bool NotesCut => NotesLong && !notesExpanded;
    public string NotesLabel => Wording.More(notesExpanded);

    /// <summary>The steps on screen, newest first.</summary>
    public ObservableCollection<StepRow> Steps { get; } = [];
    readonly List<StepRow> allSteps = [];
    Dictionary<string, StepRow> stepRows = [];
    bool stepsExpanded;
    /// <summary>All of them, rather than the newest ones.</summary>
    public bool StepsExpanded { get => stepsExpanded; set { if (Set(ref stepsExpanded, value)) { ShowSteps(); Raise(nameof(StepsLabel)); } } }
    public bool HasMoreSteps => allSteps.Count > Wording.ProgressShown;
    public string StepsLabel => Wording.More(stepsExpanded);

    void ShowSteps() => Lists.Sync(Steps, stepsExpanded ? allSteps : allSteps.Take(Wording.ProgressShown).ToList());

    bool contextOpen;
    public bool ContextOpen { get => contextOpen; set { if (Set(ref contextOpen, value)) { Raise(nameof(ContextLabel)); Raise(nameof(ShownContext)); } } }
    /// <summary>Drawn only once asked for: it can be long.</summary>
    public string ShownContext => contextOpen ? Context : "";
    public string ContextLabel => contextOpen ? "Hide" : "Show";

    // The reply boxes. These are the first card's, for the keyboard and for
    // an answer that comes back from a notification.

    public string Reply { get => Asking.FirstOrDefault()?.Reply ?? ""; set { if (Asking.FirstOrDefault() is { } c) c.Reply = value; } }
    public string ReplyError { get => Asking.FirstOrDefault()?.ReplyError ?? ""; set { if (Asking.FirstOrDefault() is { } c) c.ReplyError = value; } }
    public bool CanSend => Asking.Any(c => c.CanSend);

    readonly Dictionary<string, QuestionCard> cards = [];
    readonly Dictionary<string, AskedRow> askedRows = [];
    /// <summary>Answers that came for a card before the item had loaded.</summary>
    readonly Dictionary<string, (string Text, string Error)> kept = [];
    /// <summary>The answered question whose answer is being changed.</summary>
    public string? Changing { get; set; }

    /// <summary>An answer kept for a question that takes none any more
    /// (withdrawn, or answered elsewhere meanwhile). Once the to-do loaded.</summary>
    public string? TakeLostReply()
    {
        if (Item == null || kept.Count == 0) return null;
        var text = kept.First().Value.Text;
        kept.Clear();
        return text;
    }

    QuestionCard Card(string? questionId, bool change, string heading, string text, string startWith = "")
    {
        var key = (questionId ?? Id) + (change ? "+" : "");
        if (!cards.TryGetValue(key, out var card))
        {
            cards[key] = card = new QuestionCard(Id, questionId, change) { Reply = startWith };
            if (kept.Remove(card.Key, out var k)) (card.Reply, card.ReplyError) = k;
        }
        card.Show(heading, text);
        return card;
    }

    /// <summary>Puts text into a question's reply box (the to-do's own box
    /// without `questionId`), also when the to-do loads only later.</summary>
    public void KeepReply(string? questionId, string text, string error)
    {
        if (Asking.FirstOrDefault(c => c.QuestionId == questionId && !c.IsChange) is { } card) (card.Reply, card.ReplyError) = (text, error);
        else kept[questionId ?? Id] = (text, error);
    }

    /// <summary>The row's words, before the item itself is there.</summary>
    public void Preview(ItemSummary i, string status)
    {
        Title = i.Title;
        Summary = i.Summary ?? "";
        Facts = Wording.Facts(i.Priority, null);
        var group = Wording.GroupOf(status, i.OpenQuestions);
        Meta = string.Join(", ", Wording.StatusName(status, group), i.Project ?? "No project");
        IsDone = group == Group.Done;
        RaiseAll();
    }

    /// <summary>`status` can be ahead of the item's own, right after the
    /// user marked it done.</summary>
    public void Show(Item item, string status, string me, DateTimeOffset now)
    {
        Item = item;
        Problem = "";
        var open = item.OpenQuestions;
        var group = Wording.GroupOf(status, open.Count);
        Title = item.Title;
        Summary = item.Summary ?? "";
        Notes = (item.Notes ?? "").Trim();
        Facts = Wording.Facts(item.Priority, item.Tags);
        Changed = Wording.Did("Last changed", item.UpdatedBy, item.UpdatedAt, me, now);
        Context = item.Context ?? "";
        IsDone = group == Group.Done;
        IsAnswered = group == Group.Ready && Wording.IsAnswered(item);
        Meta = string.Join(", ", IsAnswered ? "Answered" : Wording.StatusName(status, group), Who(item, me), item.Project?.Name ?? "No project");

        var asking = new List<QuestionCard>();
        if (group == Group.NeedsYou)
        {
            foreach (var o in open) asking.Add(Card(o.Id, false, Wording.AskingTitle(o), o.Question.Trim()));
            // Blocked without a question of its own: the agent's last note.
            if (open.Count == 0)
                asking.Add(Card(null, false, Wording.AskingTitle(item), Wording.Question(item.Progress) is { } last ? Wording.QuestionText(last) : ""));
        }
        var earlier = (item.Questions ?? []).Where(x => !x.IsOpen).ToList();
        if (Changing != null && !earlier.Any(x => x.Id == Changing && x.IsAnswered)) Changing = null;
        var asked = new List<AskedRow>();
        foreach (var q in earlier)
        {
            if (q.Id == Changing && group != Group.Done) { asking.Add(Card(q.Id, true, Wording.AskedTitle(q), q.Question.Trim(), q.Answer ?? "")); continue; }
            var by = !q.IsAnswered ? "Closed without an answer" + (q.ClosedAt is { } closed ? ", " + Wording.StepWhen(closed, now) : "")
                : q.AnsweredAt is { } at ? $"{Wording.AnsweredBy(q, me)}, {Wording.StepWhen(at, now)}" : Wording.AnsweredBy(q, me);
            if (!askedRows.TryGetValue(q.Id, out var row)) askedRows[q.Id] = row = new AskedRow(q.Id);
            row.Show(q.Question.Trim(), q.IsAnswered ? (q.Answer ?? "").Trim() : "", by, q.IsAnswered, q.IsAnswered && group != Group.Done);
            asked.Add(row);
        }
        Lists.Sync(Asking, asking);
        // A finished to-do asks nothing, but Undo asks again: what was typed
        // waits for that. Its questions stay closed a moment longer than the
        // to-do. Any other card that left starts empty if it comes back.
        bool MayReturn(QuestionCard c) => group == Group.Done || (!c.IsChange && earlier.Any(q => q.Id == c.QuestionId && !q.IsAnswered));
        foreach (var gone in cards.Where(p => !asking.Contains(p.Value) && !MayReturn(p.Value)).Select(p => p.Key).ToList()) cards.Remove(gone);
        Lists.Sync(Asked, asked);
        AskedTitle = open.Count > 0 ? "Earlier questions" : "Questions";
        Fill(Links, (item.Links ?? []).Select(l => new LinkRow(l.Id, Wording.RelationName(l.Relation), l.Title,
            Wording.StatusName(l.Status, Wording.GroupOf(l.Status, l.OpenQuestions)),
            l is { CreatedBy: { } linkedBy, CreatedAt: { } linkedAt } ? Wording.Did("Added", linkedBy, linkedAt, me, now) : "")).ToList());

        // By key, so that one the user opened stays open when others come.
        var known = stepRows;
        stepRows = [];
        allSteps.Clear();
        foreach (var t in TimelineEntry.Of(item))
        {
            var step = known.GetValueOrDefault(t.Key) ?? new StepRow();
            step.Show(t.IsContext ? Wording.ContextChanged : Wording.StepText(t.Entry, item.Kind), t.IsContext ? "" : Wording.StepNote(t.Entry) ?? "",
                Wording.By(t.Entry.Author, me), Wording.StepWhen(t.Entry.At, now), Wording.Chat(t.Entry.Author), allSteps.Count == 0);
            stepRows[t.Key] = step;
            allSteps.Add(step);
        }
        ShowSteps();
        RaiseAll();
    }

    /// <summary>Unchanged rows stay, so keyboard focus does too.</summary>
    static void Fill<T>(ObservableCollection<T> have, List<T> want) where T : class
    {
        for (var i = 0; i < want.Count; i++)
            if (i >= have.Count) have.Add(want[i]);
            else if (!have[i].Equals(want[i])) have[i] = want[i];
        while (have.Count > want.Count) have.RemoveAt(have.Count - 1);
    }

    static string Who(Item item, string me)
    {
        var who = Wording.ForName(item.For, me);
        if (item.Kind == "handoff") return who == null ? "Handoff" : "Handoff for " + (who == "Me" ? "me" : who);
        return who ?? (item.Progress?.Any(e => e.Author.IsAgent && e.Step != "created") == true ? Wording.NewestAgent(item)! : "Any agent");
    }

    public void Fail(string problem)
    {
        Problem = problem;
        RaiseAll();
    }
}
