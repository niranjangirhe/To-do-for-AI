using System;
using System.Collections.Generic;
using System.Globalization;
using System.IO;
using System.Net;
using System.Net.Http;
using System.Net.Http.Headers;
using System.Text;
using System.Text.Json;
using System.Threading;
using System.Threading.Tasks;

namespace TodoForAI.Core;

public enum ApiFailure
{
    /// <summary>No answer: the server is stopped, or the network is down.</summary>
    Unreachable,
    /// <summary>The token was refused.</summary>
    SignIn,
    NotFound,
    /// <summary>The server said what is wrong with a field.</summary>
    Invalid,
    /// <summary>Anything else the server answered (database down, a bug).</summary>
    Server,
}

public sealed class ApiException(ApiFailure kind, string message, string? field = null, Exception? inner = null)
    : Exception(message, inner)
{
    public ApiFailure Kind { get; } = kind;
    public string? Field { get; } = field;
}

/// <summary>
/// The server's REST API (/api/v1). Changes are recorded as made by the
/// person: without an X-Todo-Author header the server uses its user_name.
/// </summary>
public sealed class ApiClient : IDisposable
{
    readonly HttpClient http;
    readonly HttpClient stream;
    string root;

    public Endpoint Endpoint { get; }

    public ApiClient(Endpoint endpoint)
    {
        Endpoint = endpoint;
        root = endpoint.BaseUrl.TrimEnd('/');
        http = Make(endpoint, TimeSpan.FromSeconds(20));
        stream = Make(endpoint, Timeout.InfiniteTimeSpan);
    }

    static HttpClient Make(Endpoint e, TimeSpan timeout)
    {
        var handler = new SocketsHttpHandler
        {
            // Redirects are followed by Send, which keeps the token on this
            // server only.
            AllowAutoRedirect = false,
            ConnectTimeout = TimeSpan.FromSeconds(8),
            PooledConnectionLifetime = TimeSpan.FromMinutes(5), // notice DNS changes
            UseProxy = false,
        };
        var c = new HttpClient(handler) { Timeout = timeout };
        // A token pasted with a line break or an accent isn't valid in a
        // header; without it the server answers 401, which says the same.
        if (e.Token.Length > 0)
            c.DefaultRequestHeaders.TryAddWithoutValidation("Authorization", "Bearer " + OnlyAscii(e.Token));
        return c;
    }

    static string OnlyAscii(string s)
    {
        var b = new StringBuilder(s.Length);
        foreach (var c in s) if (c is > ' ' and < (char)127) b.Append(c);
        return b.ToString();
    }

    // Items

    public Task<ItemPage> List(string query, CancellationToken stop = default) => Get<ItemPage>("/items?" + query, stop);

    /// <summary>Every page of a list. The cursor is an offset, so a change
    /// between pages can repeat a row; the first one wins.</summary>
    public async Task<List<ItemSummary>> ListAll(string query, CancellationToken stop = default) => (await Pages(query, stop)).Items;

    /// <summary>What a search found, best match first, and how much there is
    /// of each kind.</summary>
    public Task<(List<ItemSummary> Items, SearchInfo? Info)> Search(string text, SearchChoices choices, CancellationToken stop = default) =>
        Pages("q=" + Uri.EscapeDataString(text) + "&" + choices.Query, stop);

    async Task<(List<ItemSummary> Items, SearchInfo? Info)> Pages(string query, CancellationToken stop)
    {
        SearchInfo? info = null;
        var all = new List<ItemSummary>();
        var seen = new HashSet<string>();
        string? cursor = null;
        do
        {
            var page = await List(query + "&limit=100" + (cursor == null ? "" : "&cursor=" + Uri.EscapeDataString(cursor)), stop);
            foreach (var i in page.Items ?? [])
                if (seen.Add(i.Id)) all.Add(i);
            info ??= page.Search;
            if (page.NextCursor == cursor) break;
            cursor = page.NextCursor;
        } while (!string.IsNullOrEmpty(cursor));
        return (all, info);
    }

