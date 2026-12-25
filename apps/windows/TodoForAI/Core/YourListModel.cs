using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading.Tasks;

namespace TodoForAI.Core;

/// <summary>The `todo` commands behind Settings › Your list.</summary>
public interface IListWork
{
    /// <summary>Opens a list without changing anything, and counts it.</summary>
    Task<DatabaseAnswer> TestDatabase(ListPlace place, DatabaseTarget? target);
    /// <summary>Moves to a list; the old one stays in use if that fails, or
    /// if it has changes that aren't online (IsUnsent), unless told to leave
    /// them: they are sent when that list is used again. A list that an older
    /// version made is only used with `upgrade`.</summary>
    Task<DatabaseAnswer> UseDatabase(ListPlace place, DatabaseTarget? target, bool leaveUnsent, bool upgrade);
    /// <summary>Counts the to-dos in the list in use that another one doesn't have.</summary>
    Task<DatabaseAnswer> CountNew(ListPlace place, DatabaseTarget? target);
    /// <summary>Copies to-dos into the list in use, or only counts them.</summary>
    Task<DatabaseAnswer> CopyFrom(ListPlace place, DatabaseTarget? target, bool dryRun);
    Task StartServer();
    Task RestartServer();
}

/// <summary>A sentence on how something is or went. The technical message
/// stays behind Details.</summary>
public sealed class Notice(bool good, string text, string heading = "", string? detail = null, string then = "",
    string button = "", Func<Task>? action = null, Icon? icon = null) : Observable
{
    bool showsDetail, canPress = true;

    public bool IsGood => good;
    public Icon Icon => icon ?? (good ? Icon.Check : Icon.Alert);
    /// <summary>Its colour, as for a group (Themes\Controls.xaml).</summary>
    public string Tone => Icon switch { Icon.Check => "Done", Icon.Alert => "NeedsYou", _ => "Ready" };
    public string Heading => heading;
    public bool HasHeading => heading.Length > 0;
    public string Text => text;
    /// <summary>A second, quieter sentence.</summary>
    public string Then => then;
    public bool HasThen => then.Length > 0;
    public string Detail => detail ?? "";
    public bool HasDetail => Detail.Length > 0;
    public bool ShowsDetail { get => showsDetail; set => Set(ref showsDetail, value); }
    public string Button => button;
    public bool HasButton => button.Length > 0;
    public bool CanPress { get => canPress; set => Set(ref canPress, value); }
    public Task Press() => canPress && action != null ? action() : Task.CompletedTask;

    /// <summary>What a screen reader says when it comes.</summary>
    public string ReadAs => string.Join(" ", new[] { heading, text, then }.Where(s => s.Length > 0));

    public bool SaysTheSame(Notice? o) =>
        o != null && (good, text, heading, Detail, then, button) == (o.IsGood, o.Text, o.Heading, o.Detail, o.Then, o.Button);
}

/// <summary>One of the two places.</summary>
public sealed class PlaceChoice(ListPlace place, Action<ListPlace> choose) : Observable
{
    bool isChosen, isInUse;
    public ListPlace Place => place;
    public string Title => place.Title();
    public string Text => place.Explanation();
    public bool IsChosen
    {
        get => isChosen;
        set { if (value && !isChosen) choose(place); }
    }
    public bool IsInUse { get => isInUse; private set { if (Set(ref isInUse, value)) Raise(nameof(ReadAs)); } }
    public string ReadAs => Title + (isInUse ? ", in use now. " : ". ") + Text;

    internal void Show(bool chosen, bool inUse)
    {
        IsInUse = inUse;
        // Always said again: the radio button may have changed itself.
        isChosen = chosen;
        Raise(nameof(IsChosen));
    }
}

/// <summary>Says what a move does before it happens, and asks whether the
/// to-dos that the other list doesn't have should come along.</summary>
public sealed class MoveQuestion : Observable
{
    bool bring;
    readonly int items, count, skipped;

