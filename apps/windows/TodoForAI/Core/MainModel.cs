using System;
using System.Collections.Generic;
using System.Collections.ObjectModel;
using System.Linq;
using System.Threading;
using System.Threading.Tasks;

namespace TodoForAI.Core;

/// <summary>What the app knows about the server from `todo status`.</summary>
public sealed record ServerInfo(bool Known, bool Running, bool Busy, bool StoppedByUser, string? Problem, bool IsOnline = false)
{
    /// <summary>The agents that are connected, as in Wording.AnyOf: "" for
    /// none, null while that isn't known.</summary>
    public string? Agents { get; init; }
}

/// <summary>What only Windows can do, so the models stay testable.</summary>
public interface IShell
{
    /// <summary>False when another program holds the clipboard.</summary>
    bool Copy(string text);
    void StartServer();
    void ShowListSettings();
    /// <summary>The same settings, with the online list chosen.</summary>
    void UseOnlineList();
    /// <summary>Settings, where agents are connected.</summary>
    void ShowAgentSettings();
}

/// <summary>What fills the window when there is no list to show.</summary>
public enum Screen { List, Loading, Empty, Stopped, SignIn, Failed }

public sealed record Toast(string Text, string ActionLabel = "", Action? Action = null)
{
    public bool HasAction => Action != null;
}

public sealed record ConfirmDialog(string Heading, string Text, string ConfirmLabel, Action Confirm)
{
    /// <summary>The form that asked; Cancel goes back to it.</summary>
    public FormModel? Back { get; init; }
}

/// <summary>Shown when the clipboard refuses: the text, selected.</summary>
public sealed record CopyDialog(string Text)
{
    public string Heading => "Copy this";
    public string Explanation => "Another app is using the clipboard. Press Ctrl C to copy the text yourself.";
}

/// <summary>
/// The list window: navigation, rows, the open to-do, dialogs and messages.
/// It outlives the window, so what was typed and picked is still there when
/// the window opens again.
/// </summary>
public sealed class MainModel : Observable
{
    readonly TodoStore store;
    readonly IShell shell;
    readonly Dictionary<string, ItemRow> rows = [];
    readonly Dictionary<string, HeaderRow> headers = [];
    readonly Dictionary<string, DetailModel> details = [];
    ServerInfo server = new(false, false, false, false, null);

    /// <summary>Tests set the clock.</summary>
    public Func<DateTimeOffset> Now { get; init; } = () => DateTimeOffset.Now;

    public MainModel(TodoStore store, IShell shell)
    {
        this.store = store;
        this.shell = shell;
        foreach (var (group, icon) in new (Group?, Icon)[] { (null, Icon.Overview), (Group.NeedsYou, Icon.Ask), (Group.Running, Icon.Running), (Group.Ready, Icon.Ready), (Group.Done, Icon.Done) })
            Nav.Add(new NavEntry(group == null ? "Overview" : Wording.GroupName(group.Value)) { Kind = NavKind.View, Group = group, Icon = icon });
        Nav.Add(new NavEntry("Activity") { Kind = NavKind.Activity, Icon = Icon.Clock });
        current = Nav[0];
        Sync = new SyncModel(store);
        store.Changed += Update;
        Update();
    }

    public SyncModel Sync { get; }

    public TodoStore Store => store;

    // Navigation

    public ObservableCollection<NavEntry> Nav { get; } = [];
    readonly NavEntry separator = new() { Kind = NavKind.Separator };
    readonly NavEntry noProject = new("No project") { Kind = NavKind.NoProject, Icon = Icon.Folder };
    NavEntry current;

    /// <summary>The chosen view. The list box sets it.</summary>
    public NavEntry CurrentNav
    {
        get => current;
        set
        {
            if (value == null || value.IsSeparator) return;
            var searching = IsSearching;
            if (searching) SearchText = "";
            var kept = current.IsProject == value.IsProject;
            if (!Set(ref current, value) && !searching) return;
            // From one project to the next the status stays, and the other
            // way round. Between the two kinds of view it starts over.
            if (!kept) (statusFilter, projectFilter) = (null, null);
            ShowView();
        }
    }

    void ShowView()
    {
        DetailOpen = false;
        _ = store.ShowDone(ShownGroup == Group.Done);
        Update();
        SelectFirst();
    }

    public string ViewTitle => IsSearching ? "Search results" : current.Label;

    /// <summary>A view with nothing filtered out.</summary>
    public void GoTo(Group? group)
    {
        ClearFilter();
        CurrentNav = Nav.First(n => n.Kind == NavKind.View && n.Group == group);
    }

    // The filter above the list. The navigation pane picks a status or a
    // project; the filter narrows it down by the other one.

    /// <summary>In a project; null is everything open.</summary>
    Group? statusFilter;
    /// <summary>In Overview and the statuses: an entry of the navigation
    /// pane, "No project" included; null is every project.</summary>
    NavEntry? projectFilter;

    /// <summary>The status on screen; null is everything open.</summary>
    Group? ShownGroup => current.IsProject ? statusFilter : current.Group;
    /// <summary>What happened to all to-dos, in the list's place. A search
    /// looks through the to-dos, from here too.</summary>
    bool ShowsActivity => current.Kind == NavKind.Activity && !IsSearching;
    NavEntry? ShownProject => current.IsProject ? current : projectFilter;

