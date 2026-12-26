using System;
using System.Collections.Generic;
using System.Collections.ObjectModel;
using System.Collections.Specialized;
using System.Globalization;
using System.IO;
using System.Linq;
using TodoForAI.Core;
using static TodoForAI.Tests.Program;

namespace TodoForAI.Tests;

static class LogicTests
{
    static readonly Author Claude = new("agent", "claude-code");
    static readonly Author Codex = new("agent", "codex");
    static readonly Author Person = new("human", "sam");

    public static void All()
    {
        Config();
        Sse();
        Words();
        Questions();
        QuestionRecords();
        Times();
        Md();
        Icons();
        Sync();
        Screens();
        Toasts();
        SetupAgents();
        Layouts();
        SignIn();
        Timeline();
        Activity();
        Diffs();
    }

    /// <summary>The Progress section. The same cases as in the Mac app's
    /// CoreTests.</summary>
    static void Timeline()
    {
        var t0 = new DateTimeOffset(2026, 12, 20, 10, 0, 0, TimeSpan.Zero);
        DateTimeOffset At(double s) => t0.AddSeconds(s);
        ProgressEntry P(double s, string step, string? note = null, Author? by = null) => new(At(s), by ?? Claude, step, note);
        var item = I("open", P(0, "created"), P(10, "pulled"), P(20, "Built"), P(20, "Built"), P(30, "done")) with
        {
            CreatedAt = t0,
            UpdatedAt = At(30),
            UpdatedBy = Codex,
            ContextVersion = 3,
            Tags = ["a", "b"],
            ContextVersions = [new(1, Claude, t0), new(2, Person, At(15)), new(3, Claude, At(30))],
        };
        var d = new DetailModel("td_1");
        d.Show(item, "open", "sam", At(60 * 60 * 24 * 2));
        Same(string.Join("|", d.Steps.Select(s => s.What)),
            "Marked as done|Changed the context|Built|Built|Changed the context|Started|Created this to-do");
        Same(d.Steps[4].By, "by you");
        Same(d.Steps[0].When, "2 days ago");
        Same(d.Facts, "Normal priority · Tags: a, b");
        Same(d.Changed, "Last changed by Codex, 2 days ago");
        Same(d.EarlierLabel, "Earlier versions (2)");
        Check(d.HasEarlierVersions && !d.HasMoreSteps);

        // Notes that came with the to-do aren't a change; first ones written later are.
        d.Show(item with { ContextVersion = 1, ContextVersions = [new(1, Claude, t0)] }, "open", "sam", t0);
        Check(d.Steps.Count == 5 && !d.HasEarlierVersions);
        d.Show(item with { ContextVersion = 1, ContextVersions = [new(1, Claude, At(5))] }, "open", "sam", t0);
        Same(d.Steps[4].What, "Changed the context");

        // Ten are shown, with no button; with eleven there is one.
        var many = Enumerable.Range(0, 10).Select(n => P(n, "Step " + n)).ToArray();
        d = new DetailModel("td_1");
        d.Show(I("open", many), "open", "sam", t0);
        Check(d.Steps.Count == 10 && !d.HasMoreSteps);
        many = [.. many, P(10, "Step 10", new string('x', 401), Claude with { SessionName = " Fix sync " })];
        d.Show(I("open", many), "open", "sam", t0);
        Check(d.Steps.Count == 10 && d.HasMoreSteps && d.Steps[0].What == "Step 10" && d.StepsLabel == "Show more");
        d.StepsExpanded = true;
        Check(d.Steps.Count == 11 && d.StepsLabel == "Show less");
        // What was opened stays open when something new comes.
        var row = d.Steps[0];
        Same(row.Chat, "Chat: Fix sync");
        Check(row is { IsLong: true, NoteCut: true, MoreLabel: "Show more" });
        row.Expanded = true;
        Check(row is { IsLong: true, NoteCut: false, MoreLabel: "Show less" });
        d.Show(I("open", [.. many, P(11, "Step 11")]), "open", "sam", t0);
        Check(d.Steps.Count == 12 && d.Steps[1] == row && row is { Expanded: true, IsNewest: false } && d.Steps[0].IsNewest);

        Check(!Wording.IsLong(new string('x', 400)) && Wording.IsLong(new string('x', 401)));
        Check(!Wording.IsLong(string.Concat(Enumerable.Repeat("x\r\n", 6))) && Wording.IsLong(string.Concat(Enumerable.Repeat("x\r\n", 7))));
        Check(!Wording.IsLong(string.Concat(Enumerable.Repeat("😀", 400))), what: "an emoji counts once");
        Same(Wording.StepText(P(0, "created"), "handoff"), "Created this handoff");

        // Links say who added them; a sibling has nobody.
        d.Show(item with { Links = [new("after", "td_2", "API", "todo", "open", 0, Codex, t0), new("sibling", "td_3", "Pages", "todo", "open")] }, "open", "sam", t0);
        Same(string.Join("|", d.Links.Select(l => l.Added)), "Added by Codex, Just now|");

        // The user's notes and an answer.
        d.Show(item with { Notes = new string('n', 401), Questions = [new("q_1", "td_1", "Short?", "answered", Claude, t0, new string('a', 401), Person, t0)] }, "open", "sam", t0);
        Check(d is { NotesLong: true, NotesCut: true });
        d.NotesExpanded = true;
        Check(!d.NotesCut && d.NotesLabel == "Show less");
        Check(d.Asked.Single() is { IsLong: true, QuestionCut: false, AnswerCut: true });
    }

