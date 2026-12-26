using System;
using System.Collections.Generic;
using System.Globalization;
using System.Linq;

namespace TodoForAI.Core;

public enum Group { NeedsYou, Running, Ready, Done }

/// <summary>What the app says about items: groups, names, steps and times.
/// The same rules and words as the Mac app and the web viewer.</summary>
public static class Wording
{
    public static Group GroupOf(string status) => status switch
    {
        "blocked" => Group.NeedsYou,
        "in_progress" or "picked_up" => Group.Running,
        "done" or "cancelled" => Group.Done,
        _ => Group.Ready,
    };

    /// <summary>A to-do with an open question needs the user, whatever its
    /// status: the agent may go on with the rest meanwhile.</summary>
    public static Group GroupOf(string status, int openQuestions)
    {
        var g = GroupOf(status);
        return openQuestions > 0 && g != Group.Done ? Group.NeedsYou : g;
    }

    public static string GroupName(Group g) => g switch
    {
        Group.NeedsYou => "Needs you",
        Group.Running => "Running",
        Group.Ready => "Ready to start",
        _ => "Done",
    };

    /// <summary>"Cancelled" is its own word inside the Done group.</summary>
    public static string StatusName(string status) => status == "cancelled" ? "Cancelled" : GroupName(GroupOf(status));

    /// <summary>The same for a row or an open item: "Needs you" while a
    /// question waits.</summary>
    public static string StatusName(string status, Group group) => status == "cancelled" ? "Cancelled" : GroupName(group);

    public static string Prompt(string id) => "Start the to-do " + id;

    /// <summary>For a first to-do, in any agent and folder: it works in an
    /// empty chat.</summary>
    public const string FirstPrompt = "Add a to-do to my To-do for AI list: plan a weekend trip. Include a short summary and three things to decide.";

    /// <summary>"Claude Code, Codex or Antigravity"</summary>
    public static string AnyOf(IReadOnlyList<string> names) =>
        names.Count < 2 ? names.FirstOrDefault() ?? "" : string.Join(", ", names.Take(names.Count - 1)) + " or " + names[^1];

    /// <summary>Above FirstPrompt; without agents, why it isn't there.
    /// `agents` is from AnyOf.</summary>
    public static string TryItOut(string agents) => agents.Length == 0
        ? "Connect an agent such as Claude Code or Codex. Then it can save to-dos here for you."
        : $"Paste this prompt into a new chat in {agents}. Your first to-do then appears here by itself.";
    public const string TryItOutHint = "If the agent was open before you connected it, restart it first.";

    /// <summary>"1 to-do", "3 to-dos"</summary>
    public static string Count(int n) => n == 1 ? "1 to-do" : $"{n} to-dos";

    public const string DoneNote = "Marked as done by the user.";

    // Names

    static readonly Dictionary<string, string> agentNames = new(StringComparer.OrdinalIgnoreCase)
    {
        ["claude-code"] = "Claude Code",
        ["claude"] = "Claude",
        ["claude-desktop"] = "Claude",
        ["codex"] = "Codex",
        ["antigravity"] = "Antigravity",
        ["antigravity-ide"] = "Antigravity IDE",
        ["gemini"] = "Gemini",
        ["gemini-cli"] = "Gemini CLI",
        ["cursor"] = "Cursor",
        ["github-copilot"] = "GitHub Copilot",
        ["chatgpt"] = "ChatGPT",
        ["copilot"] = "Copilot",
        ["opencode"] = "OpenCode",
        ["windsurf"] = "Windsurf",
    };

    /// <summary>An agent's name as people write it: "claude-code" is Claude
    /// Code. One that isn't known keeps the name it gave itself, as in the
    /// other apps.</summary>
    public static string AgentName(string name)
    {
        name = name.Trim();
        return name.Length == 0 ? "An agent" : agentNames.GetValueOrDefault(name, name);
    }

    /// <summary>Who did something: "You", a person's name, or an agent.</summary>
    public static string AuthorName(Author a, string me) =>
        a.IsAgent ? AgentName(a.Name) : SameName(a.Name, me) ? "You" : a.Name;

    /// <summary>"by Claude Code", "by you"</summary>
    public static string By(Author a, string me)
    {
        var name = AuthorName(a, me);
        return "by " + (name == "You" ? "you" : name);
    }

    /// <summary>"Last changed by Claude Code, 5 min ago"</summary>
    public static string Did(string what, Author by, DateTimeOffset at, string me, DateTimeOffset now) =>
        $"{what} {By(by, me)}, {StepWhen(at, now)}";

    /// <summary>The chat something was done in; "" when it isn't known.</summary>
    public static string Chat(Author a) => string.IsNullOrWhiteSpace(a.SessionName) ? "" : "Chat: " + a.SessionName.Trim();

    /// <summary>Who it is for: "Me", a name, or null for any agent.</summary>
    public static string? ForName(string? who, string me)
    {
        if (string.IsNullOrWhiteSpace(who)) return null;
        if (SameName(who, me)) return "Me";
        return agentNames.TryGetValue(who.Trim(), out var agent) ? agent : who.Trim();
    }

