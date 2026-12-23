using System;
using System.Collections.Concurrent;
using System.Collections.Generic;
using System.Diagnostics;
using System.Linq;
using System.Runtime.CompilerServices;
using System.Threading;
using System.Threading.Tasks;

namespace TodoForAI.Tests;

/// <summary>A few lines instead of a test framework: no packages needed.</summary>
public static class Program
{
    static int passed;
    static readonly List<string> failed = [];
    static string current = "";

    public static int Main(string[] args)
    {
        var home = args.SkipWhile(a => a != "-server").Skip(1).FirstOrDefault();
        Run("logic", () => { LogicTests.All(); return Task.CompletedTask; });
        Run("xaml", () => { XamlTests.All(); return Task.CompletedTask; });
        Run("your list", YourListTests.All);
        Run("models, no server", ModelTests.WithoutServer);
        Run("empty list", ModelTests.EmptyList);
        if (home != null) Run("server", () => ServerTests.All(home));
        else Console.WriteLine("(server tests skipped: pass -server <test data folder>)");
        Console.WriteLine();
        foreach (var f in failed) Console.WriteLine("FAILED " + f);
        Console.WriteLine($"{passed} checks passed, {failed.Count} failed");
        return failed.Count == 0 ? 0 : 1;
    }

    static void Run(string name, Func<Task> test)
    {
        current = name;
        var clock = Stopwatch.StartNew();
        try { OneThread.Run(test); }
        catch (Exception e) { failed.Add($"{name}: {e}"); }
        Console.WriteLine($"{name}: {clock.ElapsedMilliseconds} ms");
    }

    public static void Check(bool ok, string? detail = null,
        [CallerArgumentExpression(nameof(ok))] string what = "", [CallerLineNumber] int line = 0)
    {
        if (ok) passed++;
        else failed.Add($"{current}, line {line}: {what}{(detail == null ? "" : " (" + detail + ")")}");
    }

    public static void Same<T>(T got, T want, [CallerArgumentExpression(nameof(got))] string what = "", [CallerLineNumber] int line = 0) =>
        Check(EqualityComparer<T>.Default.Equals(got, want), $"got “{got}”, want “{want}”", what, line);

    /// <summary>Waits for something the server or a timer brings about.</summary>
    public static async Task Until(Func<bool> ok, [CallerArgumentExpression(nameof(ok))] string what = "", [CallerLineNumber] int line = 0)
    {
        var clock = Stopwatch.StartNew();
        while (!ok() && clock.Elapsed < TimeSpan.FromSeconds(8)) await Task.Delay(15);
        Check(ok(), "waited 8 seconds", what, line);
    }
}

/// <summary>Runs everything on one thread with a queue, as WPF's dispatcher
/// does, so the models see the same order of events.</summary>
sealed class OneThread : SynchronizationContext
{
    readonly BlockingCollection<(SendOrPostCallback, object?)> queue = [];
    public override void Post(SendOrPostCallback d, object? state) { try { queue.Add((d, state)); } catch (InvalidOperationException) { } }

    public static void Run(Func<Task> work)
    {
        var context = new OneThread();
        SetSynchronizationContext(context);
        var task = work();
        task.ContinueWith(_ => context.queue.CompleteAdding(), TaskScheduler.Default);
        foreach (var (d, state) in context.queue.GetConsumingEnumerable()) d(state);
        task.GetAwaiter().GetResult();
    }
}