    /// <summary>`count` is null when it is the same place, with another
    /// address.</summary>
    public MoveQuestion(ListPlace from, ListPlace to, int items, DatabaseAnswer? count, bool upgrades = false)
    {
        Upgrades = upgrades;
        (From, To, this.items) = (from, to, items);
        this.count = count is { Ok: true } ? count.Items : 0;
        skipped = count is { Ok: true } ? count.Skipped : 0;
        LeavesNothing = count is { Ok: true, Items: 0, Skipped: 0 };
        // Chosen beforehand for a list that is new or already shares to-dos
        // with this one, but not for an unrelated one.
        bring = this.count > 0 && (items == 0 || skipped > 0);
        Nothing = count switch
        {
            null => "Nothing is copied by switching. The list you use now stays as it is.",
            // Lists can only be compared once both are up to date.
            { Ok: false } when upgrades => $"Your to-dos stay in {from.Phrase()}. To bring them along, switch first, then use Advanced: copy to-dos from another list.",
            { Ok: false } => $"Your to-dos in {from.Phrase()} can’t be read right now, so they can’t come along. They stay there, and you can copy them later.",
            { Skipped: > 0 } => $"Everything in {from.Phrase()} is already there, so there is nothing to copy.",
            _ => "Your current list has no to-dos to bring along.",
        };
    }

    public ListPlace From { get; }
    public ListPlace To { get; }
    public int Items => items;
    public bool ListWasEmpty => items == 0;
    /// <summary>An older version made the other list; using it here changes
    /// it.</summary>
    public bool Upgrades { get; }
    public string UpgradeText =>
        "An older version of To-do for AI made this list. Using it here updates it, and older versions can’t open it after that: update the app on your other devices too. A backup is saved on this PC first.";
    /// <summary>The list in use was read, and has no to-dos at all.</summary>
    public bool LeavesNothing { get; }

    public string Heading => To switch
    {
        ListPlace.ThisPc => "Switch to the list on this PC?",
        _ => "Switch to the online list?",
    };

    public string There =>
        (To == ListPlace.ThisPc ? "The list on this PC " : "The online list ") + (items == 0 ? "is empty." : $"has {ListPlaces.ToDos(items)}.");

    public bool CanBring => count > 0;
    public string Nothing { get; }

    public bool Bring
    {
        get => bring;
        set { if (Set(ref bring, value)) { Raise(nameof(Leave)); Raise(nameof(Button)); } }
    }
    public bool Leave { get => !bring; set => Bring = !value; }

    string New => skipped > 0 ? "new " : "";
    public string BringTitle => count == 1 ? $"Bring my {New}to-do along" : $"Bring my {count} {New}to-dos along";
    public string BringText =>
        (count == 1 ? "It is copied, and also stays in " : "They are copied, and also stay in ") + From.Phrase() + "."
        + (skipped == 0 ? "" : skipped == 1 ? " 1 more is already there and isn’t copied again." : $" {skipped} more are already there and aren’t copied again.");
    public string LeaveTitle => items == 0 ? "Start with an empty list" : "Only switch";
    public string LeaveText => $"Your to-dos stay in {From.Phrase()}. You can copy them later.";
    public string BringReadAs => BringTitle + ". " + BringText;
    public string LeaveReadAs => LeaveTitle + ". " + LeaveText;
    public string Button => bring ? "Switch and copy" : "Switch";
}

/// <summary>
/// Settings › Your list: where the list is, moving it, and copying from
/// another one (docs/WINDOWS-YOUR-LIST.md). The same flow and words as the
/// Mac's YourListSettings.swift; `todo` does the work.
/// </summary>
public sealed class YourListModel : Observable
{
    readonly IListWork work;
    readonly Func<bool> listIsEmpty;
    ListStatus? status;
    bool busy, changing;
    /// <summary>How many windows show this: Settings, and setup.</summary>
    int opened;
    string working = "";
    ListPlace choice;
    Notice? result, moved, offer;
    MoveQuestion? question;
    DatabaseTarget target = new();
    int offerAsked;

    public YourListModel(IListWork work, Func<bool> listIsEmpty, SyncModel? sync = null)
    {
        Sync = sync ?? new SyncModel(new TodoStore());
        Sync.PropertyChanged += (_, _) => { Raise(nameof(ShowsSync)); if (status != null) ShowStatus(); };
        this.work = work;
        this.listIsEmpty = listIsEmpty;
        Places = ListPlaces.All.Select(p => new PlaceChoice(p, Choose)).ToList();
        Copy = new CopyModel(this);
        target.PropertyChanged += TargetChanged;
        StatusNotice = Describe(null);
        ShowPlaces();
    }

    public IReadOnlyList<PlaceChoice> Places { get; }
    public CopyModel Copy { get; }
    public SyncModel Sync { get; }
    public bool ShowsSync => Current == ListPlace.Online && Sync.IsOn;
    public ListStatus? Status => status;
    public ListPlace Current => status?.Place ?? ListPlace.ThisPc;
    public ListPlace Choice => choice;

    // What is on the page

