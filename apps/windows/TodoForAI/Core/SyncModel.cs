using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading.Tasks;

namespace TodoForAI.Core;

/// <summary>How the online list and its copy on this PC are synced: a line
/// under the navigation, and a card in Settings › Your list. The server
/// writes the sentences, so all apps say the same.</summary>
public sealed class SyncModel : Observable
{
    readonly TodoStore store;
    SyncState? state;
    bool working;
    string error = "";

    public SyncModel(TodoStore store)
    {
        this.store = store;
        store.Changed += () => Show(store.Sync);
        Show(store.Sync);
    }

    /// <summary>Tests set the clock.</summary>
    public Func<DateTimeOffset> Now { get; init; } = () => DateTimeOffset.Now;

    /// <summary>Tests call it; otherwise it follows the store.</summary>
    public void Show(SyncState? now)
    {
        if (!ReferenceEquals(state, now))
        {
            state = now;
            // The same card stays, with what was pressed or opened on it.
            var next = (state?.NeedsYou ?? []).Select(c => Changes.FirstOrDefault(o => o.Change.SameAs(c)) ?? new SyncChangeModel(this, c)).ToList();
            if (!next.SequenceEqual(Changes)) Changes = next;
        }
        RaiseAll();
    }

    // Under the navigation

    public bool IsOn => state?.On == true;
    public string Line => !IsOn ? "" : Changes.Count > 0 ? NeedsYouLine(Changes.Count) : state!.Line ?? "";
    public bool HasLine => Line.Length > 0;
    public bool IsTrouble => IsOn && (Changes.Count > 0 || state!.State is "update" or "problem" or "direct");
    public string Tone => IsTrouble ? "NeedsYou" : "";
    public Icon LineIcon => IsTrouble ? Icon.Alert : state?.State == "offline" ? Icon.Offline : Icon.Info;

    public static string NeedsYouLine(int n) => n == 1 ? "1 change needs you" : $"{n} changes need you";

    // In Settings

    public string Heading
    {
        get
        {
            if (!IsOn) return "";
            if (!string.IsNullOrEmpty(state!.Line)) return state.Line;
            if (state.SyncedAt is not { } at) return "Syncing…";
            var when = Wording.When(at, Now());
            return "Synced " + when[..1].ToLowerInvariant() + when[1..];
        }
    }
    public string Text => state?.Problem ?? "Your list is also on this PC, so it works without a connection.";
    public bool CanSync => IsOn && state!.State != "direct" && !working;
    /// <summary>Only when nothing waits here, or it would be lost.</summary>
    public bool CanDownload => CanSync && state!.Waiting == 0 && (state.State is "synced" or "problem");
    public bool IsWorking => working;
    /// <summary>Why the last button didn't work.</summary>
    public string Error => error;
    public bool HasError => error.Length > 0;
    public IReadOnlyList<SyncChangeModel> Changes { get; private set; } = [];
    public bool HasChanges => Changes.Count > 0;
    public string ChangesTitle => NeedsYouLine(Changes.Count);

    public Task SyncNow() => Run(c => c.SyncNow());
    public Task DownloadAgain() => Run(c => c.DownloadAgain());

    internal async Task Run(Func<ApiClient, Task> work)
    {
        if (working || store.Client is not { } c) return;
        working = true;
        error = "";
        RaiseAll();
        try { await work(c); }
        catch (ApiException e) { error = FormModel.Sentence(e.Message); }
        finally { working = false; }
        await store.LoadSync();
        RaiseAll();
    }

    internal Task ReloadList() => store.Refresh();
}

/// <summary>One or more changes that couldn't be made online.</summary>
public sealed class SyncChangeModel(SyncModel page, SyncChange change) : Observable
{
    bool asks;

    public SyncChange Change => change;
    public string Title => change.Title ?? "";
    public bool HasTitle => Title.Length > 0;
    public string Message => change.Message;
    /// <summary>What was done and written here, to read and copy.</summary>
    public string Written => string.Join("\n\n", change.Changes.Select(c => string.IsNullOrEmpty(c.Text) ? c.What : c.What + ":\n" + c.Text));
    public bool CanRestore => change.CanRestore && !asks;
    public bool CanTryAgain => change.CanTryAgain && !asks;
    public string DiscardText => change.CanRestore
        ? "The to-do stays deleted, and what you wrote on this PC is lost. This can’t be undone."
        : "What you wrote on this PC is lost. This can’t be undone.";

    /// <summary>Discard was pressed, and waits for a yes.</summary>
    public bool Asks { get => asks; private set { if (Set(ref asks, value)) RaiseAll(); } }
    public bool AsksNothing => !asks;

    public void AskDiscard() => Asks = true;
    public void Keep() => Asks = false;

    public Task Restore() => page.Run(async c => { await c.RestoreChange(change.Id); await page.ReloadList(); });
    public Task TryAgain() => page.Run(c => c.RetryChange(change.Id));
    public Task Discard() => asks ? page.Run(c => c.DiscardChange(change.Id)) : Task.CompletedTask;
}