    static void Activity()
    {
        List<ActivityEntry> A(int from, int to) => Enumerable.Range(from, to - from).Reverse()
            .Select(n => new ActivityEntry(DateTimeOffset.UnixEpoch.AddSeconds(n), Claude, "td_1", "T", "todo", "progress", n.ToString())).ToList();
        Check(ActivityEntry.Merge(A(150, 250), A(0, 248)).SequenceEqual(A(0, 250)));
        // More than a page is new: what lies between isn't known.
        Check(ActivityEntry.Merge(A(150, 250), A(0, 120)).SequenceEqual(A(150, 250)));
        // Less than a page is everything there is.
        Check(ActivityEntry.Merge(A(0, 5), A(0, 9)).SequenceEqual(A(0, 5)));
        Same(Wording.ActivityText(new(DateTimeOffset.UnixEpoch, Claude, "td_1", "T", "todo", "context", Version: 2)), "Changed the context");
        Same(Wording.ActivityText(new(DateTimeOffset.UnixEpoch, Claude, "td_1", "T", "handoff", "progress", "created")), "Created this handoff");
    }

    static void Diffs()
    {
        static string D(string a, string b) => string.Join("|", DiffLine.Between(a, b).Select(l => l.Mark + l.Text));
        Same(D("", ""), "");
        Same(D("", "a\nb"), "+a|+b");
        Same(D("a\nb", ""), "−a|−b");
        Same(D("a\nb\nc", "a\nb\nc"), "a|b|c");
        Same(D("a\nb\nc", "a\nx\nc\nd"), "a|−b|+x|c|+d");
        Same(D("a\r\nb", "a\nb"), "a|b");
        // Any two texts: both come back out of it, and nothing shorter exists
        // than what a slow, simple way finds.
        var random = new Random(7);
        for (var i = 0; i < 400; i++)
        {
            string Any() => string.Join("\n", Enumerable.Range(0, random.Next(1, 12)).Select(_ => "abcd"[random.Next(4)]));
            string a = Any(), b = Any();
            var lines = DiffLine.Between(a, b);
            Same(string.Join("\n", lines.Where(l => !l.IsAdded).Select(l => l.Text)), a);
            Same(string.Join("\n", lines.Where(l => !l.IsRemoved).Select(l => l.Text)), b);
            Same(lines.Count(l => l.Change == LineChange.Same), Common(a.Split('\n'), b.Split('\n')));
        }
        // Two long texts with nothing in common don't take forever.
        var clock = System.Diagnostics.Stopwatch.StartNew();
        var long1 = string.Join("\n", Enumerable.Range(0, 20000));
        var long2 = string.Join("\n", Enumerable.Range(20000, 20000));
        Same(DiffLine.Between(long1, long2).Count, 40000);
        Check(clock.ElapsedMilliseconds < 3000, clock.ElapsedMilliseconds + " ms");

        static int Common(string[] a, string[] b)
        {
            var best = new int[a.Length + 1, b.Length + 1];
            for (var i = 1; i <= a.Length; i++)
                for (var j = 1; j <= b.Length; j++)
                    best[i, j] = a[i - 1] == b[j - 1] ? best[i - 1, j - 1] + 1 : Math.Max(best[i - 1, j], best[i, j - 1]);
            return best[a.Length, b.Length];
        }
    }

    /// <summary>Opening at sign-in: added once, then the user's choice.</summary>
    static void SignIn()
    {
        const string ours = "\"C:\\app\\TodoForAI.exe\" --background";
        Check(StartAtSignIn.ShouldWrite(false, null, ours), what: "the first launch adds the entry");
        Check(!StartAtSignIn.ShouldWrite(true, null, ours), what: "a removed entry stays removed");
        Check(StartAtSignIn.ShouldWrite(true, "\"C:\\app\\TodoForAI.exe\"", ours), what: "an entry that would open a window is corrected");
        Check(!StartAtSignIn.ShouldWrite(false, ours, ours), what: "an entry that is right is left alone");
        Check(!StartAtSignIn.IsBlocked(null) && !StartAtSignIn.IsBlocked([]), what: "never switched in Windows");
        Check(!StartAtSignIn.IsBlocked([2, 0, 0]) && !StartAtSignIn.IsBlocked([6, 0, 0]), what: "on in Task Manager");
        Check(StartAtSignIn.IsBlocked([3, 0, 0, 0, 9]) && StartAtSignIn.IsBlocked([7]), what: "off in Task Manager");
    }

