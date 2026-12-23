using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading.Tasks;
using TodoForAI.Core;
using static TodoForAI.Tests.Program;

namespace TodoForAI.Tests;

/// <summary>`todo` with two or three lists, as Settings › Your list sees it.</summary>
sealed class FakeLists : IListWork
{
    public YourListModel Page = null!;
    public ListStatus Now = new(ListPlace.ThisPc, true, "http://127.0.0.1:1");
    public readonly List<string> Calls = [];
    public readonly Dictionary<string, DatabaseAnswer> Answers = [];
    public string LastJson = "";
    public TaskCompletionSource? Gate;
    public bool IsEmpty;

    public YourListModel Open()
    {
        Page = new YourListModel(this, () => IsEmpty);
        Page.Opened();
        Page.SetStatus(Now, false);
        return Page;
    }

    async Task<DatabaseAnswer> Do(string call, DatabaseTarget? target)
    {
        Calls.Add(call);
        if (target != null) LastJson = target.Json;
        if (Gate != null) await Gate.Task;
        else await Task.Yield();
        return Answers.GetValueOrDefault(call) ?? new DatabaseAnswer(true);
    }

    async Task<DatabaseAnswer> Move(string call, DatabaseTarget? target, Func<ListStatus> then)
    {
        Page.SetStatus(Now, true);
        var a = await Do(call, target);
        if (a.Ok) Now = then();
        Page.SetStatus(Now, false);
        return a;
    }

    public Task<DatabaseAnswer> TestDatabase(ListPlace p, DatabaseTarget? t) => Do("test " + p, t);
    public Task<DatabaseAnswer> CountNew(ListPlace p, DatabaseTarget? t) => Do("count " + p, t);
    public Task<DatabaseAnswer> CopyFrom(ListPlace p, DatabaseTarget? t, bool dryRun) => Do((dryRun ? "look " : "copy ") + p, t);
    public Task<DatabaseAnswer> UseDatabase(ListPlace p, DatabaseTarget? t) => Move("use " + p, t, () => p == ListPlace.Online
        ? new ListStatus(p, true, "http://127.0.0.1:1", "db.example.com", "Neon", t!.Address)
        : new ListStatus(p, true, "http://127.0.0.1:1", OnlineAddress: Now.OnlineAddress));
    public Task<DatabaseAnswer> TestShared(string url, string token) => Do($"test {url} {token}", null);
    public Task<DatabaseAnswer> UseShared(string url, string token) => Move($"use {url} {token}", null, () => new ListStatus(ListPlace.Shared, true, url));
    public Task Refresh() { Calls.Add("refresh"); return Task.CompletedTask; }
    public Task StartServer() { Calls.Add("start"); return Task.CompletedTask; }
    public Task RestartServer() { Calls.Add("restart"); return Task.CompletedTask; }
    public string Take() { var s = string.Join(", ", Calls); Calls.Clear(); return s; }
}

static class YourListTests
{
    const string Address = "postgresql://me@db.example.com/x";

    public static async Task All()
    {
        Targets();
        Status();
        await SwitchAndBring();
        await SwitchOnly();
        await Failures();
        await CopyFailsAfterSwitch();
        await SharedList();
        await ChangeSaved();
        await Offer();
        await CopySection();
        await WindowClosed();
        Questions();
        Pausing();
    }

    static void Targets()
    {
        var t = new DatabaseTarget();
        Check(t.IsEmpty && t.IsWhole);
        var raised = 0;
        t.PropertyChanged += (_, e) => { if (e.PropertyName == nameof(t.Address)) raised++; };
        t.Address = "postgresql://me:p%40ss@db.example.com/x?sslmode=require";
        Same(t.Address, "postgresql://me@db.example.com/x?sslmode=require");
        Same(t.Password, "p@ss");
        Same(t.Json, """{"address":"postgresql://me@db.example.com/x?sslmode=require","password":"p@ss"}""");
        Check(!t.ToString().Contains("p@ss"));
        // Pasted again: the text box has the password until it is told.
        raised = 0;
        t.Address = "postgresql://me:other@db.example.com/x?sslmode=require";
        Same(raised, 1);
        Same(t.Password, "other");
        t = new DatabaseTarget { Address = "postgresql://me:[YOUR-PASSWORD]@db.example.com/x" };
        Same(t.Address, "postgresql://me@db.example.com/x");
        Same(t.Password, "");
        // Not a password: the port, and a colon after the @.
        t = new DatabaseTarget { Address = "postgresql://me@db.example.com:5432/x" };
        Same(t.Address, "postgresql://me@db.example.com:5432/x");
        t.Address = "me:x@y"; // no scheme yet
        Same(t.Address, "me:x@y");
        // A password with an @ that wasn't escaped.
        t = new DatabaseTarget { Address = "postgresql://me:a@b@db.example.com/x" };
        Same(t.Password, "a@b");
        Same(t.Address, "postgresql://me@db.example.com/x");
        t.Password = null!;
        Same(t.Password, "");

        t = new DatabaseTarget { UsesParts = true, Host = "h", User = "u", Database = "d" };
        Same(t.Json, """{"host":"h","user":"u","database":"d"}""");
        t.Port = " 6543 ";
        Check(t.Json.Contains("\"port\":6543"));
        t.Port = "abc";
        Check(t.Json.Contains("\"port\":-1"));
        t = new DatabaseTarget(Address);
        Same(t.PasswordHint, "Saved (leave empty to keep)");
        t.Address += "y";
        Same(t.PasswordHint, "Moves here when you paste the address");
    }

