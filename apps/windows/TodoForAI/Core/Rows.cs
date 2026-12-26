using System;
using System.Collections.Generic;

namespace TodoForAI.Core;

/// <summary>The icons, drawn by Glyph from the paths in IconPaths.</summary>
public enum Icon
{
    None, Overview, Ask, Running, Ready, Done, Folder, Settings, Search, Plus, Copy, Check, Edit, More,
    Menu, Back, Close, Minimize, Maximize, Restore, Down, Info, Alert, Offline, Trash, Browser, Clock,
}

/// <summary>Activity is what happened to all to-dos, not a list of them.</summary>
public enum NavKind { View, Activity, Project, NoProject, Separator }

/// <summary>An entry in the navigation pane.</summary>
public sealed class NavEntry : Observable
{
    public NavKind Kind { get; init; }
    public Group? Group { get; init; }
    public string? ProjectId { get; init; }
    public Icon Icon { get; init; }
    /// <summary>A project rather than a status: the filter then offers
    /// statuses.</summary>
    public bool IsProject => Kind is NavKind.Project or NavKind.NoProject;
    public bool IsSeparator => Kind == NavKind.Separator;
    /// <summary>For the icon's colour: "NeedsYou", "Running", … or "".</summary>
    public string Tone => Group?.ToString() ?? "";

    public string Label { get; private set; } = "";
    public string Count { get; private set; } = "";
    public string ReadAs => Count.Length > 0 ? $"{Label}, {Count}" : Label;

    public NavEntry() { }
    public NavEntry(string label) => Label = label;

    public void Show(string label, int count)
    {
        var c = count > 0 ? count.ToString() : "";
        if (label == Label && c == Count) return;
        (Label, Count) = (label, c);
        RaiseAll();
    }

    /// <summary>What a screen reader and type-to-select use.</summary>
    public override string ToString() => ReadAs;
}

/// <summary>One line of the menu above the list.</summary>
public sealed record FilterChoice(string Label, bool Chosen, Action Choose);

/// <summary>One line of the list: a group's heading, or a to-do.</summary>
public abstract class ListEntry : Observable
{
    public abstract bool IsHeader { get; }
    /// <summary>The to-do that choosing the line opens; null for a line
    /// that can't be chosen.</summary>
    public virtual string? Opens => null;
    public bool IsMore => this is MoreRow;
    /// <summary>What a screen reader says for the line.</summary>
    public abstract string ReadAs { get; }
}

public sealed class HeaderRow(string label) : ListEntry
{
    public string Label { get; } = label;
    public override bool IsHeader => true;
    public override string ReadAs => Label;
    public override string ToString() => Label;
}

/// <summary>After what a search found: what else there is, with a button to
/// show it.</summary>
public sealed class MoreRow : ListEntry
{
    public string Text { get; private set; } = "";
    /// <summary>The badge it stands for.</summary>
    public string Match { get; private set; } = "";
    public override bool IsHeader => false;
    public string ButtonLabel => "Show: " + Text;
    public override string ReadAs => Text;

    public void Show(string text, string match)
    {
        if ((text, match) == (Text, Match)) return;
        (Text, Match) = (text, match);
        RaiseAll();
    }

    public override string ToString() => Text;
}

public sealed class ItemRow(string id) : ListEntry
{
    public override bool IsHeader => false;
    public string Id { get; } = id;
    public override string? Opens => Id;
    public string Title { get; private set; } = "";
    public string Summary { get; private set; } = "";
    public string Status { get; private set; } = "";
    public string When { get; private set; } = "";
    public string Handoff { get; private set; } = "";
    public Group Group { get; private set; }
    /// <summary>For the status line's colour: the group's name.</summary>
    public string Tone => Group.ToString();
    public Icon Icon => GroupIcon(Group);
    public bool IsDone => Group == Group.Done;
    public bool HasSummary => Summary.Length > 0;
    public bool IsHandoff => Handoff.Length > 0;
    public string CheckLabel => (IsDone ? "Mark as not done: " : "Mark as done: ") + Title;
    public override string ReadAs => string.Join(", ", Parts());

    IEnumerable<string> Parts()
    {
        yield return Title;
        yield return Wording.GroupName(Group);
        if (Status != Wording.GroupName(Group)) yield return Status;
        if (IsHandoff) yield return Handoff;
        yield return When;
        yield return Id;
    }

    public static Icon GroupIcon(Group g) => g switch
    {
        Group.NeedsYou => Icon.Ask,
        Group.Running => Icon.Running,
        Group.Done => Icon.Done,
        _ => Icon.Ready,
    };

    public void Show(string title, string summary, Group group, string status, string when, string handoff)
    {
        if ((title, summary, group, status, when, handoff) == (Title, Summary, Group, Status, When, Handoff)) return;
        (Title, Summary, Group, Status, When, Handoff) = (title, summary, group, status, when, handoff);
        RaiseAll();
    }

    public override string ToString() => Title;
}

/// <summary>One line of the Activity view: the to-do, what happened, by whom
/// and when.</summary>
public sealed class ActivityRow(string itemId) : ListEntry
{
    public override bool IsHeader => false;
    public string ItemId { get; } = itemId;
    public override string? Opens => ItemId;
    public string Title { get; private set; } = "";
    /// <summary>"Started by Claude Code"</summary>
    public string What { get; private set; } = "";
    public string Chat { get; private set; } = "";
    public string When { get; private set; } = "";
    public bool HasChat => Chat.Length > 0;
    public override string ReadAs => $"{Title}, {What}, {When}" + (HasChat ? ", " + Chat : "");

    public void Show(string title, string what, string chat, string when)
    {
        if ((title, what, chat, when) == (Title, What, Chat, When)) return;
        (Title, What, Chat, When) = (title, what, chat, when);
        RaiseAll();
    }

    public override string ToString() => Title;
}