    /// <summary>Questions as records of their own (0.6), and links.</summary>
    static void QuestionRecords()
    {
        var t = DateTimeOffset.Now;
        ItemQuestion Q(string id, string text, string status = "open", string? answer = null, Author? by = null, bool behalf = false) =>
            new(id, "td_1", text, status, Claude, t, answer, by, by == null ? null : t, behalf);
        Item With(string status, params ItemQuestion[] qs) => new("td_1", "todo", "T", null, null, status, "normal", null, null, null, Claude, Claude, t, t, 0, "",
            [new(t, Claude, "Shared", "Right?")], [.. qs], [new("parent", "td_2", "Shop", "todo", "done"), new("after", "td_3", "API", "todo", "in_progress"), new("related", "td_4", "Docs", "todo", "open", 1)]);

        Same(Wording.GroupOf("in_progress", 1), Group.NeedsYou);
        Same(Wording.GroupOf("in_progress", 0), Group.Running);
        Same(Wording.GroupOf("done", 1), Group.Done);
        Same(Wording.StatusName("cancelled", Group.Done), "Cancelled");
        Same(string.Join(",", new[] { "parent", "child", "sibling", "after", "before", "related" }.Select(Wording.RelationName)),
            "Parent,Child,Sibling,Comes after,Comes before,Related");
        Same(Wording.AnsweredBy(Q("q", "?", "answered", "a", Person), "sam"), "You answered");
        Same(Wording.AnsweredBy(Q("q", "?", "answered", "a", Codex, true), "sam"), "Codex answered for you");

        var item = With("in_progress", Q("q_1", "Stripe or Paddle?"), Q("q_2", "Which currency?"),
            Q("q_3", "Dark?", "answered", "No", Person), Q("q_4", "Old?", "closed"));
        Same(Wording.NeedsLine(item), "2 questions: Stripe or Paddle?");
        Same(item.ToSummary(0).OpenQuestions, 2);
        Same(Wording.RowStatus(item.ToSummary(0), "in_progress", item.Progress, false, item.Questions), "2 questions: Stripe or Paddle?");
        Same(Wording.NeedsLine(With("blocked")), "Right?");

        var d = new DetailModel("td_1");
        d.Show(item, "in_progress", "sam", t);
        Same(string.Join("|", d.Asking), "Claude Code is asking. Stripe or Paddle?|Claude Code is asking. Which currency?");
        Check(d.Meta.StartsWith("Needs you, "), d.Meta);
        Same(string.Join("|", d.Asked.Select(a => $"{a.Question} {a.Answer} {a.By} {a.CanChange}")),
            "Dark? No You answered, Just now True|Old?  Closed without an answer False");
        Same(d.AskedTitle, "Earlier questions");
        Same(string.Join("|", d.Links), "Parent: Shop, Done|Comes after: API, Running|Related: Docs, Needs you");
        d.Show(item with { Questions = [Q("q_4", "Old?", "closed") with { ClosedAt = t.AddMinutes(-5) }] }, "in_progress", "sam", t);
        Same(d.Asked.Single().By, "Closed without an answer, 5 min ago");
        d.Show(item, "in_progress", "sam", t);
        // What is being typed for one question stays while another is answered.
        var second = d.Asking[1];
        second.Reply = "EUR";
        d.Show(With("in_progress", Q("q_1", "Stripe or Paddle?", "answered", "Stripe", Person), Q("q_2", "Which currency?")), "in_progress", "sam", t);
        Check(d.Asking.Single() == second && second.Reply == "EUR" && d.Asked.Count == 1);
        // Changing an answer starts from the old one.
        d.Changing = "q_1";
        d.Show(d.Item!, "in_progress", "sam", t);
        Check(d.Asking.Count == 2 && d.Asked.Count == 0 && d.Asking[1] is { IsChange: true, Reply: "Stripe", Heading: "Claude Code asked" });
        d.Changing = null;
        d.Show(d.Item!, "in_progress", "sam", t);
        Check(d.Asking.Count == 1 && d.Asked.Count == 1);
        // Blocked without a question of its own: one card, for the to-do.
        d.Show(With("blocked"), "blocked", "sam", t);
        Check(d.Asking.Single() is { QuestionId: null, Text: "Right?" });
        // Finished: nothing to answer or change.
        d.Show(With("done", Q("q_3", "Dark?", "answered", "No", Person)), "done", "sam", t);
        Check(!d.IsAsking && !d.Asked.Single().CanChange);
        // Half an answer, Mark as done, Undo: the text is still there, also
        // while the to-do is open again but its question isn't yet.
        d = new DetailModel("td_1");
        var asks = With("in_progress", Q("q_1", "Stripe or Paddle?"), Q("q_3", "Dark?", "answered", "No", Person));
        var closed = With("done", Q("q_1", "Stripe or Paddle?", "closed"), Q("q_3", "Dark?", "answered", "No", Person));
        d.Show(asks, "in_progress", "sam", t);
        d.Asking[0].Reply = "Stri";
        d.Changing = "q_3";
        d.Show(asks, "in_progress", "sam", t);
        d.Asking[1].Reply = "No, li";
        d.Show(asks, "done", "sam", t);
        Check(!d.IsAsking && d.IsDone);
        d.Show(closed, "done", "sam", t);
        d.Show(closed, "in_progress", "sam", t);
        d.Show(asks, "in_progress", "sam", t);
        Same(string.Join("|", d.Asking.Select(c => $"{c.Key} {c.IsChange} {c.Reply}")), "q_1 False Stri|q_3 True No, li");
        // The same for a blocked one without a question of its own.
        d = new DetailModel("td_1");
        d.Show(With("blocked"), "blocked", "sam", t);
        d.Reply = "Ye";
        d.Show(With("done"), "done", "sam", t);
        d.Show(With("blocked"), "blocked", "sam", t);
        Same(d.Reply, "Ye");
        // Answered elsewhere: its text goes.
        d = new DetailModel("td_1");
        d.Show(asks, "in_progress", "sam", t);
        d.Reply = "Stri";
        d.Show(With("in_progress", Q("q_1", "Stripe or Paddle?", "answered", "Paddle", Person)), "in_progress", "sam", t);
        d.Show(asks, "in_progress", "sam", t);
        Same(d.Reply, "");
        // An answer from a notification waits for its box; without one it isn't lost.
        d = new DetailModel("td_1");
        d.KeepReply("q_2", "EUR", "Offline.");
        Check(d.TakeLostReply() == null);
        d.Show(item, "in_progress", "sam", t);
        Check(d.Asking[1] is { Reply: "EUR", ReplyError: "Offline." } && d.Asking[0].Reply == "" && d.TakeLostReply() == null);
        d.KeepReply("q_4", "Late", "Closed.");
        Same(d.TakeLostReply(), "Late");
    }

