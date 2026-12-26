using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading;
using System.Threading.Tasks;

namespace TodoForAI.Core;

public enum StoreState { Loading, Ready, Unreachable, SignInFailed, Failed }

/// <summary>
/// The list as the server has it, kept current by its change events. Rows,
/// the open to-do, the tray and notifications all read from here.
///
/// Everything runs on the thread that created it (the UI thread): awaits come
/// back there, so there are no locks. Marking done shows at once and is taken
/// back if the server refuses.
/// </summary>
public sealed class TodoStore
{
    public event Action? Changed;

    public StoreState State { get; private set; } = StoreState.Loading;
    /// <summary>What went wrong, when State isn't Loading or Ready.</summary>
    public string? Problem { get; private set; }
    /// <summary>When the copy in memory was loaded; null before the first load.</summary>
    public DateTimeOffset? LoadedAt { get; private set; }
    public string Me { get; private set; } = "";
    public IReadOnlyList<Project> Projects { get; private set; } = [];
    /// <summary>How the online list and its copy on this PC are synced; null
    /// before that is known.</summary>
    public SyncState? Sync { get; private set; }
    public Endpoint? Endpoint => client?.Endpoint;
    public ApiClient? Client => client;

    /// <summary>A server is connected and its list is loaded.</summary>
    public bool CanChange => State == StoreState.Ready && client != null;

    /// <summary>Load finished items too (the Done view).</summary>
    public bool WantDone { get; private set; }
    public bool DoneLoaded { get; private set; }

    /// <summary>Set by ConnectTo: goes up by one for each server, so an
    /// answer from the one before is ignored.</summary>
    public int Generation { get; private set; }

    ApiClient? client;
    /// <summary>What ConnectTo was told; stays while paused.</summary>
    Endpoint? endpoint;
    string database = "";
    bool paused;
    CancellationTokenSource? stop;
    List<ItemSummary> open = [];
    List<ItemSummary> done = [];
    List<ItemSummary>? found;
    string search = "";
    /// <summary>The text that Found is for.</summary>
    string foundFor = "";
    bool anyFinished;
    readonly Dictionary<string, Item> progress = [];
    /// <summary>Statuses shown before the server confirmed them.</summary>
    readonly Dictionary<string, string> pending = [];
    /// <summary>Goes up with every change made here, so a list that was
    /// being loaded meanwhile is loaded again rather than shown.</summary>
    int changes;
    bool refreshing, again;
    Task? refresh;

    /// <summary>First wait before reconnecting; tests make it short.</summary>
    public TimeSpan FirstRetry { get; init; } = TimeSpan.FromSeconds(1);

    // Reading

    public string StatusOf(ItemSummary i) => pending.TryGetValue(i.Id, out var s) ? s : i.Status;

    /// <summary>The group a row is shown in: "Needs you" while it has an
    /// open question, whatever its status.</summary>
    public Group GroupOf(ItemSummary i) => Wording.GroupOf(StatusOf(i), i.OpenQuestions);

    IEnumerable<ItemSummary> All => open.Concat(done);

    public IReadOnlyList<ItemSummary> OpenItems => open.Where(i => GroupOf(i) != Group.Done).ToList();

    public IReadOnlyList<ItemSummary> DoneItems =>
        All.Where(i => GroupOf(i) == Group.Done).DistinctBy(i => i.Id).OrderByDescending(i => i.UpdatedAt).ToList();

    /// <summary>There is a to-do somewhere, open or finished.</summary>
    public bool HasItems => open.Count > 0 || done.Count > 0 || anyFinished;

    /// <summary>What the search found, best match first. While another one
    /// runs it is still what the last one found; null before the first.</summary>
    public IReadOnlyList<ItemSummary>? Found => found;
    /// <summary>Found is for this text.</summary>
    public bool HasFound(string text) => found != null && foundFor == text;
    public SearchInfo? SearchInfo { get; private set; }
    /// <summary>The badges under the search field.</summary>
    public SearchChoices Choices { get; private set; } = new();
    public string Search => search;

    public ItemSummary? Find(string id) => All.FirstOrDefault(i => i.Id == id) ?? found?.FirstOrDefault(i => i.Id == id);

    /// <summary>The item with its progress, if a row needed it.</summary>
    public Item? ProgressOf(string id) => progress.GetValueOrDefault(id);

    // Connecting