    public Notice StatusNotice { get; private set; }
    /// <summary>How the last test or switch went.</summary>
    public Notice? Result { get => result; private set { if (Set(ref result, value)) Raise(nameof(HasResult)); } }
    public bool HasResult => result != null;
    /// <summary>How the last move went; stays until something else is chosen.</summary>
    public Notice? Moved { get => moved; private set { if (Set(ref moved, value)) Raise(nameof(HasMoved)); } }
    public bool HasMoved => moved != null && choice == Current;
    /// <summary>The list in use is empty, and the other one has to-dos.</summary>
    public Notice? Offer { get => offer; private set { if (Set(ref offer, value)) Raise(nameof(HasOffer)); } }
    public bool HasOffer => offer != null && choice == Current && !Copy.IsOpen;
    public MoveQuestion? Question { get => question; private set { if (Set(ref question, value)) Raise(nameof(HasQuestion)); } }
    public bool HasQuestion => question != null;

    bool IsKnown => status != null;
    public bool ShowsThisPc => IsKnown && choice == ListPlace.ThisPc && Current != ListPlace.ThisPc;
    public bool ShowsSaved => IsKnown && choice == ListPlace.Online && Current == ListPlace.Online && !changing;
    public bool ShowsMeanwhile => ShowsSaved && status?.Problem != null;
    public bool ShowsOnline => IsKnown && choice == ListPlace.Online && !ShowsSaved;
    public bool ShowsCopy => IsKnown && choice == Current;
    public bool CanCancelChange => changing;

    public DatabaseTarget Target
    {
        get => target;
        private set
        {
            target.PropertyChanged -= TargetChanged;
            target = value;
            target.PropertyChanged += TargetChanged;
            Raise(nameof(Target));
            RaiseReady();
        }
    }

    /// <summary>What is going on: "Testing…", or empty.</summary>
    public string Working { get => working; private set { if (Set(ref working, value)) { Raise(nameof(IsWorking)); RaiseReady(); RaiseWorking(); } } }
    public bool IsWorking => working.Length > 0;
    /// <summary>The copy section shows its own progress.</summary>
    public bool ShowsWorking => IsWorking && !Copy.IsChecking;
    internal void RaiseWorking() => Raise(nameof(ShowsWorking));
    public bool IsFree => !IsWorking && !busy && IsKnown;
    public bool CanChoose => !IsWorking;
    public bool CanUseOnline => IsFree && !target.IsEmpty;

    void RaiseReady()
    {
        Raise(nameof(IsFree)); Raise(nameof(CanChoose)); Raise(nameof(CanUseOnline));
        foreach (var n in new[] { StatusNotice, moved, offer, result })
            if (n != null) n.CanPress = IsFree;
        Copy.RaiseReady();
    }

    void TargetChanged(object? sender, System.ComponentModel.PropertyChangedEventArgs e) => InputChanged();

    void InputChanged()
    {
        if (!IsWorking) Result = null;
        RaiseReady();
    }

    void ShowPlaces()
    {
        foreach (var p in Places) p.Show(p.Place == choice, IsKnown && p.Place == Current);
        foreach (var name in new[] { nameof(Choice), nameof(HasMoved), nameof(HasOffer), nameof(ShowsThisPc), nameof(ShowsSaved), nameof(ShowsMeanwhile),
                     nameof(ShowsOnline), nameof(ShowsCopy), nameof(ShowsSync), nameof(CanCancelChange) })
            Raise(name);
        Copy.RaiseShown();
    }

    // Following `todo status`

    /// <summary>After every status check, and when the app starts or ends
    /// something that may not run beside a switch.</summary>
    public void SetStatus(ListStatus? now, bool isBusy)
    {
        var before = status;
        status = now;
        busy = isBusy;
        ShowStatus();
        if (now != null && (before == null || before.Place != now.Place))
        {
            choice = now.Place;
            changing = false;
            // Go() does this itself when it is done.
            if (!IsWorking)
            {
                Fill();
                Copy.PlaceChanged();
                _ = LookForOther(listIsEmpty());
            }
        }
        else if (now != null && now.OnlineAddress != before?.OnlineAddress)
        {
            // Changed with `todo config set` outside the app.
            if (!IsWorking && !changing && target.Address == target.SavedAddress && target.Password.Length == 0) Fill();
            if (!IsWorking) Copy.PlaceChanged();
        }
        ShowPlaces();
        RaiseReady();
    }

    void ShowStatus()
    {
        var notice = Describe(status);
        if (notice.SaysTheSame(StatusNotice)) return;
        StatusNotice = notice;
        Raise(nameof(StatusNotice));
    }