    /// <summary>What "Set up" connects is what the first screen shows.</summary>
    static void SetupAgents()
    {
        AgentStatus A(string id, bool installed, bool configured, bool needsGuide = false) => new(id, id, installed, configured, "", null, needsGuide);
        var agents = new List<AgentStatus> { A("claude-code", true, true), A("codex", true, false), A("antigravity", false, false), A("antigravity-ide", true, true, true) };
        var choice = new AgentChoice();
        var changes = 0;
        choice.Changed += () => changes++;
        string Ticked() => string.Join(",", agents.Where(choice.IsTicked).Select(a => a.Agent));
        string Connects() => string.Join(",", choice.ToSetUp(agents).Select(a => a.Agent));

        Same(Ticked(), "claude-code,codex,antigravity-ide");
        Same(Connects(), "codex,antigravity-ide");
        Same(choice.Says(agents[1]), "Will be connected");
        choice.Tick(agents[1], false);
        Same(Ticked(), "claude-code,antigravity-ide");
        Same(Connects(), "antigravity-ide");
        Same(choice.Says(agents[1]), "Won’t be connected");
        choice.Tick(agents[1], false);
        Same(changes, 1);
        choice.Tick(agents[1], true);
        Same(Connects(), "codex,antigravity-ide");
        // One that was connected and is taken off here isn't connected again.
        choice.Tick(agents[0], false);
        agents[0] = A("claude-code", true, false);
        Same(Connects(), "codex,antigravity-ide");
        Same(choice.ToSetUp(null).Count, 0);
    }

    static void Toasts()
    {
        var ask = new Ask("td_a&b", "Claude \"Code\" is asking", "My title", "Fix <b>this</b> & that \u0001\uD800 😀?");
        var x = System.Xml.Linq.XElement.Parse(ToastText.Question(ask));
        Same(string.Join("|", x.Descendants("text").Select(t => t.Value)), "Claude \"Code\" is asking|My title|Fix <b>this</b> & that  😀?");
        Same(System.Xml.Linq.XElement.Parse(ToastText.Question(ask with { Title = new string('t', 90) })).Descendants("text").ElementAt(1).Value.Length, 60);
        Same(System.Xml.Linq.XElement.Parse(ToastText.Question(ask with { Question = "" })).Descendants("text").Count(), 2);
        Same(new Ask("i", "h", new string('t', 90), "Why?").Text, new string('t', 59) + "…: Why?");
        Same(new Ask("i", "h", "Title", "").Text, "Title");
        Same(ToastText.Parse((string)x.Attribute("launch")!), new ToastCommand("open", "td_a&b"));
        var send = x.Descendants("action").Single();
        Same(ToastText.Parse((string)send.Attribute("arguments")!), new ToastCommand("reply", "td_a&b"));
        // A reply goes to the question that was shown.
        var one = System.Xml.Linq.XElement.Parse(ToastText.Question(ask with { QuestionId = "q_1&2" })).Descendants("action").Single();
        Same(ToastText.Parse((string)one.Attribute("arguments")!), new ToastCommand("reply", "td_a&b", "q_1&2"));
        Same((ask.Key, (ask with { QuestionId = "q_1" }).Key), ("td_a&b", "q_1"));
        Same((string?)send.Attribute("hint-inputId"), (string?)x.Descendants("input").Single().Attribute("id"));
        Same(ToastText.Parse((string)System.Xml.Linq.XElement.Parse(ToastText.Answered("td_1", "T")).Descendants("action").Single().Attribute("arguments")!), new ToastCommand("copy", "td_1"));
        foreach (var bad in new[] { "", "action=run&item=x", "action=open", "item=x", "&&=" }) Check(ToastText.Parse(bad) == null, bad);
        // Cut between the halves of an emoji would be no XML.
        for (var i = 395; i < 403; i++)
            System.Xml.Linq.XElement.Parse(ToastText.Question(ask with { Question = new string('x', i) + "😀😀😀😀" }));
    }

    static void Layouts()
    {
        Check(Layout.For(520).Narrow && Layout.For(719).Narrow);
        var last = 0.0;
        for (double w = Layout.NarrowBelow; w < 2600; w += 7)
        {
            var l = Layout.For(w);
            var detail = w - l.NavWidth - l.ListWidth;
            // Copy prompt, Mark as not done, Edit, More and New to-do.
            Check(w - l.NavWidth >= (l.Labels ? 700 : 480), $"commands at {w}");
            if (detail < 370) Check(false, $"to-do {detail} wide at {w}");
            last = detail;
        }
        Check(last > 1000);
    }

