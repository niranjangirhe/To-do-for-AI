using System;
using System.Collections.Generic;
using System.Linq;
using System.Net.Http;
using System.Text;
using System.Text.Json;
using System.Threading.Tasks;
using TodoForAI.Core;
using static TodoForAI.Tests.Program;

namespace TodoForAI.Tests;

/// <summary>
/// The client and the models against a real server. Its data folder is
/// passed on the command line and must hold a list made for testing: this
/// creates and deletes items. Refuses the port of a normal install.
/// </summary>
static class ServerTests
{
    static Endpoint endpoint = null!;
    static readonly HttpClient agentHttp = new();

    public static async Task All(string home)
    {
        endpoint = ServerConfig.Load(home) ?? throw new Exception("no server in " + home);
        if (endpoint.BaseUrl.EndsWith(":" + ServerConfig.DefaultPort))
            throw new Exception("this looks like a real list, not a test one");
        agentHttp.DefaultRequestHeaders.TryAddWithoutValidation("Authorization", "Bearer " + endpoint.Token);
        agentHttp.DefaultRequestHeaders.Add("X-Todo-Author", "agent:claude-code");
        await Client();
        await Search();
        await Activity();
        await Window();
        await Paging();
    }

    /// <summary>A request as an agent makes it, through the bridge.</summary>
    static async Task<JsonElement> Agent(string method, string path, object? body = null)
    {
        using var req = new HttpRequestMessage(new HttpMethod(method), endpoint.BaseUrl + "/api/v1" + path);
        if (body != null) req.Content = new StringContent(JsonSerializer.Serialize(body), Encoding.UTF8, "application/json");
        using var res = await agentHttp.SendAsync(req);
        var text = await res.Content.ReadAsStringAsync();
        if (!res.IsSuccessStatusCode) throw new Exception($"{method} {path}: {text}");
        return text.Length == 0 ? default : JsonDocument.Parse(text).RootElement.Clone();
    }

    static async Task<string> AgentItem(string title, string? repo = "https://github.com/example/To-do-for-AI") =>
        (await Agent("POST", "/items", new { title, summary = "Made by a test.", repo })).GetProperty("item").GetProperty("id").GetString()!;

    static async Task Client()
    {
        using var c = new ApiClient(endpoint);
        Check((await c.MyName()).Length > 0);
        Check((await c.Projects()).Count > 0);

        using var wrong = new ApiClient(endpoint with { Token = "wrong\u00e9\n" });
        await Fails(ApiFailure.SignIn, () => wrong.MyName());
        using var down = new ApiClient(endpoint with { BaseUrl = "http://127.0.0.1:9" });
        await Fails(ApiFailure.Unreachable, () => down.MyName());
        await Fails(ApiFailure.NotFound, () => c.GetItem("td_nothing"));
        await Fails(ApiFailure.NotFound, () => c.GetItem("../me?x=1"));

        var i = await c.Create(new Dictionary<string, object?> { ["title"] = "Client – ünïcode “test” 日本", ["tags"] = new List<string> { "b", "a" }, ["priority"] = "low", ["context"] = "# Hi" });
        try
        {
            Same(i.Title, "Client – ünïcode “test” 日本");
            i = await c.GetItem(i.Id);
            Same(i.Context, "# Hi");
            Same(string.Join(",", i.Tags!), "a,b");
            Same(i.Progress!.Single().Step, "created");
            Check(!i.CreatedBy.IsAgent);
            var e = await Fails(ApiFailure.Invalid, () => c.Update(i.Id, new Dictionary<string, object?> { ["title"] = new string('x', 201) }));
            Same(e?.Field, "title");
            Check(e?.Message.Contains("200") == true, e?.Message);
        }
        finally { await c.Delete(i.Id); }
        await Fails(ApiFailure.NotFound, () => c.GetItem(i.Id));
    }

    static async Task<ApiException?> Fails(ApiFailure kind, Func<Task> work)
    {
        try { await work(); }
        catch (ApiException e) { Same(e.Kind, kind); return e; }
        Check(false, "expected " + kind);
        return null;
    }