    public bool IsFiltered => statusFilter != null || projectFilter != null;
    /// <summary>A search looks through everything.</summary>
    public bool ShowsFilter => !IsSearching && !ShowsActivity && (current.IsProject || store.Projects.Count > 0);
    public string FilterLabel => current.IsProject
        ? "Status: " + (statusFilter is { } g ? Wording.GroupName(g) : "All open")
        : "Project: " + (projectFilter?.Label ?? "All");

    /// <summary>What the filter's menu offers, with how many to-dos each
    /// would show. Done has no number: it is only loaded when shown.</summary>
    public IReadOnlyList<FilterChoice> FilterChoices()
    {
        var open = store.OpenItems;
        var list = new List<FilterChoice>();
        if (current.IsProject)
        {
            var here = open.Where(i => IsIn(i, current)).ToList();
            list.Add(new($"All open ({here.Count})", statusFilter == null, () => SetFilter(null, null)));
            foreach (var g in Enum.GetValues<Group>())
                list.Add(new(Wording.GroupName(g) + (g == Group.Done ? "" : $" ({here.Count(i => store.GroupOf(i) == g)})"),
                    statusFilter == g, () => SetFilter(g, null)));
            return list;
        }
        var done = ShownGroup == Group.Done;
        var shown = open.Where(i => ShownGroup is not { } g || store.GroupOf(i) == g).ToList();
        string Count(int n) => done ? "" : $" ({n})";
        list.Add(new("All projects" + Count(shown.Count), projectFilter == null, () => SetFilter(null, null)));
        foreach (var p in Nav.Where(n => n.IsProject))
            list.Add(new(p.Label + Count(shown.Count(i => IsIn(i, p))), projectFilter == p, () => SetFilter(null, p)));
        return list;
    }

    static bool IsIn(ItemSummary i, NavEntry project) =>
        project.Kind == NavKind.NoProject ? i.Project == null : i.Project == project.Label;

    void SetFilter(Group? status, NavEntry? project)
    {
        if ((status, project) == (statusFilter, projectFilter)) return;
        (statusFilter, projectFilter) = (status, project);
        ShowView();
    }

    public void ClearFilter() => SetFilter(null, null);

    // Layout, set by the window from its width

    bool labels = true, compact, navOpen;
    /// <summary>Words beside the icons in the command bar.</summary>
    public bool ShowsLabels { get => labels; set => Set(ref labels, value); }
    /// <summary>The navigation pane shows icons only.</summary>
    public bool NavCompact { get => compact; set => Set(ref compact, value); }
    /// <summary>The navigation pane is open over a narrow window.</summary>
    public bool NavOpen { get => navOpen; set => Set(ref navOpen, value); }
    public string NewLabel => narrow ? "New" : "New to-do";
    public bool ShowsNew => !ShowsBack;
    public bool ShowsMenu => narrow && !ShowsBack;
    /// <summary>The search box is in the title bar unless that is too
    /// narrow; then a button opens one under the heading.</summary>
    public bool ShowsTitleSearch => !narrow && !ShowsState;
    public bool ShowsSearchButton => ShowsMenu && !ShowsState;
    bool searchOpen;
    public bool SearchOpen { get => searchOpen; set { if (Set(ref searchOpen, value)) Raise(nameof(ShowsBarSearch)); } }
    public bool ShowsBarSearch => narrow && !ShowsBack && !ShowsState && (searchOpen || IsSearching);

    bool narrow;
    /// <summary>One column: an open to-do replaces the list.</summary>
    public bool IsNarrow
    {
        get => narrow;
        set
        {
            if (!Set(ref narrow, value)) return;
            RaiseLayout();
            if (!narrow) SelectFirst();
        }
    }

    bool detailOpen;
    public bool DetailOpen { get => detailOpen; set { if (Set(ref detailOpen, value)) RaiseLayout(); } }

    public bool ShowsList => Screen == Screen.List && !(narrow && detailOpen && detail != null);
    public bool ShowsDetail => Screen == Screen.List && (!narrow || (detailOpen && detail != null));
    /// <summary>The commands for one to-do, in the bar.</summary>
    public bool ShowsItemCommands => ShowsDetail;
    public bool ShowsBack => narrow && ShowsDetail;

    void RaiseLayout()
    {
        Raise(nameof(ShowsList)); Raise(nameof(ShowsDetail)); Raise(nameof(ShowsItemCommands)); Raise(nameof(ShowsBack));
        Raise(nameof(NewLabel)); Raise(nameof(ShowsNew)); Raise(nameof(ShowsMenu)); Raise(nameof(ShowsTitleSearch)); Raise(nameof(ShowsSearchButton)); Raise(nameof(ShowsBarSearch));
    }

    // Search

    string searchText = "";
    CancellationTokenSource? typing;
    public bool IsSearching => searchText.Trim().Length > 0;

    public string SearchText
    {
        get => searchText;
        set
        {
            if (!Set(ref searchText, value ?? "")) return;
            Raise(nameof(IsSearching));
            Raise(nameof(ShowsFilter));
            Raise(nameof(ViewTitle));
            Raise(nameof(ShowsBarSearch));
            Raise(nameof(ShowsBadges));
            DetailOpen = false;
            typing?.Cancel();
            typing = new CancellationTokenSource();
            _ = SearchSoon(typing.Token);
        }
    }

    async Task SearchSoon(CancellationToken stop)
    {
        // Wait for a pause in typing; clearing the box is instant.
        try { if (IsSearching) await Task.Delay(200, stop); }
        catch (OperationCanceledException) { return; }
        await store.SetSearch(searchText);
        if (!stop.IsCancellationRequested) SelectBest();
    }