    static void Config()
    {
        var local = ServerConfig.Parse("# Fetchup settings.\r\n\r\nmode = \"local\"\r\nport = 48102\r\ntoken = \"tfa_ab\"\r\nuser_name = \"Jane \\\"J\\\" D\\u00f6\"\r\n");
        Same(local, new Endpoint("http://127.0.0.1:48102", "tfa_ab"));
        Same(ServerConfig.ParseToml("user_name = \"Jane \\\"J\\\" D\\u00f6\\\\\"")["user_name"], "Jane \"J\" Dö\\");
        // Up to 0.2.0 the file could name a shared server.
        Same(ServerConfig.Parse("\uFEFFmode = \"remote\"\nport = 48102\ntoken = \"a=#1\" # own\nserver_url = 'https://todo.example.com/'\nremote_token = \"r\"\n"),
            new Endpoint("http://127.0.0.1:48102", "a=#1"));
        Same(ServerConfig.Parse("token = \"x\""), new Endpoint("http://127.0.0.1:47821", "x"));
        Check(ServerConfig.Parse("mode = \"local\"") == null);
        Same(ServerConfig.Parse("token = \"x\"\n[other]\ntoken = \"y\"")!.Token, "x");
        Same(ServerConfig.Parse("port = 48_102 # test\ntoken = \"x\"")!.BaseUrl, "http://127.0.0.1:48102");
        Check(!local!.ToString().Contains("tfa_"), "the token must not be in ToString");
        Check(ServerConfig.Load("/nowhere") == null);

        // The data folder: the one from before 0.6 until the server moves it.
        var root = Path.Combine(Path.GetTempPath(), "fetchup-" + Guid.NewGuid().ToString("N"));
        string now = Path.Combine(root, "fetchup"), old = Path.Combine(root, "todo-for-ai");
        Same(ServerConfig.HomeIn(root), now);
        Directory.CreateDirectory(old);
        Same(ServerConfig.HomeIn(root), old);
        Directory.CreateDirectory(now);
        Same(ServerConfig.HomeIn(root), now);
        Directory.Delete(root, recursive: true);
    }

    static void Sse()
    {
        var p = new SseParser();
        var got = "retry: 2000\n: connected\n\nevent: change\ndata: {\"a\":1}\n\n: ping\n\ndata: one\ndata: two\n\n"
            .Split('\n').Select(p.Line).OfType<SseEvent>().ToList();
        Same(got.Count, 2);
        Same(got[0], new SseEvent("change", "{\"a\":1}"));
        Same(got[1], new SseEvent("message", "one\ntwo"));
    }

    static void Words()
    {
        Same(Wording.GroupOf("blocked"), Group.NeedsYou);
        Same(Wording.GroupOf("picked_up"), Group.Running);
        Same(Wording.GroupOf("in_progress"), Group.Running);
        Same(Wording.GroupOf("open"), Group.Ready);
        Same(Wording.GroupOf("cancelled"), Group.Done);
        Same(Wording.StatusName("cancelled"), "Cancelled");
        Same(Wording.Prompt("td_abc"), "Start the to-do td_abc");
        Same(Wording.AnyOf([]) + "|" + Wording.AnyOf(["A"]) + "|" + Wording.AnyOf(["A", "B"]) + "|" + Wording.AnyOf(["A", "B", "C"]), "|A|A or B|A, B or C");
        Same(new SearchInfo("td_a", "id", new() { ["mentions"] = 1 }).More?.Text, "Mentioned in 1 to-do");
        Same(new SearchChoices("all", true, false, "a b").Query, "match=all&phrase=true&include_done=true&project_id=a%20b");
        Same(Wording.AgentName("claude-code"), "Claude Code");
        Same(Wording.AgentName("my_bot-two"), "my_bot-two"); // as on the Mac
        Same(Wording.ForName("codex", "sam"), "Codex");
        Same(Wording.ForName("Sam", "sam"), "Me");
        Same(Wording.ForName("Priya", "sam"), "Priya");
        Same(Wording.ForName(" ", "sam"), null);
        Same(Wording.AuthorName(Person, "sam"), "You");
        Same(FormModel.Sentence("is 250 characters; the limit is 200. Shorten it and retry"), "This is 250 characters; the limit is 200. Shorten it and retry.");
        Same(FormModel.Sentence("at most 20 tags"), "At most 20 tags.");
        foreach (var (step, note, want) in new[]
        {
            ("created", "", "Created this to-do"), ("pulled", "", "Started"), ("picked up", "", "Picked up"), ("synced", "", "Synced"),
            ("done", "x", "Marked as done"), ("answer", "Yes", "Answered"), ("status", "in_progress → blocked", "Asked for you"),
            ("status", "done → open", "Moved to ready to start"), ("converted", "todo → handoff", "Turned into a handoff"),
            ("converted", "handoff → todo", "Turned into a to-do"), ("Tests pass", "", "Tests pass"),
        }) Same(Wording.StepText(E(Claude, step, note)), want);
        Same(Wording.StepNote(E(Claude, "status", "a → b")), null);
        Same(Wording.StepNote(E(Person, "done", Wording.DoneNote)), null);
        Same(Wording.StepNote(E(Claude, "done", "In main.")), "In main.");
        Same(Wording.StepNote(E(Person, "answer", " Yes ")), "Yes");
    }