    public Task<Item> GetItem(string id, CancellationToken stop = default) => Get<Item>(Path(id), stop);

    /// <summary>The item with everything its page shows. `known` are the
    /// versions of the context loaded before: they never change,
    /// so they are only fetched again when there is a newer one. The first
    /// time both are fetched at once, so that opening a to-do takes no
    /// longer.</summary>
    public async Task<Item> GetItemWithHistory(string id, List<ContextVersion>? known = null, CancellationToken stop = default)
    {
        var get = GetItem(id, stop);
        var first = known == null ? ContextVersions(id, stop) : Task.FromResult(known);
        await Task.WhenAll(get, first); // throws what went wrong with the item first
        var item = await get;
        known = await first;
        if (item.ContextVersion == 0) known = [];
        else if (!known.Exists(v => v.Version >= item.ContextVersion)) known = await ContextVersions(id, stop);
        return item with { ContextVersions = known };
    }

    /// <summary>Every version of the context, oldest first.</summary>
    public async Task<List<ContextVersion>> ContextVersions(string id, CancellationToken stop = default) =>
        (await Get<VersionList>(Path(id) + "/context/versions", stop)).Versions ?? [];

    /// <summary>The text of one version.</summary>
    public async Task<string> ContextAt(string id, int version, CancellationToken stop = default) =>
        (await Get<VersionText>(Path(id) + "/context/versions/" + version, stop)).Context;

    /// <summary>What happened to all to-dos, newest first. With `before`,
    /// also entries of that very moment again: some may not have fitted on
    /// the page before.</summary>
    public async Task<List<ActivityEntry>> Activity(DateTimeOffset? before = null, CancellationToken stop = default)
    {
        var query = "/activity?limit=" + ActivityEntry.Page;
        if (before is { } b)
            query += "&before=" + Uri.EscapeDataString(b.ToUniversalTime().AddMilliseconds(1).ToString("yyyy-MM-dd'T'HH:mm:ss.fff'Z'", CultureInfo.InvariantCulture));
        return (await Get<ActivityList>(query, stop)).Activity ?? [];
    }

    public Task<Item> GetProgress(string id, CancellationToken stop = default) => Get<Item>(Path(id) + "?include=progress", stop);

    /// <summary>`fields` holds only what is set; the server refuses unknown
    /// names.</summary>
    public async Task<Item> Create(IReadOnlyDictionary<string, object?> fields) =>
        (await Send<CreateResult>(HttpMethod.Post, "/items", fields)).Item;

    public Task<Item> Update(string id, IReadOnlyDictionary<string, object?> fields) => Send<Item>(HttpMethod.Patch, Path(id), fields);

    public Task<Item> SetStatus(string id, string status) => Update(id, new Dictionary<string, object?> { ["status"] = status });

    public Task<Item> Complete(string id, string note) =>
        Send<Item>(HttpMethod.Post, Path(id) + "/complete", new Dictionary<string, object?> { ["note"] = note });

    public Task<Item> AddProgress(string id, string step, string note) =>
        Send<Item>(HttpMethod.Post, Path(id) + "/progress", new Dictionary<string, object?> { ["step"] = step, ["note"] = note });

    /// <summary>Answers one question, or changes its answer.</summary>
    public Task<ItemQuestion> AnswerQuestion(string questionId, string answer) =>
        Send<ItemQuestion>(HttpMethod.Post, "/questions/" + Uri.EscapeDataString(questionId) + "/answer",
            new Dictionary<string, object?> { ["answer"] = answer });

    public Task<Item> ReplaceContext(string id, string context) =>
        Send<Item>(HttpMethod.Put, Path(id) + "/context", new Dictionary<string, object?> { ["context"] = context, ["mode"] = "replace" });

    public Task Delete(string id) => Request(HttpMethod.Delete, Path(id), null, default);

    // Syncing an online list with its copy on this PC