    /// <summary>Best match first, the badges, and an ID.</summary>
    static async Task Search()
    {
        var store = new TodoStore { FirstRetry = TimeSpan.FromMilliseconds(50) };
        var m = new MainModel(store, new FakeShell());
        var made = new List<string>();
        string Rows() => string.Join("|", m.Entries.OfType<ItemRow>().Select(r => r.Title));
        string Badges() => string.Join(",", m.Badges.Select(b => b.Label + (b.IsOn ? "*" : "")));
        SearchBadge Badge(string key) => m.Badges.Single(b => b.Key == key);
        async Task<string> Make(string title, string summary, string context, string? repo = null)
        {
            var id = (await Agent("POST", "/items", new { title, summary, context, repo })).GetProperty("item").GetProperty("id").GetString()!;
            made.Add(id);
            return id;
        }
        try
        {
            m.SetServer(new ServerInfo(true, true, false, false, null));
            var exact = await Make("Quagga herd counter", "Counts them.", "", "https://github.com/example/To-do-for-AI");
            await Agent("PATCH", $"/items/{exact}", new { status = "in_progress" });
            var done = await Make("Feed the quagga", "The herd is hungry.", "See " + exact);
            await Agent("POST", $"/items/{done}/complete", new { note = "Done in a test." });
            var inside = await Make("Something else", "No animals here.", "It mentions a quagga herd deep inside, and " + exact);
            store.ConnectTo(endpoint);
            await Until(() => m.Screen == Screen.List);
            Check(!m.ShowsBadges);

            m.SearchText = "quagga herd";
            await Until(() => m.ShowsBadges);
            Same(Rows(), "Quagga herd counter|Feed the quagga");
            Same(Badges(), "Best matches 2*,Context 1,All 3,Exact phrase,Not done,Project: All");
            Same(Badge("best").ReadAs, "Best matches, 2 to-dos");
            Check(!m.Entries.OfType<HeaderRow>().Any() && m.ShowsFilter == false);
            Same(m.Detail?.Id, exact);
            Same((m.Entries[^1] as MoreRow)?.Text, "1 more in the context");
            m.Selected = m.Entries[^1];
            Same(m.Detail?.Id, exact);
            await m.ShowMore();
            Same((Rows(), Badge("context").IsOn, m.Entries.Count), ("Something else", true, 1));
            await m.Choose(Badge("all"));
            Same(Rows(), "Quagga herd counter|Feed the quagga|Something else");
            await m.Choose(Badge("all"));
            Check(Badge("all").IsOn, "one is always on");
            await m.Choose(Badge("notdone"));
            Same(Rows(), "Quagga herd counter|Something else");
            await m.Choose(Badge("phrase"));
            Check(Badge("phrase").IsOn && Badge("notdone").IsOn);
            m.ProjectChoices().Single(c => c.Label == "No project").Choose();
            await Until(() => Rows() == "Something else");
            Same((Badge("project").Label, m.ProjectChoices().Single(c => c.Chosen).Label), ("Project: No project", "No project"));
            // Typing on keeps them; then they leave nothing.
            m.SearchText = "herd counter";
            await Until(() => m.OffersClear);
            Same(m.EmptyText, "Nothing found for “herd counter” with these filters.");
            await m.ClearSearchFilters();
            Same((Rows(), m.EmptyText, m.OffersClear, store.Choices), ("Quagga herd counter", "", false, new SearchChoices("all")));

            // An ID is only that to-do, whatever was chosen for words.
            m.SearchText = "Start the to-do " + exact;
            await Until(() => store.SearchInfo is { IsId: true });
            await Until(() => Rows() == "Quagga herd counter");
            Same((Badges(), m.Detail?.Id), ("This to-do 1*,Mentions 2", exact));
            Same((m.Entries[^1] as MoreRow)?.Text, "Mentioned in 2 other to-dos");
            await m.ShowMore();
            Check(m.Entries.OfType<ItemRow>().Count() == 2 && Badge("mentions").IsOn);
            // Back to words: they start over.
            m.SearchText = "quagga";
            await Until(() => store.SearchInfo is { IsId: false });
            Same((Rows(), store.Choices), ("Quagga herd counter|Feed the quagga", new SearchChoices()));
            m.SearchText = "td_nothing";
            await Until(() => m.EmptyText == "No to-do has this ID.");
            Check(!m.OffersClear);
            m.SearchText = "deep inside";
            await Until(() => Rows() == "Something else");
            Check(Badge("context").IsOn && !m.Badges.Any(b => b.Key == "best"), "nothing better: the context by itself");

            // A deleted project doesn't stay chosen.
            m.SearchText = "quagga";
            await Until(() => m.HasDetail && Rows().StartsWith("Quagga"));
            await store.Choose(new SearchChoices(Project: "pr_nothing"));
            Same((Rows(), store.Choices.Project), ("Quagga herd counter|Feed the quagga", null));
            await m.Choose(Badge("notdone"));
            m.SearchText = "";
            Check(!m.ShowsBadges && m.Badges.Count == 0 && store.Choices == new SearchChoices());
            Check(m.Entries.OfType<HeaderRow>().Any() && !m.Entries.OfType<MoreRow>().Any());
        }
        finally
        {
            foreach (var id in made) await Agent("DELETE", "/items/" + id);
            store.Close();
        }
    }

