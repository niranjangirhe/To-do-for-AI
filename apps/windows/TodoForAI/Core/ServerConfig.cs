using System;
using System.Collections.Generic;
using System.Globalization;
using System.IO;
using System.Text;

namespace TodoForAI.Core;

/// <summary>Where the list is and how to sign in. ToString leaves the token
/// out, so it can't end up in a log or an error message.</summary>
public sealed record Endpoint(string BaseUrl, string Token)
{
    public override string ToString() => BaseUrl;
}

/// <summary>
/// Reads config.toml in the data folder (internal/config/config.go). The app
/// never writes it: changes go through `todo config set`. Only the simple
/// `key = value` lines that file has are understood.
/// </summary>
public static class ServerConfig
{
    public const int DefaultPort = 47821;

    /// <summary>The data folder of a copy run beside the installed one, as in
    /// testing, or null. TODO_FOR_AI_HOME is the name before 0.6.</summary>
    public static string? HomeOverride =>
        Environment.GetEnvironmentVariable("FETCHUP_HOME") is { Length: > 0 } h ? h
        : Environment.GetEnvironmentVariable("TODO_FOR_AI_HOME") is { Length: > 0 } old ? old : null;

    public static string DefaultHome =>
        HomeOverride ?? HomeIn(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData));

    /// <summary>While only a folder with the name from before 0.6 exists, that
    /// one is in use; the server moves it (internal/config/config.go).</summary>
    public static string HomeIn(string localAppData)
    {
        var home = Path.Combine(localAppData, "fetchup");
        var old = Path.Combine(localAppData, "todo-for-ai");
        return !Directory.Exists(home) && Directory.Exists(old) ? old : home;
    }

    /// <summary>Null when the file isn't there yet (`todo` makes it) or has
    /// no token.</summary>
    public static Endpoint? Load(string home)
    {
        var path = Path.Combine(home, "config.toml");
        try { return File.Exists(path) ? Parse(File.ReadAllText(path)) : null; }
        catch (IOException) { return null; }
        catch (UnauthorizedAccessException) { return null; }
    }

    public static Endpoint? Parse(string text)
    {
        var v = ParseToml(text);
        string Get(string key) => v.TryGetValue(key, out var s) ? s : "";
        var port = int.TryParse(Get("port").Replace("_", ""), NumberStyles.None, CultureInfo.InvariantCulture, out var p) && p > 0 ? p : DefaultPort;
        return Get("token").Length == 0 ? null : new Endpoint($"http://127.0.0.1:{port}", Get("token"));
    }

    /// <summary>Top-level `key = value` pairs: basic and literal strings, and
    /// bare values as they are.</summary>
    public static Dictionary<string, string> ParseToml(string text)
    {
        var values = new Dictionary<string, string>();
        foreach (var raw in text.TrimStart('\uFEFF').Split('\n'))
        {
            var line = raw.Trim();
            if (line.Length == 0 || line[0] == '#') continue;
            if (line[0] == '[') break; // a table: nothing of ours is in one
            var eq = line.IndexOf('=');
            if (eq < 1) continue;
            var key = line[..eq].Trim().Trim('"', '\'');
            values[key] = Value(line[(eq + 1)..].Trim());
        }
        return values;
    }

    static string Value(string s)
    {
        if (s.Length == 0) return "";
        if (s[0] == '\'')
        {
            var end = s.IndexOf('\'', 1);
            return end < 0 ? s[1..] : s[1..end];
        }
        if (s[0] != '"')
        {
            var hash = s.IndexOf('#');
            return (hash < 0 ? s : s[..hash]).Trim();
        }
        var b = new StringBuilder();
        for (var i = 1; i < s.Length && s[i] != '"'; i++)
        {
            if (s[i] != '\\' || i + 1 >= s.Length) { b.Append(s[i]); continue; }
            var c = s[++i];
            switch (c)
            {
                case 'b': b.Append('\b'); break;
                case 't': b.Append('\t'); break;
                case 'n': b.Append('\n'); break;
                case 'f': b.Append('\f'); break;
                case 'r': b.Append('\r'); break;
                case 'u' or 'U':
                    var n = c == 'u' ? 4 : 8;
                    if (i + n < s.Length && int.TryParse(s.AsSpan(i + 1, n), NumberStyles.HexNumber, CultureInfo.InvariantCulture, out var code)
                        && code is >= 0 and <= 0x10FFFF and not (>= 0xD800 and <= 0xDFFF))
                    {
                        b.Append(char.ConvertFromUtf32(code));
                        i += n;
                    }
                    break;
                default: b.Append(c); break; // \" and \\
            }
        }
        return b.ToString();
    }
}