    static ProgressEntry E(Author a, string step, string? note = null) => new(DateTimeOffset.UnixEpoch, a, step, note);

    static Item I(string status, params ProgressEntry[] progress) => new("td_1", "todo", "T", null, null, status, "normal", null, null, null,
        Claude, Claude, DateTimeOffset.UnixEpoch, DateTimeOffset.UnixEpoch, 0, null, [.. progress]);

    static void Questions()
    {
        // The server adds a status step after the question.
        var asked = I("blocked", E(Claude, "created"), E(Claude, "pulled"), E(Claude, "Shared", "Right to build?"), E(Claude, "status", "in_progress → blocked"));
        Same(Wording.QuestionText(Wording.Question(asked.Progress)!), "Right to build?");
        Same(Wording.LastStep(asked.Progress)!.Step, "Shared");
        Same(Wording.AskingTitle(asked), "Claude Code is asking");
        // The step is the question when it has no note.
        Same(Wording.QuestionText(Wording.Question(I("blocked", E(Codex, "Which port?")).Progress)!), "Which port?");
        // The user's answer isn't a question; the agent's step before it is.
        var answered = I("blocked", E(Claude, "Shared", "Right?"), E(Person, "answer", "Yes"), E(Claude, "status", "open → blocked"));
        Same(Wording.QuestionText(Wording.Question(answered.Progress)!), "Right?");
        // No step at all.
        var silent = I("blocked", E(Codex, "created"), E(Codex, "status", "open → blocked"));
        Check(Wording.Question(silent.Progress) == null);
        Same(Wording.AskingTitle(silent), "Codex needs you");
        Same(Wording.AskingTitle(I("blocked", E(Person, "created")) with { CreatedBy = Person, UpdatedBy = Person }), "This needs you");
        // Answered: open, with the answer newest.
        Check(Wording.IsAnswered(I("open", E(Claude, "Shared", "Right?"), E(Person, "answer", "Yes"), E(Person, "status", "blocked → open"))));
        Check(!Wording.IsAnswered(I("open", E(Person, "answer", "Yes"), E(Claude, "Read it"))));
        Check(!Wording.IsAnswered(answered));
        var row = new ItemSummary("td_1", "todo", "T", "", null, "open", "normal", DateTimeOffset.UnixEpoch);
        Same(Wording.RowStatus(row, "open", null, false), "Not started");
        Same(Wording.RowStatus(row with { Steps = 2 }, "open", null, false), "Started earlier");
        Same(Wording.RowStatus(row, "blocked", asked.Progress, false), "Right to build?");
        Same(Wording.RowStatus(row, "blocked", null, false), "Needs you");
        Same(Wording.RowStatus(row, "in_progress", [E(Claude, "pulled")], false), "Started");
        Same(Wording.RowStatus(row, "cancelled", null, false), "Cancelled");
        var d = new DetailModel("td_1");
        d.Show(asked, "blocked", "sam", DateTimeOffset.UnixEpoch);
        Same(d.Meta, "Needs you, Claude Code, No project");
        Same(d.Steps.Count, 4);
        Same(d.Steps[0].What, "Asked for you");
        Check(d.Steps[0].IsNewest && !d.Steps[1].IsNewest);
        d.Show(I("open", E(Claude, "created")) with { Kind = "handoff", For = "codex", Project = new("p", "app") }, "open", "sam", DateTimeOffset.UnixEpoch);
        Same(d.Meta, "Ready to start, Handoff for Codex, app");
        d.Show(I("open", E(Claude, "created")), "open", "sam", DateTimeOffset.UnixEpoch);
        Same(d.Meta, "Ready to start, Any agent, No project");
        Same(d.Steps.Count, 1);
    }

    static void Times()
    {
        CultureInfo.CurrentCulture = CultureInfo.GetCultureInfo("en-GB");
        var now = new DateTimeOffset(new DateTime(2026, 12, 22, 15, 0, 0, DateTimeKind.Local));
        Same(Wording.When(now.AddSeconds(5), now), "Just now"); // the server's clock is ahead
        Same(Wording.When(now.AddMinutes(-5), now), "5 min ago");
        Same(Wording.When(now.AddMinutes(-59.9), now), "59 min ago");
        Same(Wording.When(now.AddHours(-3), now), "3 h ago");
        Same(Wording.When(now.AddHours(-16), now), "Yesterday");
        Same(Wording.When(now.AddDays(-2), now), "2 days ago");
        Same(Wording.When(now.AddDays(-60), now), "23 Oct");
        Same(Wording.StepWhen(now.AddMinutes(-40), now), "40 min ago");
        Same(Wording.StepWhen(now.AddHours(-4), now), "11:00");
        Same(Wording.StepWhen(now.AddHours(-26), now), "Yesterday");
    }

