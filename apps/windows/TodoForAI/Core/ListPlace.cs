using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text.Json;

namespace TodoForAI.Core;

/// <summary>The three places a list can be (docs/DATABASE-SETTINGS-PLAN.md).</summary>
public enum ListPlace { ThisPc, Online, Shared }

public static class ListPlaces
{
    public static readonly ListPlace[] All = [ListPlace.ThisPc, ListPlace.Online, ListPlace.Shared];

    /// <summary>`mode` and `database` as `todo status --json` gives them.</summary>
    public static ListPlace From(string mode, string? database) =>
        mode == "remote" ? ListPlace.Shared : database is null or "" or "local" ? ListPlace.ThisPc : ListPlace.Online;

    public static string Title(this ListPlace p) => p switch
    {
        ListPlace.ThisPc => "Only on this PC",
        ListPlace.Online => "Online, for all your devices",
        _ => "A list someone shares with you",
    };

    public static string Explanation(this ListPlace p) => p switch
    {
        ListPlace.ThisPc => "Your list stays on this computer. Nothing to set up.",
        ListPlace.Online => "Your list is kept in an online database you own, so your other computers can use it too.",
        _ => "Connect to a To-do for AI server that you or your team already runs.",
    };

    /// <summary>Inside a sentence: "They are safe in the list on this PC".</summary>
    public static string Phrase(this ListPlace p) => p switch
    {
        ListPlace.ThisPc => "the list on this PC",
        ListPlace.Online => "your online list",
        _ => "the shared list",
    };

    public static string PhraseStart(this ListPlace p) => char.ToUpperInvariant(p.Phrase()[0]) + p.Phrase()[1..];

    /// <summary>"no to-dos", "1 to-do", "24 to-dos".</summary>
    public static string ToDos(int n) => n == 0 ? "no to-dos" : n == 1 ? "1 to-do" : $"{n} to-dos";
}

/// <summary>What `todo status --json` says about where the list is.</summary>
public sealed record ListStatus(ListPlace Place, bool Running, string ServerUrl, string? Database = null, string? Provider = null,
    string? OnlineAddress = null, string? Problem = null, string? ProblemDetail = null)
{
    public bool IsFine => Running && Problem == null;

    /// <summary>The user's list that isn't in use: on this PC, or online if
    /// one was used before.</summary>
    public ListPlace? Other => Place switch
    {
        ListPlace.Online => ListPlace.ThisPc,
        ListPlace.ThisPc when !string.IsNullOrEmpty(OnlineAddress) => ListPlace.Online,
        _ => null,
    };
}

/// <summary>What `todo config test|set database … --json` and `todo copy …
/// --json` print: the counts, or why it didn't work.</summary>
public sealed record DatabaseAnswer(bool Ok, int Items = 0, int Skipped = 0, int Projects = 0, string? Provider = null,
    string? Code = null, string? Message = null, string? Detail = null)
{
    public static DatabaseAnswer Failed(string message) => new(false, Message: message);
}

/// <summary>An online database as typed in: its address, or its parts.</summary>
public sealed class DatabaseTarget : Observable
{
    bool usesParts;
    string address = "", host = "", port = "", database = "", user = "", password = "";

    public DatabaseTarget(string? savedAddress = null)
    {
        SavedAddress = savedAddress ?? "";
        address = SavedAddress;
    }

    /// <summary>The address whose password `todo` has.</summary>
    public string SavedAddress { get; }

    public bool UsesParts { get => usesParts; set { if (Set(ref usesParts, value)) { Raise(nameof(IsWhole)); Raise(nameof(PasswordHint)); } } }
    public bool IsWhole { get => !usesParts; set => UsesParts = !value; }

    public string Address
    {
        get => address;
        set
        {
            var (shown, secret) = Split(value);
            Set(ref address, shown);
            // The text box still has what was pasted, also when the part
            // that stays is the same as before.
            if (shown != value) Raise(nameof(Address));
            if (secret != null) Password = secret;
            Raise(nameof(PasswordHint));
        }
    }

    public string Host { get => host; set => Set(ref host, value); }
    public string Port { get => port; set => Set(ref port, value); }
    public string Database { get => database; set => Set(ref database, value); }
    public string User { get => user; set => Set(ref user, value); }
    public string Password { get => password; set => Set(ref password, value ?? ""); }

    public bool IsEmpty => (usesParts ? host : address).Trim().Length == 0;

    public string PasswordHint =>
        usesParts ? ""
        : !IsEmpty && address == SavedAddress ? "Saved (leave empty to keep)"
        : "Moves here when you paste the address";

    /// <summary>What `todo … --stdin` reads.</summary>
    public string Json
    {
        get
        {
            var o = new Dictionary<string, object>();
            if (usesParts)
            {
                o["host"] = host;
                o["user"] = user;
                o["database"] = database;
                // -1 is refused with a clear message.
                if (port.Trim().Length > 0)
                    o["port"] = int.TryParse(port.Trim(), NumberStyles.None, CultureInfo.InvariantCulture, out var p) ? p : -1;
            }
            else o["address"] = address;
            if (password.Length > 0) o["password"] = password;
            return JsonSerializer.Serialize(o);
        }
    }

    /// <summary>Without the password, so it can't end up in a log.</summary>
    public override string ToString() => usesParts ? host : address;

    /// <summary>Takes a password that was pasted with the address out of it,
    /// so it doesn't stay readable on the screen.</summary>
    static (string Address, string? Password) Split(string text)
    {
        var scheme = text.IndexOf("://", StringComparison.Ordinal);
        var at = text.LastIndexOf('@');
        if (scheme < 0 || at < scheme + 3) return (text, null);
        var colon = text.IndexOf(':', scheme + 3, at - scheme - 3);
        if (colon < 0) return (text, null);
        var raw = text[(colon + 1)..at];
        // Supabase's placeholder isn't a password.
        var isSecret = raw.Length > 0 && !raw.Equals("[YOUR-PASSWORD]", StringComparison.OrdinalIgnoreCase);
        return (text[..colon] + text[at..], isSecret ? Uri.UnescapeDataString(raw) : null);
    }
}
