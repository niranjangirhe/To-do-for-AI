using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading.Tasks;
using TodoForAI.Core;
using static TodoForAI.Tests.Program;

namespace TodoForAI.Tests;

sealed class FakeShell : IShell
{
    public string? Clipboard;
    public bool ClipboardWorks = true;
    public int Starts, Connections, Onlines, Agents;
    public bool Copy(string text) { if (ClipboardWorks) Clipboard = text; return ClipboardWorks; }
    public void StartServer() => Starts++;
    public void ShowListSettings() => Connections++;
    public void UseOnlineList() => Onlines++;
    public void ShowAgentSettings() => Agents++;
}

static class ModelTests
{
    /// <summary>What the window shows while there is no server.</summary>
    public static async Task WithoutServer()
    {
        var store = new TodoStore { FirstRetry = TimeSpan.FromMilliseconds(50) };
        var shell = new FakeShell();
        var m = new MainModel(store, shell);
        Same(m.Screen, Screen.Loading);
        Same(string.Join(",", m.Nav), "Overview,Needs you,Running,Ready to start,Done,Activity");
        store.ConnectTo(new Endpoint("http://127.0.0.1:9", "x"));
        await Until(() => store.State == StoreState.Unreachable);
        Same(m.Screen, Screen.Loading); // `todo status` hasn't answered yet
        m.SetServer(new ServerInfo(true, false, false, false, null));
        Same(m.Screen, Screen.Stopped);
        Same(m.StateTitle, "The list is stopped");
        Check(!m.ShowsTitleSearch && !m.ShowsSearchButton, "nothing to search");
        m.StateAction();
        Same(shell.Starts, 1);
        m.SetServer(new ServerInfo(true, false, false, false, null));
        Same(m.Screen, Screen.Stopped);
        m.StateLinkAction();
        Same(shell.Connections, 1);

        // What was typed stays when saving fails.
        m.NewItem();
        var form = (FormModel)m.Dialog!;
        Check(!form.CanSave);
        form.Title = "Keep me";
        form.IsMe = true;
        await m.SaveDialog();
        Check(m.Dialog == form && form.Error.Length > 0 && form.Title == "Keep me", form.Error);
        form.IsAgent = true;
        await m.SaveDialog();
        Check(m.Dialog == form && form.Error.Contains("Nothing you typed is lost"), form.Error);
        form.IsOther = true;
        Check(!form.CanSave);
        form.OtherName = "Priya";
        Same(form.ForLabel, "For: Priya");
        m.Escape();
        Check(m.Dialog is ConfirmDialog);
        m.Escape();
        Check(m.Dialog == form);
        m.Escape();
        m.AcceptDialog();
        Check(!m.HasDialog);

        store.ConnectTo(null);
        Same(m.Screen, Screen.Loading);
        store.Close();
    }

    /// <summary>An empty list on this PC offers an online one; an online one
    /// doesn't.</summary>
    public static async Task EmptyList()
    {
        // Answers every request with an empty list.
        var probe = new System.Net.Sockets.TcpListener(System.Net.IPAddress.Loopback, 0);
        probe.Start();
        var address = $"http://127.0.0.1:{((System.Net.IPEndPoint)probe.LocalEndpoint).Port}";
        probe.Stop();
        using var server = new System.Net.HttpListener();
        server.Prefixes.Add(address + "/");
        server.Start();
        var finished = false;
        _ = Task.Run(async () =>
        {
            try
            {
                while (true)
                {
                    var c = await server.GetContextAsync();
                    if (c.Request.Url!.AbsolutePath.EndsWith("/events"))
                    {
                        // Stays open, as the real one does.
                        c.Response.SendChunked = true;
                        await c.Response.OutputStream.WriteAsync(System.Text.Encoding.UTF8.GetBytes(":\n\n"));
                        await c.Response.OutputStream.FlushAsync();
                        continue;
                    }
                    if (finished && c.Request.Url.Query.Contains("status=done"))
                    {
                        c.Response.Close(System.Text.Encoding.UTF8.GetBytes("""{"items":[{"id":"td_1","kind":"todo","title":"Old","status":"done","priority":"normal","updated_at":"2026-12-26T10:00:00Z"}]}"""), false);
                        continue;
                    }
                    c.Response.Close(System.Text.Encoding.UTF8.GetBytes("""{"items":[],"projects":[],"author":{"type":"human","name":"Test"}}"""), false);
                }
            }
            catch (System.Exception) { } // stopped
        });
        var store = new TodoStore();
        var shell = new FakeShell();
        var m = new MainModel(store, shell);
        store.ConnectTo(new Endpoint(address, "x"));
        await Until(() => m.Screen == Screen.Empty);
        Check(!m.HasStateLink, "where the list is isn't known yet");
        m.SetServer(new ServerInfo(true, true, false, false, null));
        Same(m.StateLink, "Use an online list…");
        m.StateLinkAction();
        Check(shell.Onlines == 1 && shell.Connections == 0);
        m.SetServer(new ServerInfo(true, true, false, false, null, IsOnline: true));
        Check(m.Screen == Screen.Empty && !m.HasStateLink);

        // Which agents are connected isn't known: only what the user can do.
        Same((m.StateTitle, m.StateText, m.StateButton, m.HasStatePrompt, m.OffersNew), ("Try it out", "", "New to-do", false, false));
        // None: the prompt couldn't work yet.
        var info = new ServerInfo(true, true, false, false, null);
        m.SetServer(info with { Agents = "" });
        Same((m.StateButton, m.HasStatePrompt, m.OffersNew), ("Connect an agent", false, true));
        Check(m.StateText.StartsWith("Connect an agent such as"), m.StateText);
        m.StateAction();
        Same(shell.Agents, 1);
        m.SetServer(info with { Agents = "Claude Code or Codex" });
        Same(m.StateText, "Paste this prompt into a new chat in Claude Code or Codex. Your first to-do then appears here by itself.");
        Same((m.StateButton, m.StatePrompt, m.OffersNew), ("Copy prompt", Wording.FirstPrompt, true));
        m.StateAction();
        Same((shell.Clipboard, m.Toast?.Text, m.HasDialog), (Wording.FirstPrompt, "Copied", false));
        Check(m.Nav.All(n => n.Count == ""));

        // Everything is finished: an empty view, not a first start.
        finished = true;
        await store.Refresh();
        Same((m.Screen, m.EmptyText), (Screen.List, "Nothing here right now."));
        store.Close();
    }
}
