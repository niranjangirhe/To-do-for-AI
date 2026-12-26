using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading.Tasks;

namespace TodoForAI.Core;

/// <summary>One version in the list on the left.</summary>
public sealed record VersionRow(int Version, string By)
{
    public string Title => "Version " + Version;
    public string ReadAs => $"{Title}, {By}";
    public override string ToString() => ReadAs;
}

/// <summary>Earlier versions of the notes for the agent, over the window:
/// choose one to read it, or what changed in it.</summary>
public sealed class HistoryModel : Observable
{
    readonly ApiClient client;
    readonly string id;
    readonly Dictionary<int, string> texts = [];
    int showing;

    /// <summary>Newest first; the newest is chosen.</summary>
    public IReadOnlyList<VersionRow> Versions { get; }
    public string Heading => "Notes for the agent";

    public HistoryModel(ApiClient client, string id, IEnumerable<ContextVersion> versions, string me, DateTimeOffset now)
    {
        (this.client, this.id) = (client, id);
        Versions = versions.OrderByDescending(v => v.Version)
            .Select(v => new VersionRow(v.Version, $"{Wording.AuthorName(v.Author, me)}, {Wording.When(v.CreatedAt, now)}")).ToList();
        selected = Versions.FirstOrDefault();
        Loading = Show();
    }

    /// <summary>For tests: the last load.</summary>
    public Task Loading { get; private set; }

    VersionRow? selected;
    /// <summary>The list box sets it.</summary>
    public VersionRow? Selected
    {
        get => selected;
        set { if (value != null && Set(ref selected, value)) { Raise(nameof(CanCompare)); Loading = Show(); } }
    }

    bool changesOnly = true;
    /// <summary>"Show what changed": also the lines that went.</summary>
    public bool ChangesOnly { get => changesOnly; set { if (Set(ref changesOnly, value)) Loading = Show(); } }
    /// <summary>The first version has nothing before it.</summary>
    public bool CanCompare => selected is { Version: > 1 };

    public IReadOnlyList<DiffLine> Lines { get; private set; } = [];
    public string Problem { get; private set; } = "";
    public bool HasProblem => Problem.Length > 0;

    async Task Show()
    {
        if (selected is not { } v) return;
        var mine = ++showing;
        IReadOnlyList<DiffLine> lines = Lines;
        var problem = "";
        try
        {
            var text = await Text(v.Version);
            var old = changesOnly && v.Version > 1 ? await Text(v.Version - 1) : text;
            lines = await Task.Run(() => DiffLine.Between(old, text));
        }
        catch (ApiException e) { problem = FormModel.Sentence(e.Message); }
        catch (Exception e) when (e is OperationCanceledException or ObjectDisposedException) { return; } // another server
        if (mine != showing) return; // another version was chosen meanwhile
        (Lines, Problem) = (lines, problem);
        Raise(nameof(Lines)); Raise(nameof(Problem)); Raise(nameof(HasProblem));
    }

    async Task<string> Text(int version) =>
        texts.TryGetValue(version, out var known) ? known : texts[version] = await client.ContextAt(id, version);
}