    /// <summary>The first result when it was last looked at.</summary>
    string? best;

    /// <summary>After another search or badge: the best match is the one to
    /// read, not what an earlier letter found.</summary>
    void SelectBest()
    {
        Update();
        var first = IsSearching ? Entries.OfType<ItemRow>().FirstOrDefault() : null;
        if (first != null && first.Id != best && !narrow) Selected = first;
        best = first?.Id;
        SelectFirst();
    }

    // The badges under the search field

    readonly Dictionary<string, SearchBadge> badges = [];
    public ObservableCollection<SearchBadge> Badges { get; } = [];
    public bool ShowsBadges => IsSearching && store.SearchInfo != null;

    void UpdateBadges()
    {
        var want = new List<SearchBadge>();
        void Add(string key, string label, string readAs, string help, bool isOn)
        {
            if (!badges.TryGetValue(key, out var b)) badges[key] = b = new SearchBadge(key);
            b.Show(label, readAs, help, isOn);
            want.Add(b);
        }
        if (IsSearching && store.SearchInfo is { } info)
        {
            var c = store.Choices;
            foreach (var m in info.Offered)
                Add(m, $"{SearchInfo.Title(m)} {info.Count(m)}", $"{SearchInfo.Title(m)}, {Wording.Count(info.Count(m))}", SearchInfo.Help(m), m == info.Match);
            // An ID is one to-do: nothing to leave out.
            if (!info.IsId)
            {
                Add("phrase", "Exact phrase", "Exact phrase", "Only the words next to each other, in this order", c.Phrase);
                Add("notdone", "Not done", "Not done", "Leave out done and cancelled to-dos", c.NotDone);
                if (store.Projects.Count > 0)
                {
                    var name = "Project: " + (c.Project == null ? "All" : c.Project == SearchChoices.NoProject ? "No project" : store.Projects.FirstOrDefault(p => p.Id == c.Project)?.Name ?? "");
                    Add("project", name, name, "Only one project", c.Project != null);
                }
            }
        }
        Lists.Sync(Badges, want);
        Raise(nameof(ShowsBadges));
    }

    /// <summary>A badge was clicked; the project's one opens ProjectChoices
    /// instead.</summary>
    public Task Choose(SearchBadge badge) => badge.Key switch
    {
        "phrase" => Choose(store.Choices with { Phrase = !store.Choices.Phrase }),
        "notdone" => Choose(store.Choices with { NotDone = !store.Choices.NotDone }),
        "project" => Task.CompletedTask,
        var match => Choose(store.Choices with { Match = match }),
    };

    /// <summary>"12 more in the context": Show.</summary>
    public Task ShowMore() => store.SearchInfo?.More is { } more ? Choose(store.Choices with { Match = more.Match }) : Task.CompletedTask;
    public Task ClearSearchFilters() => Choose(store.Choices.Widen());

    async Task Choose(SearchChoices choices)
    {
        await store.Choose(choices);
        SelectBest();
    }

    public IReadOnlyList<FilterChoice> ProjectChoices()
    {
        FilterChoice Of(string label, string? id) => new(label, store.Choices.Project == id, () => _ = Choose(store.Choices with { Project = id }));
        return [Of("All projects", null), .. store.Projects.Select(p => Of(p.Name, p.Id)), Of("No project", SearchChoices.NoProject)];
    }

    /// <summary>The badges leave out what the search would find. With an ID
    /// they don't count.</summary>
    bool IsSearchNarrowed => IsSearching && store.Choices.IsNarrowed && store.SearchInfo is not { IsId: true };

    string NothingFound() => store.SearchInfo is { IsId: true } info
        ? info.Match switch { "linked" => "No to-do is linked to it.", "mentions" => "No to-do mentions this ID.", _ => "No to-do has this ID." }
        : $"Nothing found for “{searchText.Trim()}”" + (IsSearchNarrowed ? " with these filters." : ".");

    // The list

    public ObservableCollection<ListEntry> Entries { get; } = [];
    ListEntry? selected;
    bool syncing;

    /// <summary>After every look at Entries, so the window can keep the
    /// keyboard and the highlight on the chosen row.</summary>
    public event Action? RowsChanged;

    /// <summary>The chosen row; null while the to-do that is open isn't in
    /// this view. A list box told to choose a row it doesn't have would not
    /// choose it later either. The list box sets it, also to null while its
    /// items change, which doesn't count.</summary>
    public ListEntry? Selected
    {
        get => selected != null && Entries.Contains(selected) ? selected : null;
        set
        {
            if (syncing) return;
            if (value?.Opens is not { } id) return;
            if (!Set(ref selected, value)) return;
            Open(id);
        }
    }

    void SelectFirst()
    {
        // Beside the activity, what was open stays until another is chosen.
        if (narrow || Entries.Count == 0 || ShowsActivity) return;
        if (selected != null && Entries.Contains(selected)) return;
        Selected = Entries.OfType<ItemRow>().FirstOrDefault();
    }

    /// <summary>Opens a to-do, wherever it is: from the tray, a notification
    /// or after creating it.</summary>
    public void OpenItem(string id)
    {
        if (IsSearching) SearchText = "";
        var row = Entries.OfType<ItemRow>().FirstOrDefault(r => r.Id == id);
        if (row == null)
        {
            // Also clears a filter that hides it.
            GoTo(store.Find(id) is { } i && store.GroupOf(i) == Group.Done ? Group.Done : null);
            row = Entries.OfType<ItemRow>().FirstOrDefault(r => r.Id == id);
        }
        if (row != null) Selected = row;
        else
        {
            // No row to mark. Leaving the old one marked would make a click on
            // it do nothing, since a list box only reports a change.
            selected = null;
            Raise(nameof(Selected));
            Open(id);
        }
        DetailOpen = true;
    }