    static void Status()
    {
        var f = new FakeLists();
        var m = new YourListModel(f, () => false);
        Same(m.StatusNotice.Text, "Checking…");
        Check(!m.IsFree && !m.ShowsCopy);
        Same(ListPlaces.From("local", "local"), ListPlace.ThisPc);
        Same(ListPlaces.From("local", null), ListPlace.ThisPc);
        Same(ListPlaces.From("local", "db.example.com"), ListPlace.Online);
        Same(ListPlaces.From("remote", null), ListPlace.Shared);

        void Says(ListStatus s, bool good, string heading, string text, string button)
        {
            m.SetStatus(s, false);
            Same(m.StatusNotice.IsGood, good);
            Same(m.StatusNotice.Heading, heading);
            Same(m.StatusNotice.Text, text);
            Same(m.StatusNotice.Button, button);
        }
        var pc = new ListStatus(ListPlace.ThisPc, true, "http://127.0.0.1:1");
        var online = pc with { Place = ListPlace.Online, Database = "db.example.com", Provider = "Neon" };
        var shared = pc with { Place = ListPlace.Shared, ServerUrl = "https://todo.example.com" };
        Says(pc, true, "Your list is on this PC.", "Only this computer can use it.", "");
        Says(pc with { Running = false }, false, "Your list is stopped.", "Agents can’t save or read to-dos until you start it again. Nothing was lost.", "Start");
        _ = m.StatusNotice.Press();
        Same(f.Take(), "start");
        Says(online, true, "Your list is online, in Neon.", "Connected to db.example.com.", "");
        Says(online with { Provider = null }, true, "Your list is online.", "Connected to db.example.com.", "");
        Says(online with { Problem = "It doesn't answer.", ProblemDetail = "dial tcp" }, false, "Can’t open your online list.",
            "It doesn't answer. It keeps trying, and nothing was lost.", "Try again");
        Check(m.StatusNotice.HasDetail && m.ShowsMeanwhile);
        // The same news again keeps the notice, with its open details.
        var notice = m.StatusNotice;
        notice.ShowsDetail = true;
        m.SetStatus(online with { Problem = "It doesn't answer.", ProblemDetail = "dial tcp" }, false);
        Check(ReferenceEquals(notice, m.StatusNotice));
        m.SetStatus(online with { Problem = "It doesn't answer.", ProblemDetail = "dial tcp" }, true);
        Check(!notice.CanPress);
        _ = notice.Press();
        Same(f.Take(), "");
        m.SetStatus(online with { Problem = "It doesn't answer.", ProblemDetail = "dial tcp" }, false);
        _ = notice.Press();
        Same(f.Take(), "restart");
        Says(shared, true, "You are using a shared list.", "Connected to https://todo.example.com.", "");
        Says(shared with { Running = false }, false, "Can’t reach your shared list.", "https://todo.example.com doesn’t answer.", "Try again");
        _ = m.StatusNotice.Press();
        Same(f.Take(), "refresh");
        Check(!m.ShowsCopy && m.ShowsShared);
    }

