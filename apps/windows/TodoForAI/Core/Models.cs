using System;
using System.Collections.Generic;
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
    bool OnBehalf = false)
{
    public bool IsOpen => Status == "open";
    public bool IsAnswered => Status == "answered";
}

/// <summary>A linked item, as seen from the item it is listed on (core.Link).
/// Relation is "parent", "child", "sibling", "after", "before" or "related".</summary>
public sealed record LinkedItem(string Relation, string Id, string Title, string Kind, string Status, int OpenQuestions = 0);

public sealed record Author(string Type, string Name, string? SessionName = null)
{
    public bool IsAgent => Type == "agent";
}

public sealed record Project(string Id, string Name);

public sealed record ProgressEntry(DateTimeOffset At, Author Author, string Step, string? Note = null);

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
    List<LinkedItem>? Links = null)
{
    /// <summary>The questions that wait for the user, oldest first.</summary>
    public List<ItemQuestion> OpenQuestions => Questions?.FindAll(q => q.IsOpen) ?? [];

    public ItemSummary ToSummary(int steps) =>
        new(Id, Kind, Title, Summary, Project?.Name, Status, Priority, UpdatedAt, steps, OpenQuestions.Count);
}

public sealed record ItemPage(List<ItemSummary>? Items, string? NextCursor);
public sealed record CreateResult(Item Item, List<ItemSummary>? Similar);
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