    string emptyText = "";
    /// <summary>In the list's place when this view has nothing.</summary>
    public string EmptyText { get => emptyText; private set { if (Set(ref emptyText, value)) Raise(nameof(HasEmptyText)); } }
    public bool HasEmptyText => emptyText.Length > 0;
    bool offersClear;
    /// <summary>Below it: nothing was found because of the badges.</summary>
    public bool OffersClear { get => offersClear; private set => Set(ref offersClear, value); }

    // The open to-do

    DetailModel? detail;
    public DetailModel? Detail
    {
        get => detail;
        private set
        {
            if (!Set(ref detail, value)) return;
            Raise(nameof(HasDetail));
            Raise(nameof(CanAct));
            RaiseLayout();
        }
    }

    public bool HasDetail => detail != null;
    public bool CanChange => store.CanChange;
    /// <summary>A to-do is open and the server can be told about it.</summary>
    public bool CanAct => detail != null && store.CanChange;

    void Open(string id)
    {
        if (!details.TryGetValue(id, out var d)) details[id] = d = new DetailModel(id);
        if (!d.Loaded && store.Find(id) is { } i) d.Preview(i, store.StatusOf(i));
        Detail = d;
        _ = Load(d);
    }

    async Task Load(DetailModel d)
    {
        if (store.Client is not { } c) return;
        var generation = store.Generation;
        try
        {
            var item = await c.GetItemWithHistory(d.Id, d.Item?.ContextVersions);
            if (generation != store.Generation) return;
            d.Show(item, StatusOf(item), store.Me, Now());
            SayLost(d);
        }
        catch (ApiException e)
        {
            if (generation != store.Generation) return;
            if (e.Kind == ApiFailure.NotFound) Forget(d.Id);
            else if (!d.Loaded)
            {
                failedFor = store.LoadedAt;
                d.Fail(FormModel.Sentence(e.Message));
            }
        }
        catch (Exception e) when (e is OperationCanceledException or ObjectDisposedException)
        {
            // Another server was chosen meanwhile.
        }
    }

    public Task ReloadDetail()
    {
        if (detail == null) return Task.CompletedTask;
        detail.Fail("");
        return Load(detail);
    }

    string StatusOf(Item item) => store.Find(item.Id) is { } i && store.StatusOf(i) != i.Status ? store.StatusOf(i) : item.Status;

    void Forget(string id)
    {
        details.Remove(id);
        rows.Remove(id);
        if (selected?.Opens == id) { selected = null; Raise(nameof(Selected)); }
        if (detail?.Id != id) return;
        Detail = null;
        DetailOpen = false;
        SelectFirst();
    }

    // Keeping up with the store

    int generationShown;

    /// <summary>Also called every minute, for "5 min ago".</summary>
    public void Update()
    {
        if (generationShown != store.Generation)
        {
            generationShown = store.Generation;
            rows.Clear();
            details.Clear();
            activityRows.Clear();
            activity = [];
            (activityEnd, moreWanted, activityFor, activityProblem) = (false, false, null, "");
            selected = null;
            Detail = null;
            DetailOpen = false;
            Raise(nameof(Selected));
            // Undo, and what is being edited or deleted, belong to the list
            // before. A new to-do that is being typed goes to this one.
            Toast = null;
            if (dialog is FormModel { IsNew: true } or ConfirmDialog { Back: FormModel { IsNew: true } })
                (dialog as FormModel ?? (FormModel)((ConfirmDialog)dialog).Back!).RefreshProjects();
            else Dialog = null;
            if (current.IsProject) current = Nav[0];
            (statusFilter, projectFilter) = (null, null);
            _ = store.ShowDone(ShownGroup == Group.Done);
            Raise(nameof(CurrentNav));
        }
        UpdateNav();
        UpdateRows();
        UpdateBadges();
        UpdateDetail();
        UpdateScreen();
        Raise(nameof(ViewTitle));
        Raise(nameof(FilterLabel));
        Raise(nameof(IsFiltered));
        Raise(nameof(ShowsFilter));
        Raise(nameof(CanChange));
        Raise(nameof(CanAct));
        // Not when a to-do is open: one just ticked off stays in view.
        if (detail == null) SelectFirst();
    }

    void UpdateNav()
    {
        var open = store.OpenItems;
        // Beside "The list is stopped", numbers would look current.
        var counted = !ShowsState || screen == Screen.Empty;
        foreach (var n in Nav)
            if (n.Kind == NavKind.View && n.Group is { } g and not Group.Done)
                n.Show(n.Label, counted ? open.Count(i => store.GroupOf(i) == g) : 0);
        var want = Nav.Where(n => n.Kind is NavKind.View or NavKind.Activity).ToList();
        if (store.Projects.Count > 0)
        {
            want.Add(separator);
            foreach (var p in store.Projects)
            {
                var n = Nav.FirstOrDefault(x => x.ProjectId == p.Id) ?? new NavEntry { Kind = NavKind.Project, ProjectId = p.Id, Icon = Icon.Folder };
                n.Show(p.Name, 0);
                want.Add(n);
            }
            want.Add(noProject);
        }
        Lists.Sync(Nav, want);
        // The project was deleted.
        if (projectFilter != null && !Nav.Contains(projectFilter)) projectFilter = null;
        if (Nav.Contains(current)) return;
        current = Nav[0];
        statusFilter = null;
        _ = store.ShowDone(false);
        Raise(nameof(CurrentNav));
    }