    static async Task SwitchAndBring()
    {
        var f = new FakeLists();
        var m = f.Open();
        Check(m.Places[0].IsChosen && m.Places[0].IsInUse && !m.ShowsThisPc && m.ShowsCopy);
        m.Places[1].IsChosen = true;
        Same(m.Choice, ListPlace.Online);
        Check(!m.Places[0].IsChosen && m.Places[0].IsInUse && m.ShowsOnline && !m.ShowsCopy && !m.CanUseOnline);
        m.Target.Address = "postgresql://me:secret@db.example.com/x";
        Check(m.CanUseOnline);
        f.Answers["count Online"] = new(true, Items: 3);
        await m.Ask();
        Same(f.Take(), "test Online, count Online");
        Check(f.LastJson.Contains("secret"));
        var q = m.Question!;
        Same(q.Heading, "Switch to the online list?");
        Same(q.There, "The online list is empty.");
        Same(q.BringTitle, "Bring my 3 to-dos along");
        Same(q.Button, "Switch and copy");
        Check(q.CanBring && q.Bring && !q.Leave);
        // The places can't be changed under the question.
        m.Choose(ListPlace.Shared);
        Same(m.Choice, ListPlace.Online);
        m.Cancel();
        Check(!m.HasQuestion && f.Take() == "" && f.Now.Place == ListPlace.ThisPc);

        await m.Ask();
        f.Take();
        f.Answers["copy ThisPc"] = new(true, Items: 3);
        f.Gate = new();
        var go = m.Go();
        Same(m.Working, "Switching…");
        Check(!m.CanChoose && !m.IsFree && !m.HasQuestion);
        m.Choose(ListPlace.ThisPc);
        Same(m.Choice, ListPlace.Online);
        f.Gate.SetResult(); f.Gate = null;
        await go;
        Same(f.Take(), "use Online, copy ThisPc");
        Same(m.Moved!.Text, "Switched, and copied 3 to-dos.");
        Check(m.HasMoved && m.ShowsSaved && m.Places[1].IsInUse && m.IsFree && !m.HasResult);
        Same(m.Target.Password, "", "the password is forgotten");
        Same(m.Target.PasswordHint, "Saved (leave empty to keep)");
        m.Choose(ListPlace.ThisPc);
        Check(!m.HasMoved && m.ShowsThisPc);
    }

    static async Task SwitchOnly()
    {
        var f = new FakeLists { Now = new(ListPlace.Online, true, "u", "db.example.com", null, Address) };
        var m = f.Open();
        m.Choose(ListPlace.ThisPc);
        f.Answers["test ThisPc"] = new(true, Items: 5);
        f.Answers["count ThisPc"] = new(true, Items: 2);
        await m.Ask();
        Check(!m.HasResult, "nothing to say about this PC's own list");
        Check(!m.Question!.Bring, "not chosen beforehand for an unrelated list");
        Same(m.Question.LeaveTitle, "Only switch");
        Same(m.Question.Button, "Switch");
        f.Take();
        await m.Go();
        Same(f.Take(), "use ThisPc");
        Same(m.Moved!.Text, "Switched. Nothing was copied.");
        Same(m.Current, ListPlace.ThisPc);
    }

    static async Task Failures()
    {
        var f = new FakeLists();
        var m = f.Open();
        m.Choose(ListPlace.Online);
        await m.Ask(); // nothing typed: the buttons are off, but Ask only tests
        f.Take();
        m.Cancel();
        m.Target.Address = Address;
        f.Answers["test Online"] = new(false, Code: "wrong_password", Message: "The password is wrong.", Detail: "FATAL: 28P01");
        await m.Ask();
        Same(f.Take(), "test Online");
        Check(!m.HasQuestion);
        Same(m.Result!.Text, "The password is wrong.");
        Same(m.Result.Then, "Nothing changed; you are still using the same list.");
        Same(m.Result.Detail, "FATAL: 28P01");
        m.Target.Password = "x";
        Check(!m.HasResult, "typing takes the result away");
        f.Answers["test Online"] = new(true, Items: 24);
        await m.Test();
        Same(m.Result!.Text, "Connected. This database already has 24 to-dos.");
        f.Answers["use Online"] = new(false, Message: "The database stopped answering.");
        await m.Ask();
        await m.Go();
        Same(m.Result!.Text, "The database stopped answering.");
        Check(m.Current == ListPlace.ThisPc && m.Choice == ListPlace.Online && !m.HasMoved && m.IsFree);
        Same(m.Target.Address, Address, "what was typed stays");
        Same(m.Target.Password, "x");
        // The own to-dos can't be read: say so, and switch without them.
        f.Answers["count Online"] = new(false, Message: "no");
        await m.Ask();
        Check(!m.Question!.CanBring && m.Question.Nothing.StartsWith("Your to-dos in the list on this PC can’t be read right now"));
    }

