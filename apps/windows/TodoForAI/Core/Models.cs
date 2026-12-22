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
    int Steps = 0);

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
    List<ProgressEntry>? Progress)
{
    public ItemSummary ToSummary(int steps) =>
        new(Id, Kind, Title, Summary, Project?.Name, Status, Priority, UpdatedAt, steps);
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
