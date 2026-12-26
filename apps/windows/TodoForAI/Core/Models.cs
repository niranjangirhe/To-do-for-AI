using System;
using System.Collections.Generic;
using System.Linq;
using System.Text.Json;

namespace TodoForAI.Core;

// The REST API's records (internal/core/types.go). Files in Core use no WPF
// types, so apps/windows/TodoForAI.Tests can run them on any computer.

/// <summary>One row of GET /items: no progress, no `for`.</summary>
public sealed record ItemSummary(
    string Id,
    string Kind,
    string Title,
    string? Summary,
    string? Project,
    string Status,
    string Priority,
    DateTimeOffset UpdatedAt,
    int Steps = 0,
    // Questions waiting for the user. With one, the item needs them.
    int OpenQuestions = 0);

/// <summary>Something an agent asks the user about one item (core.Question).
/// Status is "open", "answered" or "closed": withdrawn, or the item was
/// finished first.</summary>
public sealed record ItemQuestion(
    string Id,
    string ItemId,
    string Question,
    string Status,
    Author AskedBy,
    DateTimeOffset AskedAt,
    string? Answer = null,
    Author? AnsweredBy = null,
    DateTimeOffset? AnsweredAt = null,
    // An agent gave the answer because the user told it to.
    bool OnBehalf = false,
    // When it was closed without an answer.
    DateTimeOffset? ClosedAt = null)
{
    public bool IsOpen => Status == "open";
    public bool IsAnswered => Status == "answered";
}

/// <summary>A linked item, as seen from the item it is listed on (core.Link).
/// Relation is "parent", "child", "sibling", "after", "before" or "related".
/// CreatedBy and CreatedAt say who linked the two, and when; null for a
/// sibling, as nobody links those.</summary>
public sealed record LinkedItem(string Relation, string Id, string Title, string Kind, string Status, int OpenQuestions = 0,
    Author? CreatedBy = null, DateTimeOffset? CreatedAt = null);

public sealed record Author(string Type, string Name, string? SessionName = null)
{
    public bool IsAgent => Type == "agent";
}

public sealed record Project(string Id, string Name);

public sealed record ProgressEntry(DateTimeOffset At, Author Author, string Step, string? Note = null);

/// <summary>Who changed the context, and when. The text of a
/// version is asked for by itself.</summary>
public sealed record ContextVersion(int Version, Author Author, DateTimeOffset CreatedAt);

/// <summary>One line of the activity of all to-dos. Type is "progress" or
/// "context".</summary>
public sealed record ActivityEntry(DateTimeOffset At, Author Author, string ItemId, string ItemTitle, string ItemKind, string Type,
    string? Step = null, string? Note = null, int Version = 0)
{
    /// <summary>How many entries one request brings.</summary>
    public const int Page = 100;

    public string Key => $"{ItemId}|{At.UtcTicks}|{Type}|{Step}|{Version}";

    /// <summary>The newest page, with the older entries that were loaded
    /// before still after it. Without an overlap something could be missing
    /// in between, so then only the new page stays.</summary>
    public static List<ActivityEntry> Merge(List<ActivityEntry> newest, List<ActivityEntry> have)
    {
        if (newest.Count < Page) return newest;
        var at = have.FindIndex(a => a.Key == newest[^1].Key);
        if (at < 0) return newest;
        var known = new HashSet<string>();
        foreach (var a in newest) known.Add(a.Key);
        var all = new List<ActivityEntry>(newest);
        foreach (var a in have.GetRange(at + 1, have.Count - at - 1)) if (known.Add(a.Key)) all.Add(a);
        return all;
    }
}

/// <summary>GET /items/{id}. Context and Progress are null when not asked for.</summary>
public sealed record Item(
    string Id,
    string Kind,
    string Title,
    string? Notes,
    string? Summary,
    string Status,
    string Priority,
    Project? Project,
    List<string>? Tags,
    string? For,
    Author CreatedBy,
    Author UpdatedBy,
    DateTimeOffset CreatedAt,
    DateTimeOffset UpdatedAt,
    int ContextVersion,
    string? Context,
    List<ProgressEntry>? Progress,
    List<ItemQuestion>? Questions = null,
    List<LinkedItem>? Links = null,
    // From a request of its own (ApiClient.GetItemWithHistory).
    List<ContextVersion>? ContextVersions = null)
{
    /// <summary>The questions that wait for the user, oldest first.</summary>
    public List<ItemQuestion> OpenQuestions => Questions?.FindAll(q => q.IsOpen) ?? [];

    public ItemSummary ToSummary(int steps) =>
        new(Id, Kind, Title, Summary, Project?.Name, Status, Priority, UpdatedAt, steps, OpenQuestions.Count);
}

/// <summary>GET /sync: how the online list and its copy on this PC are
/// synced. On is false for a list that is only on this PC.</summary>
public sealed record SyncState(bool On, string State, int Waiting, string? Line, string? Problem, string? ProblemDetail,
    DateTimeOffset? SyncedAt, List<SyncChange>? NeedsYou);

/// <summary>One or more changes that couldn't be made in the online list.</summary>
public sealed record SyncChange(string Id, string Reason, string? ItemId, string? Title, string Message, List<MadeChange> Changes,
    bool CanRestore, bool CanTryAgain)
{
    public bool SameAs(SyncChange o) => (Id, Reason, Title, Message) == (o.Id, o.Reason, o.Title, o.Message) && Changes.SequenceEqual(o.Changes);
}

public sealed record MadeChange(string What, string? Text, Author Author, DateTimeOffset At);

public sealed record ItemPage(List<ItemSummary>? Items, string? NextCursor, SearchInfo? Search = null);
public sealed record CreateResult(Item Item, List<ItemSummary>? Similar);
public sealed record VersionList(List<ContextVersion>? Versions);
public sealed record VersionText(string Context);
public sealed record ActivityList(List<ActivityEntry>? Activity);
public sealed record ProjectList(List<Project>? Projects);
public sealed record Me(Author Author);

/// <summary>The server's limits, so forms can stop too-long text early.</summary>
public static class Limits
{
    public const int Title = 200, Summary = 400, Notes = 4000, For = 40, Tags = 20, Tag = 40, Answer = 4000;
}

public static class Api
{
    public static readonly JsonSerializerOptions Json = new()
    {
        PropertyNamingPolicy = JsonNamingPolicy.SnakeCaseLower,
        PropertyNameCaseInsensitive = true,
    };
}