    static async Task CopyFailsAfterSwitch()
    {
        var f = new FakeLists();
        var m = f.Open();
        m.Choose(ListPlace.Online);
        m.Target.Address = Address;
        f.Answers["count Online"] = new(true, Items: 1);
        f.Answers["copy ThisPc"] = new(false, Message: "The database stopped answering.", Detail: "EOF");
        await m.Ask();
        Same(m.Question!.BringTitle, "Bring my to-do along");
        f.Take();
        await m.Go();
        Same(m.Moved!.Text, "The list was switched, but your to-dos weren’t copied. They are safe in the list on this PC. The database stopped answering.");
        Check(!m.Moved.IsGood && m.Moved.HasDetail && m.Moved.CanPress);
        f.Answers["copy ThisPc"] = new(true, Items: 1);
        await m.Moved.Press();
        Same(m.Moved!.Text, "Switched, and copied 1 to-do.");
        Same(f.Take(), "use Online, copy ThisPc, copy ThisPc");
    }

    static async Task SharedList()
    {
        var f = new FakeLists();
        var m = f.Open();
        m.Choose(ListPlace.Shared);
        Check(m.ShowsShared && !m.CanUseShared);
        m.Url = " https://todo.example.com ";
        Check(!m.CanUseShared, "a token is needed");
        m.Token = "t";
        Check(m.CanUseShared);
        await m.Test();
        Same(m.Result!.Text, "Connected.");
        await m.Ask();
        Same(m.Question!.There, "The shared list is separate from yours.");
        Same(m.Question.Nothing, "Nothing is copied by switching. The list you use now stays as it is.");
        await m.Go();
        Same(f.Take(), "test https://todo.example.com t, test https://todo.example.com t, use https://todo.example.com t");
        Same(m.Current, ListPlace.Shared);
        Check(m.Token.Length == 0 && m.CanUseShared && !m.ShowsCopy);
        Same(m.TokenHint, "Saved (leave empty to keep)");
        m.Choose(ListPlace.ThisPc);
        await m.Ask();
        Same(m.Question!.Nothing, "Nothing is copied by switching. The shared list stays as it is.");
        Same(f.Take(), "test ThisPc");
        await m.Go();
        Same(m.Current, ListPlace.ThisPc);
    }

    static async Task ChangeSaved()
    {
        var f = new FakeLists { Now = new(ListPlace.Online, true, "u", "db.example.com", null, Address) };
        var m = f.Open();
        Check(m.ShowsSaved && !m.ShowsOnline);
        m.ChangeSaved();
        Check(!m.ShowsSaved && m.ShowsOnline && m.CanCancelChange);
        Same(m.Target.Address, Address);
        m.Target.Password = "new";
        m.SetStatus(f.Now, false); // the check every 15 seconds
        Same(m.Target.Password, "new");
        Check(m.ShowsOnline);
        m.CancelChange();
        Check(m.ShowsSaved);
        m.ChangeSaved();
        Same(m.Target.Password, "");
        await m.Ask();
        Same(f.Take(), "test Online");
        Same(m.Question!.Nothing, "Nothing is copied by switching. The list you use now stays as it is.");
        await m.Go();
        Check(m.ShowsSaved && !m.CanCancelChange && m.HasMoved);
    }

    static async Task Offer()
    {
        var f = new FakeLists { IsEmpty = true, Now = new(ListPlace.Online, true, "u", "db.example.com", null, Address) };
        f.Answers["look ThisPc"] = new(true, Items: 3);
        var m = f.Open();
        await Until(() => m.HasOffer);
        Same(m.Offer!.Text, "This list is empty. The list on this PC has 3 to-dos.");
        await m.Offer.Press();
        Check(m.Copy.IsOpen && !m.HasOffer);
        f = new FakeLists { IsEmpty = true };
        m = f.Open();
        await Task.Delay(20);
        Same(f.Take(), "", "no other list to look in");
    }