    /// <summary>Null from a server that doesn't know it yet.</summary>
    public async Task<SyncState?> Sync(CancellationToken stop = default)
    {
        try { return await Get<SyncState>("/sync", stop); }
        catch (ApiException e) when (e.Kind == ApiFailure.NotFound) { return null; }
    }

    public Task SyncNow() => Request(HttpMethod.Post, "/sync", null, default);
    public Task DownloadAgain() => Request(HttpMethod.Post, "/sync/download", null, default);
    public Task RestoreChange(string id) => ForChange(id, "restore");
    public Task RetryChange(string id) => ForChange(id, "retry");
    public Task DiscardChange(string id) => ForChange(id, "discard");
    Task ForChange(string id, string act) => Request(HttpMethod.Post, "/sync/changes/" + Uri.EscapeDataString(id) + "/" + act, null, default);

    // The rest

    public async Task<List<Project>> Projects(CancellationToken stop = default) => (await Get<ProjectList>("/projects", stop)).Projects ?? [];

    public async Task<string> MyName(CancellationToken stop = default) => (await Get<Me>("/me", stop)).Author.Name;

    /// <summary>
    /// GET /events until it ends or `stop`: calls opened once connected and
    /// changed for each change, or synced if only the state of syncing
    /// changed. The server sends a comment every 25 seconds,
    /// so a minute of silence means the connection is dead (the computer
    /// slept, the network changed).
    /// </summary>
    public async Task Listen(Func<Task> opened, Action changed, Action synced, CancellationToken stop)
    {
        using var req = new HttpRequestMessage(HttpMethod.Get, root + "/api/v1/events");
        req.Headers.Accept.Add(new MediaTypeWithQualityHeaderValue("text/event-stream"));
        using var connect = CancellationTokenSource.CreateLinkedTokenSource(stop);
        connect.CancelAfter(TimeSpan.FromSeconds(20));
        using var res = await stream.SendAsync(req, HttpCompletionOption.ResponseHeadersRead, connect.Token);
        if (!res.IsSuccessStatusCode) throw await Failure(res, connect.Token);
        using var reader = new StreamReader(await res.Content.ReadAsStreamAsync(stop), Encoding.UTF8);
        await opened();
        var parser = new SseParser();
        while (true)
        {
            using var quiet = CancellationTokenSource.CreateLinkedTokenSource(stop);
            quiet.CancelAfter(TimeSpan.FromSeconds(60));
            var line = await reader.ReadLineAsync(quiet.Token);
            if (line == null) return;
            if (parser.Line(line) is { Name: "change" } e) (IsSync(e.Data) ? synced : changed)();
        }
    }

    static bool IsSync(string data)
    {
        try
        {
            using var doc = JsonDocument.Parse(data);
            return doc.RootElement.ValueKind == JsonValueKind.Object && doc.RootElement.TryGetProperty("type", out var t)
                && t.ValueKind == JsonValueKind.String && t.GetString() == "sync.changed";
        }
        catch (JsonException) { return false; }
    }

    // Requests

    static string Path(string id) => "/items/" + Uri.EscapeDataString(id);

    Task<T> Get<T>(string path, CancellationToken stop) where T : class => Send<T>(HttpMethod.Get, path, null, stop);

    async Task<T> Send<T>(HttpMethod method, string path, object? body, CancellationToken stop = default) where T : class
    {
        var text = await Request(method, path, body, stop);
        try
        {
            return JsonSerializer.Deserialize<T>(text, Api.Json) ?? throw new JsonException("empty");
        }
        catch (JsonException e)
        {
            throw new ApiException(ApiFailure.Server, $"{root} doesn't look like a To-do for AI server.", inner: e);
        }
    }