    static void Md()
    {
        var b = Markdown.Parse("# Goal\r\n\r\nSome **bold** and\r\nmore `code`.\r\n\r\n- one\r\n  - two\r\n3. three\r\n- [x] did\r\n\r\n```sh\r\ntodo # not a heading\r\n```\r\n<script>alert(1)</script>\r\n---\r\n> said");
        Same(string.Join(" ", b.Select(x => x.Kind)), "Heading Paragraph Item Item Item Item Code Paragraph Rule Quote");
        Same(string.Concat(b[1].Spans.Select(s => s.Text)), "Some bold and\nmore code.");
        Check(b[1].Spans.Single(s => s.Bold).Text == "bold" && b[1].Spans.Single(s => s.Code).Text == "code");
        Same(b[3].Level, 1);
        Same(b[4].Marker, "3.");
        Same(b[5].Marker, "☑");
        Same(b[6].Spans[0].Text, "todo # not a heading");
        Same(b[7].Spans[0].Text, "<script>alert(1)</script>");
        // Bold can go on in the next line; so can a list item.
        b = Markdown.Parse("a **bold\ntext** b\n- item\n  more");
        Check(b[0].Spans.Single(s => s.Bold).Text == "bold\ntext" && b[1].Kind == BlockKind.Item);
        Same(string.Concat(b[1].Spans.Select(s => s.Text)), "item\nmore");
        MdTables();
        var s = Markdown.Spans("see [docs](https://a.example/x) or [bad](javascript:alert(1)) at https://b.example/y. End");
        Same(string.Join("|", s.Where(x => x.Link != null).Select(x => x.Link)), "https://a.example/x|https://b.example/y");
        Same(string.Concat(s.Select(x => x.Text)), "see docs or [bad](javascript:alert(1)) at https://b.example/y. End");
        Same(Markdown.SafeLink("file:///c:/windows/system32/calc.exe"), null);
        Same(Markdown.SafeLink("ms-settings:"), null);
        Same(string.Concat(Markdown.Spans("snake_case_name and 2*3*4 and *it*").Select(x => x.Text)), "snake_case_name and 2*3*4 and it");
        Check(Markdown.Spans("***x*** ** ** [a](").Count > 0);
        Same(string.Concat(Markdown.Spans("**a *b* c**").Select(x => x.Text)), "a b c");
        Same(Markdown.Parse("").Count, 0);
        // Odd text must neither crash nor hang.
        var random = new Random(7);
        const string odd = "*_`[]()#>-| \n\tabc1.!\\h";
        var clock = System.Diagnostics.Stopwatch.StartNew();
        for (var i = 0; i < 400; i++)
            Markdown.Parse(new string(Enumerable.Range(0, 300).Select(_ => odd[random.Next(odd.Length)]).ToArray()));
        Markdown.Parse(new string('*', 60000));
        Markdown.Parse(string.Concat(Enumerable.Repeat("[a](", 15000)));
        Check(clock.Elapsed < TimeSpan.FromSeconds(6), clock.Elapsed.ToString());
    }

    static string Here([System.Runtime.CompilerServices.CallerFilePath] string file = "") => System.IO.Path.GetDirectoryName(file)!;
    static string Text(IReadOnlyList<MdSpan> spans) => string.Concat(spans.Select(s => s.Text));

    /// <summary>The same cases as in the Mac app's CoreTests.</summary>
    static void MdTables()
    {
        string Show(string text) => string.Join(" ", Markdown.Parse(text).Select(b => b.Kind + (b.Level > 0 ? b.Level.ToString() : "") + ":"
            + (b.Table is { } t ? string.Join(",", t.Align) + "/" + string.Join("/", t.Rows.Select(r => string.Join(",", r.Select(Text)))) : b.Marker + Text(b.Spans))));
        // No outer pipes, a short and a long row, a line break, `<br>` as code.
        Same(Show("Name | Count | Note\n:-- | --: | :-:\na | 1\nb<br/>c | 2 | `<br>` | extra\n\nafter | that"),
            "Table:Left,Right,Center/Name,Count,Note/a,1,/b\nc,2,<br> Paragraph:after | that");
        Same(Show("| A | B |\r\n|---|:-:|\r\n| 1 | x \\| y |"), "Table:Left,Center/A,B/1,x | y");
        Same(Show("a | b\n- | x"), "Paragraph:a | b Item:•| x");
        Check(Markdown.Parse("|A|\n|-|\n|**b** [l](https://a.example)|")[0].Table!.Rows[1][0] is [{ Bold: true }, _, { Link: "https://a.example/" }]);

        Same(string.Join(" ", TableWidths.Fit([40, 90], [40, 300], 400)), "40 300");
        Same(string.Join(" ", TableWidths.Fit([40, 90], [40, 300], 200)), "40 160");
        Same(string.Join(" ", TableWidths.Fit([90, 90, 90], [200, 200, 200], 200)), "90 90 90");
        Same(string.Join(" ", TableWidths.Fit([90], [5000], 300)), "300");
        Same(TableWidths.Least(30, 30), 30.0);
        Same(TableWidths.Least(900, 700), 160.0);

        Same(Show("1. one\n\n   ```sh\n   ls\n     -l\n   ```\n   more\n   - sub\n2. two\n```\nx\n```\ntext"),
            "Item:1.one Code1:ls\n  -l Item:more Item1:•sub Item:2.two Code:x Paragraph:text");
        Same(Show("- a\n  ```\n  x\n  ```\ntext"), "Item:•a Code1:x Paragraph:text");
        Same(Show("- a\n  - b\n\n  ```\n  x\n  ```"), "Item:•a Item1:•b Code1:x");
        Same(Show("````md\n```\nx\n```\n````"), "Code:```\nx\n```");
        Same(Show("a\n\n- - -\n* * *"), "Paragraph:a Rule: Rule:");
        Same(Show("- a\n\n  still a\n\nnot a"), "Item:•a\nstill a Paragraph:not a");
        Same(string.Join(" ", Markdown.Parse("> one\n>\n> - two\n> > three")[0].Children!.Select(b => b.Kind)), "Paragraph Item Quote");
        Check(Markdown.Parse(new string('>', 5000) + " x").Count == 1);

        // The Mac app's tests read the same text; it is also for looking at both apps.
        var sample = Markdown.Parse(System.IO.File.ReadAllText(System.IO.Path.Combine(Here(), "..", "..", "shared", "markdown-sample.md")));
        var kinds = string.Concat(sample.Select(b => b.Kind == BlockKind.Paragraph ? 'p' : b.Kind.ToString().ToLowerInvariant()[0]));
        Same(kinds, "hphiiiiciiihqhchththththtrprp");
        Same(sample.First(b => b.Kind == BlockKind.Quote).Children!.Count, 6);
    }