    /// <summary>What happened to all to-dos, in the list's place.</summary>
    static async Task Activity()
    {
        var store = new TodoStore { FirstRetry = TimeSpan.FromMilliseconds(50) };
        var m = new MainModel(store, new FakeShell());
        ActivityRow First() => (ActivityRow)m.Entries[0];
        var id = "";
        try
        {
            m.SetServer(new ServerInfo(true, true, false, false, null));
            store.ConnectTo(endpoint);
            await Until(() => m.Detail?.Loaded == true);
            var before = m.Detail;
            id = await AgentItem("Has a history", null);
            m.CurrentNav = m.Nav.Single(n => n.Kind == NavKind.Activity);
            await Until(() => m.Entries.Count > 0 && First().Title == "Has a history");
            Same((m.ViewTitle, m.ShowsFilter, m.EmptyText, First().What), ("Activity", false, "", "Created this to-do by Claude Code"));
            Check(m.Detail == before && m.Selected == null, "what was open stays");
            // By itself, and what is chosen stays chosen.
            m.Selected = First();
            await Until(() => m.Detail?.Id == id && m.Detail.Loaded);
            var chosen = m.Selected;
            await Agent("PUT", $"/items/{id}/context", new { context = "First notes", mode = "replace" });
            await Until(() => First().What == "Changed the context by Claude Code");
            Check(m.Selected == chosen && m.Entries[1] == chosen);
            await Until(() => m.Detail.Steps[0].What == "Changed the context");
            // The next pages, until there are no more; every entry once.
            for (var i = 0; i < 130; i++) await Agent("POST", $"/items/{id}/progress", new { step = "Step " + i, note = "" });
            await store.Refresh();
            await Until(() => First().What == "Step 129 by Claude Code");
            // Asked for during a refresh, a page still comes.
            var had = m.Entries.Count;
            await Agent("POST", $"/items/{id}/progress", new { step = "Meanwhile", note = "" });
            var refresh = store.Refresh();
            await Task.WhenAll(m.MoreActivity(), refresh);
            await Until(() => m.Entries.Count > had + 1);
            bool AtEnd() => ((ActivityRow)m.Entries[^1]).What.StartsWith("Created") && m.Entries.Count >= 133;
            for (var i = 0; i < 100 && !AtEnd(); i++) { await m.MoreActivity(); await Task.Delay(20); }
            // Everything there is, in order and once.
            var every = new List<ActivityEntry>();
            for (DateTimeOffset? at = null; ;)
            {
                var page = await store.Client!.Activity(at);
                var more = page.Where(a => !every.Exists(e => e.Key == a.Key)).ToList();
                if (more.Count == 0) break;
                every.AddRange(more);
                at = every[^1].At;
            }
            await Until(() => m.Entries.Count == every.Count);
            Same(string.Join("|", m.Entries.OfType<ActivityRow>().Select(r => r.ItemId)), string.Join("|", every.Select(a => a.ItemId)));
            Same(m.Entries.OfType<ActivityRow>().Count(r => r.ItemId == id), 133);
            var all = m.Entries.Count;
            await Agent("POST", $"/items/{id}/progress", new { step = "Last", note = "" });
            await Until(() => First().What == "Last by Claude Code");
            Same(m.Entries.Count, all + 1);
            // A search looks through the to-dos; ending it comes back here.
            m.SearchText = "history";
            await Until(() => m.Entries.OfType<ItemRow>().Any(r => r.Id == id));
            m.SearchText = "";
            await Until(() => m.Entries.Count > 0 && m.Entries[0] is ActivityRow);
            m.OpenItem(id);
            Check(m.Selected is ItemRow row && row.Id == id && m.CurrentNav == m.Nav[0]);
            // Deleted: its history goes with it.
            m.CurrentNav = m.Nav.Single(n => n.Kind == NavKind.Activity);
            await Until(() => m.Entries.Count > 0 && m.Entries[0] is ActivityRow);
        }
        finally
        {
            if (id != "") await store.Client!.Delete(id);
            store.Close();
        }
    }