    /// <summary>Uses this server from now on (null: none yet). The same one
    /// again does nothing. The server on this PC keeps its address when it
    /// opens another database, so `list` says which one that is: another
    /// one is another list.</summary>
    public void ConnectTo(Endpoint? to, string list = "")
    {
        if (to == client?.Endpoint && (to == null || list == database)) return;
        Close();
        (endpoint, database, paused) = (to, list, false);
        Generation++;
        halfAnswered.Clear();
        open = []; done = []; found = null; Projects = []; Me = "";
        anyFinished = false; SearchInfo = null; Choices = new();
        progress.Clear(); pending.Clear();
        DoneLoaded = false; LoadedAt = null; Problem = null; Sync = null;
        State = StoreState.Loading;
        Open();
        Changed?.Invoke();
    }

    void Open()
    {
        if (endpoint == null) return;
        client = new ApiClient(endpoint);
        stop = new CancellationTokenSource();
        _ = Follow(client, stop.Token);
    }

    /// <summary>While the server moves to another list: nothing is loaded or
    /// changed, and what is on the screen stays. Resume goes on with the same
    /// list; ConnectTo with another one starts over.</summary>
    public void Pause()
    {
        if (paused || client == null) return;
        paused = true;
        Close();
        Changed?.Invoke();
    }

    public void Resume()
    {
        if (!paused) return;
        paused = false;
        Open();
        Changed?.Invoke();
    }

    public void Close()
    {
        stop?.Cancel();
        stop = null;
        client?.Dispose();
        client = null;
    }

    /// <summary>Keeps an event stream open. Every connection starts with a
    /// full reload, so nothing that happened in between is missed.</summary>
    async Task Follow(ApiClient c, CancellationToken stopping)
    {
        var wait = FirstRetry;
        while (!stopping.IsCancellationRequested)
        {
            try
            {
                await c.Listen(async () =>
                {
                    await Refresh();
                    // Connected, but the list didn't load (its database is
                    // away): try again soon instead of waiting for a change.
                    if (State != StoreState.Ready) throw new ApiException(ApiFailure.Server, Problem ?? "");
                    wait = FirstRetry;
                    await LoadSync();
                }, () => _ = Refresh(), () => _ = LoadSync(), stopping);
            }
            catch (OperationCanceledException) when (stopping.IsCancellationRequested)
            {
                return;
            }
            catch (Exception)
            {
                // Refresh says what is wrong, in the words the user sees.
                if (stopping.IsCancellationRequested) return;
                await Refresh();
            }
            retry = CancellationTokenSource.CreateLinkedTokenSource(stopping);
            try { await Task.Delay(wait, retry.Token); }
            catch (OperationCanceledException) { if (stopping.IsCancellationRequested) return; }
            wait = TimeSpan.FromSeconds(Math.Min(30, Math.Max(wait.TotalSeconds * 2, 0.05)));
        }
    }

    CancellationTokenSource? retry;

    /// <summary>The user pressed Try again, or the server just started:
    /// don't wait for the next attempt.</summary>
    public Task RetryNow()
    {
        retry?.Cancel();
        return Refresh();
    }

    // Loading

    /// <summary>Goes up with each request, so that a slow answer doesn't
    /// replace a newer one.</summary>
    int syncAsked;

    public async Task LoadSync()
    {
        var c = client;
        if (c == null || stop == null) return;
        var asked = ++syncAsked;
        try
        {
            var now = await c.Sync(stop.Token);
            if (c != client || asked != syncAsked) return;
            Sync = now;
        }
        catch (Exception e) when (e is ApiException or OperationCanceledException or ObjectDisposedException)
        {
            return; // Refresh says when the server is away
        }
        Changed?.Invoke();
    }

    /// <summary>Loads the list again. One load at a time: a call during one
    /// makes it run once more, and waits for that.</summary>
    public Task Refresh()
    {
        if (refreshing)
        {
            again = true;
            return refresh ?? Task.CompletedTask;
        }
        refreshing = true;
        return refresh = Run();

        async Task Run()
        {
            try
            {
                do
                {
                    again = false;
                    await Load();
                } while (again);
            }
            finally
            {
                refreshing = false;
            }
        }
    }

