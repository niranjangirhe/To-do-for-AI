using System;
using System.Collections.Generic;
using System.Collections.ObjectModel;
using System.Linq;

namespace TodoForAI.Core;

public sealed class StepRow : Observable
{
    public string What { get; private set; } = "";
    public string Note { get; private set; } = "";
    public string By { get; private set; } = "";
    public bool IsNewest { get; private set; }
    public bool HasNote => Note.Length > 0;
    public string ReadAs => HasNote ? $"{What}. {Note}. {By}" : $"{What}. {By}";

    public void Show(string what, string note, string by, bool newest)
    {
        if ((what, note, by, newest) == (What, Note, By, IsNewest)) return;
        (What, Note, By, IsNewest) = (what, note, by, newest);
        RaiseAll();
    }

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
    public string AskingTitle { get; private set; } = "";
    public string Question { get; private set; } = "";
    public bool IsAsking { get; private set; }
    public bool IsAnswered { get; private set; }
    public bool IsDone { get; private set; }
    public string Context { get; private set; } = "";
    public string Priority { get; private set; } = "";
    public string Tags { get; private set; } = "";
    /// <summary>Why it couldn't be loaded.</summary>
    public string Problem { get; private set; } = "";

    public bool HasSummary => Summary.Length > 0;
    public bool HasNotes => Notes.Length > 0;
    public bool HasQuestion => Question.Length > 0;
    public bool HasContext => Context.Trim().Length > 0;
    public bool HasTags => Tags.Length > 0;
    public bool HasProblem => Problem.Length > 0;
    public bool IsLoading => !Loaded && !HasProblem;
    public string DoneLabel => IsDone ? "Mark as not done" : "Mark as done";

    public ObservableCollection<StepRow> Steps { get; } = [];

    bool contextOpen;
    public bool ContextOpen { get => contextOpen; set { if (Set(ref contextOpen, value)) { Raise(nameof(ContextLabel)); Raise(nameof(ShownContext)); } } }
    /// <summary>Drawn only once asked for: it can be long.</summary>
    public string ShownContext => contextOpen ? Context : "";
    public string ContextLabel => contextOpen ? "Hide" : "Show";

    // The reply box

    string reply = "", replyError = "";
    bool sending;
    public string Reply { get => reply; set { if (Set(ref reply, value)) { ReplyError = ""; Raise(nameof(CanSend)); } } }
    public string ReplyError { get => replyError; set { if (Set(ref replyError, value)) Raise(nameof(HasReplyError)); } }
    public bool HasReplyError => replyError.Length > 0;
    public bool Sending { get => sending; set { if (Set(ref sending, value)) Raise(nameof(CanSend)); } }
    public bool CanSend => !sending && reply.Trim().Length > 0;

    /// <summary>The row's words, before the item itself is there.</summary>
    public void Preview(ItemSummary i, string status)
    {
        Title = i.Title;
        Summary = i.Summary ?? "";
        Priority = Wording.PriorityName(i.Priority);
        Meta = string.Join(", ", Wording.StatusName(status), i.Project ?? "No project");
        IsDone = Wording.GroupOf(status) == Group.Done;
        RaiseAll();
    }

    /// <summary>`status` can be ahead of the item's own, right after the
    /// user marked it done.</summary>
    public void Show(Item item, string status, string me, DateTimeOffset now)
    {
        Item = item;
        Problem = "";
        var group = Wording.GroupOf(status);
        Title = item.Title;
        Summary = item.Summary ?? "";
        Notes = (item.Notes ?? "").Trim();
        Priority = Wording.PriorityName(item.Priority);
        Tags = string.Join(", ", item.Tags ?? []);
        Context = item.Context ?? "";
        IsDone = group == Group.Done;
        IsAsking = group == Group.NeedsYou;
        AskingTitle = Wording.AskingTitle(item);
        Question = IsAsking && Wording.Question(item.Progress) is { } q ? Wording.QuestionText(q) : "";
        IsAnswered = group == Group.Ready && Wording.IsAnswered(item);
        Meta = string.Join(", ", IsAnswered ? "Answered" : Wording.StatusName(status), Who(item, me), item.Project?.Name ?? "No project");

        var steps = (item.Progress ?? []).AsEnumerable().Reverse().ToList();
        while (Steps.Count > steps.Count) Steps.RemoveAt(Steps.Count - 1);
        while (Steps.Count < steps.Count) Steps.Add(new StepRow());
        for (var i = 0; i < steps.Count; i++)
            Steps[i].Show(Wording.StepText(steps[i]), Wording.StepNote(steps[i]) ?? "",
                $"{Wording.AuthorName(steps[i].Author, me)}, {Wording.StepWhen(steps[i].At, now)}", i == 0);
        RaiseAll();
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