    static async Task Window()
    {
        var made = new List<string>();
        var store = new TodoStore { FirstRetry = TimeSpan.FromMilliseconds(50) };
        var shell = new FakeShell();
        var m = new MainModel(store, shell);
        var watcher = new NeedsYouWatcher { Wait = TimeSpan.Zero };
        var asks = new List<Ask>();
        var ended = new List<string>();
        store.Changed += () => { var (n, e) = watcher.Look(store, DateTimeOffset.Now); asks.AddRange(n); ended.AddRange(e); };
        ItemRow? Row(string id) => m.Entries.OfType<ItemRow>().FirstOrDefault(r => r.Id == id);
        try
        {
            m.SetServer(new ServerInfo(true, true, false, false, null));
            store.ConnectTo(endpoint);
            await Until(() => m.Screen == Screen.List);
            Same(string.Join(",", m.Entries.OfType<HeaderRow>().Select(h => h.Label)), "Needs you,Running,Ready to start");
            Check(m.Entries[0].IsHeader && !m.Entries[1].IsHeader);
            Check(m.Selected is ItemRow && m.Selected == m.Entries[1], "the first to-do is open");
            await Until(() => m.Detail?.Loaded == true);
            Check(m.Detail!.IsAsking && m.Detail.Question.EndsWith('?'), m.Detail.Question);
            Same(asks.Count, 0); // those already waiting don't notify

            // An agent adds one; it appears by itself.
            var id = await AgentItem("Added by an agent");
            made.Add(id);
            await Until(() => Row(id) != null);
            Same(Row(id)!.Status, "Not started");
            Same(Row(id)!.Group, Group.Ready);

            // It starts, works and asks.
            await Agent("POST", $"/items/{id}/pull");
            await Agent("POST", $"/items/{id}/progress", new { step = "Half way", note = "" });
            await Until(() => Row(id)?.Status == "Half way");
            Same(Row(id)!.Group, Group.Running);
            m.Selected = Row(id);
            await Until(() => m.Detail?.Id == id && m.Detail.Loaded);
            Same(m.Detail!.Meta, "Running, Claude Code, to-do-for-ai");
            await Agent("POST", $"/items/{id}/progress", new { step = "Two ways", note = "Red or blue?" });
            await Agent("PATCH", $"/items/{id}", new { status = "blocked" });
            await Until(() => asks.Count == 1);
            Same(asks[0], new Ask(id, "Claude Code is asking", "Added by an agent", "Red or blue?"));
            Same(Row(id)!.Status, "Red or blue?");
            await Until(() => m.Detail.IsAsking);
            Same(m.Detail.Question, "Red or blue?");
            Same(m.Detail.AskingTitle, "Claude Code is asking");
            Same(((ItemRow)m.Selected!).Id, id);

            var tray = new TrayModel();
            tray.Update(store, m, null, DateTimeOffset.Now);
            Check(tray.Needs.Any(c => c.Id == id && c.Text == "Red or blue?"));
            Check(tray.HasRunning && !tray.HasMessage);
            Check(tray.Running[0].Text.Contains(", just now") || tray.Running[0].Text.Contains(" ago") || tray.Running[0].Text.Contains("yesterday"), tray.Running[0].Text);

            // Another question on the same to-do is told too, once.
            await Agent("POST", $"/items/{id}/progress", new { step = "One more", note = "Light or dark?" });
            await Until(() => asks.Count == 2);
            Same(asks[1].Question, "Light or dark?");
            await store.Refresh();
            Same(asks.Count, 2);

            // The status first, the question after it: only the question.
            var late = await AgentItem("Asks late");
            made.Add(late);
            var slow = new NeedsYouWatcher();
            await Until(() => Row(late) != null);
            var at = DateTimeOffset.Now;
            slow.Look(store, at);
            await Agent("POST", $"/items/{late}/progress", new { step = "Old note", note = "Not a question" });
            await Agent("PATCH", $"/items/{late}", new { status = "blocked" });
            await Until(() => Row(late)?.Group == Group.NeedsYou);
            Check(slow.Look(store, at).New.Count == 0 && slow.Waiting);
            await Agent("POST", $"/items/{late}/progress", new { step = "Asked", note = "Now or later?" });
            await Until(() => Row(late)?.Status == "Now or later?");
            Check(slow.Look(store, at + TimeSpan.FromSeconds(1)).New.Count == 0);
            Same(slow.Look(store, at + slow.Wait).New.Single().Question, "Now or later?");
            Check(!slow.Waiting && slow.Look(store, at + slow.Wait).New.Count == 0);
            asks.Clear();

            // The answer.
            Check(!m.Detail.CanSend);
            m.Detail.Reply = "Blue.\r\nDark blue.";
            await m.SendReply();
            Same(m.Detail.ReplyError, "");
            Same(m.Detail.Reply, "");
            Check(m.Detail.IsAnswered && !m.Detail.IsAsking);
            Same(m.Toast?.Text, "Answer saved for the agent");
            m.ToastAction();
            Same(shell.Clipboard, "Start the to-do " + id);
            Same(m.Toast?.Text, "Copied");
            var full = await store.Client!.GetItem(id);
            Same(full.Progress!.Single(p => p.Step == "answer").Note, "Blue.\nDark blue.");
            Same(full.Status, "open");
            await Until(() => Row(id)?.Status == "Answered");
            await Until(() => ended.Contains(id));

            // Two questions of their own on a running to-do: told one by one,
            // answered one by one, and it goes on running.
            await Agent("POST", $"/items/{id}/pull");
            await Until(() => Row(id)?.Group == Group.Running);
            asks.Clear();
            ended.Clear();
            string Qid(JsonElement q) => q.GetProperty("id").GetString()!;
            var q1 = Qid(await Agent("POST", $"/items/{id}/questions", new { question = "Tea or coffee?" }));
            var q2 = Qid(await Agent("POST", $"/items/{id}/questions", new { question = "Milk?" }));
            await Until(() => asks.Count == 2 && Row(id)?.Status == "2 questions: Tea or coffee?" && m.Detail.Asking.Count == 2);
            Same(asks[0], new Ask(id, "Claude Code is asking", "Added by an agent", "Tea or coffee?", q1));
            Same(asks[1].Key, q2);
            Same(Row(id)!.Group, Group.NeedsYou);
            m.Detail.Asking[0].Reply = "Not sent";
            m.Detail.Asking[1].Reply = "Oat";
            await m.SendReply(m.Detail.Asking[1]);
            Check(m.Detail.Asking.Single() is { Reply: "Not sent" } left && left.QuestionId == q1);
            await Until(() => ended.Contains(q2) && !ended.Contains(q1));
            // A question withdrawn while its notification was answered.
            await Agent("POST", $"/questions/{q1}/withdraw");
            await Until(() => Row(id)?.Group == Group.Running && ended.Contains(q1));
            await Fails(ApiFailure.Invalid, () => store.AnswerQuestion(id, q1, "Tea"));
            m.KeepReply(id, q1, "Tea", "Closed.");
            await Until(() => m.Toast?.ActionLabel == "Copy answer");
            m.ToastAction();
            Same(shell.Clipboard, "Tea");
            await Until(() => m.Detail.Asked.Any(a => a.QuestionId == q2));
            m.ChangeAnswer(q2);
            Check(m.Detail.Asking.Single() is { IsChange: true, Reply: "Oat" });
            m.Detail.Asking[0].Reply = "Soy";
            await m.SendReply();
            Check(m.Detail.Asking.Count == 0 && m.Detail.Asked.Any(a => a.Answer == "Soy"));
            // A linked to-do opens from here.
            await Agent("PATCH", $"/items/{id}", new { link = new[] { new { id = late, relation = "after" } } });
            await Until(() => m.Detail.HasLinks);
            Same(m.Detail.Links.Single().ReadAs, "Comes after: Asks late, Needs you");
            // Its status here follows it, also for a question of its own.
            await Agent("PATCH", $"/items/{late}", new { status = "in_progress" });
            await Until(() => m.Detail.Links.Single().Status == "Running");
            var asked = Qid(await Agent("POST", $"/items/{late}/questions", new { question = "This week?" }));
            await Until(() => m.Detail.Links.Single().Status == "Needs you");
            await Agent("POST", $"/questions/{asked}/withdraw");
            await Until(() => m.Detail.Links.Single().Status == "Running");
            m.OpenItem(late);
            Same((m.Selected as ItemRow)?.Id, late);
            // One without a row here marks none, or a click on the marked row
            // couldn't bring its to-do back.
            var finished = await AgentItem("Finished, linked");
            made.Add(finished);
            await Agent("POST", $"/items/{finished}/complete", new { note = "Done." });
            await Until(() => Row(id) != null && store.Find(finished) == null);
            m.OpenItem(id);
            m.OpenItem(finished);
            Same((m.Selected, m.Detail?.Id), (null, finished));
            m.Selected = Row(id);
            Same(m.Detail?.Id, id);
            m.OpenItem(id);
            await store.SetStatus(id, "open");
            await Until(() => Row(id)?.Group == Group.Ready);

            // Done, Undo, done again, moved back.
            var done = m.ToggleDone(id);
            Check(Row(id) == null && m.Detail.Id == id && m.Detail.IsDone, "shown before the server answers");
            Same(m.Toast?.ActionLabel, "Undo");
            await done;
            Same((await store.Client.GetItem(id)).Status, "done");
            Same((await store.Client.GetItem(id)).Progress![^1].Note, Wording.DoneNote);
            await m.Undo();
            Same((await store.Client.GetItem(id)).Status, "open");
            await Until(() => Row(id) != null && !m.Detail.IsDone);
            // Half an answer survives Mark as done and Undo.
            await Agent("POST", $"/items/{id}/questions", new { question = "Sugar?" });
            await Until(() => m.Detail.Asking.Count == 1);
            m.Detail.Reply = "Two sp";
            await m.ToggleDone(id);
            await Until(() => m.Detail.Item!.Status == "done" && !m.Detail.IsAsking);
            await m.Undo();
            await Until(() => m.Detail.IsAsking);
            Same(m.Detail.Reply, "Two sp");
            m.Detail.Reply = "Two spoons";
            await m.SendReply();
            await Until(() => Row(id)?.Group == Group.Ready);
            // Undo at once, before the first request is back.
            _ = m.ToggleDone(id);
            await m.Undo();
            Same((await store.Client.GetItem(id)).Status, "open");
            Check(!m.CanUndo);
            await m.ToggleDone(id);
            m.GoTo(Group.Done);
            await Until(() => Row(id)?.IsDone == true);
            await Until(() => m.Entries.OfType<ItemRow>().Any(r => r.Status == "Cancelled"));
            await m.ToggleDone(id);
            Same(m.Toast?.Text, "Moved back to your list");
            await Until(() => Row(id) == null);
            m.GoTo(null);
            Check(Row(id) != null);
            // A to-do that was running goes back to running.
            await Agent("POST", $"/items/{id}/pull");
            await Until(() => Row(id)?.Group == Group.Running);
            await m.ToggleDone(id);
            await m.Undo();
            Same((await store.Client.GetItem(id)).Status, "in_progress");
            // An agent finished it first.
            await Agent("POST", $"/items/{id}/complete", new { note = "Done by the agent." });
            await m.ToggleDone(id).ContinueWith(_ => { });
            await Until(() => store.State == StoreState.Ready);

            // New, for each kind of person.
            foreach (var (pick, want) in new (Action<FormModel>, string?)[]
                { (f => f.IsMe = true, store.Me), (f => f.IsAgent = true, null), (f => { f.IsOther = true; f.OtherName = "Priya"; }, "Priya") })
            {
                m.NewItem();
                var form = (FormModel)m.Dialog!;
                form.Title = " For someone ";
                pick(form);
                await m.SaveDialog();
                Check(!m.HasDialog, form.Error + form.TitleError);
                await Until(() => m.Detail?.Item != null && m.Detail.Title == "For someone");
                made.Add(m.Detail!.Id);
                Same(m.Detail.Item!.For, want);
                Same(m.Toast?.HasAction, want == null);
                Same((m.Selected as ItemRow)?.Id, m.Detail.Id);
            }

            // Edit: only what changed is sent.
            m.EditItem();
            var edit = (FormModel)m.Dialog!;
            Check(!edit.HasChanges && edit.IsOther && edit.OtherName == "Priya");
            var editId = m.Detail!.Id;
            await Agent("PATCH", $"/items/{editId}", new { summary = "The agent's words." });
            await Agent("PUT", $"/items/{editId}/context", new { context = "Agent notes", mode = "replace" });
            edit.Title = "Edited";
            edit.Tags = "One, #two, one";
            edit.Notes = "Line 1\r\nLine 2";
            edit.IsHigh = true;
            edit.IsMe = true;
            edit.Project = edit.Projects.First(p => p.Id != "");
            edit.Context = "My notes";
            await m.SaveDialog();
            Check(m.Dialog == edit && edit.ContextError.Contains("Save again"), edit.ContextError);
            await m.SaveDialog();
            Check(!m.HasDialog, edit.Error + edit.ContextError + edit.TagsError);
            var saved = await store.Client.GetItem(editId);
            Same((saved.Title, saved.Summary, saved.Notes, saved.Priority, saved.For, saved.Context), ("Edited", "The agent's words.", "Line 1\nLine 2", "high", store.Me, "My notes"));
            Same(string.Join(",", saved.Tags!), "one,two");
            await Until(() => m.Detail.Title == "Edited" && m.Detail.HasContext);
            // The changes to the context are in the progress, and
            // the versions can be read.
            await Until(() => m.Detail.Item!.ContextVersion == 2 && m.Detail.Steps.Count(x => x.What == "Changed the context") == 2);
            Check(m.Detail.Changed.StartsWith("Last changed by you, "), m.Detail.Changed);
            Same(m.Detail.Facts, "High priority · Tags: one, two");
            m.ShowHistory();
            var history = (HistoryModel)m.Dialog!;
            await history.Loading;
            Same(string.Join("|", history.Versions.Select(v => v.Title)), "Version 2|Version 1");
            Same(string.Join("|", history.Lines.Select(l => l.Mark + l.Text)), "−Agent notes|+My notes");
            history.ChangesOnly = false;
            await history.Loading;
            Same(string.Join("|", history.Lines.Select(l => l.Mark + l.Text)), "My notes");
            history.Selected = history.Versions[1];
            await history.Loading;
            Check(!history.CanCompare && history.Lines.Single().Text == "Agent notes" && !history.HasProblem, history.Problem);
            m.Escape();
            Check(!m.HasDialog);
            // Back to no project, no tags, any agent.
            m.EditItem();
            edit = (FormModel)m.Dialog!;
            edit.Project = edit.Projects[0];
            edit.Tags = "";
            edit.IsAgent = true;
            edit.Title = new string('x', 201);
            await m.SaveDialog();
            Check(edit.TitleError.Contains("200"), edit.TitleError);
            edit.Title = "Edited";
            await m.SaveDialog();
            saved = await store.Client.GetItem(editId);
            Check(saved.Project == null && saved.Tags == null && saved.For == null);

            // Projects, search, copy.
            m.CurrentNav = m.Nav.First(n => n.Kind == NavKind.NoProject);
            await Until(() => Row(editId) != null);
            Check(m.Entries.OfType<ItemRow>().All(r => store.Find(r.Id)!.Project == null));
            m.CurrentNav = m.Nav.First(n => n.Kind == NavKind.Project);
            Check(Row(editId) == null && m.Entries.Count > 0);
            await Filter(m, store);
            m.SearchText = "Edited";
            Same(m.ViewTitle, "Search results");
            await Until(() => Row(editId) != null);
            m.SearchText = "zzqqxx";
            await Until(() => m.EmptyText == "Nothing found for “zzqqxx”.");
            Check(m.Escape() && !m.IsSearching);
            await Until(() => m.Entries.Count > 0);
            shell.ClipboardWorks = false;
            m.OpenItem(editId);
            m.CopyId();
            Same((m.Dialog as CopyDialog)?.Text, editId);
            m.CloseDialog();
            shell.ClipboardWorks = true;
            await Until(() => m.Detail?.Id == editId && m.Detail.Loaded);
            m.CopyContext();
            Same((shell.Clipboard, m.Toast?.Text), (m.Detail!.Item!.Context, "Copied"));
            Check(m.Detail.HasContext && !m.Detail.ContextOpen, "copied without opening it");

            // Narrow: the to-do replaces the list.
            m.IsNarrow = true;
            Check(m.ShowsDetail && !m.ShowsList && m.ShowsBack);
            Check(m.Escape() && m.ShowsList && !m.ShowsDetail);
            Check(!m.Escape());
            m.IsNarrow = false;

            // Deleting asks first.
            m.OpenItem(editId);
            m.DeleteItem();
            Check(m.Dialog is ConfirmDialog);
            m.AcceptDialog();
            await Until(() => m.Toast?.Text == "Deleted");
            await Fails(ApiFailure.NotFound, () => store.Client.GetItem(editId));
            // An agent deletes the open one.
            m.OpenItem(id);
            await Until(() => m.Detail?.Id == id && m.Detail.Loaded);
            await Agent("DELETE", $"/items/{id}");
            await Until(() => m.Detail?.Id != id);

            // Another server, and back: nothing of the first may stay.
            store.ConnectTo(endpoint with { BaseUrl = "http://127.0.0.1:9" });
            m.SetServer(new ServerInfo(true, false, false, false, null));
            Same(m.Entries.Count, 0);
            await Until(() => m.Screen == Screen.Stopped);
            store.ConnectTo(endpoint with { Token = "tfa_wrong" });
            await Until(() => m.Screen == Screen.SignIn);
            asks.Clear();
            store.ConnectTo(endpoint);
            await Until(() => m.Screen == Screen.List && m.Entries.Count > 0);
            Same(asks.Count, 0);
        }
        finally
        {
            foreach (var id in made)
                try { await Agent("DELETE", "/items/" + id); } catch (Exception) { }
            store.Close();
        }
    }