    async Task Load()
    {
        var c = client;
        if (c == null || stop == null) return;
        var (generation, change, token, query, choices) = (Generation, changes, stop.Token, search, Choices);
        try
        {
            var openTask = c.ListAll("", token);
            var doneTask = WantDone ? c.ListAll("status=done,cancelled", token) : Task.FromResult<List<ItemSummary>>([]);
            var projectsTask = c.Projects(token);
            var meTask = Me.Length == 0 ? c.MyName(token) : Task.FromResult(Me);
            var foundTask = query.Length > 0 ? Search_(c, query, choices, token) : Task.FromResult<(List<ItemSummary> Items, SearchInfo? Info)>(([], null));
            await Task.WhenAll(openTask, doneTask, projectsTask, meTask, foundTask);
            var details = await LoadProgress(c, openTask.Result.Concat(foundTask.Result.Items), token);
            // Finished to-dos pile up, so without their own view they are only
            // looked for to tell a finished list from an empty one.
            var finished = doneTask.Result.Count > 0;
            if (openTask.Result.Count == 0 && !WantDone) finished = (await c.List("status=done,cancelled&limit=1", token)).Items is { Count: > 0 };
            if (generation != Generation || c != client) return;
            if (change != changes) { again = true; return; }

            open = openTask.Result;
            done = doneTask.Result;
            DoneLoaded = WantDone;
            Projects = projectsTask.Result;
            Me = meTask.Result;
            anyFinished = finished;
            if (query != search || choices != Choices) again = true;
            else if (choices.Project is { } p && p != SearchChoices.NoProject && Projects.All(x => x.Id != p))
            {
                Choices = choices with { Project = null };
                again = true;
            }
            else if (query.Length > 0)
            {
                // From words to an ID, or back, the badges start over.
                if (SearchInfo is { } was && foundTask.Result.Info is { } now && was.IsId != now.IsId) Choices = new();
                (found, SearchInfo) = foundTask.Result;
                foundFor = query;
            }
            progress.Clear();
            foreach (var d in details) progress[d.Id] = d;
            State = StoreState.Ready;
            Problem = null;
            LoadedAt = DateTimeOffset.Now;
        }
        catch (Exception e) when (e is ApiException or OperationCanceledException or ObjectDisposedException)
        {
            // Another server, or paused: the connection was closed on purpose.
            if (generation != Generation || (c != client && paused)) return;
            Fail(e as ApiException);
        }
        Changed?.Invoke();
    }

    void Fail(ApiException? e)
    {
        Problem = e?.Message ?? "The connection was closed.";
        State = e?.Kind switch
        {
            ApiFailure.SignIn => StoreState.SignInFailed,
            ApiFailure.Unreachable or null => StoreState.Unreachable,
            _ => StoreState.Failed,
        };
    }

    static async Task<(List<ItemSummary> Items, SearchInfo? Info)> Search_(ApiClient c, string query, SearchChoices choices, CancellationToken token)
    {
        try { return await c.Search(query, choices, token); }
        catch (ApiException e) when (e is { Kind: ApiFailure.Invalid, Field: "project_id" })
        {
            return ([], null); // it was deleted: Load goes on without it
        }
    }

    /// <summary>List rows don't say the last step or who asks, so rows that
    /// show one load their progress, again only when they changed.</summary>
    async Task<List<Item>> LoadProgress(ApiClient c, IEnumerable<ItemSummary> rows, CancellationToken token)
    {
        var needed = rows.DistinctBy(i => i.Id).Where(NeedsProgress).ToList();
        using var slots = new SemaphoreSlim(6);
        var loads = needed.Select(async i =>
        {
            if (progress.TryGetValue(i.Id, out var have) && have.UpdatedAt == i.UpdatedAt) return have;
            await slots.WaitAsync(token);
            try { return await c.GetProgress(i.Id, token); }
            catch (ApiException e) when (e.Kind == ApiFailure.NotFound) { return null; } // deleted meanwhile
            finally { slots.Release(); }
        });
        return (await Task.WhenAll(loads)).OfType<Item>().ToList();
    }

    static bool NeedsProgress(ItemSummary i) => Wording.GroupOf(i.Status, i.OpenQuestions) switch
    {
        Group.NeedsYou or Group.Running => true,
        Group.Ready => i.Steps > 0 || i.Kind == "handoff",
        _ => false,
    };

    public Task ShowDone(bool want)
    {
        if (want == WantDone) return Task.CompletedTask;
        WantDone = want;
        return want ? Refresh() : Task.CompletedTask;
    }

    public Task SetSearch(string text)
    {
        text = text.Trim();
        if (text == search) return Task.CompletedTask;
        search = text;
        if (text.Length == 0) (found, SearchInfo, Choices) = (null, null, new());
        Changed?.Invoke();
        return text.Length == 0 ? Task.CompletedTask : Refresh();
    }