    static async Task CopySection()
    {
        var f = new FakeLists { Now = new(ListPlace.Online, true, "u", "db.example.com", null, Address) };
        f.Answers["look ThisPc"] = new(true, Items: 3, Skipped: 1, Projects: 2);
        f.Answers["copy ThisPc"] = new(true, Items: 3, Skipped: 1);
        var m = f.Open();
        var c = m.Copy;
        Check(c.HasOther && c.IsOther && c.OtherTitle == "The list on this PC");
        Same(f.Take(), "");
        c.IsOpen = true;
        await Until(() => c.HasNotice);
        Same(c.Notice!.Text, "3 to-dos in 2 projects will be added. 1 is already here and stays as it is.");
        Same(c.Button, "Copy 3 to-dos");
        await c.Press();
        Same(c.Notice!.Text, "Copied 3 to-dos. 1 is already here and stays as it is.");
        Check(!c.HasButton);
        Same(f.Take(), "look ThisPc, copy ThisPc");

        c.IsAnother = true;
        Check(!c.HasNotice && c.HasButton && !c.CanPress);
        Same(c.Button, "Check");
        c.Target.Address = "postgresql://me:pw@else.example.com/x";
        Check(c.CanPress);
        f.Answers["look Online"] = new(false, Message: "It doesn’t answer.", Detail: "tcp");
        await c.Press();
        Check(!c.Notice!.IsGood && c.HasButton && c.Notice.HasDetail);
        f.Answers["look Online"] = new(true, Items: 1);
        await c.Press();
        Same(c.Button, "Copy 1 to-do");
        c.Target.Address += "2";
        Check(!c.HasNotice && c.Button == "Check", "another address needs another check");
        await c.Press();
        f.Answers["copy Online"] = new(true, Items: 1);
        await c.Press();
        Same(c.Notice!.Text, "Copied 1 to-do.");
        Same(c.Target.Password, "", "the password is forgotten");

        // An answer that comes after another choice is ignored.
        f.Gate = new();
        c.IsOther = true;
        c.IsAnother = true;
        f.Gate.SetResult(); f.Gate = null;
        await Task.Delay(20);
        Check(!c.HasNotice && !c.IsChecking);

        // Without an online list before, only another database is left.
        m = new FakeLists().Open();
        Check(!m.Copy.HasOther && m.Copy.IsAnother);
        m.Copy.IsOther = true;
        Check(m.Copy.IsAnother);
    }

    static async Task WindowClosed()
    {
        var f = new FakeLists();
        var m = f.Open();
        m.Choose(ListPlace.Online);
        m.Target.Address = Address;
        m.Target.Password = "secret";
        m.Closed();
        Check(m.Choice == ListPlace.ThisPc && m.Target.Password == "" && m.Target.IsEmpty);
        // Closed while it switches: the result is there the next time.
        m.Opened();
        m.Choose(ListPlace.Online);
        m.Target.Address = Address;
        f.Answers["count Online"] = new(true, Items: 2);
        f.Answers["copy ThisPc"] = new(false, Message: "It stopped.");
        await m.Ask();
        f.Gate = new();
        var go = m.Go();
        m.Closed();
        Check(m.IsWorking);
        f.Gate.SetResult(); f.Gate = null;
        await go;
        m.Opened();
        Check(m.HasMoved && m.Moved!.Text.Contains("They are safe in") && m.Current == ListPlace.Online);
    }

    static void Questions()
    {
        MoveQuestion Q(int items, int fresh, int skipped) => new(ListPlace.Online, ListPlace.ThisPc, items, new DatabaseAnswer(true, fresh, skipped));
        var q = Q(4, 1, 3);
        Check(q.Bring);
        Same(q.BringTitle, "Bring my new to-do along");
        Same(q.BringText, "It is copied, and also stays in your online list. 3 more are already there and aren’t copied again.");
        Same(q.LeaveText, "Your to-dos stay in your online list. You can copy them later.");
        q.Leave = true;
        Same(q.Button, "Switch");
        Same(Q(4, 2, 1).BringTitle, "Bring my 2 new to-dos along");
        Same(Q(4, 0, 4).Nothing, "Everything in your online list is already there, so there is nothing to copy.");
        Same(Q(4, 0, 0).Nothing, "Your current list has no to-dos to bring along.");
        Same(Q(1, 0, 0).There, "The list on this PC has 1 to-do.");
        Same(Q(0, 2, 0).LeaveTitle, "Start with an empty list");
    }

    /// <summary>The list window during a switch.</summary>
    static void Pausing()
    {
        var store = new TodoStore();
        var m = new MainModel(store, new FakeShell());
        var here = new Endpoint("http://127.0.0.1:9", "x", true);
        store.ConnectTo(here);
        var first = store.Generation;
        store.Pause();
        Check(store.Client == null && !store.CanChange);
        store.Resume();
        Check(store.Client != null);
        store.ConnectTo(here);
        Same(store.Generation, first, "the same list goes on");
        m.NewItem();
        var form = (FormModel)m.Dialog!;
        form.Title = "Keep me";
        store.Pause();
        store.Resume();
        store.ConnectTo(here, "db.example.com");
        Same(store.Generation, first + 1, "the same server with another database is another list");
        Check(m.Dialog == form && form.Title == "Keep me", "a new to-do being typed stays");
        store.ConnectTo(null);
        store.Close();
    }
}