    /// <summary>The fields as they are saved.</summary>
    void Fill()
    {
        Target = new DatabaseTarget(status?.OnlineAddress);
    }

    /// <summary>One sentence on where the list is now, and whether it works.</summary>
    Notice Describe(ListStatus? s)
    {
        if (s == null) return new Notice(true, "Checking…", icon: Icon.None);
        if (!s.Running)
            return new Notice(false, "Agents can’t save or read to-dos until you start it again. Nothing was lost.", "Your list is stopped.",
                s.ProblemDetail, button: "Start", action: work.StartServer);
        var heading = (s.Place, s.IsFine) switch
        {
            (ListPlace.ThisPc, true) => "Your list is on this PC.",
            (ListPlace.ThisPc, _) => "Can’t open the list on this PC.",
            (ListPlace.Online, true) => string.IsNullOrEmpty(s.Provider) ? "Your list is online." : $"Your list is online, in {s.Provider}.",
            _ => "Can’t open your online list.",
        };
        if (s.Problem is { } problem)
            return new Notice(false, FormModel.Sentence(problem) + (s.Place == ListPlace.Online ? " It keeps trying, and nothing was lost." : ""),
                heading, s.ProblemDetail, button: "Try again", action: work.RestartServer);
        return new Notice(true, s.Place switch
        {
            ListPlace.ThisPc => "Only this computer can use it.",
            // With a copy on this PC it works without a connection too.
            _ => Sync.IsOn ? $"It is kept at {s.Database}." : $"Connected to {s.Database}.",
        }, heading);
    }

    // The user's choices

    public void Choose(ListPlace place)
    {
        if (!CanChoose || Question != null) { ShowPlaces(); return; }
        if (place != choice)
        {
            Result = null;
            if (place != Current) Moved = null;
        }
        choice = place;
        ShowPlaces();
    }

    public void ChangeSaved()
    {
        Target = new DatabaseTarget(status?.OnlineAddress);
        changing = true;
        ShowPlaces();
    }

    public void CancelChange()
    {
        changing = false;
        Result = null;
        ShowPlaces();
    }

    /// <summary>The window was closed: typed passwords don't stay around.</summary>
    public void Closed()
    {
        opened = Math.Max(0, opened - 1);
        if (opened > 0) return; // the other window goes on
        if (IsWorking) return; // Done() does it
        Moved = null;
        Reset();
    }

    /// <summary>A test or switch ended. The window may be closed by now.</summary>
    void Done()
    {
        Working = "";
        if (opened == 0) Reset();
    }

    void Reset()
    {
        Question = null;
        Result = null;
        changing = false;
        choice = Current;
        Fill();
        Copy.Close();
        ShowPlaces();
    }

    /// <summary>The window was opened.</summary>
    public void Opened()
    {
        opened++;
        if (IsKnown && !IsWorking) _ = LookForOther(listIsEmpty());
    }

    // Testing and switching

    public async Task Test()
    {
        if (!IsFree) return;
        try { await Test(choice); }
        finally { Done(); }
    }

    /// <summary>Tests a place and says how it went; null when it can't be
    /// used.</summary>
    async Task<DatabaseAnswer?> Test(ListPlace place)
    {
        Working = "Testing the connection…";
        Result = null;
        var a = await work.TestDatabase(place, TargetFor(place));
        if (!a.Ok)
        {
            Result = Unchanged(a);
            return null;
        }
        if (place == ListPlace.Online)
            Result = new Notice(true, a.Items == 0 ? "Connected. This database has no to-dos yet." : $"Connected. This database already has {ListPlaces.ToDos(a.Items)}.");
        return a;
    }

    DatabaseTarget? TargetFor(ListPlace place) => place == ListPlace.Online ? target : null;

    static string Why(DatabaseAnswer a) => FormModel.Sentence(string.IsNullOrEmpty(a.Message) ? "Something went wrong." : a.Message);

    static Notice Unchanged(DatabaseAnswer a) => new(false, Why(a), detail: a.Detail, then: "Nothing changed; you are still using the same list.");

    /// <summary>"Use this list…": tests it, counts what could come along, and
    /// asks.</summary>
    public async Task Ask() => Question = await Prepare() ?? Question;

