using System;
using System.Collections.Generic;
using System.Linq;

namespace TodoForAI.Core;

/// <summary>What the server says about a search, beside the to-dos
/// (core.SearchInfo). Match is what the list holds, which isn't always what
/// was asked for: for an ID, "best" is the to-do itself. Counts are for
/// "best", "context" and "all" with words, and "id", "linked" and "mentions"
/// with an ID.</summary>
public sealed record SearchInfo(string? Id, string Match, Dictionary<string, int>? Counts)
{
    /// <summary>An ID was searched for, not words.</summary>
    public bool IsId => !string.IsNullOrEmpty(Id);

    public int Count(string match) => Counts?.GetValueOrDefault(match) ?? 0;

    /// <summary>The badges to choose from: those with to-dos, and the chosen
    /// one.</summary>
    public IEnumerable<string> Offered =>
        (IsId ? new[] { "id", "linked", "mentions" } : ["best", "context", "all"]).Where(m => m == Match || Count(m) > 0);

    /// <summary>Below the results: what else there is, and the badge that
    /// shows it.</summary>
    public (string Text, string Match)? More
    {
        get
        {
            if (!IsId) return Match == "best" && Count("context") is > 0 and var c ? ($"{c} more in the context", "context") : null;
            if (Match != "id" || Count("mentions") is not (> 0 and var n)) return null;
            return ($"Mentioned in {n} {(Count("id") > 0 ? "other " : "")}{(n == 1 ? "to-do" : "to-dos")}", "mentions");
        }
    }

    public static string Title(string match) => match switch
    {
        "best" => "Best matches",
        "context" => "Context",
        "all" => "All",
        "id" => "This to-do",
        "linked" => "Linked",
        _ => "Mentions",
    };

    public static string Help(string match) => match switch
    {
        "best" => "Every word is in the title, summary or notes",
        "context" => "Some of the words are only in the context",
        "all" => "Best matches first, then those found in the context",
        "id" => "The to-do with this ID",
        "linked" => "To-dos linked to it",
        _ => "To-dos with this ID in their text",
    };
}

/// <summary>The badges under the search field. The default is right for most
/// searches. Project is a project's ID, "none" for to-dos without one, or
/// null for all.</summary>
public sealed record SearchChoices(string Match = "best", bool Phrase = false, bool NotDone = false, string? Project = null)
{
    public const string NoProject = "none";

    /// <summary>Something is left out that the search would find.</summary>
    public bool IsNarrowed => Phrase || NotDone || Project != null;

    /// <summary>With everything found again, but the same badge.</summary>
    public SearchChoices Widen() => new(Match);

    public string Query => "match=" + Match + (Phrase ? "&phrase=true" : "") + (NotDone ? "" : "&include_done=true")
        + (Project == null ? "" : "&project_id=" + Uri.EscapeDataString(Project));
}

/// <summary>One badge. A screen reader gets its name, number and whether it
/// is on.</summary>
public sealed class SearchBadge(string key) : Observable
{
    public string Key { get; } = key;
    public string Label { get; private set; } = "";
    public string ReadAs { get; private set; } = "";
    public string Help { get; private set; } = "";
    public bool IsOn { get; private set; }
    /// <summary>Opens the menu with the projects.</summary>
    public bool IsMenu => Key == "project";

    public void Show(string label, string readAs, string help, bool isOn)
    {
        if ((label, readAs, help, isOn) == (Label, ReadAs, Help, IsOn)) return;
        (Label, ReadAs, Help, IsOn) = (label, readAs, help, isOn);
        RaiseAll();
    }

    public override string ToString() => ReadAs;
}
