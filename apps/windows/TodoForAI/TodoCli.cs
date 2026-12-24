using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Text;
using System.Text.Json;
using System.Text.Json.Serialization;
using System.Threading.Tasks;
using TodoForAI.Core;

namespace TodoForAI;

/// <summary>
/// Runs the bundled `todo.exe`. The app keeps no logic of its own for
/// agents, config or the server: it calls `todo` commands, which the CLI and
/// the Mac app share (docs/WINDOWS-APP-PLAN.md, Mac plan D1).
/// </summary>
public static class TodoCli
{
    public sealed class Failure(string message, string output = "") : Exception(message)
    {
        /// <summary>What it wrote to stdout: with --json, the reason.</summary>
        public string Output => output;
    }

    static readonly UTF8Encoding Utf8NoBom = new(encoderShouldEmitUTF8Identifier: false);

    static readonly JsonSerializerOptions Json = new()
    {
        PropertyNamingPolicy = JsonNamingPolicy.SnakeCaseLower,
        PropertyNameCaseInsensitive = true,
    };

    /// <summary>
    /// todo.exe next to the app. For development, TODO_BIN overrides it, and
    /// dist\windows\todo.exe in the repository is the fallback.
    /// </summary>
    public static string? Binary
    {
        get
        {
            var env = Environment.GetEnvironmentVariable("TODO_BIN");
            if (!string.IsNullOrEmpty(env) && File.Exists(env)) return env;
            var bundled = Path.Combine(AppContext.BaseDirectory, "todo.exe");
            if (File.Exists(bundled)) return bundled;
            // bin\Debug\net10.0-windows…\ → repository root
            for (var dir = new DirectoryInfo(AppContext.BaseDirectory); dir != null; dir = dir.Parent)
            {
                var dev = Path.Combine(dir.FullName, "dist", "windows", "todo.exe");
                if (File.Exists(dev)) return dev;
            }
            return null;
        }
    }

    /// <summary>
    /// Runs `todo args…` without a console window and returns stdout. A
    /// non-zero exit throws with the command's error message. `input` goes
    /// to standard input (secrets go there, never in the arguments).
    /// </summary>
    public static async Task<string> Run(IEnumerable<string> args, string? input = null)
    {
        var bin = Binary ?? throw new Failure("The todo program is missing from the app. Reinstall To-do for AI.");
        var psi = new ProcessStartInfo(bin)
        {
            UseShellExecute = false,
            CreateNoWindow = true,
            RedirectStandardOutput = true,
            RedirectStandardError = true,
            RedirectStandardInput = true,
            StandardOutputEncoding = Encoding.UTF8,
            StandardErrorEncoding = Encoding.UTF8,
            StandardInputEncoding = Utf8NoBom,
        };
        foreach (var a in args) psi.ArgumentList.Add(a);

        using var p = Process.Start(psi) ?? throw new Failure("Couldn't start todo.exe.");
        if (input != null) await p.StandardInput.WriteLineAsync(input);
        p.StandardInput.Close();
        var outTask = p.StandardOutput.ReadToEndAsync();
        var errTask = p.StandardError.ReadToEndAsync();
        await p.WaitForExitAsync();
        var stdout = await outTask;
        var stderr = await errTask;
        if (p.ExitCode != 0)
        {
            var msg = (stderr.Length > 0 ? stderr : stdout).Trim().Replace("todo: ", "");
            throw new Failure(msg.Length > 0 ? msg : $"todo {psi.ArgumentList[0]} failed", stdout);
        }
        return stdout;
    }

    /// <summary>A command that tests, switches or copies a list. It answers
    /// with JSON also when it fails.</summary>
    public static async Task<DatabaseAnswer> Database(IEnumerable<string> args, DatabaseTarget? target)
    {
        try
        {
            var text = await Run([.. args, .. target == null ? Array.Empty<string>() : ["--stdin"], "--json"], target?.Json);
            return JsonSerializer.Deserialize<DatabaseAnswer>(text, Json) ?? DatabaseAnswer.Failed("todo returned nothing.");
        }
        catch (Failure f)
        {
            try
            {
                if (JsonSerializer.Deserialize<DatabaseAnswer>(f.Output, Json) is { Message.Length: > 0 } a) return a with { Ok = false };
            }
            catch (JsonException) { /* not JSON: the message says it */ }
            return DatabaseAnswer.Failed(f.Message);
        }
        catch (Exception e) { return DatabaseAnswer.Failed(e.Message); }
    }

    public static Task<string> Run(params string[] args) => Run((IEnumerable<string>)args);

    /// <summary>todow.exe next to todo.exe: the same program without a
    /// console window, which the scheduled task runs.</summary>
    public static string? ServiceProgram
    {
        get
        {
            var bin = Binary;
            if (bin == null) return null;
            var w = Path.Combine(Path.GetDirectoryName(Path.GetFullPath(bin))!, "todow.exe");
            return File.Exists(w) ? w : null;
        }
    }

    public static async Task<InstallStatus> Status()
    {
        var text = await Run("status", "--json");
        return JsonSerializer.Deserialize<InstallStatus>(text, Json)
               ?? throw new Failure("todo status returned nothing");
    }

    /// <summary>A one-time sign-in link for the viewer. `todo open` also
    /// makes sure the local server is running first.</summary>
    public static async Task<Uri> SignInLink(string? item = null)
    {
        var args = new List<string> { "open", "--print" };
        if (item != null) args.Add(item);
        var text = (await Run(args)).Trim();
        if (Uri.TryCreate(text, UriKind.Absolute, out var u) && (u.Scheme == "http" || u.Scheme == "https"))
            return u;
        throw new Failure($"Unexpected sign-in link: {text}");
    }
}

/// <summary>`todo status --json`.</summary>
public sealed record InstallStatus(
    string Version,
    int Schema,
    string DataFolder,
    string? Database,
    string? Provider,
    string? OnlineAddress,
    bool Running,
    string? ServerVersion,
    bool Managed,
    string? ServiceExe,
    string? Problem,
    string? ProblemDetail,
    string? Cli,
    List<AgentStatus>? Agents)
{
    public ListPlace Place => ListPlaces.From(Database);

    public ListStatus List => new(Place, Running, Database, Provider, OnlineAddress,
        string.IsNullOrEmpty(Problem) ? null : Problem, string.IsNullOrEmpty(ProblemDetail) ? null : ProblemDetail);
}

public sealed record AgentStatus(
    string Agent,
    string Name,
    bool Installed,
    bool Configured,
    string ConfigPath,
    string? Problem,
    // Set up, but without the guide for agents (from before 0.6).
    bool NeedsGuide = false)
{
    /// <summary>What Set up would do something for.</summary>
    public bool WantsSetup => (Installed && !Configured) || NeedsGuide;
}