    static bool SameName(string a, string b) => b.Length > 0 && a.Trim().Equals(b.Trim(), StringComparison.OrdinalIgnoreCase);

    // Progress

    static readonly HashSet<string> automatic = ["created", "pulled", "picked up", "status", "converted", "done", "synced"];

    /// <summary>A step the server writes by itself (core.AutomaticSteps); it
    /// says nothing about the work.</summary>
    public static bool IsAutomatic(ProgressEntry e) => automatic.Contains(e.Step);

    public static int WorkSteps(IEnumerable<ProgressEntry>? progress) => progress?.Count(e => !IsAutomatic(e)) ?? 0;

    static bool IsAnswer(ProgressEntry e) => e.Step == "answer" && !e.Author.IsAgent;

    /// <summary>The newest step about the work itself. The server adds a
    /// `status` step after an agent's question, so the very last entry is
    /// often not it.</summary>
    public static ProgressEntry? LastStep(IReadOnlyList<ProgressEntry>? progress) => progress?.LastOrDefault(e => !IsAutomatic(e));

    /// <summary>The entry holding what a blocked item asks. The user's own
    /// answer is never the question: then it is the newest agent's.</summary>
    public static ProgressEntry? Question(IReadOnlyList<ProgressEntry>? progress)
    {
        var last = LastStep(progress);
        return last != null && IsAnswer(last)
            ? progress!.LastOrDefault(e => !IsAutomatic(e) && e.Author.IsAgent)
            : last;
    }

    public static string QuestionText(ProgressEntry e) => string.IsNullOrWhiteSpace(e.Note) ? e.Step : e.Note.Trim();

    // Questions as records of their own (0.6). A blocked item without one
    // still asks through its progress, as above.

    /// <summary>What a row says about the questions that wait: the first
    /// one, and how many there are.</summary>
    public static string QuestionsLine(IReadOnlyList<ItemQuestion> open) =>
        open.Count > 1 ? $"{open.Count} questions: {open[0].Question.Trim()}" : open[0].Question.Trim();

    /// <summary>What an item that needs the user is waiting for, in one
    /// line; null when nothing says.</summary>
    public static string? NeedsLine(Item? item)
    {
        if (item == null) return null;
        var open = item.OpenQuestions;
        if (open.Count > 0) return OneLine(QuestionsLine(open));
        return Question(item.Progress) is { } q ? OneLine(QuestionText(q)) : null;
    }

    /// <summary>Above a question's reply box: "Claude Code is asking".</summary>
    public static string AskingTitle(ItemQuestion q) => AgentName(q.AskedBy.Name) + " is asking";

    /// <summary>Above the box that changes an answer: "Claude Code asked".</summary>
    public static string AskedTitle(ItemQuestion q) => AgentName(q.AskedBy.Name) + " asked";

    /// <summary>Under an answer: "You answered", "Codex answered for you".</summary>
    public static string AnsweredBy(ItemQuestion q, string me)
    {
        if (q.AnsweredBy == null) return "Answered";
        var who = AuthorName(q.AnsweredBy, me);
        return q.OnBehalf ? who + " answered for you" : who + " answered";
    }

    /// <summary>How a linked item belongs to the one it is listed on.</summary>
    public static string RelationName(string relation) => relation switch
    {
        "parent" => "Parent",
        "child" => "Child",
        "sibling" => "Sibling",
        "after" => "Comes after",
        "before" => "Comes before",
        _ => "Related",
    };

    /// <summary>The heading above the reply box.</summary>
    public static string AskingTitle(Item item)
    {
        if (Question(item.Progress) is { } q)
            return q.Author.IsAgent ? AgentName(q.Author.Name) + " is asking" : "This needs you";
        return NewestAgent(item) is { } agent ? agent + " needs you" : "This needs you";
    }

    /// <summary>The agent that worked on it last, else the one that made it.</summary>
    public static string? NewestAgent(Item item)
    {
        var a = item.Progress?.LastOrDefault(e => e.Author.IsAgent)?.Author
                ?? (item.UpdatedBy.IsAgent ? item.UpdatedBy : item.CreatedBy.IsAgent ? item.CreatedBy : null);
        return a == null ? null : AgentName(a.Name);
    }

    /// <summary>True when the newest word on an open item is the user's
    /// answer: no agent has read it yet.</summary>
    public static bool IsAnswered(Item item) =>
        GroupOf(item.Status) == Group.Ready && LastStep(item.Progress) is { } e && IsAnswer(e);

    public const string ContextChanged = "Changed the context";

    /// <summary>One line of the activity of all to-dos: "Started".</summary>
    public static string ActivityText(ActivityEntry a) =>
        a.Type == "context" ? ContextChanged : StepText(new ProgressEntry(a.At, a.Author, a.Step ?? "", a.Note), a.ItemKind);

