using System;
using System.Collections.Generic;
using System.Linq;

namespace TodoForAI.Core;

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

/// <summary>Which agents "Set up" connects: every installed one, unless the
/// user unticks it first.</summary>
public sealed class AgentChoice
{
    readonly HashSet<string> leftOut = [];

    public event Action? Changed;

    public bool IsTicked(AgentStatus a) => a.Configured || (a.Installed && !leftOut.Contains(a.Agent));

    public void Tick(AgentStatus a, bool ticked)
    {
        if (ticked ? leftOut.Remove(a.Agent) : leftOut.Add(a.Agent)) Changed?.Invoke();
    }

    public List<AgentStatus> ToSetUp(IEnumerable<AgentStatus>? agents) =>
        (agents ?? []).Where(a => a.WantsSetup && IsTicked(a)).ToList();

    /// <summary>Said under an agent that isn't connected yet.</summary>
    public string Says(AgentStatus a) => IsTicked(a) ? "Will be connected" : "Won’t be connected";
}