    async Task<string> Request(HttpMethod method, string path, object? body, CancellationToken stop)
    {
        for (var redirected = false; ; redirected = true)
        {
            using var req = new HttpRequestMessage(method, root + "/api/v1" + path);
            if (body != null) req.Content = new StringContent(JsonSerializer.Serialize(body), Encoding.UTF8, "application/json");
            HttpResponseMessage res;
            try
            {
                res = await http.SendAsync(req, stop);
            }
            catch (HttpRequestException e)
            {
                throw new ApiException(ApiFailure.Unreachable, $"Can't reach {root}.", inner: e);
            }
            catch (OperationCanceledException e) when (!stop.IsCancellationRequested)
            {
                throw new ApiException(ApiFailure.Unreachable, $"{root} didn't answer in time.", inner: e);
            }
            using (res)
            {
                if (!redirected && FollowRedirect(res, path)) continue;
                if (!res.IsSuccessStatusCode) throw await Failure(res, stop);
                try { return await res.Content.ReadAsStringAsync(stop); }
                catch (HttpRequestException e) { throw new ApiException(ApiFailure.Unreachable, $"Lost the connection to {root}.", inner: e); }
            }
        }
    }

    /// <summary>A server behind a proxy that sends http to https: use the new
    /// address from now on, if it is the same host.</summary>
    bool FollowRedirect(HttpResponseMessage res, string path)
    {
        if ((int)res.StatusCode is not (301 or 302 or 307 or 308) || res.Headers.Location is not { } to) return false;
        var from = new Uri(root + "/api/v1" + path);
        to = new Uri(from, to);
        if (to.Scheme != "https" || !to.Host.Equals(from.Host, StringComparison.OrdinalIgnoreCase)) return false;
        var suffix = "/api/v1" + path;
        var text = to.AbsoluteUri;
        if (!text.EndsWith(suffix, StringComparison.Ordinal)) return false;
        root = text[..^suffix.Length];
        return true;
    }

    async Task<ApiException> Failure(HttpResponseMessage res, CancellationToken stop)
    {
        string? message = null, field = null;
        try
        {
            using var doc = JsonDocument.Parse(await res.Content.ReadAsStringAsync(stop));
            if (doc.RootElement.ValueKind == JsonValueKind.Object && doc.RootElement.TryGetProperty("error", out var err)
                && err.ValueKind == JsonValueKind.Object)
            {
                if (err.TryGetProperty("message", out var m) && m.ValueKind == JsonValueKind.String) message = m.GetString();
                if (err.TryGetProperty("field", out var f) && f.ValueKind == JsonValueKind.String) field = f.GetString();
            }
        }
        catch (Exception e) when (e is JsonException or HttpRequestException or IOException)
        {
            // Not our server's JSON (a proxy's page): the status code is enough.
        }
        return res.StatusCode switch
        {
            HttpStatusCode.Unauthorized or HttpStatusCode.Forbidden =>
                new ApiException(ApiFailure.SignIn, "The server didn't accept the access token."),
            HttpStatusCode.NotFound => new ApiException(ApiFailure.NotFound, message ?? "Not found."),
            HttpStatusCode.BadRequest => new ApiException(ApiFailure.Invalid, message ?? "The server refused this.", field),
            _ => new ApiException(ApiFailure.Server, message ?? $"The server answered with an error ({(int)res.StatusCode})."),
        };
    }

    public void Dispose()
    {
        http.Dispose();
        stream.Dispose();
    }
}

public sealed record SseEvent(string Name, string Data);

/// <summary>Server-Sent Events, one line at a time.</summary>
public sealed class SseParser
{
    string name = "";
    readonly StringBuilder data = new();
    bool any;

    /// <summary>Returns an event when this line (an empty one) ends it.</summary>
    public SseEvent? Line(string line)
    {
        if (line.Length == 0)
        {
            var e = any ? new SseEvent(name.Length == 0 ? "message" : name, data.ToString()) : null;
            name = "";
            data.Clear();
            any = false;
            return e;
        }
        if (line[0] == ':') return null;
        var colon = line.IndexOf(':');
        var field = colon < 0 ? line : line[..colon];
        var value = colon < 0 ? "" : line[(colon + 1)..];
        if (value.StartsWith(' ')) value = value[1..];
        if (field == "event") name = value;
        else if (field == "data")
        {
            if (any) data.Append('\n');
            data.Append(value);
            any = true;
        }
        return null;
    }
}