    /// <summary>For setup: asks only if the list in use has to-dos, or can't
    /// be read, so that none are left behind silently, or if other devices with
    /// an older version would lose the new list.</summary>
    public async Task AskIfNeeded()
    {
        if (await Prepare() is not { } q) return;
        if (!q.LeavesNothing || q.Upgrades)
        {
            Question = q;
            return;
        }
        await Go(q);
        if (Current == q.To && Moved is { IsGood: true })
            Moved = new Notice(true, q.ListWasEmpty ? "This is a new list, with no to-dos yet." : $"This list already has {ListPlaces.ToDos(q.Items)}.");
    }

    async Task<MoveQuestion?> Prepare()
    {
        if (!IsFree || Question != null) return null;
        var (from, to) = (Current, choice);
        Moved = null;
        try
        {
            if (await Test(to) is not { } a) return null;
            DatabaseAnswer? count = null;
            // One after the other: both may start the database on this PC.
            if (to != from)
            {
                Working = "Counting your to-dos…";
                count = await work.CountNew(to, TargetFor(to));
            }
            // The list was changed elsewhere meanwhile: what the question
            // would say isn't true any more.
            return from == Current && to == choice ? new MoveQuestion(from, to, a.Items, count, a.Upgrade) : null;
        }
        finally { Done(); }
    }

    public void Cancel() => Question = null;

    public async Task Go()
    {
        if (Question is not { } q || !IsFree) return;
        Question = null;
        await Go(q);
    }

    async Task Go(MoveQuestion q, bool leaveUnsent = false)
    {
        if (!IsFree) return;
        Offer = null;
        Working = "Switching…";
        try
        {
            var a = await work.UseDatabase(q.To, TargetFor(q.To), leaveUnsent, q.Upgrades);
            if (a.IsUnsent)
            {
                Result = new Notice(false, Why(a), "Your list isn’t switched yet.", button: "Switch anyway", action: () => Go(q, leaveUnsent: true));
                return;
            }
            if (!a.Ok)
            {
                Result = Unchanged(a);
                return;
            }
            Result = null;
            changing = false;
            Fill();
            ShowPlaces();
            if (q.Bring) await CopyAlong(q.From);
            else Moved = new Notice(true, "Switched. Nothing was copied.");
        }
        finally
        {
            Done();
            Copy.PlaceChanged();
        }
        if (!q.Bring && q.To == Current) await LookForOther(q.ListWasEmpty);
    }

    /// <summary>After a move: brings the to-dos that the list in use doesn't
    /// have yet.</summary>
    async Task CopyAlong(ListPlace from)
    {
        Moved = null;
        Working = "Copying your to-dos…";
        try
        {
            var a = await work.CopyFrom(from, null, dryRun: false);
            Moved = a.Ok
                ? new Notice(true, $"Switched, and copied {ListPlaces.ToDos(a.Items)}.")
                : new Notice(false, $"The list was switched, but your to-dos weren’t copied. They are safe in {from.Phrase()}. {Why(a)}",
                    detail: a.Detail, button: "Try again", action: () => CopyAlong(from));
            if (a.Ok) Copy.PlaceChanged();
        }
        finally { Working = ""; }
    }

    /// <summary>Is the list in use empty while the other one has to-dos?</summary>
    async Task LookForOther(bool isEmpty)
    {
        var asked = ++offerAsked;
        Offer = null;
        if (!isEmpty || status?.Other is not { } from) return;
        var place = Current;
        var a = await work.CopyFrom(from, null, dryRun: true);
        if (asked != offerAsked || place != Current || IsWorking || !a.Ok || a.Items == 0) return;
        Offer = new Notice(true, $"This list is empty. {from.PhraseStart()} has {ListPlaces.ToDos(a.Items)}.", button: "Copy them…", icon: Icon.Info,
            action: () => { Copy.IsOpen = true; return Task.CompletedTask; });
        RaiseReady();
    }

    internal void CopyOpened() => Raise(nameof(HasOffer));

    internal async Task<DatabaseAnswer> RunCopy(ListPlace from, DatabaseTarget? target, bool dryRun)
    {
        if (dryRun) return await work.CopyFrom(from, target, dryRun: true);
        Working = "Copying…";
        try
        {
            var a = await work.CopyFrom(from, target, dryRun: false);
            if (a.Ok) { offerAsked++; Offer = null; }
            return a;
        }
        finally { Working = ""; }
    }
}

/// <summary>Advanced: a one-time copy into the list in use.</summary>
public sealed class CopyModel : Observable
{
    readonly YourListModel page;
    bool isOpen, another, checking;
    DatabaseTarget target = new();
    Notice? notice;
    int count, run;
    bool counted, done, failed;