    static void Icons()
    {
        foreach (var icon in Enum.GetValues<Icon>().Where(i => i != Icon.None))
        {
            var ok = PathReader.IsValid(IconPaths.Of(icon), out var why);
            Check(ok, $"{icon}: {why}");
        }
    }

    static void Sync()
    {
        var random = new Random(3);
        var pool = Enumerable.Range(0, 12).Select(i => "row" + i).ToList();
        var have = new ObservableCollection<string>();
        for (var i = 0; i < 500; i++)
        {
            var want = pool.OrderBy(_ => random.Next()).Take(random.Next(13)).ToList();
            Lists.Sync(have, want);
            if (!have.SequenceEqual(want)) { Check(false, "sync " + i); return; }
        }
        // The pinned row never moves; the others move around it.
        var moved = new List<string>();
        void Note(object? _, System.Collections.Specialized.NotifyCollectionChangedEventArgs e)
        {
            foreach (var o in e.OldItems ?? e.NewItems!) moved.Add((string)o!);
        }
        for (var i = 0; i < 500; i++)
        {
            var pin = have.Count > 0 ? have[random.Next(have.Count)] : null;
            var want = pool.OrderBy(_ => random.Next()).Where(r => r == pin || random.Next(3) > 0).ToList();
            moved.Clear();
            have.CollectionChanged += Note;
            Lists.Sync(have, want, pin);
            have.CollectionChanged -= Note;
            if (!have.SequenceEqual(want) || (pin != null && moved.Contains(pin))) { Check(false, "sync around a pinned row " + i); return; }
        }
        var events = 0;
        have.CollectionChanged += (_, _) => events++;
        Lists.Sync(have, have.ToList());
        Same(events, 0);
    }

    static void Screens()
    {
        var running = new ServerInfo(true, true, false, false, null);
        var off = running with { Running = false };
        Same(MainModel.Decide(StoreState.Ready, true, true, running), Screen.List);
        Same(MainModel.Decide(StoreState.Ready, true, false, running), Screen.Empty);
        Same(MainModel.Decide(StoreState.Loading, false, false, off), Screen.Loading);
        Same(MainModel.Decide(StoreState.Loading, false, false, off with { StoppedByUser = true }), Screen.Stopped);
        Same(MainModel.Decide(StoreState.Unreachable, false, false, off with { Known = false }), Screen.Loading);
        Same(MainModel.Decide(StoreState.Unreachable, true, true, off), Screen.Stopped);
        Same(MainModel.Decide(StoreState.Unreachable, true, true, off with { Busy = true }), Screen.Loading);
        Same(MainModel.Decide(StoreState.SignInFailed, true, true, running), Screen.SignIn);
        Same(MainModel.Decide(StoreState.Failed, true, true, running), Screen.List);
        Same(MainModel.Decide(StoreState.Failed, false, false, running), Screen.Failed);
    }
}

/// <summary>Reads WPF's path syntax strictly: letters, and as many numbers as
/// each takes, all separated by spaces.</summary>
static class PathReader
{
    public static bool IsValid(string path, out string why)
    {
        var takes = new Dictionary<string, int> { ["M"] = 2, ["L"] = 2, ["H"] = 1, ["V"] = 1, ["A"] = 7, ["Z"] = 0 };
        why = "empty";
        if (path.Length == 0) return false;
        var tokens = new Queue<string>(System.Text.RegularExpressions.Regex.Matches(path, @"[A-Z]|[^\sA-Z]+").Select(m => m.Value));
        var first = true;
        while (tokens.Count > 0)
        {
            var command = tokens.Dequeue();
            why = "at " + command;
            if (!takes.TryGetValue(command, out var n) || (first && command != "M")) return false;
            first = false;
            for (var i = 0; i < n; i++)
            {
                if (tokens.Count == 0 || !double.TryParse(tokens.Dequeue(), NumberStyles.Float, CultureInfo.InvariantCulture, out var v)) return false;
                if (command == "A" && i is 3 or 4 && v is not (0 or 1)) return false;
                if (command != "A" && v is < 0 or > 24) return false;
            }
        }
        return true;
    }
}