    /// <summary>A badge under the search field was clicked.</summary>
    public Task Choose(SearchChoices choices)
    {
        if (choices == Choices || search.Length == 0) return Task.CompletedTask;
        Choices = choices;
        Changed?.Invoke();
        return Refresh();
    }

    // Changing

    ApiClient Need() => client ?? throw new ApiException(ApiFailure.Unreachable, "The list isn't connected.");

    /// <summary>Marks an item finished, or puts it back with its earlier
    /// status. Shown at once; if the server refuses, the row goes back and
    /// the error is thrown.</summary>
    public async Task SetStatus(string id, string status)
    {
        var c = Need();
        pending[id] = status;
        changes++;
        Changed?.Invoke();
        try
        {
            Apply(status == "done" ? await c.Complete(id, Wording.DoneNote) : await c.SetStatus(id, status));
        }
        catch (ApiException e) when (e.Kind == ApiFailure.Invalid && status == "done")
        {
            // Fine if an agent finished it a moment earlier: that is what
            // the user wanted.
            if (!await IsDone(c, id)) throw;
        }
        finally
        {
            pending.Remove(id);
            changes++;
            Changed?.Invoke();
        }
        _ = Refresh();
    }

    async Task<bool> IsDone(ApiClient c, string id)
    {
        try
        {
            var i = await c.GetProgress(id);
            if (i.Status != "done") return false;
            Apply(i);
            return true;
        }
        catch (ApiException) { return false; }
    }

    public async Task<Item> Create(IReadOnlyDictionary<string, object?> fields)
    {
        var item = await Need().Create(fields);
        Apply(item);
        _ = Refresh();
        return item;
    }

    public async Task<Item> Update(string id, IReadOnlyDictionary<string, object?> fields)
    {
        var item = await Need().Update(id, fields);
        Apply(item);
        _ = Refresh();
        return item;
    }

    public async Task<Item> ReplaceContext(string id, string context)
    {
        var item = await Need().ReplaceContext(id, context);
        Apply(item);
        _ = Refresh();
        return item;
    }

    public async Task Delete(string id)
    {
        try { await Need().Delete(id); }
        catch (ApiException e) when (e.Kind == ApiFailure.NotFound) { } // already gone
        open.RemoveAll(i => i.Id == id);
        done.RemoveAll(i => i.Id == id);
        found?.RemoveAll(i => i.Id == id);
        progress.Remove(id);
        changes++;
        Changed?.Invoke();
        _ = Refresh();
    }

    /// <summary>Answers whose text the server has but whose item is still
    /// blocked, because the second request failed.</summary>
    readonly Dictionary<string, string> halfAnswered = [];

    /// <summary>
    /// Saves an answer as a progress step, then makes the item ready to
    /// start again. If only the second part fails, sending the same text
    /// again repeats only that part.
    /// </summary>
    public async Task Answer(string id, string text)
    {
        var c = Need();
        if (halfAnswered.GetValueOrDefault(id) != text)
        {
            await c.AddProgress(id, "answer", text);
            halfAnswered[id] = text;
        }
        await c.SetStatus(id, "open");
        halfAnswered.Remove(id);
        Apply(await c.GetProgress(id));
        _ = Refresh();
    }

    /// <summary>Answers one question of an item, or changes its answer.
    /// The server makes a blocked item ready again with its last answer.</summary>
    public async Task AnswerQuestion(string itemId, string questionId, string text)
    {
        var c = Need();
        await c.AnswerQuestion(questionId, text);
        Apply(await c.GetProgress(itemId));
        _ = Refresh();
    }

    /// <summary>Puts an item the server returned into the lists, so the
    /// change shows without waiting for the next load.</summary>
    void Apply(Item item)
    {
        var known = Find(item.Id);
        var row = item.ToSummary(item.Progress != null ? Wording.WorkSteps(item.Progress) : known?.Steps ?? 0);
        open.RemoveAll(i => i.Id == item.Id);
        done.RemoveAll(i => i.Id == item.Id);
        // Lists are newest change first, and this just changed.
        (Wording.GroupOf(item.Status) == Group.Done ? done : open).Insert(0, row);
        if (found?.FindIndex(i => i.Id == item.Id) is >= 0 and var at) found![at] = row;
        if (item.Progress != null) progress[item.Id] = item;
        else if (progress.TryGetValue(item.Id, out var old)) progress[item.Id] = item with { Progress = old.Progress };
        changes++;
        Changed?.Invoke();
    }
}