    // Activity. Newest first, a page at a time.

    List<ActivityEntry> activity = [];
    readonly Dictionary<string, ActivityRow> activityRows = [];
    bool activityEnd, activityBusy, moreWanted;
    string activityProblem = "";
    /// <summary>The list the newest page was loaded with: a change to any
    /// to-do loads the list again, and then this page too.</summary>
    DateTimeOffset? activityFor;

    async Task LoadActivity(bool older)
    {
        // The end was reached during another request: right after it, as
        // nobody scrolls there a second time.
        if (activityBusy) moreWanted |= older;
        if (activityBusy || store.Client is not { } c || (older && (activityEnd || activity.Count == 0))) return;
        activityBusy = true;
        if (older) moreWanted = false;
        var generation = store.Generation;
        var loaded = store.LoadedAt;
        try
        {
            var page = await c.Activity(older ? activity[^1].At : null);
            if (generation != store.Generation) { } // of the list before
            else if (older)
            {
                var have = activity.Select(a => a.Key).ToHashSet();
                activity = [.. activity, .. page.Where(a => have.Add(a.Key))];
                activityEnd = page.Count < ActivityEntry.Page;
            }
            else
            {
                var merged = ActivityEntry.Merge(page, activity);
                // What was loaded before is still there, and so is its end.
                activityEnd = page.Count < ActivityEntry.Page || (activityEnd && merged.Count > page.Count);
                (activity, activityFor, activityProblem) = (merged, loaded, "");
            }
        }
        catch (ApiException e)
        {
            if (generation == store.Generation && !older)
                (activityFor, activityProblem) = (loaded, FormModel.Sentence(e.Message)); // again with the next list, not at once
        }
        catch (Exception e) when (e is OperationCanceledException or ObjectDisposedException)
        {
            // Paused, or another server was chosen meanwhile.
            if (generation == store.Generation) return;
        }
        finally { activityBusy = false; }
        Update();
        if (moreWanted && !activityBusy)
        {
            moreWanted = false;
            await MoreActivity();
        }
    }

    /// <summary>The end of the list is in sight.</summary>
    public Task MoreActivity() => ShowsActivity ? LoadActivity(older: true) : Task.CompletedTask;

    void UpdateActivity()
    {
        var now = Now();
        var want = new List<ListEntry>();
        foreach (var a in activity)
        {
            if (!activityRows.TryGetValue(a.Key, out var row)) activityRows[a.Key] = row = new ActivityRow(a.ItemId);
            row.Show(a.ItemTitle, $"{Wording.ActivityText(a)} {Wording.By(a.Author, store.Me)}", Wording.Chat(a.Author), Wording.StepWhen(a.At, now));
            want.Add(row);
        }
        ShowEntries(want);
        OffersClear = false;
        EmptyText = Entries.Count > 0 ? "" : activityProblem.Length > 0 ? activityProblem : activityFor == null ? "Loading…" : "Nothing has happened yet.";
        if (store.State == StoreState.Ready && activityFor != store.LoadedAt) _ = LoadActivity(older: false);
    }

    void ShowEntries(List<ListEntry> want)
    {
        syncing = true;
        try { Lists.Sync(Entries, want, selected); }
        finally { syncing = false; }
        // The list box drops a selection whose row it lost sight of.
        Raise(nameof(Selected));
        RowsChanged?.Invoke();
    }

    void UpdateRows()
    {
        if (ShowsActivity) { UpdateActivity(); return; }
        if (IsSearching) { UpdateResults(); return; }
        var now = Now();
        IEnumerable<ItemSummary> items = ShownGroup == Group.Done ? store.DoneItems : store.OpenItems;
        if (ShownProject is { } project) items = items.Where(i => IsIn(i, project));
        var want = new List<ListEntry>();
        foreach (var g in Enum.GetValues<Group>())
        {
            if (ShownGroup is { } only && only != g) continue;
            var members = items.Where(i => store.GroupOf(i) == g).ToList();
            if (members.Count == 0) continue;
            var name = Wording.GroupName(g);
            if (!headers.TryGetValue(name, out var header)) headers[name] = header = new HeaderRow(name);
            want.Add(header);
            foreach (var i in members) want.Add(Row(i, g, now));
        }
        ShowEntries(want);
        OffersClear = false;
        EmptyText = Entries.Count > 0 ? ""
            : ShownGroup == Group.Done && !store.DoneLoaded ? "Loading…"
            : IsFiltered ? "Nothing here matches the filter."
            : "Nothing here right now.";
    }

    readonly MoreRow moreRow = new();

    /// <summary>Best match first, whatever its status, so without headings.
    /// While typing, the last results stay until the next are there.</summary>
    void UpdateResults()
    {
        var now = Now();
        var want = new List<ListEntry>();
        foreach (var i in store.Found ?? []) want.Add(Row(i, store.GroupOf(i), now));
        var nothing = want.Count == 0;
        if (store.Found != null && store.SearchInfo?.More is { } more)
        {
            moreRow.Show(more.Text, more.Match);
            want.Add(moreRow);
        }
        ShowEntries(want);
        var ready = store.HasFound(searchText.Trim());
        OffersClear = nothing && ready && IsSearchNarrowed;
        EmptyText = !nothing ? "" : ready ? NothingFound() : "Searching…";
    }