    /// <summary>A step in plain words.</summary>
    public static string StepText(ProgressEntry e, string kind = "todo") => e.Step switch
    {
        "created" => kind == "handoff" ? "Created this handoff" : "Created this to-do",
        "pulled" => "Started",
        "picked up" => "Picked up",
        "synced" => "Synced",
        "done" => "Marked as done",
        "answer" => "Answered",
        "question" => "Asked a question",
        "question withdrawn" => "Withdrew a question",
        "status" => StatusStep(e.Note),
        "converted" => (e.Note ?? "").TrimEnd().EndsWith("handoff", StringComparison.Ordinal) ? "Turned into a handoff" : "Turned into a to-do",
        _ => e.Step,
    };

    /// <summary>"in_progress → blocked" and the like.</summary>
    static string StatusStep(string? note)
    {
        var to = (note ?? "").Split('→').Last().Trim();
        return to switch
        {
            "open" => "Moved to ready to start",
            "in_progress" => "Started",
            "blocked" => "Asked for you",
            "picked_up" => "Picked up",
            "done" => "Marked as done",
            "cancelled" => "Cancelled",
            _ => "Changed the status",
        };
    }

    /// <summary>Notes on automatic steps are for the record ("open →
    /// blocked"), except what was written when finishing.</summary>
    public static string? StepNote(ProgressEntry e)
    {
        if (string.IsNullOrWhiteSpace(e.Note)) return null;
        if (e.Step == "done") return e.Note.Trim() == DoneNote ? null : e.Note.Trim();
        return IsAutomatic(e) ? null : e.Note.Trim();
    }

    /// <summary>The coloured line under a row. `progress` is null when it
    /// wasn't loaded (only needs-you, running and handoff rows load it).</summary>
    public static string RowStatus(ItemSummary i, string status, IReadOnlyList<ProgressEntry>? progress, bool answered,
        IReadOnlyList<ItemQuestion>? questions = null)
    {
        // The loaded item knows its questions; the row only how many.
        var open = questions?.Where(q => q.IsOpen).ToList();
        switch (GroupOf(status, open?.Count ?? i.OpenQuestions))
        {
            case Group.Done:
                return StatusName(status);
            case Group.Ready:
                if (answered) return "Answered";
                return i.Steps > 0 ? "Started earlier" : "Not started";
            case Group.Running:
                return LastStep(progress) is { } r ? OneLine(StepText(r)) : status == "picked_up" ? "Picked up" : "Started";
            default:
                if (open is { Count: > 0 }) return OneLine(QuestionsLine(open));
                return Question(progress) is { } q ? OneLine(QuestionText(q)) : "Needs you";
        }
    }

    public static string OneLine(string s) => string.Join(' ', s.Split((char[]?)null, StringSplitOptions.RemoveEmptyEntries));

    public static string PriorityName(string p) => p switch { "low" => "Low", "high" => "High", _ => "Normal" };

    /// <summary>Beside the ID: "High priority · Tags: a, b".</summary>
    public static string Facts(string priority, IReadOnlyCollection<string>? tags) =>
        PriorityName(priority) + " priority" + (tags is { Count: > 0 } ? " · Tags: " + string.Join(", ", tags) : "");

    // Long text. The same limits as on the Mac (TodoCore/Wording.swift).

    /// <summary>Progress shows this many entries until asked for more.</summary>
    public const int ProgressShown = 10;

    /// <summary>Too long to show in full unasked: it is cut to five lines.</summary>
    public static bool IsLong(string s) => s.EnumerateRunes().Count() > 400 || s.Count(c => c == '\n') > 6;

    public static string More(bool expanded) => expanded ? "Show less" : "Show more";

    // Times

    public static string When(DateTimeOffset at, DateTimeOffset now)
    {
        var ago = now - at;
        if (ago < TimeSpan.FromSeconds(60)) return "Just now";
        if (ago < TimeSpan.FromMinutes(60)) return $"{(int)ago.TotalMinutes} min ago";
        var days = (now.LocalDateTime.Date - at.LocalDateTime.Date).Days;
        if (days == 0 || ago < TimeSpan.FromHours(6)) return $"{(int)ago.TotalHours} h ago";
        return Day(at, now, days);
    }

    /// <summary>In the progress list: a clock time for earlier the same day.</summary>
    public static string StepWhen(DateTimeOffset at, DateTimeOffset now)
    {
        var ago = now - at;
        if (ago < TimeSpan.FromSeconds(60)) return "Just now";
        if (ago < TimeSpan.FromMinutes(60)) return $"{(int)ago.TotalMinutes} min ago";
        var days = (now.LocalDateTime.Date - at.LocalDateTime.Date).Days;
        return days == 0 ? Clock(at) : Day(at, now, days);
    }

    public static string Clock(DateTimeOffset at) => at.LocalDateTime.ToString("t", CultureInfo.CurrentCulture);

    static string Day(DateTimeOffset at, DateTimeOffset now, int days)
    {
        if (days <= 1) return "Yesterday";
        if (days < 7) return $"{days} days ago";
        var d = at.LocalDateTime;
        return d.ToString(d.Year == now.LocalDateTime.Year ? "d MMM" : "d MMM yyyy", CultureInfo.CurrentCulture);
    }
}