    public CopyModel(YourListModel page)
    {
        this.page = page;
        target.PropertyChanged += TargetChanged;
    }

    public bool IsOpen
    {
        get => isOpen;
        set
        {
            if (!Set(ref isOpen, value)) return;
            page.CopyOpened();
            Start();
        }
    }

    ListPlace? Other => page.Status?.Other;
    public bool HasOther => Other != null;
    public string OtherTitle => Other?.PhraseStart() ?? "";
    public bool IsOther { get => !another; set => IsAnother = !value; }
    public bool IsAnother
    {
        get => another;
        set
        {
            if (!value && Other == null) return;
            if (!Set(ref another, value)) return;
            Raise(nameof(IsOther));
            Start();
        }
    }
    public DatabaseTarget Target => target;

    public bool IsShown => page.ShowsCopy;
    internal void RaiseShown() => Raise(nameof(IsShown));

    public string Intro => $"A one-time copy into the list you are using now, {(page.Current == ListPlace.Online ? "your online list" : "the one on this PC")}. To copy the other way, switch lists above: your to-dos can come along.";

    public Notice? Notice { get => notice; private set { if (Set(ref notice, value)) Raise(nameof(HasNotice)); } }
    public bool HasNotice => notice != null;
    public bool IsChecking => checking;
    public bool HasButton => !done && !checking && (counted ? count > 0 || another : another || failed);
    public string Button => counted && count > 0 ? $"Copy {ListPlaces.ToDos(count)}" : "Check";
    public bool CanPress => page.IsFree && !checking && !(another && target.IsEmpty);

    internal void RaiseReady() => Raise(nameof(CanPress));

    void ShowAll()
    {
        foreach (var n in new[] { nameof(HasOther), nameof(OtherTitle), nameof(IsOther), nameof(IsAnother), nameof(Intro), nameof(IsChecking), nameof(HasButton), nameof(Button), nameof(CanPress) })
            Raise(n);
        page.RaiseWorking();
    }

    internal void PlaceChanged()
    {
        another = Other == null;
        Start();
    }

    internal void Close()
    {
        NewTarget();
        another = Other == null;
        IsOpen = false;
        Clear();
    }

    void NewTarget()
    {
        target.PropertyChanged -= TargetChanged;
        target = new DatabaseTarget();
        target.PropertyChanged += TargetChanged;
        Raise(nameof(Target));
    }

    void TargetChanged(object? sender, System.ComponentModel.PropertyChangedEventArgs e) => Clear();

    void Clear()
    {
        run++;
        counted = done = failed = checking = false;
        count = 0;
        Notice = null;
        ShowAll();
    }

    /// <summary>The user's own other list is counted at once; another
    /// database needs its address first.</summary>
    void Start()
    {
        Clear();
        if (isOpen && !another && HasOther) _ = Run(dryRun: true);
    }

    public Task Press() => CanPress && HasButton ? Run(dryRun: !(counted && count > 0)) : Task.CompletedTask;

    async Task Run(bool dryRun)
    {
        var from = another ? ListPlace.Online : Other ?? ListPlace.Online;
        var mine = ++run;
        checking = true;
        ShowAll();
        var a = await page.RunCopy(from, another ? target : null, dryRun);
        if (mine != run) return;
        checking = false;
        failed = !a.Ok;
        if (!a.Ok)
        {
            counted = false;
            Notice = new Notice(false, FormModel.Sentence(a.Message ?? "Something went wrong."), detail: a.Detail);
        }
        else if (dryRun)
        {
            (counted, count) = (true, a.Items);
            var projects = a.Projects == 0 ? "" : a.Projects == 1 ? " in 1 project" : $" in {a.Projects} projects";
            Notice = a.Items == 0
                ? new Notice(true, a.Skipped == 0 ? "That list has no to-dos." : "There is nothing new to copy." + Skipped(a), icon: Icon.Info)
                : new Notice(true, $"{ListPlaces.ToDos(a.Items)}{projects} will be added.{Skipped(a)}", then: "The other list is only read.", icon: Icon.Info);
        }
        else
        {
            if (another) NewTarget(); // the password isn't needed any more
            done = true;
            Notice = new Notice(true, $"Copied {ListPlaces.ToDos(a.Items)}.{Skipped(a)}");
        }
        ShowAll();
    }

    static string Skipped(DatabaseAnswer a) =>
        a.Skipped == 0 ? "" : a.Skipped == 1 ? " 1 is already here and stays as it is." : $" {a.Skipped} are already here and stay as they are.";
}