    /// <summary>More than one page, and a burst of changes.</summary>
    /// <summary>A status within a project, and a project within a status.</summary>
    static async Task Filter(MainModel m, TodoStore store)
    {
        void Choose(string label) => m.FilterChoices().First(c => c.Label == label || c.Label.StartsWith(label + " (")).Choose();
        List<ItemRow> Rows() => m.Entries.OfType<ItemRow>().ToList();
        var project = m.CurrentNav;
        var all = Rows().Count;
        Check(m.ShowsFilter && !m.IsFiltered);
        Same(m.FilterLabel, "Status: All open");
        Same((m.FilterChoices()[0].Label, m.FilterChoices()[0].Chosen), ($"All open ({all})", true));
        Same(m.FilterChoices().Count, 5);

        Choose("Ready to start");
        Same(m.FilterLabel, "Status: Ready to start");
        Check(m.IsFiltered && Rows().Count > 0 && Rows().Count < all && Rows().All(r => r.Group == Group.Ready));
        Same(m.FilterChoices().Single(c => c.Chosen).Label, $"Ready to start ({Rows().Count})");
        Choose("Done");
        await Until(() => Rows().Count > 0);
        Check(Rows().All(r => r.IsDone && store.Find(r.Id)!.Project == project.Label));

        // The next project keeps the status; a status view starts over.
        m.CurrentNav = m.Nav.First(n => n.Kind == NavKind.NoProject);
        Same(m.FilterLabel, "Status: Done");
        m.CurrentNav = m.Nav.First(n => n.Group == Group.Ready);
        Same(m.FilterLabel, "Project: All");
        Check(!m.IsFiltered);
        var ready = Rows().Count;
        Choose(project.Label);
        Same(m.FilterLabel, "Project: " + project.Label);
        Check(Rows().Count > 0 && Rows().Count < ready && Rows().All(r => r.Group == Group.Ready && store.Find(r.Id)!.Project == project.Label));
        m.NewItem();
        Same(((FormModel)m.Dialog!).Project?.Id, project.ProjectId);
        m.CloseDialog();
        m.CurrentNav = m.Nav.First(n => n.Group == Group.NeedsYou);
        Same(m.FilterLabel, "Project: " + project.Label);
        Choose("No project");
        Check(Rows().All(r => store.Find(r.Id)!.Project == null));
        if (Rows().Count == 0) Same(m.EmptyText, "Nothing here matches the filter.");

        // Opening a to-do the filter hides shows it; the tray clears it too.
        var hidden = store.OpenItems.First(i => i.Project != null).Id;
        m.OpenItem(hidden);
        Check(!m.IsFiltered && Rows().Any(r => r.Id == hidden));
        Choose("No project");
        m.GoTo(null);
        Check(!m.IsFiltered);
        m.CurrentNav = project;
        Same(Rows().Count, all);
    }

    static async Task Paging()
    {
        var ids = (await Task.WhenAll(Enumerable.Range(0, 120).Select(i => AgentItem("Page test " + i, null)))).ToList();
        var store = new TodoStore();
        try
        {
            store.ConnectTo(endpoint);
            await Until(() => store.State == StoreState.Ready);
            Check(ids.All(id => store.Find(id) != null));
            // Paused for a switch: the rows stay, and nothing fails.
            var (generation, changes) = (store.Generation, 0);
            store.Changed += () => changes++;
            _ = store.Refresh();
            store.Pause();
            await Task.Delay(300);
            Check(store.State == StoreState.Ready && !store.CanChange && store.Problem == null && ids.All(id => store.Find(id) != null), store.State.ToString());
            store.Resume();
            store.ConnectTo(endpoint);
            var late = await AgentItem("Added after the pause", null);
            ids.Add(late);
            await Until(() => store.Find(late) != null);
            Same(store.Generation, generation);
        }
        finally
        {
            await Task.WhenAll(ids.Select(id => Agent("DELETE", "/items/" + id)));
            await Until(() => ids.All(id => store.Find(id) == null));
            store.Close();
        }
    }
}