    ItemRow Row(ItemSummary i, Group g, DateTimeOffset now)
    {
        if (!rows.TryGetValue(i.Id, out var row)) rows[i.Id] = row = new ItemRow(i.Id);
        var full = store.ProgressOf(i.Id);
        var answered = full != null && g == Group.Ready && Wording.IsAnswered(full);
        var who = Wording.ForName(full?.For, store.Me);
        row.Show(i.Title, Wording.OneLine(i.Summary ?? ""), g, Wording.RowStatus(i, store.StatusOf(i), full?.Progress, answered, full?.Questions ?? (i.OpenQuestions == 0 ? [] : null)),
            Wording.When(i.UpdatedAt, now),
            i.Kind != "handoff" ? "" : who == null ? "Handoff" : "Handoff for " + (who == "Me" ? "me" : who));
        return row;
    }

    void UpdateDetail()
    {
        if (detail == null) return;
        var row = store.Find(detail.Id);
        if (detail.Item is { } item)
        {
            detail.Show(item, StatusOf(item), store.Me, Now());
            // Done items leave the open list, so a missing row alone
            // doesn't mean it was deleted; loading it tells.
            if (store.State == StoreState.Ready && (row == null || row.UpdatedAt != item.UpdatedAt || LinksChanged(item))) _ = LoadOnce(detail);
        }
        else if (store.State == StoreState.Ready && !detail.HasProblem) _ = LoadOnce(detail);
        // The list was loaded again since, so the server is back.
        else if (store.State == StoreState.Ready && failedFor != store.LoadedAt)
        {
            detail.Fail("");
            _ = LoadOnce(detail);
        }
    }

    /// <summary>A linked to-do changed. That doesn't change this one, so
    /// only the list tells.</summary>
    bool LinksChanged(Item item) => (item.Links ?? []).Any(l => store.Find(l.Id) is { } r
        ? (r.Status, r.OpenQuestions) != (l.Status, l.OpenQuestions)
        : Wording.GroupOf(l.Status) != Group.Done);

    readonly HashSet<string> loading = [];
    DateTimeOffset? loadedFor;
    /// <summary>The list that was loaded when the open to-do couldn't be.</summary>
    DateTimeOffset? failedFor;

    /// <summary>One load per item at a time, and for an item without a row
    /// one per loaded list.</summary>
    async Task LoadOnce(DetailModel d)
    {
        if (store.Find(d.Id) == null)
        {
            if (loadedFor == store.LoadedAt) return;
            loadedFor = store.LoadedAt;
        }
        if (!loading.Add(d.Id)) return;
        try { await Load(d); }
        finally { loading.Remove(d.Id); }
    }

    // Screens without a list

    Screen screen = Screen.Loading;
    public Screen Screen
    {
        get => screen;
        private set { if (Set(ref screen, value)) { Raise(nameof(ShowsState)); Raise(nameof(IsLoadingScreen)); RaiseLayout(); UpdateNav(); } }
    }
    public bool ShowsState => screen is not (Screen.List or Screen.Loading);
    public bool IsLoadingScreen => screen == Screen.Loading;

    public string StateTitle { get; private set; } = "";
    public string StateText { get; private set; } = "";
    public string StateButton { get; private set; } = "";
    public string StateLink { get; private set; } = "";
    public bool HasStateLink => StateLink.Length > 0;
    /// <summary>For the first to-do: what to paste into an agent.</summary>
    public string StatePrompt { get; private set; } = "";
    public bool HasStatePrompt => StatePrompt.Length > 0;
    public string StateHint => Wording.TryItOutHint;
    /// <summary>"New to-do" as a link, below the main button.</summary>
    public bool OffersNew => screen == Screen.Empty && server.Agents != null;
    public Icon StateIcon { get; private set; }
    /// <summary>Over the list, when it can't be opened any more but a copy is
    /// still in memory.</summary>
    public string Banner { get; private set; } = "";
    public bool HasBanner => Banner.Length > 0;

    public void SetServer(ServerInfo info)
    {
        if (info == server) return;
        server = info;
        UpdateScreen();
    }

    public static Screen Decide(StoreState state, bool hasCopy, bool hasItems, ServerInfo s) => state switch
    {
        StoreState.Ready => hasItems ? Screen.List : Screen.Empty,
        // Nothing from `todo status` yet, or the server is being started.
        StoreState.Loading => s is { Known: true, StoppedByUser: true, Running: false } ? Screen.Stopped : Screen.Loading,
        StoreState.SignInFailed => Screen.SignIn,
        StoreState.Unreachable when !s.Known => Screen.Loading,
        StoreState.Unreachable => s.Busy || s.Running ? Screen.Loading : Screen.Stopped,
        _ => hasCopy ? Screen.List : Screen.Failed,
    };

