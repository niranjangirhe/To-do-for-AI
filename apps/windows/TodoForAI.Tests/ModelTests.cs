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
    public int Starts, Connections;
    public bool Copy(string text) { if (ClipboardWorks) Clipboard = text; return ClipboardWorks; }
    public void StartServer() => Starts++;
    public void ShowConnectionSettings() => Connections++;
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
        Same(m.Nav.Count, 5);
        store.ConnectTo(new Endpoint("http://127.0.0.1:9", "x", true));
        await Until(() => store.State == StoreState.Unreachable);
        Same(m.Screen, Screen.Loading); // `todo status` hasn't answered yet
        m.SetServer(new ServerInfo(true, true, false, false, false, null));
        Same(m.Screen, Screen.Stopped);
        Same(m.StateTitle, "The list is stopped");
        Check(!m.ShowsTitleSearch && !m.ShowsSearchButton, "nothing to search");
        m.StateAction();
        Same(shell.Starts, 1);
        m.SetServer(new ServerInfo(true, false, false, false, false, null));
        Same(m.Screen, Screen.Disconnected);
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
}