    void UpdateScreen()
    {
        var hasCopy = store.LoadedAt != null;
        // An empty view of a list that has items somewhere is only that
        // view's "Nothing here right now".
        var hasItems = store.HasItems || store.Projects.Count > 0 || IsSearching || ShownGroup == Group.Done || ShowsActivity;
        var now = Decide(store.State, hasCopy, hasItems, server);
        var problem = FormModel.Sentence(store.Problem ?? "");
        (StateIcon, StateTitle, StateText, StateButton, StateLink) = now switch
        {
            Screen.Empty => (Icon.Overview, "Try it out", server.Agents is { } agents ? Wording.TryItOut(agents) : "",
                server.Agents switch { null => "New to-do", "" => "Connect an agent", _ => "Copy prompt" },
                server is { Known: true, IsOnline: false } ? "Use an online list…" : ""),
            Screen.Stopped => (Icon.Offline, "The list is stopped",
                "Agents can’t save or read to-dos until you start it again. Nothing was lost." + (server.Problem != null ? "\n\n" + server.Problem : ""), "Start", ""),
            Screen.SignIn => (Icon.Info, "Can’t open the list", "The server didn’t accept this app’s access token. Restarting To-do for AI usually fixes it.", "Try again", "List settings"),
            Screen.Failed => (Icon.Info, "The list can’t be loaded right now", problem, "Try again", "List settings"),
            _ => (Icon.None, "", "", "", ""),
        };
        StatePrompt = now == Screen.Empty && server.Agents is { Length: > 0 } ? Wording.FirstPrompt : "";
        var banner = now != Screen.List || store.State == StoreState.Ready ? ""
            : problem + $" You’re seeing the last copy from {Wording.Clock(store.LoadedAt!.Value)}. Changes are off until it reconnects.";
        if (banner != Banner)
        {
            Banner = banner;
            Raise(nameof(Banner)); Raise(nameof(HasBanner));
        }
        Screen = now;
        Raise(nameof(StateIcon)); Raise(nameof(StateTitle)); Raise(nameof(StateText)); Raise(nameof(StateButton));
        Raise(nameof(StateLink)); Raise(nameof(HasStateLink)); Raise(nameof(StatePrompt)); Raise(nameof(HasStatePrompt)); Raise(nameof(OffersNew));
    }

    /// <summary>The button on the screens above.</summary>
    public void StateAction()
    {
        if (screen == Screen.Empty)
        {
            if (server.Agents == null) NewItem();
            else if (server.Agents.Length == 0) shell.ShowAgentSettings();
            else Copy(Wording.FirstPrompt, "Copied");
        }
        else if (screen == Screen.Stopped) shell.StartServer();
        else TryAgain();
    }

    public void StateLinkAction()
    {
        if (screen == Screen.Empty) shell.UseOnlineList();
        else shell.ShowListSettings();
    }

    public void TryAgain() => _ = store.RetryNow();

    // Messages

    Toast? toast;
    CancellationTokenSource? toastEnd;
    public Toast? Toast { get => toast; private set { if (Set(ref toast, value)) Raise(nameof(HasToast)); } }
    public bool HasToast => toast != null;
    /// <summary>How long a message stays.</summary>
    public TimeSpan ToastTime { get; init; } = TimeSpan.FromSeconds(6);

    public void Say(string text, string label = "", Action? action = null)
    {
        toastEnd?.Cancel();
        toastEnd = new CancellationTokenSource();
        Toast = new Toast(text, label, action);
        _ = End(toastEnd.Token);

        async Task End(CancellationToken stop)
        {
            try { await Task.Delay(ToastTime, stop); Toast = null; }
            catch (OperationCanceledException) { }
        }
    }

    public void ToastAction()
    {
        var action = toast?.Action;
        toastEnd?.Cancel();
        Toast = null;
        action?.Invoke();
    }

    // Commands

    object? dialog;
    /// <summary>A FormModel, ConfirmDialog, CopyDialog or HistoryModel over
    /// the window.</summary>
    public object? Dialog { get => dialog; private set { if (Set(ref dialog, value)) Raise(nameof(HasDialog)); } }
    public bool HasDialog => dialog != null;

    public void CloseDialog() => Dialog = null;

    void Copy(string text, string say)
    {
        if (shell.Copy(text)) Say(say);
        else Dialog = new CopyDialog(text);
    }

    public void CopyPrompt(string id) => Copy(Wording.Prompt(id), "Copied");
    public void CopyPrompt() { if (detail != null) CopyPrompt(detail.Id); }
    public void CopyId() { if (detail != null) Copy(detail.Id, "Copied"); }
    /// <summary>All of the context as it was written, in Markdown.</summary>
    public void CopyContext() { if (detail is { HasContext: true }) Copy(detail.Context, "Copied"); }

    /// <summary>What Undo takes back: the last item ticked off and its
    /// status before.</summary>
    (string Id, string Status, Task Done)? undo;
    public bool CanUndo => undo != null;

    public Task ToggleDone() => detail == null ? Task.CompletedTask : ToggleDone(detail.Id);

    public async Task ToggleDone(string id)
    {
        if (!store.CanChange) { SayOffline(); return; }
        var status = store.Find(id) is { } i ? store.StatusOf(i) : details.GetValueOrDefault(id)?.Item?.Status;
        if (status == null) return;
        try
        {
            if (Wording.GroupOf(status) == Group.Done)
            {
                if (undo?.Id == id) undo = null;
                await store.SetStatus(id, "open");
                Say("Moved back to your list");
                return;
            }
            var work = store.SetStatus(id, "done");
            undo = (id, status, work);
            Say("Marked as done", "Undo", () => _ = Undo());
            await work;
        }
        catch (ApiException e)
        {
            if (undo?.Id == id) undo = null;
            SayFailed(e);
        }
    }

    public async Task Undo()
    {
        if (undo is not { } u) return;
        undo = null;
        try { await u.Done; } catch (ApiException) { return; } // it never became done
        try
        {
            await store.SetStatus(u.Id, u.Status);
            Say("Moved back to your list");
        }
        catch (ApiException e)
        {
            undo = u;
            SayFailed(e);
        }
    }

    void SayFailed(ApiException e)
    {
        Say(FormModel.Sentence(e.Message));
        if (e.Kind is ApiFailure.Unreachable or ApiFailure.NotFound) _ = store.Refresh();
    }

    void SayOffline() => Say("Changes are off until the list is connected.");

    public void NewItem()
    {
        if (Dialog is FormModel) return;
        Dialog = new FormModel(store, ShownProject?.ProjectId);
    }

    /// <summary>The earlier versions of the context.</summary>
    public void ShowHistory()
    {
        if (detail?.Item is not { ContextVersions: { Count: > 0 } versions } || store.Client is not { } c) return;
        Dialog = new HistoryModel(c, detail.Id, versions, store.Me, Now());
    }

    public void EditItem()
    {
        if (!store.CanChange) { SayOffline(); return; }
        if (detail?.Item is { Context: not null } item) Dialog = new FormModel(store, item);
    }

    public async Task SaveDialog()
    {
        if (Dialog is not FormModel form) return;
        var saved = await form.Save();
        if (saved == null) return;
        if (Dialog == form) Dialog = null;
        if (!form.IsNew)
        {
            await ReloadDetail();
            Say("Saved");
            return;
        }
        OpenItem(saved.Id);
        SayAdded(saved, form);
    }

    /// <summary>Also after Quick add, which has a window of its own.</summary>
    public void SayAdded(Item item, FormModel form)
    {
        if (form.IsAgent) Say("Added", "Copy prompt", () => CopyPrompt(item.Id));
        else Say("Added");
    }

    /// <summary>Closing a form with text in it asks first.</summary>
    public void CancelDialog()
    {
        if (Dialog is FormModel { Busy: true }) return;
        if (Dialog is FormModel { HasChanges: true } form)
            Dialog = new ConfirmDialog(form.IsNew ? "Discard this to-do?" : "Discard your changes?", "What you typed is lost.", "Discard", () => { }) { Back = form };
        else Dialog = Dialog is ConfirmDialog { Back: { } back } ? back : null;
    }

    public void AcceptDialog()
    {
        if (Dialog is not ConfirmDialog c) return;
        Dialog = null;
        c.Confirm();
    }

    public void DeleteItem()
    {
        if (detail is not { } d) return;
        if (!store.CanChange) { SayOffline(); return; }
        Dialog = new ConfirmDialog("Delete this to-do?", $"“{d.Title}” and its history are deleted for you and your agents. This can’t be undone.", "Delete", () => _ = Delete(d.Id));
    }

    async Task Delete(string id)
    {
        try
        {
            await store.Delete(id);
            Forget(id);
            Say("Deleted");
        }
        catch (ApiException e) { SayFailed(e); }
    }

    /// <summary>Sends the first answer that is written.</summary>
    public Task SendReply() => detail?.Asking.FirstOrDefault(c => c.CanSend) is { } card ? SendReply(card) : Task.CompletedTask;

    /// <summary>Answers the card's question. A blocked to-do without a
    /// question of its own gets the answer as a progress step.</summary>
    public async Task SendReply(QuestionCard card)
    {
        if (detail is not { } d || d.Id != card.ItemId || !card.CanSend) return;
        var text = card.Reply.Trim();
        if (text.Length > Limits.Answer)
        {
            card.ReplyError = $"This is {text.Length} characters; the limit is {Limits.Answer}.";
            return;
        }
        card.Sending = true;
        try
        {
            if (card.QuestionId is { } question) await store.AnswerQuestion(d.Id, question, text.ReplaceLineEndings("\n"));
            else await store.Answer(d.Id, text.ReplaceLineEndings("\n"));
            card.Reply = "";
            if (card.IsChange) d.Changing = null;
            await Load(d);
            SayAnswered(d.Id);
        }
        catch (ApiException e)
        {
            card.ReplyError = FormModel.Sentence(e.Message) + " Your answer is still here; send it again.";
        }
        finally
        {
            card.Sending = false;
        }
    }

    /// <summary>Opens a box to give an answered question another answer.</summary>
    public void ChangeAnswer(string questionId)
    {
        if (detail is not { Item: not null } d) return;
        d.Changing = questionId;
        UpdateDetail();
    }

    public void CancelChange()
    {
        if (detail is not { Item: not null } d) return;
        d.Changing = null;
        UpdateDetail();
    }

    public void SayAnswered(string id) => Say("Answer saved for the agent", "Copy prompt", () => CopyPrompt(id));

    /// <summary>An answer from a notification that couldn't be saved: the
    /// to-do opens with the text in its reply box.</summary>
    public void KeepReply(string id, string? questionId, string text, string error)
    {
        OpenItem(id);
        if (detail?.Id != id) return;
        detail.KeepReply(questionId, text, error);
        // Loaded already: maybe with an older copy of the question.
        if (detail.Loaded) _ = Load(detail);
    }

    /// <summary>Its question is closed, so there is no box to put it in.</summary>
    void SayLost(DetailModel d)
    {
        if (d.TakeLostReply() is { } text)
            Say("The question was closed, so your answer wasn’t saved", "Copy answer", () => Copy(text, "Copied"));
    }

    /// <summary>Esc: closes the topmost thing. False when there was none.</summary>
    public bool Escape()
    {
        if (HasDialog) CancelDialog();
        else if (NavOpen) NavOpen = false;
        else if (IsSearching || SearchOpen) { SearchText = ""; SearchOpen = false; }
        else if (ShowsBack) DetailOpen = false;
        else return false;
        return true;
    }
}
